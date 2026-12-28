package middleware

import (
	"crypto/tls"
	"net"
	"net/http"
	"time"
)

// Limits of every listener. They are what closes a connection that is opened
// and then left alone, at each point where the server waits for the client.
const (
	// Also bounds the TLS handshake.
	readHeaderTimeout = 10 * time.Second
	// Time to receive a whole request. net/http lifts it as soon as the body
	// has been read, or at once when there is none, so it does not end video
	// streams, downloads, WebSockets or slow handlers. LimitBody lifts it for
	// the upload routes.
	readTimeout = 30 * time.Second
	// How long a kept-alive connection may wait for its next request.
	idleTimeout = 2 * time.Minute
	// Leaves room for the cookies of other services on the same host, headers
	// added by a proxy, and the folder list in the query of the file browser.
	maxHeaderBytes = 64 << 10
	// Closes an HTTP/2 connection that takes no byte at all for this long. Any
	// progress starts the time again, so a slow client keeps its download.
	http2WriteStallTimeout = time.Minute
)

// newServer returns a server with the limits above. It has no WriteTimeout on
// purpose: that one covers the whole response, and a video stream or an image
// download may take hours.
func newServer(addr string, handler http.Handler) *http.Server {
	return &http.Server{
		Addr:              addr,
		Handler:           handler,
		ReadHeaderTimeout: readHeaderTimeout,
		ReadTimeout:       readTimeout,
		IdleTimeout:       idleTimeout,
		MaxHeaderBytes:    maxHeaderBytes,
		HTTP2:             &http.HTTP2Config{WriteByteTimeout: http2WriteStallTimeout},
	}
}

// ListenAndServe replaces gin's Run, which sets no limits.
func ListenAndServe(addr string, handler http.Handler) error {
	return newServer(addr, handler).ListenAndServe()
}

// ServeTLS replaces gin's RunTLS, which sets no limits. The certificate comes
// from a function, because the device may have to make it first.
func ServeTLS(listener net.Listener, certificate func(*tls.ClientHelloInfo) (*tls.Certificate, error), handler http.Handler) error {
	server := newServer("", handler)
	server.TLSConfig = &tls.Config{MinVersion: tls.VersionTLS12, GetCertificate: certificate}
	return server.ServeTLS(listener, "", "")
}
