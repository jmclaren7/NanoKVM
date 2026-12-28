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
			want := 2
			if !test.want {
				want = 4 // each has a second name on plain HTTP
			}
			if len(cookies) != want {
				t.Fatalf("got %d cookies, want %d: %s", len(cookies), want, recorder.Body.String())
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
	if code != 0 || len(cookies) != 4 || cookies[0].Name != middleware.CookieName {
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

// A browser that used HTTPS before refuses to replace that cookie over HTTP.
func TestLoginOverHTTPWorksAfterHTTPSWasTurnedOff(t *testing.T) {
	gin.SetMode(gin.TestMode)
	store := authn.NewStore(filepath.Join(t.TempDir(), "pwd"))
	defer useTestStore(store)()
	if _, err := store.SetPassword("admin", "valid-password"); err != nil {
		t.Fatal(err)
	}
	service := NewService()
	router := gin.New()
	router.POST("/login", service.Login)
	router.GET("/account", middleware.CheckToken(), service.GetAccount)
	router.POST("/logout", middleware.CheckToken(), service.Logout)

	recorder := httptest.NewRecorder()
	router.ServeHTTP(recorder, jsonRequest(http.MethodPost, "/login", map[string]string{
		"username": "admin", "password": encryptForRequest("valid-password"),
	}))
	send := func(method, path string) *httptest.ResponseRecorder {
		request := jsonRequest(method, path, nil)
		for _, cookie := range recorder.Result().Cookies() {
			if cookie.Name != middleware.CookieName {
				request.AddCookie(cookie)
			}
		}
		answer := httptest.NewRecorder()
		router.ServeHTTP(answer, request)
		return answer
	}
	if status := send(http.MethodGet, "/account").Code; status != http.StatusOK {
		t.Fatalf("status = %d", status)
	}
	cleared := map[string]bool{}
	for _, cookie := range send(http.MethodPost, "/logout").Result().Cookies() {
		cleared[cookie.Name] = cookie.MaxAge < 0
	}
	if !cleared[middleware.CookieName] || !cleared[middleware.PlainCookieName] {
		t.Fatalf("cookies cleared at logout: %v", cleared)
	}
	if status := send(http.MethodGet, "/account").Code; status != http.StatusUnauthorized {
		t.Fatalf("status after logout = %d", status)
	}
}
