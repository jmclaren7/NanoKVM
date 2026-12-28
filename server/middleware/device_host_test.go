package middleware

import (
	"errors"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"NanoKVM-Server/authn"
	"NanoKVM-Server/config"

	"github.com/gin-gonic/gin"
)

func useTailscale(t *testing.T, output string, err error) *int {
	t.Helper()
	calls := 0
	original := tailscale
	tailscale = &tailscaleNames{query: func() ([]byte, error) {
		calls++
		return []byte(output), err
	}}
	t.Cleanup(func() { tailscale = original })
	return &calls
}

func disableAuthentication(t *testing.T, allowed ...string) {
	t.Helper()
	conf := config.GetInstance()
	authentication, hosts := conf.Authentication, conf.Security.AllowedHosts
	conf.Authentication = "disable"
	conf.Security.AllowedHosts = allowed
	t.Cleanup(func() {
		conf.Authentication = authentication
		conf.Security.AllowedHosts = hosts
	})
}

func TestLoginRequiredWithAuthenticationDisabled(t *testing.T) {
	useTailscale(t, `Warning: client version differs
{"Self":{"DNSName":"attic-kvm.tail1234.ts.net."}}`, nil)
	disableAuthentication(t, "kvm.example.com", "https://Proxy.example.com:8443/", "2001:db8::5")

	hostname, err := os.Hostname()
	if err != nil {
		t.Fatal(err)
	}

	tests := []struct {
		host string
		want bool
	}{
		{"192.0.2.5", false},
		{"192.0.2.5:8080", false},
		{"[2001:db8::1]", false},
		{"[2001:db8::1]:8080", false},
		{"[fe80::1%25eth0]", false},
		{"100.64.0.7", false},
		{"localhost:3001", false},
		{hostname, false},
		{strings.ToUpper(hostname) + ":80", false},
		{hostname + ".local", false},
		{hostname + ".local.", false},
		{"attic-kvm", false},
		{"attic-kvm.tail1234.ts.net", false},
		{"kvm.example.com", false},
		{"KVM.example.com:8443", false},
		{"proxy.example.com", false},

		{"", true},
		{"evil.example", true},
		{"evil.example:80", true},
		{"192.0.2.5.evil.example", true},
		{"localhost.evil.example", true},
		{hostname + ".evil.example", true},
		{hostname + ".local.evil.example", true},
		{"attic-kvm.evil.example", true},
		{"attic-kvm.other.ts.net", true},
		{"sub.kvm.example.com", true},
		{"example.com", true},
	}
	for _, test := range tests {
		t.Run(test.host, func(t *testing.T) {
			request := httptest.NewRequest(http.MethodGet, "/api/vm/info", nil)
			request.Host = test.host
			if got := LoginRequired(request); got != test.want {
				t.Fatalf("LoginRequired = %v, want %v", got, test.want)
			}
		})
	}
}

func TestLoginRequiredWithAuthenticationEnabled(t *testing.T) {
	calls := useTailscale(t, "", nil)
	disableAuthentication(t, "kvm.example.com")
	config.GetInstance().Authentication = "enable"

	for _, host := range []string{"192.0.2.5", "localhost", "kvm.example.com", "evil.example"} {
		request := httptest.NewRequest(http.MethodGet, "/api/vm/info", nil)
		request.Host = host
		if !LoginRequired(request) {
			t.Errorf("host %q skips the login", host)
		}
	}
	if *calls != 0 {
		t.Errorf("tailscale was asked %d times", *calls)
	}
}

