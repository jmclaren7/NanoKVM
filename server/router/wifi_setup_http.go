package router

import (
	"encoding/json"
	"net/http"
	"strings"

	"NanoKVM-Server/middleware"
	"NanoKVM-Server/service/network"
)

// PlainHTTP is the handler of the HTTP port while HTTPS is on. It redirects
// everything to HTTPS, except the Wi-Fi setup page for a client on the device's
// own setup access point.
//
// A phone gets there by scanning a code, on a network without internet, and
// maybe in a window for network logins that offers no way past a certificate
// warning. The access point encrypts the traffic with the key from the screen.
func PlainHTTP(app http.Handler, httpsPort string) http.Handler {
	return plainHTTP(app, httpsPort, network.OnSetupAccessPoint)
}

func plainHTTP(app http.Handler, httpsPort string, onSetupAccessPoint func(*http.Request) bool) http.Handler {
	redirect := middleware.HTTPSRedirectHandler(httpsPort)

	return http.HandlerFunc(func(w http.ResponseWriter, req *http.Request) {
		if !onSetupAccessPoint(req) {
			redirect.ServeHTTP(w, req)
			return
		}
		if isWifiSetupRequest(req) {
			app.ServeHTTP(w, req)
			return
		}

		// The browser does not send the part of the address that names the page,
		// so every page loads, and the others find out here. A script cannot
		// follow a redirect to another origin.
		w.Header().Set("Content-Type", "application/json; charset=utf-8")
		w.Header().Set("Cache-Control", "no-store")
		w.WriteHeader(http.StatusUpgradeRequired)
		_ = json.NewEncoder(w).Encode(map[string]any{
			"code": -1,
			"msg":  "HTTPS required",
			"data": map[string]string{"origin": middleware.HTTPSOrigin(req.Host, httpsPort)},
		})
	})
}

// isWifiSetupRequest accepts the static files of the web UI and the two calls
// of the setup page, which need the key from the screen instead of a login.
func isWifiSetupRequest(req *http.Request) bool {
	switch req.Method {
	case http.MethodPost:
		return req.URL.Path == "/api/network/wifi" || req.URL.Path == "/api/network/wifi/verify"
	case http.MethodGet, http.MethodHead:
		return req.URL.Path != "/api" && !strings.HasPrefix(req.URL.Path, "/api/")
	default:
		return false
	}
}
