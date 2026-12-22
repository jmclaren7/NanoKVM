package middleware

import (
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestHTTPSRedirectServesNothingElse(t *testing.T) {
	tests := []struct {
		name, host, port, path, want string
	}{
		{"default port", "kvm.local", "443", "/api/vm/info?a=1", "https://kvm.local/api/vm/info?a=1"},
		{"drops the HTTP port", "kvm.local:80", "443", "/", "https://kvm.local/"},
		{"custom port", "192.0.2.5", "8443", "/x", "https://192.0.2.5:8443/x"},
		{"IPv6", "[2001:db8::1]:80", "443", "/", "https://[2001:db8::1]/"},
		{"former local recovery route", "127.0.0.1", "443", "/api/internal/usb/recover", "https://127.0.0.1/api/internal/usb/recover"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			req := httptest.NewRequest(http.MethodPost, tt.path, nil)
			req.Host = tt.host
			req.RemoteAddr = "127.0.0.1:40000"
			req.Header.Set("X-NanoKVM-Internal-Token", "anything")
			recorder := httptest.NewRecorder()
			httpsRedirectHandler(tt.port).ServeHTTP(recorder, req)
			if recorder.Code != http.StatusTemporaryRedirect || recorder.Header().Get("Location") != tt.want {
				t.Fatalf("got %d %q, want 307 %q", recorder.Code, recorder.Header().Get("Location"), tt.want)
			}
		})
	}
}
