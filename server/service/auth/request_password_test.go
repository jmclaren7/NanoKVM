package auth

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"testing"

	"NanoKVM-Server/authn"
	"NanoKVM-Server/middleware"

	"github.com/gin-gonic/gin"
)

// What the web UI of an earlier release sends for "valid-password".
const outdatedForm = "U2FsdGVkX1%2F7%2FHsL93QP7nC8vzQw3jYm1xKwyEKOo0Q%3D"

// A page that was open during the update, or an old script, still encrypts.
// Storing that text as a password would lock the account.
func TestEncryptedPasswordsAreRefused(t *testing.T) {
	gin.SetMode(gin.TestMode)
	store := authn.NewStore(filepath.Join(t.TempDir(), "pwd"))
	defer useTestStore(store)()
	originalUpdater := systemPasswordUpdater
	defer func() { systemPasswordUpdater = originalUpdater }()
	systemPasswordUpdater = func(string) error {
		t.Error("the system password was changed")
		return nil
	}
	if _, err := store.SetPassword("admin", "valid-password"); err != nil {
		t.Fatal(err)
	}
	if err := store.Create("alice", "alice-password", authn.RoleUser); err != nil {
		t.Fatal(err)
	}

	service := NewService()
	router := gin.New()
	router.POST("/login", service.Login)
	router.POST("/password", middleware.CheckToken(), service.ChangePassword)
	router.POST("/users", middleware.CheckToken(), service.CreateUser)
	router.POST("/users/:username/password", middleware.CheckToken(), service.ChangeUserPassword)

	var session []*http.Cookie
	send := func(path string, body map[string]any) (int, string) {
		t.Helper()
		request := jsonRequest(http.MethodPost, path, body)
		for _, cookie := range session {
			request.AddCookie(cookie)
		}
		recorder := httptest.NewRecorder()
		router.ServeHTTP(recorder, request)
		var rsp struct {
			Code int
			Msg  string
		}
		if err := json.Unmarshal(recorder.Body.Bytes(), &rsp); err != nil {
			t.Fatalf("%s: %s", path, recorder.Body.String())
		}
		if cookies := recorder.Result().Cookies(); path == "/login" && rsp.Code == 0 {
			session = cookies
		}
		return rsp.Code, rsp.Msg
	}

	// More often than the limit: it is not a guess, and must not lock anybody out.
	for range 20 {
		if code, msg := send("/login", map[string]any{"username": "admin", "password": outdatedForm}); code != codeOutdatedClient ||
			!strings.Contains(msg, "no longer supported") {
			t.Fatalf("login: %d %q", code, msg)
		}
	}
	if code, msg := send("/login", map[string]any{"username": "admin", "password": "valid-password"}); code != 0 {
		t.Fatalf("login with the password itself: %d %q", code, msg)
	}

	for path, body := range map[string]map[string]any{
		"/password":             {"currentPassword": "valid-password", "password": outdatedForm},
		"/users":                {"username": "bob", "password": outdatedForm, "role": "user"},
		"/users/alice/password": {"password": outdatedForm},
	} {
		if code, msg := send(path, body); code == 0 || !strings.Contains(msg, "no longer supported") {
			t.Errorf("%s: %d %q", path, code, msg)
		}
	}
	for username, password := range map[string]string{"admin": "valid-password", "alice": "alice-password"} {
		if _, ok, err := store.Authenticate(username, password); !ok || err != nil {
			t.Errorf("%s: the password changed (%v)", username, err)
		}
	}
	if _, err := store.Get("bob"); err == nil {
		t.Error("an account was created with a password nobody knows")
	}
}

// Passwords used to be decoded, so these characters were not safe on their own.
func TestPasswordsAreUsedAsSent(t *testing.T) {
	gin.SetMode(gin.TestMode)
	store := authn.NewStore(filepath.Join(t.TempDir(), "pwd"))
	defer useTestStore(store)()
	router := gin.New()
	router.POST("/login", NewService().Login)

	for _, password := range []string{"100%+ sure", "%41%42%43%44", " pässwörd ", "U2FsdGVkX1-short"} {
		if err := checkNewPassword(password); err != nil {
			t.Fatalf("%q: %s", password, err)
		}
		if _, err := store.SetPassword("admin", password); err != nil {
			t.Fatal(err)
		}
		recorder := httptest.NewRecorder()
		router.ServeHTTP(recorder, jsonRequest(http.MethodPost, "/login", map[string]string{"username": "admin", "password": password}))
		if !strings.Contains(recorder.Body.String(), `"code":0`) {
			t.Errorf("%q: %s", password, recorder.Body.String())
		}
	}
}
