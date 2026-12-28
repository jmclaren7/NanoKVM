package middleware

import (
	"net/http"

	"NanoKVM-Server/proto"

	"github.com/gin-gonic/gin"
)

// The body of the 403 that refuses a session whose account still has to change
// its password. Every other 403 carries the plain string "forbidden", and no
// handler uses this code, so a client can tell the two apart.
const (
	PasswordChangeRequiredCode = -10
	PasswordChangeRequiredMsg  = "password_change_required"
)

// passwordChangeRoutes are the only session routes an account with
// MustChangePassword reaches: what the password step needs to render, finish or
// be left. CheckToken refuses every other route, so a new route is covered
// without opting in.
var passwordChangeRoutes = map[string]struct{}{
	http.MethodGet + " /api/auth/account":   {},
	http.MethodGet + " /api/auth/password":  {},
	http.MethodPost + " /api/auth/password": {},
	http.MethodPost + " /api/auth/logout":   {},
}

// isPasswordChangeRoute matches the registered route, not the request path, so
// no spelling of a URL can pass for one of the routes above.
func isPasswordChangeRoute(c *gin.Context) bool {
	_, ok := passwordChangeRoutes[c.Request.Method+" "+c.FullPath()]
	return ok
}

func abortPasswordChangeRequired(c *gin.Context) {
	c.AbortWithStatusJSON(http.StatusForbidden, proto.Response{
		Code: PasswordChangeRequiredCode,
		Msg:  PasswordChangeRequiredMsg,
	})
}
