package mcpservice

import (
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"regexp"
	"testing"

	"NanoKVM-Server/service/controlmode"

	"github.com/gin-gonic/gin"
)

// The reset button is handled by kvm_system, which removes these two files while
// the server runs: see apply_credentials() in password_reset.cpp.
const resetHeader = "../../../support/sg2002/kvm_system/main/lib/system_ctrl/password_reset.h"

func TestResetButtonKnowsTheMCPFiles(t *testing.T) {
	header, err := os.ReadFile(resetHeader)
	if err != nil {
		t.Fatal(err)
	}
	for name, want := range map[string]string{"mcp_key": ConfigFile, "mcp_mode": controlmode.ModeFile} {
		found := regexp.MustCompile(name + ` = "([^"]*)"`).FindSubmatch(header)
		if found == nil || string(found[1]) != want {
			t.Errorf("%s in password_reset.h is %q, the server uses %q", name, found, want)
		}
	}
}

func TestResetButtonEndsMCPAccess(t *testing.T) {
	gin.SetMode(gin.TestMode)
	keyPath := useTestConfig(t)
	modePath := filepath.Join(t.TempDir(), "ai-control.mode")
	control := controlmode.NewManager(modePath, controlmode.ModeOff)
	router := gin.New()
	router.POST("/api/mcp", APIKeyMiddleware(control), func(c *gin.Context) { c.Status(http.StatusOK) })

	turnOn := func() string {
		t.Helper()
		cfg, err := updateConfig(ensureAPIKey)
		if err == nil {
			err = control.SwitchToMCP(nil)
		}
		if err != nil {
			t.Fatal(err)
		}
		return cfg.APIKey
	}
	want := func(when, key string, code int) {
		t.Helper()
		request := httptest.NewRequest(http.MethodPost, "/api/mcp", nil)
		request.Header.Set("Authorization", "Bearer "+key)
		recorder := httptest.NewRecorder()
		router.ServeHTTP(recorder, request)
		if recorder.Code != code {
			t.Fatalf("%s: status %d, want %d", when, recorder.Code, code)
		}
	}
	remove := func(path string) {
		t.Helper()
		if err := os.Remove(path); err != nil {
			t.Fatal(err)
		}
	}

	oldKey := turnOn()
	want("before the reset", oldKey, http.StatusOK)

	remove(keyPath)
	want("with the key gone", oldKey, http.StatusUnauthorized)
	want("without a key", "", http.StatusUnauthorized)
	remove(modePath)
	want("after the reset", oldKey, http.StatusForbidden)

	newKey := turnOn()
	if newKey == oldKey {
		t.Fatal("the old key came back")
	}
	want("old key after turning MCP on again", oldKey, http.StatusUnauthorized)
	want("new key after turning MCP on again", newKey, http.StatusOK)
}
