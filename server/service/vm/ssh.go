package vm

import (
	"NanoKVM-Server/proto"
	"errors"
	"os"
	"os/exec"

	"github.com/gin-gonic/gin"
	log "github.com/sirupsen/logrus"
)

const (
	SSHEnableFlag = "/etc/kvm/ssh_enabled"
	SSHStopFlag   = "/etc/kvm/ssh_stop"
)

// Variables so that tests do not reach the real files.
var (
	SSHScript  = "/etc/init.d/S50sshd"
	shadowFile = "/etc/shadow"
)

func (s *Service) GetSSHState(c *gin.Context) {
	var rsp proto.Response

	enabled := isSSHEnabled(SSHEnableFlag, SSHStopFlag)
	rsp.OkRspWithData(c, &proto.GetSSHStateRsp{
		Enabled:         enabled,
		DefaultPassword: enabled && rootHasKnownPassword(shadowFile),
	})
}

func (s *Service) EnableSSH(c *gin.Context) {
	var rsp proto.Response

	if rootHasKnownPassword(shadowFile) {
		rsp.ErrRsp(c, errCodeKnownRootPassword, "root still has the default password, change the password of the device owner account first")
		return
	}

	err := exec.Command(SSHScript, "permanent_on").Run()
	if err != nil {
		log.Errorf("failed to run SSH script: %s", err)
		rsp.ErrRsp(c, -1, "operation failed")
		return
	}

	rsp.OkRsp(c)
	log.Debugf("SSH enabled")
}

func (s *Service) DisableSSH(c *gin.Context) {
	var rsp proto.Response

	err := exec.Command(SSHScript, "permanent_off").Run()
	if err != nil {
		log.Errorf("failed to run SSH script: %s", err)
		rsp.ErrRsp(c, -1, "operation failed")
		return
	}

	rsp.OkRsp(c)
	log.Debugf("SSH disabled")
}

// isSSHEnabled applies the same rule as SSHScript does at boot.
func isSSHEnabled(enableFlag, stopFlag string) bool {
	if _, err := os.Stat(enableFlag); err != nil {
		return false
	}
	_, err := os.Stat(stopFlag)
	return errors.Is(err, os.ErrNotExist)
}
