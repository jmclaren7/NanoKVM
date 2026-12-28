package middleware

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/gin-gonic/gin"
)

func securityHeaders(t *testing.T, host string, frameAncestors ...string) http.Header {
	t.Helper()
	gin.SetMode(gin.TestMode)
	r := gin.New()
	r.Use(SecurityHeaders(frameAncestors))
	request := httptest.NewRequest(http.MethodGet, "/missing", nil)
	request.Host = host
	recorder := httptest.NewRecorder()
	r.ServeHTTP(recorder, request)
	return recorder.Header()
}

func directive(header http.Header, name string) string {
	for _, part := range strings.Split(header.Get("Content-Security-Policy"), ";") {
		if value, found := strings.CutPrefix(strings.TrimSpace(part), name+" "); found {
			return value
		}
	}
	return ""
}

func TestSecurityHeaders(t *testing.T) {
	header := securityHeaders(t, "kvm.lan:8080")
	for name, want := range map[string]string{
		"X-Content-Type-Options": "nosniff",
		"X-Frame-Options":        "SAMEORIGIN",
		"Referrer-Policy":        "same-origin",
		// It would take away the way past the warning about the device's own
		// certificate, for good.
		"Strict-Transport-Security": "",
	} {
		if got := header.Get(name); got != want {
			t.Errorf("%s = %q, want %q", name, got, want)
		}
	}
	for name, want := range map[string]string{
		"default-src":     "'self'",
		"script-src":      "", // falls back to default-src
		"connect-src":     "'self' ws://kvm.lan:8080 wss://kvm.lan:8080",
		"frame-ancestors": "'self'",
		"object-src":      "'none'",
		"base-uri":        "'none'",
	} {
		if got := directive(header, name); got != want {
			t.Errorf("%s = %q, want %q", name, got, want)
		}
	}
}

func TestSecurityHeadersIgnoreValuesThatAreNotSources(t *testing.T) {
	for _, host := range []string{"", "[2001:db8::1]:443", "a; script-src *", "a b", "a,b"} {
		header := securityHeaders(t, host)
		if got := directive(header, "connect-src"); got != "'self'" {
			t.Errorf("Host %q: connect-src = %q", host, got)
		}
		if directive(header, "script-src") != "" {
			t.Errorf("Host %q adds a directive", host)
		}
	}
	header := securityHeaders(t, "kvm", "https://home.example.com:8123", "x; script-src *", "'none'")
	if got := directive(header, "frame-ancestors"); got != "'self' https://home.example.com:8123" {
		t.Errorf("frame-ancestors = %q", got)
	}
	// It would forbid what frame-ancestors allows.
	if got := header.Get("X-Frame-Options"); got != "" {
		t.Errorf("X-Frame-Options = %q", got)
	}
}
