package download

import (
	"context"
	"crypto/tls"
	"crypto/x509"
	"encoding/json"
	"errors"
	"fmt"
	"net"
	"net/http"
	"net/http/httptest"
	"net/netip"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/gin-gonic/gin"

	"NanoKVM-Server/proto"
)

const testImage = "not really an image"

// testDevice runs the download handlers against a temporary directory.
type testDevice struct {
	*Service
	t        *testing.T
	router   *gin.Engine
	released chan struct{}
}

// newTestDevice returns a device whose real address policy, with private
// networks allowed, makes one exception: the listed servers. Test servers
// listen on the loopback interface, so every other one stands for a service
// that must not be reached.
func newTestDevice(t *testing.T, public ...*httptest.Server) *testDevice {
	t.Helper()

	savedSentinel, savedDirectory := transferSentinelPath, imageDirectory
	savedBegin, savedInstall := beginDataPartitionWrite, installImage
	t.Cleanup(func() {
		transferSentinelPath, imageDirectory = savedSentinel, savedDirectory
		beginDataPartitionWrite, installImage = savedBegin, savedInstall
	})

	device := &testDevice{t: t, released: make(chan struct{}, 1)}
	transferSentinelPath = filepath.Join(t.TempDir(), "transfer")
	imageDirectory = t.TempDir()
	beginDataPartitionWrite = func() (func(), error) {
		return func() { device.released <- struct{}{} }, nil
	}
	installImage = os.Rename

	allowed := map[string]bool{}
	for _, server := range public {
		allowed[server.Listener.Addr().String()] = true
	}
	policy := addressPolicy{allowPrivate: true, interfaceAddrs: net.InterfaceAddrs}
	device.Service = &Service{
		downloadStatus: downloadStatusIdle,
		source: newRemoteSource(func(addr netip.AddrPort) error {
			if allowed[addr.String()] {
				return nil
			}
			return policy.check(addr.Addr())
		}),
	}

	gin.SetMode(gin.TestMode)
	device.router = gin.New()
	device.router.POST("/image", device.DownloadImage)
	device.router.POST("/cancel", device.CancelDownloadImage)
	device.router.GET("/status", device.StatusImage)
	return device
}

func (d *testDevice) request(method, path, body string) (int, string, proto.StatusImageRsp) {
	d.t.Helper()

	req := httptest.NewRequest(method, path, strings.NewReader(body))
	req.Header.Set("Content-Type", "application/json")
	recorder := httptest.NewRecorder()
	d.router.ServeHTTP(recorder, req)

	var rsp struct {
		Code int                  `json:"code"`
		Data proto.StatusImageRsp `json:"data"`
	}
	if err := json.Unmarshal(recorder.Body.Bytes(), &rsp); err != nil {
		d.t.Fatalf("%s %s: %v in %q", method, path, err, recorder.Body)
	}
	return rsp.Code, recorder.Body.String(), rsp.Data
}

// start begins a download that has to be accepted.
func (d *testDevice) start(rawURL string) string {
	d.t.Helper()

	body, _ := json.Marshal(proto.DownloadImageReq{File: rawURL})
	code, raw, _ := d.request(http.MethodPost, "/image", string(body))
	if code != 0 {
		d.t.Fatalf("start %s: %s", rawURL, raw)
	}
	return raw
}

// finish waits for the running download to end, checks that it gave up the
// transfer slot and its temporary file, and returns the final status.
func (d *testDevice) finish() proto.StatusImageRsp {
	d.t.Helper()

	select {
	case <-d.released:
	case <-time.After(10 * time.Second):
		d.t.Fatal("the download did not end")
	}

	if _, err := os.Stat(transferSentinelPath); !os.IsNotExist(err) {
		d.t.Errorf("the transfer slot is still held: %v", err)
	}
	for _, name := range d.files() {
		if strings.HasPrefix(name, transferTempPrefix) {
			d.t.Errorf("temporary file %s was left behind", name)
		}
	}
	_, _, status := d.request(http.MethodGet, "/status", "")
	return status
}

func (d *testDevice) files() []string {
	d.t.Helper()

	entries, err := os.ReadDir(imageDirectory)
	if err != nil {
		d.t.Fatal(err)
	}
	names := make([]string, 0, len(entries))
	for _, entry := range entries {
		names = append(names, entry.Name())
	}
	return names
}

