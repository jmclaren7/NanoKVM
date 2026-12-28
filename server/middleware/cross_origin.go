package middleware

import (
	"net/http"

	"github.com/gin-gonic/gin"
	log "github.com/sirupsen/logrus"
)

// RejectCrossOrigin answers 403 to a state-changing request that a browser sent
// from a page of another origin. The session cookie alone does not stop those:
// SameSite treats other ports and sibling hosts as the same site.
//
// Browsers send Sec-Fetch-Site only to HTTPS addresses and to localhost, so on
// plain HTTP the decision rests on comparing Origin with Host. A request with
// neither header does not come from a browser and is let through.
func RejectCrossOrigin() gin.HandlerFunc {
	protection := http.NewCrossOriginProtection()

	return func(c *gin.Context) {
		err := protection.Check(c.Request)
		if err == nil {
			c.Next()
			return
		}

		// The standard library compares Origin and Host as strings. A proxy may
		// spell out the default port in Host; the console's WebSockets accept
		// that, and an address that opens the console must also be able to log in.
		if c.GetHeader("Sec-Fetch-Site") == "" && CheckWebSocketOrigin(c.Request) {
			c.Next()
			return
		}

		log.Warnf("rejected %s %s from another origin (Origin %q, Host %q): %s",
			c.Request.Method, c.Request.URL.Path, c.GetHeader("Origin"), c.Request.Host, err)
		c.AbortWithStatusJSON(http.StatusForbidden, gin.H{"code": -1, "msg": "cross-origin request rejected"})
	}
}
