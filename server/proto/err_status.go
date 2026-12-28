package proto

import (
	"net/http"

	"github.com/gin-gonic/gin"
)

const errStatusKey = "errStatus"

// SetErrStatus makes ErrRsp answer this request with an HTTP error status in
// place of 200. It is for failures below the handler, such as a body over the
// limit, which a handler only sees as a read error.
func SetErrStatus(c *gin.Context, status int) {
	c.Set(errStatusKey, status)
}

// errStatus returns the HTTP status and message of an error response.
func errStatus(c *gin.Context, msg string) (int, string) {
	if status := c.GetInt(errStatusKey); status != 0 {
		return status, http.StatusText(status)
	}
	return http.StatusOK, msg
}
