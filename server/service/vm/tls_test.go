package vm

import (
	"context"
	"crypto/tls"
	"crypto/x509"
	"encoding/json"
	"encoding/pem"
	"net"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"NanoKVM-Server/certificate"
	"NanoKVM-Server/config"

	"github.com/gin-gonic/gin"
	"github.com/spf13/viper"
	"gopkg.in/yaml.v3"
)

// tlsDevice keeps the handlers away from the files and services of the machine
// that runs the tests.
type tlsDevice struct {
	t        *testing.T
	yaml     string
	restarts chan struct{}
}

func newTLSDevice(t *testing.T, configuration string) *tlsDevice {
	t.Helper()
	gin.SetMode(gin.TestMode)
	directory := t.TempDir()
	device := &tlsDevice{t: t, yaml: filepath.Join(directory, "server.yaml"), restarts: make(chan struct{}, 10)}
	writeTestFile(t, device.yaml, configuration)

	conf := config.GetInstance()
	savedConfig, savedDevice, savedOwner := *conf, certificate.Device, certificate.Owner
	savedRestart, savedDelay, savedSource := restartService, restartDelay, HTTPSCertificate
	savedPath := viper.ConfigFileUsed()
	t.Cleanup(func() {
		*conf, certificate.Device, certificate.Owner = savedConfig, savedDevice, savedOwner
		restartService, restartDelay, HTTPSCertificate = savedRestart, savedDelay, savedSource
		viper.SetConfigFile(savedPath)
	})

	viper.SetConfigFile(device.yaml)
	certificate.Device = certificate.Files{Crt: filepath.Join(directory, "server.crt"), Key: filepath.Join(directory, "server.key")}
	custom := filepath.Join(directory, "custom.pem")
	certificate.Owner = certificate.Files{Crt: custom, Key: custom}
	conf.Cert = device.stored().Cert
	restartService = func() error { device.restarts <- struct{}{}; return nil }
	restartDelay = 0
	HTTPSCertificate = nil
	return device
}

func (d *tlsDevice) stored() config.Config {
	d.t.Helper()
	data, err := os.ReadFile(d.yaml)
	if err != nil {
		d.t.Fatal(err)
	}
	var conf config.Config
	if err = yaml.Unmarshal(data, &conf); err != nil {
		d.t.Fatal(err)
	}
	return conf
}

// post calls the handler for a client that reached the device at 192.0.2.7.
func (d *tlsDevice) post(handler gin.HandlerFunc, body any, wantRestart bool) (int, string) {
	d.t.Helper()
	data, err := json.Marshal(body)
	if err != nil {
		d.t.Fatal(err)
	}
	request := httptest.NewRequest(http.MethodPost, "/", strings.NewReader(string(data)))
	request.Header.Set("Content-Type", "application/json")
	request = request.WithContext(context.WithValue(request.Context(), http.LocalAddrContextKey,
		net.Addr(&net.TCPAddr{IP: net.ParseIP("192.0.2.7"), Port: 80})))
	recorder := httptest.NewRecorder()
	engine := gin.New()
	engine.POST("/", handler)
	engine.ServeHTTP(recorder, request)

	var rsp struct {
		Code int
		Msg  string
	}
	if err = json.Unmarshal(recorder.Body.Bytes(), &rsp); err != nil {
		d.t.Fatal(err)
	}
	wait := time.Second
	if !wantRestart {
		wait = 50 * time.Millisecond
	}
	select {
	case <-d.restarts:
		if !wantRestart {
			d.t.Fatalf("the server restarts after %d %q", rsp.Code, rsp.Msg)
		}
	case <-time.After(wait):
		if wantRestart {
			d.t.Fatalf("the server does not restart after %d %q", rsp.Code, rsp.Msg)
		}
	}
	return rsp.Code, rsp.Msg
}

// leaf loads what the next start uses.
func (d *tlsDevice) leaf() *x509.Certificate {
	d.t.Helper()
	files := d.stored().Cert
	pair, err := tls.LoadX509KeyPair(files.Crt, files.Key)
	if err != nil {
		d.t.Fatal(err)
	}
	return pair.Leaf
}

func TestTurningHTTPSOnAndOff(t *testing.T) {
	// The relative paths are the ones earlier releases wrote into every file.
	device := newTLSDevice(t, "proto: http\ncert:\n    crt: server.crt\n    key: server.key\n# mine\n")
	service := NewService()

	if code, msg := device.post(service.SetTls, map[string]bool{"enabled": true}, true); code != 0 {
		t.Fatalf("turn on: %d %s", code, msg)
	}
	first := device.leaf()
	if device.stored().Proto != "https" || !slices.ContainsFunc(first.IPAddresses, net.ParseIP("192.0.2.7").Equal) {
		t.Fatalf("proto = %s, certificate for %v", device.stored().Proto, first.IPAddresses)
	}

	config.GetInstance().Cert = device.stored().Cert
	for _, enabled := range []bool{false, true} {
		if code, msg := device.post(service.SetTls, map[string]bool{"enabled": enabled}, true); code != 0 {
			t.Fatalf("enabled = %v: %d %s", enabled, code, msg)
		}
		if got := device.stored().Proto == "https"; got != enabled {
			t.Fatalf("enabled = %v, want %v", got, enabled)
		}
	}
	if !device.leaf().Equal(first) {
		t.Fatal("the certificate changed when HTTPS was turned off and on")
	}
}

