package mcpservice

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"testing"

	"NanoKVM-Server/authn"
	"NanoKVM-Server/middleware"
	"NanoKVM-Server/proto"
	"NanoKVM-Server/service/controlmode"

	"github.com/gin-gonic/gin"
)

func TestKeyManagement(t *testing.T) {
	useTestConfig(t)
	useTestActivity(t)
	gin.SetMode(gin.TestMode)
	service := NewService(controlmode.NewManager(filepath.Join(t.TempDir(), "mode"), controlmode.ModeOff), func() error { return nil })

	var account middleware.Principal
	router := gin.New()
	router.Use(func(c *gin.Context) { c.Set("principal", account) }) // as CheckToken does
	router.GET("/config", service.GetConfig)
	router.POST("/keys", service.CreateKey)
	router.DELETE("/keys/:id", service.RevokeKey)
	call := func(who middleware.Principal, method, path, body string, data any) (int, string) {
		t.Helper()
		account = who
		request := httptest.NewRequest(method, path, strings.NewReader(body))
		request.Header.Set("Content-Type", "application/json")
		recorder := httptest.NewRecorder()
		router.ServeHTTP(recorder, request)
		response := proto.Response{Data: data}
		if err := json.Unmarshal(recorder.Body.Bytes(), &response); err != nil || recorder.Code != http.StatusOK {
			t.Fatalf("%s %s: %d %s", method, path, recorder.Code, recorder.Body)
		}
		return response.Code, recorder.Body.String()
	}
	list := func(who middleware.Principal) map[string]proto.MCPKey {
		t.Helper()
		var config proto.GetMCPConfigRsp
		if code, body := call(who, http.MethodGet, "/config", "", &config); code != 0 || strings.Contains(body, apiKeyPrefix) {
			t.Fatalf("config: %s", body)
		}
		keys := make(map[string]proto.MCPKey)
		for _, key := range config.Keys {
			keys[key.Name] = key
		}
		return keys
	}

	admin := middleware.Principal{Username: "admin", Role: authn.RoleAdmin}
	alice := middleware.Principal{Username: "alice", Role: authn.RoleUser, Permissions: []authn.Permission{authn.PermMcp}}

	var created proto.CreateMCPKeyRsp
	if code, body := call(admin, http.MethodPost, "/keys", `{"name":"Server","expiresInDays":90}`, &created); code != 0 || !strings.HasPrefix(created.Key, apiKeyPrefix) {
		t.Fatalf("create: %s", body)
	}
	if code, _ := call(alice, http.MethodPost, "/keys", `{"name":"Laptop"}`, &created); code != 0 {
		t.Fatal("an account with the mcp grant cannot create a key")
	}
	for _, body := range []string{`{}`, `{"name":"server"}`, `{"name":"x","expiresInDays":-1}`, `no json`} {
		if code, _ := call(admin, http.MethodPost, "/keys", body, nil); code == 0 {
			t.Errorf("%s was accepted", body)
		}
	}

	keys := list(alice)
	server, laptop := keys["Server"], keys["Laptop"]
	if len(keys) != 2 || server.Owner != "admin" || server.CanRevoke || server.ExpiresAt-server.CreatedAt != 90*24*60*60 ||
		laptop.Owner != "alice" || !laptop.CanRevoke || laptop.ExpiresAt != 0 || laptop.Expired {
		t.Fatalf("keys: %+v", keys)
	}

	if code, _ := call(alice, http.MethodDelete, "/keys/"+server.ID, "", nil); code == 0 || len(list(admin)) != 2 {
		t.Fatal("alice revoked the administrator's key")
	}
	if code, _ := call(admin, http.MethodDelete, "/keys/nothing", "", nil); code == 0 {
		t.Fatal("an unknown key was revoked")
	}
	if code, _ := call(admin, http.MethodDelete, "/keys/"+laptop.ID, "", nil); code != 0 || len(list(admin)) != 1 {
		t.Fatal("the administrator could not revoke alice's key")
	}
}
