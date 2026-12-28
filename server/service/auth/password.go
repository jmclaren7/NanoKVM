package auth

import (
	"io"
	"os"
	"os/exec"
	"time"

	"NanoKVM-Server/authn"
	"NanoKVM-Server/middleware"
	"NanoKVM-Server/proto"
	"NanoKVM-Server/utils"

	"github.com/gin-gonic/gin"
	log "github.com/sirupsen/logrus"
)

var systemPasswordUpdater = changeRootPassword

// unfinishedShadow is the copy of /etc/shadow that passwd writes before it
// replaces the file.
var unfinishedShadow = "/etc/shadow+"

func (s *Service) ChangePassword(c *gin.Context) {
	var req proto.ChangePasswordReq
	var rsp proto.Response
	if err := proto.ParseFormRequest(c, &req); err != nil {
		rsp.ErrRsp(c, -1, "invalid parameters")
		return
	}
	principal, ok := middleware.CurrentPrincipal(c)
	if !ok {
		rsp.ErrRsp(c, -2, "invalid session")
		return
	}
	username := principal.Username
	if !middleware.LoginRequired(c.Request) {
		// Nobody is logged in. The stand-in administrator is always called
		// "admin", which need not be the name of the device owner account, and
		// SSH stays off until the password of that one is changed.
		if owner, ownerErr := authn.DefaultStore.DeviceOwner(); ownerErr == nil {
			username = owner
		}
	}
	currentPassword, err := utils.DecodeDecrypt(req.CurrentPassword)
	if err != nil || currentPassword == "" {
		rsp.ErrRsp(c, -3, "current password is required")
		return
	}
	if _, authenticated, authErr := authn.DefaultStore.Authenticate(username, currentPassword); authErr != nil {
		rsp.ErrRsp(c, -4, "authentication unavailable")
		return
	} else if !authenticated {
		rsp.ErrRsp(c, -3, "current password is incorrect")
		return
	}
	if err := changeUserPassword(username, req.Password); err != nil {
		rsp.ErrRsp(c, -5, err.Error())
		return
	}

	middleware.RevokeUserSessions(username)
	clearSessionCookie(c)
	if user, getErr := authn.DefaultStore.Get(username); getErr == nil {
		setKnownClientCookie(c, user)
	}
	rsp.OkRsp(c)
	log.Infof("password changed for user: %s", username)
}

func (s *Service) IsPasswordUpdated(c *gin.Context) {
	var rsp proto.Response
	if !middleware.LoginRequired(c.Request) {
		rsp.OkRspWithData(c, &proto.IsPasswordUpdatedRsp{IsUpdated: true})
		return
	}
	principal, ok := middleware.CurrentPrincipal(c)
	if !ok {
		rsp.ErrRsp(c, -1, "invalid session")
		return
	}
	user, err := authn.DefaultStore.Get(principal.Username)
	if err != nil {
		rsp.ErrRsp(c, -2, "failed to get password state")
		return
	}
	rsp.OkRspWithData(c, &proto.IsPasswordUpdatedRsp{IsUpdated: !user.MustChangePassword})
}

func changeUserPassword(username, encryptedPassword string) error {
	password, err := utils.DecodeDecrypt(encryptedPassword)
	if err != nil || password == "" {
		return errInvalidPassword
	}
	if err = authn.ValidatePassword(password); err != nil {
		return err
	}
	user, err := authn.DefaultStore.Get(username)
	if err != nil {
		return err
	}
	if user.SystemAccount && user.Role == authn.RoleAdmin && user.Enabled {
		_, err = authn.DefaultStore.SetPasswordAndRun(username, password, func() error {
			return systemPasswordUpdater(password)
		})
		return err
	}
	_, err = authn.DefaultStore.SetPassword(username, password)
	return err
}

func changeRootPassword(password string) error {
	err := passwd(password)
	// A power cut can leave the copy behind. passwd takes it for the work of
	// another process and fails, every time, and an account that has to change its
	// password could never be used again.
	if err != nil && os.Remove(unfinishedShadow) == nil {
		err = passwd(password)
	}
	if err != nil {
		log.Errorf("failed to change root password: %s", err)
		return err
	}
	log.Debug("change root password successful")
	return nil
}

func passwd(password string) error {
	cmd := exec.Command("passwd", "root")
	stdin, err := cmd.StdinPipe()
	if err != nil {
		return err
	}
	defer func() { _ = stdin.Close() }()
	cmd.Stdout = os.Stdout
	cmd.Stderr = os.Stderr
	if err = cmd.Start(); err != nil {
		return err
	}
	if _, err = io.WriteString(stdin, password+"\n"); err != nil {
		return err
	}
	time.Sleep(100 * time.Millisecond)
	if _, err = io.WriteString(stdin, password+"\n"); err != nil {
		return err
	}
	return cmd.Wait()
}
