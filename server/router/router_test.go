package router

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"NanoKVM-Server/config"

	"github.com/gin-gonic/gin"
)

// Every route is covered, so a new one cannot be added outside the check.
//
// This runs with authentication enabled on purpose: should the check ever be
// missing, the login still keeps the requests away from handlers that reboot or
// reconfigure the machine running the test.
func TestStateChangingRoutesRejectCrossOriginRequests(t *testing.T) {
	setAuthentication(t, "enable")
	gin.SetMode(gin.TestMode)
	r := gin.New()
	server(r)

	checked := 0
	for _, route := range r.Routes() {
		switch route.Method {
		case http.MethodGet, http.MethodHead, http.MethodOptions:
			continue
		}
		checked++
		recorder := crossOriginRequest(r, route.Method, strings.ReplaceAll(route.Path, ":", ""))
		if recorder.Code != http.StatusForbidden || !strings.Contains(recorder.Body.String(), "cross-origin") {
			t.Errorf("%s %s = %d %q, want a cross-origin 403", route.Method, route.Path, recorder.Code, recorder.Body.String())
		}
	}
	if checked == 0 {
		t.Fatal("no state-changing route found")
	}
}

// Without a login nothing else stands between another page and the handlers.
// Only routes that change nothing are used here, see above.
func TestDisabledAuthenticationStaysClosedToOtherOrigins(t *testing.T) {
	setAuthentication(t, "disable")
	gin.SetMode(gin.TestMode)
	r := gin.New()
	server(r)

	if recorder := crossOriginRequest(r, http.MethodPost, "/api/auth/logout"); recorder.Code != http.StatusForbidden {
		t.Errorf("state-changing request: status = %d, want 403", recorder.Code)
	}
	for _, method := range []string{http.MethodOptions, http.MethodGet} {
		for name := range crossOriginRequest(r, method, "/api/auth/account").Header() {
			if strings.HasPrefix(name, "Access-Control-") {
				t.Errorf("%s answered with %s", method, name)
			}
		}
	}
}

func setAuthentication(t *testing.T, value string) {
	t.Helper()
	conf := config.GetInstance()
	original := conf.Authentication
	conf.Authentication = value
	t.Cleanup(func() { conf.Authentication = original })
}

func crossOriginRequest(handler http.Handler, method, path string) *httptest.ResponseRecorder {
	request := httptest.NewRequest(method, path, nil)
	request.Host = "192.0.2.5"
	request.Header.Set("Origin", "http://evil.example")
	request.Header.Set("Access-Control-Request-Method", http.MethodPost)
	recorder := httptest.NewRecorder()
	handler.ServeHTTP(recorder, request)
	return recorder
}

func TestSameOriginAndScriptRequestsReachTheHandlers(t *testing.T) {
	setAuthentication(t, "enable")
	gin.SetMode(gin.TestMode)
	r := gin.New()
	server(r)

	for _, origin := range []string{"", "http://kvm.local"} {
		request := httptest.NewRequest(http.MethodPost, "/api/auth/logout", nil)
		request.Host = "kvm.local"
		if origin != "" {
			request.Header.Set("Origin", origin)
		}
		recorder := httptest.NewRecorder()
		r.ServeHTTP(recorder, request)
		// The request has no session, so reaching the login check means 401.
		if recorder.Code != http.StatusUnauthorized {
			t.Errorf("origin %q: status = %d, want 401", origin, recorder.Code)
		}
	}
}

func TestEveryAnswerHasSecurityHeaders(t *testing.T) {
	setAuthentication(t, "enable")
	gin.SetMode(gin.TestMode)
	r := gin.New()
	Init(r)

	for _, path := range []string{"/", "/missing", "/api/auth/account"} {
		recorder := httptest.NewRecorder()
		r.ServeHTTP(recorder, httptest.NewRequest(http.MethodGet, path, nil))
		if recorder.Header().Get("Content-Security-Policy") == "" || recorder.Header().Get("X-Content-Type-Options") == "" {
			t.Errorf("GET %s: headers are missing: %v", path, recorder.Header())
		}
	}
}
