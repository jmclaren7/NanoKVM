package middleware

import "github.com/gin-gonic/gin"

// PlainCookieName is a second name for the session cookie of a login over plain
// HTTP. A browser that has a cookie from an HTTPS login keeps it for days, and
// lets no HTTP answer replace it. Without the second name, nobody who used HTTPS
// before could log in after it was turned off.
const PlainCookieName = CookieName + "-http"

// sessionCookie returns the session token of the request. Browsers do not send
// the cookie of an HTTPS login over HTTP, so the second name is only needed
// where the first one is missing.
func sessionCookie(c *gin.Context) (string, error) {
	cookie, err := c.Cookie(CookieName)
	if err != nil {
		return c.Cookie(PlainCookieName)
	}
	return cookie, nil
}
