package auth

import (
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"testing"

	"NanoKVM-Server/authn"

	"github.com/gin-gonic/gin"
)

func TestLoginCookiesAreSecureOnlyForHTTPSPages(t *testing.T) {
	gin.SetMode(gin.TestMode)
	defer useTestStore(authn.NewStore(filepath.Join(t.TempDir(), "pwd")))()

	router := gin.New()
	router.POST("/login", NewService().Login)

	tests := []struct {
		name, origin, forwarded string
		want                    bool
	}{
		{"HTTPS page behind a TLS proxy", "https://kvm.example.com", "https", true},
		{"TLS proxy without a forwarded scheme", "https://kvm.example.com", "", true},
		{"HTTP page", "http://kvm.local", "", false},
		{"client claims HTTPS", "http://kvm.local", "https", false},
		{"script", "", "", false},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			request := jsonRequest(http.MethodPost, "/login", map[string]string{
				"username": "admin",
				"password": encryptForRequest("admin"),
			})
			if test.origin != "" {
				request.Header.Set("Origin", test.origin)
			}
			if test.forwarded != "" {
				request.Header.Set("X-Forwarded-Proto", test.forwarded)
			}
			recorder := httptest.NewRecorder()
			router.ServeHTTP(recorder, request)
			cookies := recorder.Result().Cookies()
			if len(cookies) != 2 {
				t.Fatalf("got %d cookies, want 2: %s", len(cookies), recorder.Body.String())
			}
			for _, cookie := range cookies {
				if cookie.Secure != test.want {
					t.Errorf("%s: Secure = %v, want %v", cookie.Name, cookie.Secure, test.want)
				}
			}
		})
	}
}
