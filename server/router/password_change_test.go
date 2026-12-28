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

// Routes that carry no login session. Adding one here is a decision: it is
// reachable without a password, so nothing below protects it.
var loginFreeRoutes = []string{
	"POST /api/auth/login",
	"POST /api/network/wifi",
	"POST /api/network/wifi/verify",
	"ANY /api/mcp", // guarded by the MCP API key
}

var passwordStepRoutes = []string{
	"GET /api/auth/account",
	"GET /api/auth/password",
	"POST /api/auth/password",
	"POST /api/auth/logout",
}

// The routes run commands and reboot the machine, so no real handler may run
// here: the first pass only reads which handlers a route has, and the second
// one replays the table with an empty handler in place of the real one.
func TestEveryRouteEnforcesThePasswordChange(t *testing.T) {
	gin.SetMode(gin.TestMode)

	var chain []string
	real := gin.New()
	real.Use(func(c *gin.Context) {
		chain = c.HandlerNames()
		c.Abort()
	})
	server(real)
	routes := real.Routes()

	reached := false
	replay := gin.New()
	var sessionRoutes []gin.RouteInfo
	for _, route := range routes {
		chain = nil
		real.ServeHTTP(httptest.NewRecorder(), httptest.NewRequest(route.Method, samplePath(route.Path), nil))
		if len(chain) == 0 {
			t.Fatalf("%s %s did not match its own route", route.Method, route.Path)
		}
		checksToken := slices.ContainsFunc(chain, func(name string) bool {
			return strings.Contains(name, "middleware.CheckToken")
		})
		loginFree := slices.Contains(loginFreeRoutes, route.Method+" "+route.Path) ||
			slices.Contains(loginFreeRoutes, "ANY "+route.Path)
		if checksToken == loginFree {
			t.Errorf("%s %s: CheckToken = %v, listed as login-free = %v", route.Method, route.Path, checksToken, loginFree)
		}
		if checksToken {
			sessionRoutes = append(sessionRoutes, route)
			replay.Handle(route.Method, route.Path, middleware.CheckToken(), func(*gin.Context) { reached = true })
		}
	}

	cookie := defaultAccountCookie(t)
	allowed := make([]string, 0, len(passwordStepRoutes))
	for _, route := range sessionRoutes {
		reached = false
		recorder := httptest.NewRecorder()
		request := httptest.NewRequest(route.Method, samplePath(route.Path), nil)
		request.AddCookie(cookie)
		replay.ServeHTTP(recorder, request)
		if reached {
			allowed = append(allowed, route.Method+" "+route.Path)
		} else if recorder.Code != http.StatusForbidden {
			t.Errorf("%s %s: status = %d, want 403", route.Method, route.Path, recorder.Code)
		}
	}
	slices.Sort(allowed)
	want := slices.Sorted(slices.Values(passwordStepRoutes))
	if !slices.Equal(allowed, want) {
		t.Errorf("routes open to an account that must change its password:\n got %v\nwant %v", allowed, want)
	}
}

// samplePath fills in the parameters of a route pattern.
func samplePath(pattern string) string {
	segments := strings.Split(pattern, "/")
	for index, segment := range segments {
		if strings.HasPrefix(segment, ":") || strings.HasPrefix(segment, "*") {
			segments[index] = "x"
		}
	}
	return strings.Join(segments, "/")
}

// defaultAccountCookie signs in the account of a fresh device.
func defaultAccountCookie(t *testing.T) *http.Cookie {
	t.Helper()
	conf := config.GetInstance()
	originalStore, originalAuthentication, originalJWT := authn.DefaultStore, conf.Authentication, conf.JWT
	t.Cleanup(func() {
		authn.DefaultStore, conf.Authentication, conf.JWT = originalStore, originalAuthentication, originalJWT
	})
	authn.DefaultStore = authn.NewStore(filepath.Join(t.TempDir(), "pwd"))
	conf.Authentication = "enable"
	conf.JWT.SecretKey = "test-secret"
	conf.JWT.RefreshTokenDuration = 3600

	user, ok, err := authn.DefaultStore.Authenticate("admin", "admin")
	if err != nil || !ok {
		t.Fatalf("default login: ok=%v err=%v", ok, err)
	}
	token, err := middleware.GenerateJWT(user.Username, user.TokenVersion)
	if err != nil {
		t.Fatal(err)
	}
	return &http.Cookie{Name: middleware.CookieName, Value: token}
}