func TestHasDeviceNameInSearchDomain(t *testing.T) {
	path := filepath.Join(t.TempDir(), "resolv.conf")
	data := "# search commented.example\ndomain Home.arpa\nsearch lan corp.example. # trailing\nnameserver 192.0.2.1\nsearch .\n"
	if err := os.WriteFile(path, []byte(data), 0o644); err != nil {
		t.Fatal(err)
	}
	domains := searchDomains(path)

	for host, want := range map[string]bool{
		"kvm-1a2b.lan":               true,
		"kvm-1a2b.home.arpa":         true,
		"kvm-1a2b.corp.example":      true,
		"kvm-1a2b.":                  false,
		"kvm-1a2b.commented.example": false,
		"kvm-1a2b.evil.example":      false,
		"kvm-1a2blan":                false,
		"other.lan":                  false,
	} {
		if got := hasDeviceName(host, "kvm-1a2b", domains); got != want {
			t.Errorf("%q = %v, want %v", host, got, want)
		}
	}
	if got := searchDomains(filepath.Join(t.TempDir(), "missing")); got != nil {
		t.Errorf("missing file gave %q", got)
	}
}

func TestTailscaleIsAskedOncePerLifetime(t *testing.T) {
	calls := useTailscale(t, "", errors.New("not running"))
	for range 3 {
		if names := tailscale.names(); len(names) != 0 {
			t.Fatalf("names = %q", names)
		}
	}
	if *calls != 1 {
		t.Fatalf("asked %d times, want 1", *calls)
	}
	tailscale.asked = time.Now().Add(-2 * tailscaleNamesLifetime)
	tailscale.names()
	if *calls != 2 {
		t.Fatalf("asked %d times after the lifetime, want 2", *calls)
	}
}

func TestParseTailscaleNamesIgnoresUnusableOutput(t *testing.T) {
	for _, output := range []string{"", "stopped", "{", "{}", `{"Self":{"DNSName":""}}`, `{"Self":null}`} {
		if names := parseTailscaleNames([]byte(output)); len(names) != 0 {
			t.Errorf("%q gave %q", output, names)
		}
	}
}

// A page that points its own domain at the device is same-origin with it, so
// neither Origin nor SameSite helps: reads and WebSockets need the Host check.
func TestDisabledAuthenticationAsksUnknownNamesForLogin(t *testing.T) {
	gin.SetMode(gin.TestMode)
	useTailscale(t, "", errors.New("not installed"))

	store := authn.NewStore(filepath.Join(t.TempDir(), "pwd"))
	admin, err := store.SetPassword("admin", "admin-password")
	if err != nil {
		t.Fatal(err)
	}
	defer useTestAuthStore(t, store)()
	config.GetInstance().Authentication = "disable"
	token, err := GenerateJWT(admin.Username, admin.TokenVersion)
	if err != nil {
		t.Fatal(err)
	}

	router := gin.New()
	handler := func(c *gin.Context) { c.Status(http.StatusNoContent) }
	for _, path := range []string{"/api/vm/info", "/api/ws", "/api/vm/terminal"} {
		router.GET(path, CheckToken(), RequireRole(authn.RoleAdmin), handler)
	}

	tests := []struct {
		name, host, token string
		want              int
	}{
		{"address", "192.0.2.5", "", http.StatusNoContent},
		{"rebound domain", "evil.example", "", http.StatusUnauthorized},
		{"unlisted name after login", "kvm.example.com", token, http.StatusNoContent},
		{"unlisted name with a bad session", "kvm.example.com", "forged", http.StatusUnauthorized},
	}
	for _, test := range tests {
		for _, path := range []string{"/api/vm/info", "/api/ws", "/api/vm/terminal"} {
			t.Run(test.name+path, func(t *testing.T) {
				request := httptest.NewRequest(http.MethodGet, path, nil)
				request.Host = test.host
				request.Header.Set("Origin", "http://"+test.host)
				if test.token != "" {
					request.AddCookie(&http.Cookie{Name: CookieName, Value: test.token})
				}
				recorder := httptest.NewRecorder()
				router.ServeHTTP(recorder, request)
				if recorder.Code != test.want {
					t.Fatalf("status = %d, want %d", recorder.Code, test.want)
				}
			})
		}
	}
}
