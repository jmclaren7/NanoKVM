package auth

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"testing"

	"NanoKVM-Server/authn"
	"NanoKVM-Server/config"
	"NanoKVM-Server/middleware"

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

func TestLoginWithAuthenticationDisabled(t *testing.T) {
	gin.SetMode(gin.TestMode)
	store := authn.NewStore(filepath.Join(t.TempDir(), "pwd"))
	defer useTestStore(store)()
	config.GetInstance().Authentication = "disable"

	service := NewService()
	router := gin.New()
	router.POST("/login", service.Login)
	router.POST("/logout", middleware.CheckToken(), service.Logout)

	login := func(host, username, password string) (int, []*http.Cookie) {
		t.Helper()
		request := jsonRequest(http.MethodPost, "/login", map[string]string{
			"username": username,
			"password": encryptForRequest(password),
		})
		request.Host = host
		recorder := httptest.NewRecorder()
		router.ServeHTTP(recorder, request)
		var response struct {
			Code int `json:"code"`
		}
		if err := json.Unmarshal(recorder.Body.Bytes(), &response); err != nil {
			t.Fatal(err)
		}
		return response.Code, recorder.Result().Cookies()
	}

	if code, cookies := login("192.0.2.5", "", ""); code != 0 || len(cookies) != 0 {
		t.Errorf("by address: code %d, %d cookies, want 0 and none", code, len(cookies))
	}
	if code, cookies := login("kvm.example.com", "admin", "admin"); code != -6 || len(cookies) != 0 {
		t.Errorf("default password under an unknown name: code %d, %d cookies, want -6 and none", code, len(cookies))
	}
	if _, err := store.SetPassword("admin", "valid-password"); err != nil {
		t.Fatal(err)
	}
	code, cookies := login("kvm.example.com", "admin", "valid-password")
	if code != 0 || len(cookies) != 2 || cookies[0].Name != middleware.CookieName {
		t.Fatalf("under an unknown name: code %d, cookies %v, want 0 and the session cookie first", code, cookies)
	}

	logout := func() int {
		request := jsonRequest(http.MethodPost, "/logout", nil)
		request.Host = "kvm.example.com"
		request.AddCookie(cookies[0])
		recorder := httptest.NewRecorder()
		router.ServeHTTP(recorder, request)
		return recorder.Code
	}
	if status := logout(); status != http.StatusOK {
		t.Fatalf("logout status = %d", status)
	}
	if status := logout(); status != http.StatusUnauthorized {
		t.Fatalf("session still works after logout: status %d", status)
	}
}
