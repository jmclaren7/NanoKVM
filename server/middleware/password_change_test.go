package middleware

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"sync"
	"testing"
	"time"

	"NanoKVM-Server/authn"
	"NanoKVM-Server/config"
	"NanoKVM-Server/proto"

	"github.com/gin-gonic/gin"
)

func TestMustChangePasswordLimitsSessionToThePasswordStep(t *testing.T) {
	gin.SetMode(gin.TestMode)
	path := filepath.Join(t.TempDir(), "pwd")
	store := authn.NewStore(path)
	admin, ok, err := store.Authenticate("admin", "admin")
	if err != nil || !ok {
		t.Fatalf("default login: ok=%v err=%v", ok, err)
	}
	restore := useTestAuthStore(t, store)
	defer restore()

	routes := []struct {
		method, pattern, path string
		allowed               bool
	}{
		{http.MethodGet, "/api/auth/account", "/api/auth/account", true},
		{http.MethodGet, "/api/auth/password", "/api/auth/password", true},
		{http.MethodPost, "/api/auth/password", "/api/auth/password", true},
		{http.MethodPost, "/api/auth/logout", "/api/auth/logout", true},

		{http.MethodDelete, "/api/auth/password", "/api/auth/password", false},
		{http.MethodGet, "/api/auth/users", "/api/auth/users", false},
		{http.MethodPost, "/api/auth/users/:username/password", "/api/auth/users/admin/password", false},
		{http.MethodGet, "/api/files/*path", "/api/files//api/auth/account", false},
		{http.MethodGet, "/api/vm/web-title", "/api/vm/web-title", false},
		{http.MethodPost, "/api/mcp/key/regenerate", "/api/mcp/key/regenerate", false},
		// The long-lived channels: refused before the connection is upgraded.
		{http.MethodGet, "/api/ws", "/api/ws", false},
		{http.MethodGet, "/api/stream/mjpeg", "/api/stream/mjpeg", false},
		{http.MethodGet, "/api/stream/h264", "/api/stream/h264", false},
		{http.MethodGet, "/api/vm/terminal", "/api/vm/terminal", false},
	}
	reached := false
	router := gin.New()
	for _, route := range routes {
		router.Handle(route.method, route.pattern, CheckToken(), func(c *gin.Context) {
			reached = true
			c.Status(http.StatusNoContent)
		})
	}
	call := func(method, path, token string) (*httptest.ResponseRecorder, bool) {
		reached = false
		recorder := httptest.NewRecorder()
		request := httptest.NewRequest(method, path, nil)
		if token != "" {
			request.AddCookie(&http.Cookie{Name: CookieName, Value: token})
		}
		router.ServeHTTP(recorder, request)
		return recorder, reached
	}

	oldToken, err := GenerateJWT(admin.Username, admin.TokenVersion)
	if err != nil {
		t.Fatal(err)
	}
	for _, route := range routes {
		recorder, handled := call(route.method, route.path, oldToken)
		if handled != route.allowed {
			t.Errorf("%s %s: handler reached = %v, want %v", route.method, route.path, handled, route.allowed)
		}
		if route.allowed {
			continue
		}
		var body proto.Response
		if err = json.Unmarshal(recorder.Body.Bytes(), &body); err != nil {
			t.Fatalf("%s %s: decode %q: %v", route.method, route.path, recorder.Body, err)
		}
		if recorder.Code != http.StatusForbidden || body.Code != PasswordChangeRequiredCode || body.Msg != PasswordChangeRequiredMsg {
			t.Errorf("%s %s: status %d body %+v", route.method, route.path, recorder.Code, body)
		}
	}

	// Another account on the same device is not held back.
	if err = store.Create("alice", "alice-password", authn.RoleAdmin); err != nil {
		t.Fatal(err)
	}
	alice, err := store.Get("alice")
	if err != nil {
		t.Fatal(err)
	}
	aliceToken, err := GenerateJWT(alice.Username, alice.TokenVersion)
	if err != nil {
		t.Fatal(err)
	}
	admin, err = store.SetPassword("admin", "new-password")
	if err != nil {
		t.Fatal(err)
	}
	newToken, err := GenerateJWT(admin.Username, admin.TokenVersion)
	if err != nil {
		t.Fatal(err)
	}
	for _, route := range routes {
		if recorder, handled := call(route.method, route.path, oldToken); handled || recorder.Code != http.StatusUnauthorized {
			t.Errorf("%s %s: session from before the change: status %d", route.method, route.path, recorder.Code)
		}
		for name, token := range map[string]string{"changed": newToken, "other": aliceToken} {
			if recorder, handled := call(route.method, route.path, token); !handled {
				t.Errorf("%s %s: %s account refused with %d", route.method, route.path, name, recorder.Code)
			}
		}
	}
}

func TestMustChangePasswordIsIgnoredWithoutAuthentication(t *testing.T) {
	gin.SetMode(gin.TestMode)
	store := authn.NewStore(filepath.Join(t.TempDir(), "pwd"))
	if _, ok, err := store.Authenticate("admin", "admin"); err != nil || !ok {
		t.Fatalf("default login: ok=%v err=%v", ok, err)
	}
	restore := useTestAuthStore(t, store)
	defer restore()
	config.GetInstance().Authentication = "disable"

	router := gin.New()
	router.GET("/api/vm/info", CheckToken(), func(c *gin.Context) { c.Status(http.StatusNoContent) })
	if status := requestWithToken(router, "http://192.0.2.5/api/vm/info", ""); status != http.StatusNoContent {
		t.Fatalf("status = %d", status)
	}
}

func TestSessionRecheckAppliesMustChangePassword(t *testing.T) {
	path := filepath.Join(t.TempDir(), "pwd")
	store := authn.NewStore(path)
	if _, err := store.SetPassword("admin", "admin-password"); err != nil {
		t.Fatal(err)
	}
	restore := useTestAuthStore(t, store)
	defer restore()

	// Set the flag without touching the token version, so only the flag can end
	// the session.
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	var file map[string]any
	decoder := json.NewDecoder(bytes.NewReader(data))
	decoder.UseNumber()
	if err = decoder.Decode(&file); err != nil {
		t.Fatal(err)
	}
	file["users"].([]any)[0].(map[string]any)["mustChangePassword"] = true
	if data, err = json.Marshal(file); err != nil {
		t.Fatal(err)
	}
	if err = os.WriteFile(path, data, 0o600); err != nil {
		t.Fatal(err)
	}
	user, err := store.Get("admin")
	if err != nil || !user.MustChangePassword {
		t.Fatalf("flagged account: user=%+v err=%v", user, err)
	}

	full, cancelFull := context.WithCancel(context.Background())
	step, cancelStep := context.WithCancel(context.Background())
	var watchers sync.WaitGroup
	defer func() {
		cancelFull()
		cancelStep()
		watchers.Wait()
	}()
	watchers.Go(func() {
		watchSessionState(full, cancelFull, Principal{Username: "admin"}, user.TokenVersion, 10*time.Millisecond)
	})
	watchers.Go(func() {
		watchSessionState(step, cancelStep, Principal{Username: "admin", MustChangePassword: true}, user.TokenVersion, 10*time.Millisecond)
	})

	select {
	case <-full.Done():
	case <-time.After(2 * time.Second):
		t.Fatal("session kept its full access after the account was flagged")
	}
	select {
	case <-step.Done():
		t.Fatal("password step was cancelled")
	case <-time.After(100 * time.Millisecond):
	}
}