func newServer(t *testing.T, handler http.HandlerFunc) *httptest.Server {
	t.Helper()
	server := httptest.NewServer(handler)
	t.Cleanup(func() {
		// Close alone waits for a handler that is still blocked.
		server.CloseClientConnections()
		server.Close()
	})
	return server
}

// newInternalServer returns a server that serves an image to anyone who asks,
// and the number of requests that reached it.
func newInternalServer(t *testing.T) (*httptest.Server, *atomic.Int32) {
	t.Helper()
	var hits atomic.Int32
	server := newServer(t, func(w http.ResponseWriter, _ *http.Request) {
		hits.Add(1)
		fmt.Fprint(w, testImage)
	})
	return server, &hits
}

func TestDownloadRefusesInternalAddresses(t *testing.T) {
	internal, hits := newInternalServer(t)
	_, port, err := net.SplitHostPort(internal.Listener.Addr().String())
	if err != nil {
		t.Fatal(err)
	}

	redirect := func(status int, target string) http.HandlerFunc {
		return func(w http.ResponseWriter, r *http.Request) {
			http.Redirect(w, r, target, status)
		}
	}

	tests := []struct {
		name   string
		remote http.HandlerFunc // the download starts at internal when nil
		url    string
	}{
		{"address", nil, internal.URL + "/a.iso"},
		{"name", nil, "http://localhost:" + port + "/a.iso"},
		{"mapped address", nil, "http://[::ffff:127.0.0.1]:" + port + "/a.iso"},
		{"unspecified address", nil, "http://0.0.0.0:" + port + "/a.iso"},
		{"redirect to an address", redirect(http.StatusFound, internal.URL+"/a.iso"), ""},
		{"redirect to a name", redirect(http.StatusTemporaryRedirect, "http://localhost:"+port+"/a.iso"), ""},
		{"redirect without a host", redirect(http.StatusFound, "http://:"+port+"/a.iso"), ""},
		{"second redirect", func(w http.ResponseWriter, r *http.Request) {
			if r.URL.Path == "/a.iso" {
				http.Redirect(w, r, "/next", http.StatusMovedPermanently)
				return
			}
			http.Redirect(w, r, internal.URL+"/a.iso", http.StatusFound)
		}, ""},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			var device *testDevice
			target := tt.url
			if tt.remote == nil {
				device = newTestDevice(t)
			} else {
				remote := newServer(t, tt.remote)
				device = newTestDevice(t, remote)
				target = remote.URL + "/a.iso"
			}

			device.start(target)
			status := device.finish()
			if status.Status != string(downloadStatusFailed) || status.Reason != downloadReasonAddressRefused {
				t.Errorf("status = %+v, want failed with reason %s", status, downloadReasonAddressRefused)
			}
			if got := hits.Load(); got != 0 {
				t.Errorf("the internal server received %d requests", got)
			}
			if files := device.files(); len(files) != 0 {
				t.Errorf("stored %v", files)
			}
		})
	}
}

// A proxy would connect on this device's behalf to addresses that were never
// checked.
func TestRemoteSourceIgnoresProxyEnvironment(t *testing.T) {
	source := newRemoteSource(func(netip.AddrPort) error { return nil })
	if source.client.Transport.(*http.Transport).Proxy != nil {
		t.Fatal("image downloads go through the proxy the environment names")
	}
}

func TestDownloadRefusesRedirectToPlainHTTP(t *testing.T) {
	plain, hits := newInternalServer(t)
	secure := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		http.Redirect(w, r, plain.URL+"/a.iso", http.StatusFound)
	}))
	t.Cleanup(secure.Close)

	device := newTestDevice(t, plain, secure)
	roots := x509.NewCertPool()
	roots.AddCert(secure.Certificate())
	device.source.client.Transport.(*http.Transport).TLSClientConfig = &tls.Config{RootCAs: roots}

	device.start(secure.URL + "/a.iso")
	status := device.finish()
	if status.Status != string(downloadStatusFailed) || status.Reason != downloadReasonInsecureRedirect {
		t.Errorf("status = %+v, want failed with reason %s", status, downloadReasonInsecureRedirect)
	}
	if got := hits.Load(); got != 0 {
		t.Errorf("the plain HTTP server received %d requests", got)
	}
}

