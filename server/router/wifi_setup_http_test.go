package router

import (
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestPlainHTTPWhileHTTPSIsOn(t *testing.T) {
	app := http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) { w.WriteHeader(http.StatusTeapot) })
	onAccessPoint := false
	handler := plainHTTP(app, "8443", func(*http.Request) bool { return onAccessPoint })

	const served, redirected, refused = http.StatusTeapot, http.StatusTemporaryRedirect, http.StatusUpgradeRequired
	tests := []struct {
		method, path string
		want         int // on the setup access point
	}{
		{http.MethodGet, "/", served},
		{http.MethodGet, "/assets/index.js", served},
		{http.MethodPost, "/api/network/wifi", served},
		{http.MethodPost, "/api/network/wifi/verify", served},
		// Anything that carries a password or a session needs HTTPS there too.
		{http.MethodPost, "/api/auth/login", refused},
		{http.MethodGet, "/api/auth/account", refused},
		{http.MethodGet, "/%61pi/auth/account", refused},
		{http.MethodGet, "/api/network/wifi", refused},
		{http.MethodGet, "/api/ws", refused},
		{http.MethodPost, "/api/network/wifi/connect", refused},
		{http.MethodPost, "/api/mcp", refused},
		{http.MethodPost, "/", refused},
	}
	for _, test := range tests {
		for _, onAccessPoint = range []bool{false, true} {
			want := redirected
			if onAccessPoint {
				want = test.want
			}
			request := httptest.NewRequest(test.method, test.path, nil)
			request.Host = "10.1.2.1"
			recorder := httptest.NewRecorder()
			handler.ServeHTTP(recorder, request)
			if recorder.Code != want {
				t.Errorf("%s %s, access point = %v: %d, want %d", test.method, test.path, onAccessPoint, recorder.Code, want)
			}
			if want == refused && recorder.Body.String() !=
				`{"code":-1,"data":{"origin":"https://10.1.2.1:8443"},"msg":"HTTPS required"}`+"\n" {
				t.Errorf("%s %s: %s", test.method, test.path, recorder.Body.String())
			}
		}
	}
}
