package router

import (
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"NanoKVM-Server/authn"
	"NanoKVM-Server/config"
	"NanoKVM-Server/middleware"

	"github.com/gin-gonic/gin"
)

func isRemoteAccessRoute(route gin.RouteInfo) bool {
	return route.Method != http.MethodGet && (strings.HasPrefix(route.Path, "/api/vm/tls") ||
		strings.HasPrefix(route.Path, "/api/vm/ssh/") ||
		strings.HasPrefix(route.Path, "/api/extensions/tailscale/"))
}

// TestRemoteAccessRoutesAreAdminOnly covers every route that changes transport
// security or a remote-access service, for an account that holds every grant.
func TestRemoteAccessRoutesAreAdminOnly(t *testing.T) {
	gin.SetMode(gin.TestMode)
	useTestAccounts(t)

	// The handlers change the machine they run on, so the first pass only reads
	// the handler chain of each route. No refused request is sent before every
	// chain is known to hold the role check.
	var chain []string
	inspecting := true
	router := gin.New()
	router.Use(func(c *gin.Context) {
		if inspecting {
			chain = c.HandlerNames()
			c.Abort()
		}
	})
	vmRouter(router)
	extensionsRouter(router)

	var routes []gin.RouteInfo
	for _, route := range router.Routes() {
		if !isRemoteAccessRoute(route) {
			continue
		}
		routes = append(routes, route)
		send(router, route.Method, route.Path, "", "")
		if !slices.ContainsFunc(chain, func(name string) bool { return strings.Contains(name, "middleware.RequireRole") }) {
			t.Fatalf("%s %s is not limited to a role: %v", route.Method, route.Path, chain)
		}
	}
	if len(routes) != 14 {
		t.Fatalf("found %d remote-access routes, want 14: %v", len(routes), routes)
	}

	inspecting = false
	user := login(t, "alice")
	for _, route := range routes {
		if status := send(router, route.Method, route.Path, user, "{").Code; status != http.StatusForbidden {
			t.Fatalf("%s %s = %d for a regular user, want 403", route.Method, route.Path, status)
		}
	}
	// The state stays readable with the grants that showed it before.
	for _, path := range []string{"/api/vm/ssh", "/api/extensions/tailscale/status"} {
		if status := send(router, http.MethodGet, path, user, "").Code; status != http.StatusOK {
			t.Fatalf("GET %s = %d for a regular user, want 200", path, status)
		}
	}
	// The malformed body makes the handler answer without changing anything.
	response := send(router, http.MethodPost, "/api/vm/tls", login(t, "admin"), "{")
	if response.Code != http.StatusOK || !strings.Contains(response.Body.String(), "invalid arguments") {
		t.Fatalf("an administrator did not reach the TLS handler: %d %s", response.Code, response.Body.String())
	}
}

func useTestAccounts(t *testing.T) {
	t.Helper()
	conf := config.GetInstance()
	originalConfig, originalStore := *conf, authn.DefaultStore
	t.Cleanup(func() {
		*conf = originalConfig
		authn.DefaultStore = originalStore
	})
	conf.Authentication = "enable"
	conf.JWT.SecretKey = "test-secret"
	conf.JWT.RefreshTokenDuration = 3600
	authn.DefaultStore = authn.NewStore(filepath.Join(t.TempDir(), "pwd"))
	if err := authn.DefaultStore.Create("alice", "valid-password", authn.RoleUser, authn.PermissionIDs()...); err != nil {
		t.Fatal(err)
	}
	// With the default password an administrator reaches only the password step.
	if _, err := authn.DefaultStore.SetPassword("admin", "valid-password"); err != nil {
		t.Fatal(err)
	}
}

func login(t *testing.T, username string) string {
	t.Helper()
	user, err := authn.DefaultStore.Get(username)
	if err != nil {
		t.Fatal(err)
	}
	token, err := middleware.GenerateJWT(user.Username, user.TokenVersion)
	if err != nil {
		t.Fatal(err)
	}
	return token
}

func send(handler http.Handler, method, path, token, body string) *httptest.ResponseRecorder {
	request := httptest.NewRequest(method, path, strings.NewReader(body))
	request.Header.Set("Content-Type", "application/json")
	if token != "" {
		request.AddCookie(&http.Cookie{Name: middleware.CookieName, Value: token})
	}
	response := httptest.NewRecorder()
	handler.ServeHTTP(response, request)
	return response
}

// Without the hook, the shells of a revoked account would keep running.
func TestVMRouterWiresTheTerminalSessionCloser(t *testing.T) {
	gin.SetMode(gin.TestMode)
	original := middleware.TerminalSessionCloser
	t.Cleanup(func() { middleware.TerminalSessionCloser = original })
	middleware.TerminalSessionCloser = nil

	vmRouter(gin.New())
	if middleware.TerminalSessionCloser == nil {
		t.Fatal("no terminal session closer after router setup")
	}
}