func TestDownloadLimitsRedirects(t *testing.T) {
	var hits atomic.Int32
	remote := newServer(t, func(w http.ResponseWriter, r *http.Request) {
		hits.Add(1)
		http.Redirect(w, r, "/a.iso", http.StatusFound)
	})
	device := newTestDevice(t, remote)

	device.start(remote.URL + "/a.iso")
	if status := device.finish(); status.Status != string(downloadStatusFailed) {
		t.Errorf("status = %+v, want failed", status)
	}
	if got := hits.Load(); got != maxRemoteRedirects+1 {
		t.Errorf("made %d requests, want %d", got, maxRemoteRedirects+1)
	}
}

// The name comes from the URL the user gave, whatever the server says.
func TestDownloadFollowsRedirectAndKeepsRequestedName(t *testing.T) {
	var referer atomic.Value
	remote := newServer(t, func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/debian 12.iso" {
			http.Redirect(w, r, "/mirror/other.img", http.StatusFound)
			return
		}
		referer.Store(r.Referer())
		w.Header().Set("Content-Disposition", `attachment; filename="evil.iso"`)
		fmt.Fprint(w, testImage)
	})
	device := newTestDevice(t, remote)

	device.start(remote.URL + "/debian%2012.iso?signature=secret")
	if status := device.finish(); status.Status != string(downloadStatusSuccess) || status.Reason != "" {
		t.Fatalf("status = %+v, want success", status)
	}
	if files := device.files(); len(files) != 1 || files[0] != "debian 12.iso" {
		t.Fatalf("stored %v, want only the requested name", files)
	}
	stored, err := os.ReadFile(filepath.Join(imageDirectory, "debian 12.iso"))
	if err != nil || string(stored) != testImage {
		t.Fatalf("stored %q, %v", stored, err)
	}
	if got := referer.Load(); got != "" {
		t.Errorf("the redirect target received Referer %q", got)
	}
}

func TestDownloadRejectsNameBeforeConnecting(t *testing.T) {
	remote, hits := newInternalServer(t)
	device := newTestDevice(t, remote)

	for _, target := range []string{
		remote.URL,
		remote.URL + "/",
		remote.URL + "/download?file=a.iso",
		remote.URL + "/a.zip",
		remote.URL + "/a.iso.exe",
		remote.URL + "/a%3Ab.iso",
		remote.URL + "/nul.iso",
		"ftp://example.com/a.iso",
		"http:///a.iso",
		"http://:80/a.iso",
	} {
		body, _ := json.Marshal(proto.DownloadImageReq{File: target})
		if code, _, _ := device.request(http.MethodPost, "/image", string(body)); code == 0 {
			t.Errorf("%s was accepted", target)
			device.finish()
		}
		if _, err := os.Stat(transferSentinelPath); !os.IsNotExist(err) {
			t.Errorf("%s took the transfer slot", target)
		}
	}
	if got := hits.Load(); got != 0 {
		t.Errorf("the server received %d requests", got)
	}
}

func TestDownloadStatusNamesOnlyTheFile(t *testing.T) {
	started, proceed := make(chan struct{}), make(chan struct{})
	remote := newServer(t, func(w http.ResponseWriter, r *http.Request) {
		if user, password, _ := r.BasicAuth(); user != "someuser" || password != "somepassword" {
			t.Errorf("credentials = %q, %q", user, password)
		}
		close(started)
		<-proceed
		fmt.Fprint(w, testImage)
	})
	device := newTestDevice(t, remote)

	target, err := url.Parse(remote.URL + "/private/a.iso?token=sometoken")
	if err != nil {
		t.Fatal(err)
	}
	target.User = url.UserPassword("someuser", "somepassword")

	accepted := device.start(target.String())
	<-started
	_, polled, status := device.request(http.MethodGet, "/status", "")
	close(proceed)
	device.finish()

	if status.Status != string(downloadStatusInProgress) || status.File != "a.iso" {
		t.Errorf("status = %+v, want a.iso in progress", status)
	}
	for _, body := range []string{accepted, polled} {
		for _, secret := range []string{"someuser", "somepassword", "sometoken", "private", target.Host} {
			if strings.Contains(body, secret) {
				t.Errorf("response %s contains %q", body, secret)
			}
		}
	}
}

