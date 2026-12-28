package network

import (
	"context"
	"encoding/json"
	"errors"
	"net"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"

	"NanoKVM-Server/proto"

	"github.com/gin-gonic/gin"
)

const setupKey = "ABCDEFGH2345"

func mustCIDR(t *testing.T, cidr string) net.Addr {
	t.Helper()
	ip, network, err := net.ParseCIDR(cidr)
	if err != nil {
		t.Fatal(err)
	}
	return &net.IPNet{IP: ip, Mask: network.Mask}
}

// newTestSetupAccess returns a guard for a device in setup mode, with the given
// addresses (interface name to CIDR).
func newTestSetupAccess(t *testing.T, addresses map[string]string) *setupAccess {
	t.Helper()
	interfaces := make(map[string][]net.Addr)
	for name, cidr := range addresses {
		interfaces[name] = []net.Addr{mustCIDR(t, cidr)}
	}

	return &setupAccess{
		inSetupMode: func() bool { return true },
		key:         func() string { return setupKey },
		interfaces:  func() (map[string][]net.Addr, error) { return interfaces, nil },
	}
}

func TestSetupNetworkCheck(t *testing.T) {
	const ap = "10.12.34.1/24"

	tests := []struct {
		name   string
		wlan0  string
		eth0   string
		local  string
		remote string
		want   bool
	}{
		{"client of the access point", ap, "192.168.1.5/24", "10.12.34.1:80", "10.12.34.100:5000", true},
		{"IPv4 client on a dual-stack listener", ap, "192.168.1.5/24", "[::ffff:10.12.34.1]:80", "[::ffff:10.12.34.100]:5000", true},
		{"wired network is a larger network around it", ap, "10.0.0.5/8", "10.12.34.1:80", "10.12.34.100:5000", true},
		{"wired client", ap, "192.168.1.5/24", "192.168.1.5:80", "192.168.1.9:5000", false},
		{"wired client with a route to the access point", ap, "192.168.1.5/24", "10.12.34.1:80", "192.168.1.9:5000", false},
		{"routed client", ap, "192.168.1.5/24", "10.12.34.1:80", "172.16.0.9:5000", false},
		{"wired client in a larger network", ap, "10.0.0.5/8", "10.0.0.5:80", "10.0.0.9:5000", false},
		{"wired network has the same subnet", ap, "10.12.34.7/24", "10.12.34.1:80", "10.12.34.100:5000", false},
		{"access point client that uses the wired address", ap, "192.168.1.5/24", "192.168.1.5:80", "10.12.34.100:5000", false},
		{"IPv6 link-local", "fe80::1/64", "fe80::2/64", "[fe80::1%wlan0]:80", "[fe80::9%wlan0]:5000", false},
		{"unknown addresses", ap, "192.168.1.5/24", "", "", false},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			access := newTestSetupAccess(t, map[string]string{"wlan0": tt.wlan0, "eth0": tt.eth0, "lo": "127.0.0.1/8"})
			request := httptest.NewRequest(http.MethodPost, "/", nil)
			request.RemoteAddr = tt.remote
			if tt.local != "" {
				local := testAddr(tt.local)
				request = request.WithContext(context.WithValue(request.Context(), http.LocalAddrContextKey, local))
			}

			if got := access.fromSetupNetwork(request); got != tt.want {
				t.Fatalf("fromSetupNetwork() = %v, want %v", got, tt.want)
			}
		})
	}

	t.Run("interfaces unavailable", func(t *testing.T) {
		access := newTestSetupAccess(t, nil)
		access.interfaces = func() (map[string][]net.Addr, error) { return nil, errors.New("no netlink") }
		request := httptest.NewRequest(http.MethodPost, "/", nil)
		request.RemoteAddr = "10.12.34.100:5000"
		request = request.WithContext(context.WithValue(request.Context(), http.LocalAddrContextKey, testAddr("10.12.34.1:80")))
		if access.fromSetupNetwork(request) {
			t.Fatal("accepted a client without knowing the interfaces")
		}
	})
}

type testAddr string

func (testAddr) Network() string  { return "tcp" }
func (a testAddr) String() string { return string(a) }

