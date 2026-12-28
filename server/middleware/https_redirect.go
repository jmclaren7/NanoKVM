package middleware

import (
	"net"
	"net/http"
	"strings"
)

// HTTPSRedirectHandler answers plain HTTP with a redirect to the HTTPS port and
// nothing else.
func HTTPSRedirectHandler(httpsPort string) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, req *http.Request) {
		http.Redirect(w, req, HTTPSOrigin(req.Host, httpsPort)+req.URL.RequestURI(), http.StatusTemporaryRedirect)
	})
}

// HTTPSOrigin returns the HTTPS address of the host a request was sent to.
func HTTPSOrigin(requestHost string, httpsPort string) string {
	return "https://" + redirectHost(requestHost, httpsPort)
}

func redirectHost(requestHost string, httpsPort string) string {
	host := requestHost
	if h, _, err := net.SplitHostPort(requestHost); err == nil {
		host = h
	} else if strings.HasPrefix(host, "[") && strings.HasSuffix(host, "]") {
		host = strings.TrimPrefix(strings.TrimSuffix(host, "]"), "[")
	}

	if httpsPort != "443" {
		return net.JoinHostPort(host, httpsPort)
	}

	if strings.Contains(host, ":") && !strings.HasPrefix(host, "[") && !strings.HasSuffix(host, "]") {
		return "[" + host + "]"
	}

	return host
}
