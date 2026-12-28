package auth

import (
	"errors"
	"fmt"
	"math"
	"net/http"
	"strings"
	"time"

	"NanoKVM-Server/authn"
	"NanoKVM-Server/config"
	"NanoKVM-Server/middleware"
	"NanoKVM-Server/proto"
	"NanoKVM-Server/utils"

	"github.com/gin-gonic/gin"
	log "github.com/sirupsen/logrus"
)

var (
	// How long a login waits for the passwords ahead of it to be checked.
	loginQueueTimeout = 5 * time.Second

	failedLoginDelay = 2 * time.Second
)

func (s *Service) Login(c *gin.Context) {
	var req proto.LoginReq
	var rsp proto.Response

	if !middleware.LoginRequired(c.Request) {
		rsp.OkRsp(c)
		return
	}

	if err := proto.ParseFormRequest(c, &req); err != nil {
		time.Sleep(3 * time.Second)
		rsp.ErrRsp(c, -1, "invalid parameters")
		return
	}
	password, passwordErr := utils.DecodeDecrypt(req.Password)

	// The reset button replaces the accounts while the server runs, and shows the
	// new password for a short time only. Whoever pressed it has often failed to
	// log in before, which must not keep them out now.
	if authn.DefaultStore.WasReset() {
		logins.forget()
	}

	// A known client has its own limit and is not turned away while others keep
	// the device busy.
	source, account, maxWait := loginSource(c.RemoteIP()), loginAccount(req.Username), loginQueueTimeout
	if client, known := knownClient(c, req.Username); known {
		source, account, maxWait = client, "", 0
	}
	attempt, wait := logins.begin(source, account, currentLoginLimits())
	if attempt == nil {
		loginThrottled(c, wait)
		return
	}
	defer attempt.cancel()

	if passwordErr != nil || password == "" {
		s.loginFailed(c, attempt, &rsp)
		return
	}
	user, ok, err := authn.DefaultStore.AuthenticateQueued(c.Request.Context(), maxWait, req.Username, password)
	if errors.Is(err, authn.ErrBusy) {
		loginThrottled(c, loginQueueTimeout)
		return
	}
	if err != nil {
		log.Errorf("load account during login: %s", err)
		time.Sleep(2 * time.Second)
		rsp.ErrRsp(c, -3, "authentication unavailable")
		return
	}
	if !ok {
		s.loginFailed(c, attempt, &rsp)
		return
	}

	attempt.succeed()
	// With authentication disabled, a login is asked for only under a name the
	// device does not know. That may be a web page that pointed its own domain
	// here, so the default password must not be enough.
	if user.MustChangePassword && config.GetInstance().Authentication == "disable" {
		log.Warnf("refused a login with the default password under the unknown name %q", c.Request.Host)
		rsp.ErrRsp(c, -6, "default password refused under this address")
		return
	}
	token, err := middleware.GenerateJWT(user.Username, user.TokenVersion)
	if err != nil {
		time.Sleep(time.Second)
		rsp.ErrRsp(c, -3, "generate token failed")
		return
	}
	setSessionCookie(c, token)
	setKnownClientCookie(c, user)
	rsp.OkRsp(c)
	log.Infof("user logged in: %s", user.Username)
}

func (s *Service) loginFailed(c *gin.Context, attempt *loginAttempt, rsp *proto.Response) {
	attempt.fail()
	time.Sleep(failedLoginDelay)
	rsp.ErrRsp(c, -2, "invalid username or password")
}

// loginThrottled refuses an attempt whose password was not checked.
func loginThrottled(c *gin.Context, wait time.Duration) {
	seconds := int(math.Ceil(wait.Seconds()))
	c.JSON(http.StatusOK, &proto.Response{
		Code: -5,
		Msg:  fmt.Sprintf("too many login attempts, please try again in %d seconds", seconds),
		Data: &proto.LoginThrottledRsp{RetryAfter: seconds},
	})
}

func (s *Service) Logout(c *gin.Context) {
	var rsp proto.Response
	principal, ok := middleware.CurrentPrincipal(c)
	if ok && middleware.LoginRequired(c.Request) {
		if _, err := authn.DefaultStore.Revoke(principal.Username); err != nil {
			rsp.ErrRsp(c, -1, "failed to revoke session")
			return
		}
		middleware.RevokeUserSessions(principal.Username)
		log.Infof("user logged out: %s", principal.Username)
	}
	clearSessionCookie(c)
	rsp.OkRsp(c)
}

func (s *Service) GetAccount(c *gin.Context) {
	var rsp proto.Response
	principal, ok := middleware.CurrentPrincipal(c)
	if !ok {
		rsp.ErrRsp(c, -1, "get account failed")
		return
	}
	rsp.OkRspWithData(c, &proto.GetAccountRsp{
		Username:    principal.Username,
		Role:        string(principal.Role),
		Permissions: permissionStrings(principal.Permissions),

		MustChangePassword: principal.MustChangePassword,
	})
}

func setSessionCookie(c *gin.Context, token string) {
	conf := config.GetInstance()
	c.SetSameSite(http.SameSiteStrictMode)
	c.SetCookie(
		middleware.CookieName,
		token,
		int(conf.JWT.RefreshTokenDuration),
		"/",
		"",
		isSecureContext(c),
		true,
	)
	if !isSecureContext(c) {
		c.SetCookie(middleware.PlainCookieName, token, int(conf.JWT.RefreshTokenDuration), "/", "", false, true)
	}
}

func clearSessionCookie(c *gin.Context) {
	c.SetSameSite(http.SameSiteStrictMode)
	c.SetCookie(middleware.CookieName, "", -1, "/", "", isSecureContext(c), true)
	c.SetCookie(middleware.PlainCookieName, "", -1, "/", "", false, true)
}

// isSecureContext reports whether the browser reached the device over HTTPS.
// Behind a proxy that terminates TLS the device sees plain HTTP, but the browser
// states the scheme in Origin, and unlike X-Forwarded-Proto that does not depend
// on what the proxy sets or passes on.
func isSecureContext(c *gin.Context) bool {
	return c.Request.TLS != nil ||
		strings.HasPrefix(strings.ToLower(c.GetHeader("Origin")), "https://")
}