func TestUploadAndRenewCertificate(t *testing.T) {
	device := newTLSDevice(t, "proto: https\n")
	service := NewService()

	// Any pair will do as the owner's.
	owner := certificate.Files{Crt: filepath.Join(t.TempDir(), "a.crt"), Key: filepath.Join(t.TempDir(), "a.key")}
	made := certificate.Device
	certificate.Device = owner
	if err := certificate.Renew(nil); err != nil {
		t.Fatal(err)
	}
	certificate.Device = made
	crt, _ := os.ReadFile(owner.Crt)
	key, _ := os.ReadFile(owner.Key)
	block, _ := pem.Decode(crt)

	code, msg := device.post(service.UploadCertificate, map[string]string{"certificate": string(crt), "key": string(crt)}, false)
	if code != -2 || msg == "" || device.stored().Cert.Crt != "" {
		t.Fatalf("a certificate without its key: %d %q, configured %q", code, msg, device.stored().Cert.Crt)
	}
	if exists(certificate.Owner.Crt) {
		t.Fatal("a refused certificate was stored")
	}

	code, msg = device.post(service.UploadCertificate, map[string]string{"certificate": string(crt), "key": string(key)}, true)
	if code != 0 || string(device.leaf().Raw) != string(block.Bytes) {
		t.Fatalf("upload: %d %q", code, msg)
	}
	if info, err := os.Stat(certificate.Owner.Key); err != nil || info.Mode().Perm() != 0o600 {
		t.Fatalf("the key is stored with %v, %v", info, err)
	}

	// Off and on again keeps it.
	device.post(service.SetTls, map[string]bool{"enabled": false}, true)
	device.post(service.SetTls, map[string]bool{"enabled": true}, true)
	if device.stored().Cert.Crt != certificate.Owner.Crt || device.stored().Proto != "https" {
		t.Fatalf("configured after off and on: %+v", device.stored().Cert)
	}

	if code, msg = device.post(service.RenewCertificate, nil, true); code != 0 {
		t.Fatalf("renew: %d %q", code, msg)
	}
	if string(device.leaf().Raw) == string(block.Bytes) || exists(certificate.Owner.Key) {
		t.Fatal("the certificate of the owner is still there")
	}
}

func TestTLSState(t *testing.T) {
	device := newTLSDevice(t, "proto: http\n")
	get := func() (state struct {
		Data struct {
			Enabled     bool
			Certificate *struct {
				MadeByDevice bool
				Names        []string
				Fingerprint  string
			}
		}
	}) {
		recorder := httptest.NewRecorder()
		context, _ := gin.CreateTestContext(recorder)
		NewService().GetTls(context)
		if err := json.Unmarshal(recorder.Body.Bytes(), &state); err != nil {
			device.t.Fatal(err)
		}
		return state
	}
	if state := get(); state.Data.Enabled || state.Data.Certificate != nil {
		t.Fatalf("plain HTTP: %+v", state)
	}

	HTTPSCertificate = certificate.Open(certificate.Device)
	if _, err := HTTPSCertificate.Get(nil); err != nil {
		t.Fatal(err)
	}
	state := get()
	if !state.Data.Enabled || !state.Data.Certificate.MadeByDevice || len(state.Data.Certificate.Fingerprint) != 32*3-1 ||
		!slices.Contains(state.Data.Certificate.Names, "127.0.0.1") {
		t.Fatalf("HTTPS: %+v %+v", state.Data, state.Data.Certificate)
	}
}

// A device from before server.yaml gets one that keeps plain HTTP. A new one
// gets none, which the server takes as "new".
func TestMigrationKeepsPlainHTTPOnAnUpgradedDevice(t *testing.T) {
	const own = "proto: https\nport:\n    http: 80\n    https: 8443\n"
	for _, test := range []struct{ name, script, file, content, want string }{
		{"upgraded, no file", oldSSHScript, "", "", "proto: http\nport:\n    http: 80\n    https: 443\n"},
		{"upgraded, own file", oldSSHScript, "server.yaml", own, own},
		{"upgraded, empty file", oldSSHScript, "server.yaml", "", ""},
		{"upgraded, other name", oldSSHScript, "server.yml", own, ""},
		{"new", currentSSHScript(t), "", "", ""},
	} {
		t.Run(test.name, func(t *testing.T) {
			root, _, _ := deviceRoot(t, test.script)
			if test.file != "" {
				writeTestFile(t, filepath.Join(root, "etc/kvm", test.file), test.content)
			}
			migrateAccess(t, root)
			content, _ := os.ReadFile(filepath.Join(root, "etc/kvm/server.yaml"))
			if string(content) != test.want {
				t.Fatalf("server.yaml = %q, want %q", content, test.want)
			}
		})
	}
}
