package auth

import (
	"encoding/json"
	"net/http"
	"os"
	"path/filepath"
	"testing"

	"NanoKVM-Server/authn"
	"NanoKVM-Server/middleware"
	"NanoKVM-Server/proto"

	"github.com/gin-gonic/gin"
)

func passwordStepRouter() *gin.Engine {
	service := NewService()
	router := gin.New()
	router.POST("/login", service.Login)
	session := router.Group("/api/auth").Use(middleware.CheckToken())
	session.GET("/account", service.GetAccount)
	session.GET("/password", service.IsPasswordUpdated)
	session.POST("/password", service.ChangePassword)
	session.POST("/logout", service.Logout)
	session.GET("/users", service.ListUsers)
	return router
}

func responseData(t *testing.T, body []byte, data any) int {
	t.Helper()
	response := proto.Response{Data: data}
	if err := json.Unmarshal(body, &response); err != nil {
		t.Fatalf("decode %s: %v", body, err)
	}
	return response.Code
}

func TestDefaultAccountGetsThroughThePasswordStep(t *testing.T) {
	gin.SetMode(gin.TestMode)
	store := authn.NewStore(filepath.Join(t.TempDir(), "pwd"))
	restore := useTestStore(store)
	defer restore()
	originalUpdater := systemPasswordUpdater
	systemPasswordUpdater = func(string) error { return nil }
	defer func() { systemPasswordUpdater = originalUpdater }()

	router := passwordStepRouter()
	cookie := loginCookie(t, router, "admin", "admin")

	var account proto.GetAccountRsp
	recorder := requestJSONRecorder(router, http.MethodGet, "/api/auth/account", nil, cookie)
	if code := responseData(t, recorder.Body.Bytes(), &account); code != 0 || !account.MustChangePassword {
		t.Fatalf("account before the change: code=%d %+v", code, account)
	}
	var state proto.IsPasswordUpdatedRsp
	recorder = requestJSONRecorder(router, http.MethodGet, "/api/auth/password", nil, cookie)
	if code := responseData(t, recorder.Body.Bytes(), &state); code != 0 || state.IsUpdated {
		t.Fatalf("password state before the change: code=%d %+v", code, state)
	}
	if code := requestJSON(router, http.MethodGet, "/api/auth/users", nil, cookie); code != http.StatusForbidden {
		t.Fatalf("user list before the change: status %d, want 403", code)
	}

	// The default password itself is not accepted as the new one.
	recorder = requestJSONRecorder(router, http.MethodPost, "/api/auth/password", map[string]any{
		"currentPassword": "admin",
		"password":        "admin",
	}, cookie)
	if code := responseData(t, recorder.Body.Bytes(), nil); code == 0 {
		t.Fatal("the default password was accepted as the new password")
	}

	recorder = requestJSONRecorder(router, http.MethodPost, "/api/auth/password", map[string]any{
		"currentPassword": "admin",
		"password":        "new-password",
	}, cookie)
	if code := responseData(t, recorder.Body.Bytes(), nil); recorder.Code != http.StatusOK || code != 0 {
		t.Fatalf("change password: status %d body %s", recorder.Code, recorder.Body)
	}
	if code := requestJSON(router, http.MethodGet, "/api/auth/account", nil, cookie); code != http.StatusUnauthorized {
		t.Fatalf("session from before the change: status %d, want 401", code)
	}

	cookie = loginCookie(t, router, "admin", "new-password")
	account = proto.GetAccountRsp{}
	recorder = requestJSONRecorder(router, http.MethodGet, "/api/auth/account", nil, cookie)
	if code := responseData(t, recorder.Body.Bytes(), &account); code != 0 || account.MustChangePassword {
		t.Fatalf("account after the change: code=%d %+v", code, account)
	}
	if code := requestJSON(router, http.MethodGet, "/api/auth/users", nil, cookie); code != http.StatusOK {
		t.Fatalf("user list after the change: status %d, want 200", code)
	}
}

func TestDefaultAccountCanLogOutWithoutChangingThePassword(t *testing.T) {
	gin.SetMode(gin.TestMode)
	store := authn.NewStore(filepath.Join(t.TempDir(), "pwd"))
	restore := useTestStore(store)
	defer restore()

	router := passwordStepRouter()
	cookie := loginCookie(t, router, "admin", "admin")
	if code := requestJSON(router, http.MethodPost, "/api/auth/logout", nil, cookie); code != http.StatusOK {
		t.Fatalf("logout status = %d", code)
	}
	if code := requestJSON(router, http.MethodGet, "/api/auth/account", nil, cookie); code != http.StatusUnauthorized {
		t.Fatalf("session after logout: status %d, want 401", code)
	}
}

// An account file from a single-user release holds one name and one password,
// stored encrypted. Only the default password sends its owner to the password
// step; any other one keeps full access.
func TestLegacyAccountMustChangeOnlyTheDefaultPassword(t *testing.T) {
	gin.SetMode(gin.TestMode)
	const (
		encryptedAdmin = "U2FsdGVkX191QUhYtr2wziGUIwj2mV3qSVyv7zgjks4%3D"
		encryptedShort = "U2FsdGVkX18fFmtKW8vQ40Bw4AHQFBTPhQXQvcyPW8o%3D"
	)
	for _, test := range []struct {
		username, password, stored string
		wantUsers                  int
	}{
		{"admin", "admin", encryptedAdmin, http.StatusForbidden},
		{"owner", "admin", encryptedAdmin, http.StatusForbidden},
		{"admin", "short", encryptedShort, http.StatusOK},
	} {
		path := filepath.Join(t.TempDir(), "pwd")
		legacy, err := json.Marshal(map[string]string{
			"username": test.username,
			"password": test.stored,
		})
		if err != nil {
			t.Fatal(err)
		}
		if err = os.WriteFile(path, legacy, 0o600); err != nil {
			t.Fatal(err)
		}
		restore := useTestStore(authn.NewStore(path))
		if err = authn.DefaultStore.ConvertLegacyPasswords(); err != nil {
			t.Fatal(err)
		}
		router := passwordStepRouter()
		cookie := loginCookie(t, router, test.username, test.password)
		if code := requestJSON(router, http.MethodGet, "/api/auth/users", nil, cookie); code != test.wantUsers {
			t.Errorf("%s/%s: user list status = %d, want %d", test.username, test.password, code, test.wantUsers)
		}
		restore()
	}
}