func TestSetupKeyFailureLimit(t *testing.T) {
	key := setupKey
	access := &setupAccess{key: func() string { return key }}

	var wg sync.WaitGroup
	var mu sync.Mutex
	refused := 0
	for range 3 * maxSetupFailures {
		wg.Go(func() {
			if valid, locked := access.checkKey("wrong"); !valid && !locked {
				mu.Lock()
				refused++
				mu.Unlock()
			}
		})
	}
	wg.Wait()
	if refused != maxSetupFailures {
		t.Fatalf("%d wrong keys were compared, want %d", refused, maxSetupFailures)
	}

	if valid, locked := access.checkKey(setupKey); valid || !locked {
		t.Fatalf("checkKey() after the limit = %v, %v, want locked", valid, locked)
	}

	key = ""
	access.checkKey("wrong")
	key = setupKey
	if valid, locked := access.checkKey(setupKey); valid || !locked {
		t.Fatalf("checkKey() after the key was unreadable = %v, %v, want locked", valid, locked)
	}

	key = "NEWKEY234567"
	if valid, locked := access.checkKey(setupKey); valid || locked {
		t.Fatalf("checkKey() with the old key = %v, %v, want a failure", valid, locked)
	}
	if valid, locked := access.checkKey(key); !valid || locked {
		t.Fatalf("checkKey() with the new key = %v, %v, want valid", valid, locked)
	}
}

func TestSetupKeyMissing(t *testing.T) {
	access := &setupAccess{key: func() string { return "" }}
	if valid, _ := access.checkKey(""); valid {
		t.Fatal("an empty key was accepted while no key is set")
	}
}

// The endpoints are served over a real connection, so that the addresses come
// from net/http as they do on the device. Every SSID is invalid: a request that
// gets past the guard must not write credentials on the build machine.
func TestSetupEndpoints(t *testing.T) {
	gin.SetMode(gin.TestMode)

	onSetupNetwork := map[string]string{"wlan0": "127.0.0.1/8", "eth0": "192.168.1.5/24"}
	onWiredNetwork := map[string]string{"wlan0": "10.12.34.1/24", "eth0": "127.0.0.1/8"}

	tests := []struct {
		name      string
		path      string
		addresses map[string]string
		setupMode bool
		key       string
		body      string
		want      int
	}{
		{"verify", "/verify", onSetupNetwork, true, setupKey, `{}`, 0},
		{"verify with a wrong key", "/verify", onSetupNetwork, true, "wrong", `{}`, -4},
		{"verify without a key", "/verify", onSetupNetwork, true, "", `{}`, -4},
		{"verify outside setup mode", "/verify", onSetupNetwork, false, setupKey, `{}`, -1},
		{"verify from the wired network", "/verify", onWiredNetwork, true, setupKey, `{}`, -1},
		{"connect with a wrong key", "/connect", onSetupNetwork, true, "wrong", `{"ssid":"a\nb","password":"12345678"}`, -4},
		{"connect from the wired network", "/connect", onWiredNetwork, true, setupKey, `{"ssid":"a\nb","password":"12345678"}`, -1},
		{"connect with an invalid SSID", "/connect", onSetupNetwork, true, setupKey, `{"ssid":"a\nb","password":"12345678"}`, -2},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			access := newTestSetupAccess(t, tt.addresses)
			access.inSetupMode = func() bool { return tt.setupMode }
			service := &Service{setup: access}

			router := gin.New()
			router.POST("/verify", service.VerifyApLogin)
			router.POST("/connect", service.ConnectWifiNoAuth)
			server := httptest.NewServer(router)
			defer server.Close()

			request, err := http.NewRequest(http.MethodPost, server.URL+tt.path, strings.NewReader(tt.body))
			if err != nil {
				t.Fatal(err)
			}
			request.Header.Set("Content-Type", "application/json")
			if tt.key != "" {
				request.Header.Set("X-AP-Key", tt.key)
			}
			response, err := http.DefaultClient.Do(request)
			if err != nil {
				t.Fatal(err)
			}
			defer func() { _ = response.Body.Close() }()

			var body proto.Response
			if err := json.NewDecoder(response.Body).Decode(&body); err != nil {
				t.Fatal(err)
			}
			if body.Code != tt.want {
				t.Fatalf("code = %d (%s), want %d", body.Code, body.Msg, tt.want)
			}
		})
	}
}
