package middleware

import (
	"regexp"
	"strings"

	"github.com/gin-gonic/gin"
	log "github.com/sirupsen/logrus"
)

// contentSecurityPolicy fits the web UI as it is built: every script, worker,
// font and picture comes from the device, except pictures the UI makes itself.
// Ant Design, xterm.js and React write styles into the page.
const contentSecurityPolicy = "default-src 'self'; " +
	"style-src 'self' 'unsafe-inline'; " +
	"img-src 'self' data: blob:; " +
	"media-src 'self' blob:; " +
	"font-src 'self' data:; " +
	"worker-src 'self' blob:; " +
	"object-src 'none'; " +
	"base-uri 'none'; " +
	"form-action 'self'"

var (
	hostSource = regexp.MustCompile(`^[A-Za-z0-9.-]+(:[0-9]+)?$`)
	// Origins, possibly with a wildcard, but nothing that ends the directive.
	frameSource = regexp.MustCompile(`^[A-Za-z0-9.:/*_\[\]-]+$`)
)

// SecurityHeaders limits what a browser lets a page of this device do, and
// which other pages may show it in a frame.
//
// There is no Strict-Transport-Security on purpose. It removes the browser's way
// past a certificate warning, and the device cannot take it back: an owner with
// the self-signed certificate, or with one that has expired, would be locked
// out. A proxy with a certificate that is looked after can add it.
func SecurityHeaders(frameAncestors []string) gin.HandlerFunc {
	ancestors := "'self'"
	for _, origin := range frameAncestors {
		if !frameSource.MatchString(origin) {
			log.Errorf("ignored %q in security.frameAncestors: not an origin", origin)
			continue
		}
		ancestors += " " + origin
	}

	return func(c *gin.Context) {
		connect := "'self'"
		// Not every browser counts WebSockets of the same host as 'self'.
		if host := c.Request.Host; hostSource.MatchString(host) {
			connect += " ws://" + host + " wss://" + host
		}

		header := c.Writer.Header()
		header.Set("Content-Security-Policy", strings.Join([]string{
			contentSecurityPolicy, "connect-src " + connect, "frame-ancestors " + ancestors,
		}, "; "))
		if ancestors == "'self'" {
			// For browsers without frame-ancestors. It cannot name other origins.
			header.Set("X-Frame-Options", "SAMEORIGIN")
		}
		header.Set("X-Content-Type-Options", "nosniff")
		header.Set("Referrer-Policy", "same-origin")
		c.Next()
	}
}
