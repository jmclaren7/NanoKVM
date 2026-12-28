package middleware

import (
	"crypto/tls"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/gin-gonic/gin"
)

func TestRejectCrossOrigin(t *testing.T) {
	gin.SetMode(gin.TestMode)

	const (
		allowed  = http.StatusNoContent
		rejected = http.StatusForbidden
	)
	tests := []struct {
		name      string
		method    string
		host      string
		origin    string
		fetchSite string
		want      int
	}{
		{"script without browser headers", http.MethodPost, "192.0.2.5", "", "", allowed},
		{"web UI over HTTP", http.MethodPost, "kvm.local", "http://kvm.local", "", allowed},
		{"web UI over HTTP on another port", http.MethodPost, "kvm.local:8080", "http://kvm.local:8080", "", allowed},
		{"web UI over IPv6", http.MethodPost, "[2001:db8::1]", "http://[2001:db8::1]", "", allowed},
		{"web UI over HTTPS", http.MethodPost, "kvm.local", "https://kvm.local", "same-origin", allowed},
		{"behind a TLS proxy, older browser", http.MethodPost, "kvm.example.com", "https://kvm.example.com", "", allowed},
		{"proxy rewrites Host, HTTPS", http.MethodPost, "192.0.2.5", "https://kvm.example.com", "same-origin", allowed},
		{"proxy spells out the HTTP port", http.MethodPost, "kvm.example.com:80", "http://kvm.example.com", "", allowed},
		{"proxy spells out the HTTPS port", http.MethodPost, "kvm.example.com:443", "https://kvm.example.com", "", allowed},
		{"Host in another case", http.MethodPost, "KVM.local", "http://kvm.local", "", allowed},
		{"reading", http.MethodGet, "kvm.local", "http://evil.example", "cross-site", allowed},

		{"other site over HTTP", http.MethodPost, "kvm.local", "http://evil.example", "", rejected},
		{"other site over HTTPS", http.MethodPost, "kvm.local", "https://evil.example", "cross-site", rejected},
		{"sibling host", http.MethodPost, "kvm.example.com", "https://www.example.com", "same-site", rejected},
		{"other port of the same host", http.MethodPost, "kvm.local", "http://kvm.local:8080", "", rejected},
		{"other port, HTTPS", http.MethodPost, "kvm.local", "https://kvm.local:8443", "same-site", rejected},
		{"matching Origin does not override the browser", http.MethodPost, "kvm.local", "https://kvm.local", "cross-site", rejected},
		{"sandboxed page", http.MethodPost, "kvm.local", "null", "", rejected},
		{"PUT", http.MethodPut, "kvm.local", "http://evil.example", "", rejected},
		{"PATCH", http.MethodPatch, "kvm.local", "http://evil.example", "", rejected},
		{"DELETE", http.MethodDelete, "kvm.local", "http://evil.example", "", rejected},
		{"proxy rewrites Host, HTTP", http.MethodPost, "192.0.2.5", "http://kvm.example.com", "", rejected},
	}
	router := gin.New()
	router.Use(RejectCrossOrigin())
	router.Any("/api/test", func(c *gin.Context) { c.Status(http.StatusNoContent) })

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			request := httptest.NewRequest(test.method, "/api/test", nil)
			request.Host = test.host
			if test.origin != "" {
				request.Header.Set("Origin", test.origin)
			}
			if test.fetchSite != "" {
				request.Header.Set("Sec-Fetch-Site", test.fetchSite)
			}
			recorder := httptest.NewRecorder()
			router.ServeHTTP(recorder, request)
			if recorder.Code != test.want {
				t.Fatalf("status = %d, want %d", recorder.Code, test.want)
			}
		})
	}
}

func TestCheckWebSocketOriginBehindProxy(t *testing.T) {
	tests := []struct {
		name      string
		tls       bool
		host      string
		origin    string
		forwarded string
		want      bool
	}{
		{"TLS proxy", false, "kvm.example.com", "https://kvm.example.com", "https", true},
		{"TLS proxy without a forwarded scheme", false, "kvm.example.com", "https://kvm.example.com", "", true},
		{"TLS proxy that forwards its own scheme", false, "kvm.example.com", "https://kvm.example.com", "http", true},
		{"TLS proxy on another port", false, "kvm.example.com:8443", "https://kvm.example.com:8443", "https", true},
		{"re-encrypting proxy", true, "kvm.example.com", "https://kvm.example.com", "https", true},
		{"HTTPS on the device", true, "kvm.local", "https://kvm.local", "", true},
		{"plain HTTP page of an HTTPS device", true, "kvm.local", "http://kvm.local", "", false},
		{"forwarded scheme cannot vouch for a page", true, "kvm.local", "http://kvm.local", "http", false},
		{"other port", false, "kvm.example.com", "https://kvm.example.com:8443", "https", false},
		{"other host", false, "kvm.example.com", "https://evil.example", "https", false},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			request := httptest.NewRequest(http.MethodGet, "/api/ws", nil)
			request.Host = test.host
			request.Header.Set("Origin", test.origin)
			if test.tls {
				request.TLS = &tls.ConnectionState{}
			}
			if test.forwarded != "" {
				request.Header.Set("X-Forwarded-Proto", test.forwarded)
			}
			if got := CheckWebSocketOrigin(request); got != test.want {
				t.Fatalf("got %v, want %v", got, test.want)
			}
		})
	}
}