func TestStalledDownloadReleasesTheSlot(t *testing.T) {
	// block keeps the connection open without sending anything more.
	block := func(w http.ResponseWriter, r *http.Request) {
		if err := http.NewResponseController(w).Flush(); err != nil {
			t.Error(err)
		}
		<-r.Context().Done()
	}

	tests := []struct {
		name    string
		handler http.HandlerFunc
	}{
		{"no response", func(_ http.ResponseWriter, r *http.Request) {
			<-r.Context().Done()
		}},
		{"redirect body", func(w http.ResponseWriter, r *http.Request) {
			w.Header().Set("Location", "/b.iso")
			w.Header().Set("Content-Length", "100")
			w.WriteHeader(http.StatusFound)
			block(w, r)
		}},
		{"image", func(w http.ResponseWriter, r *http.Request) {
			w.Header().Set("Content-Length", "1000")
			fmt.Fprint(w, testImage)
			block(w, r)
		}},
		{"image without a length", func(w http.ResponseWriter, r *http.Request) {
			fmt.Fprint(w, testImage)
			block(w, r)
		}},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			remote := newServer(t, func(w http.ResponseWriter, r *http.Request) {
				if r.URL.Path == "/good.iso" {
					fmt.Fprint(w, testImage)
					return
				}
				tt.handler(w, r)
			})
			device := newTestDevice(t, remote)
			device.source.startTimeout = 500 * time.Millisecond
			device.source.stallTimeout = 500 * time.Millisecond

			device.start(remote.URL + "/a.iso")
			if status := device.finish(); status.Status != string(downloadStatusFailed) {
				t.Errorf("status = %+v, want failed", status)
			}

			device.source.startTimeout = remoteStartTimeout
			device.source.stallTimeout = remoteStallTimeout
			device.start(remote.URL + "/good.iso")
			if status := device.finish(); status.Status != string(downloadStatusSuccess) {
				t.Errorf("next download: status = %+v, want success", status)
			}
			if files := device.files(); len(files) != 1 || files[0] != "good.iso" {
				t.Errorf("stored %v, want only good.iso", files)
			}
		})
	}
}

func TestStallErrorIsNotACancellation(t *testing.T) {
	stalled, stop := context.WithCancelCause(context.Background())
	stop(errRemoteStalled)
	if err := stallError(stalled, stalled.Err()); err != errRemoteStalled {
		t.Errorf("after a stall: %v", err)
	}

	cancelled, cancel := context.WithCancel(context.Background())
	cancel()
	if err := stallError(cancelled, cancelled.Err()); !errors.Is(err, context.Canceled) {
		t.Errorf("after a cancellation: %v", err)
	}
}

// Only silence counts as a stall: a transfer that keeps moving may take longer
// than either limit.
func TestSlowDownloadIsNotStalled(t *testing.T) {
	const chunks = 15
	remote := newServer(t, func(w http.ResponseWriter, _ *http.Request) {
		for range chunks {
			fmt.Fprint(w, testImage)
			if err := http.NewResponseController(w).Flush(); err != nil {
				t.Error(err)
			}
			time.Sleep(100 * time.Millisecond)
		}
	})
	device := newTestDevice(t, remote)
	device.source.startTimeout = 1200 * time.Millisecond
	device.source.stallTimeout = 1200 * time.Millisecond

	device.start(remote.URL + "/a.iso")
	if status := device.finish(); status.Status != string(downloadStatusSuccess) {
		t.Fatalf("status = %+v, want success", status)
	}
	stored, err := os.ReadFile(filepath.Join(imageDirectory, "a.iso"))
	if err != nil || string(stored) != strings.Repeat(testImage, chunks) {
		t.Fatalf("stored %d bytes, %v", len(stored), err)
	}
}

func TestCancelledDownloadIsNotAFailure(t *testing.T) {
	started := make(chan struct{})
	remote := newServer(t, func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Length", "1000")
		fmt.Fprint(w, testImage)
		if err := http.NewResponseController(w).Flush(); err != nil {
			t.Error(err)
		}
		close(started)
		<-r.Context().Done()
	})
	device := newTestDevice(t, remote)

	device.start(remote.URL + "/a.iso")
	<-started
	if code, body, _ := device.request(http.MethodPost, "/cancel", ""); code != 0 {
		t.Fatalf("cancel: %s", body)
	}
	if status := device.finish(); status.Status != string(downloadStatusIdle) {
		t.Errorf("status = %+v, want idle", status)
	}
	if files := device.files(); len(files) != 0 {
		t.Errorf("stored %v", files)
	}
}
