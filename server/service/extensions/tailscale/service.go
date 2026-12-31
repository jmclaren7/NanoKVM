package tailscale

import (
	"NanoKVM-Server/proto"
	"NanoKVM-Server/utils"
	"net"
	"net/http"
	"os"
	"slices"

	"github.com/gin-gonic/gin"
	log "github.com/sirupsen/logrus"
)

type Service struct{}

const (
	TailscalePath  = "/usr/bin/tailscale"
	TailscaledPath = "/usr/sbin/tailscaled"

	GoMemLimit int64 = 75
)

var StateMap = map[string]proto.TailscaleState{
	"NoState":          proto.TailscaleNotRunning,
	"Starting":         proto.TailscaleNotRunning,
	"NeedsLogin":       proto.TailscaleNotLogin,
	"NeedsMachineAuth": proto.TailscaleNotLogin,
	"InUseOtherUser":   proto.TailscaleNotLogin,
	"Running":          proto.TailscaleRunning,
	"Stopped":          proto.TailscaleStopped,
}

func NewService() *Service {
	return &Service{}
}

func (s *Service) Install(c *gin.Context) {
	var rsp proto.Response

	installed, err := defaultInstaller.installIfMissing(c.Request.Context())
	if err != nil {
		rsp.ErrRsp(c, -1, "install failed")
		return
	}

	if installed {
		_ = NewCli().Start()
	}

	rsp.OkRsp(c)
	log.Debugf("install tailscale successfully")
}

func (s *Service) Update(c *gin.Context) {
	var rsp proto.Response

	if err := defaultInstaller.update(c.Request.Context()); err != nil {
		rsp.ErrRsp(c, -1, "update failed")
		log.Errorf("failed to update tailscale: %s", err)
		return
	}

	rsp.OkRsp(c)
	log.Debugf("update tailscale successfully")
}

// FinishInterruptedUpdate has to be called once when the server starts.
func FinishInterruptedUpdate() {
	go defaultInstaller.finishInterruptedUpdate()
}

// RefuseDuringUpdate keeps requests that act on the service away while an update
// replaces its programs.
func (s *Service) RefuseDuringUpdate(c *gin.Context) {
	if !defaultInstaller.inUse.TryRLock() {
		var rsp proto.Response
		rsp.ErrRsp(c, -10, "tailscale is being updated")
		c.Abort()
		return
	}
	defer defaultInstaller.inUse.RUnlock()
	c.Next()
}

func (s *Service) Uninstall(c *gin.Context) {
	var rsp proto.Response

	_ = NewCli().Stop()
	_ = utils.DelGoMemLimit()

	_ = os.Remove(TailscalePath)
	_ = os.Remove(TailscaledPath)

	rsp.OkRsp(c)
	log.Debugf("uninstall tailscale successfully")
}

func (s *Service) Start(c *gin.Context) {
	var rsp proto.Response

	err := NewCli().Start()
	if err != nil {
		rsp.ErrRsp(c, -1, "start failed")
		log.Errorf("failed to run tailscale start: %s", err)
		return
	}

	if !utils.IsGoMemLimitExist() {
		_ = utils.SetGoMemLimit(GoMemLimit)
	}

	rsp.OkRsp(c)
	log.Debugf("tailscale start successfully")
}

func (s *Service) Restart(c *gin.Context) {
	var rsp proto.Response

	err := NewCli().Restart()
	if err != nil {
		rsp.ErrRsp(c, -1, "restart failed")
		log.Errorf("failed to run tailscale restart: %s", err)
		return
	}

	rsp.OkRsp(c)
	log.Debugf("tailscale restart successfully")
}

func (s *Service) Stop(c *gin.Context) {
	var rsp proto.Response

	err := NewCli().Stop()
	if err != nil {
		rsp.ErrRsp(c, -1, "stop failed")
		log.Errorf("failed to run tailscale stop: %s", err)
		return
	}

	_ = utils.DelGoMemLimit()

	rsp.OkRsp(c)
	log.Debugf("tailscale stop successfully")
}

func (s *Service) Up(c *gin.Context) {
	var rsp proto.Response

	err := NewCli().Up()
	if err != nil {
		rsp.ErrRsp(c, -1, "tailscale up failed")
		log.Errorf("failed to run tailscale up: %s", err)
		return
	}

	rsp.OkRsp(c)
	log.Debugf("run tailscale up successfully")
}

func (s *Service) Down(c *gin.Context) {
	var rsp proto.Response

	err := NewCli().Down()
	if err != nil {
		rsp.ErrRsp(c, -1, "tailscale down failed")
		log.Errorf("failed to run tailscale down: %s", err)
		return
	}

	rsp.OkRsp(c)
	log.Debugf("run tailscale down successfully")
}

func (s *Service) Login(c *gin.Context) {
	var rsp proto.Response

	// check tailscale status
	cli := NewCli()
	status, err := cli.Status()
	if err != nil {
		_ = cli.Start()
		status, err = cli.Status()
	}

	if err != nil {
		log.Errorf("failed to get tailscale status: %s", err)
		rsp.ErrRsp(c, -1, "unknown status")
		return
	}

	if status.BackendState == "Running" {
		rsp.OkRspWithData(c, &proto.LoginTailscaleRsp{})
		return
	}

	// get login url
	url, err := cli.Login()
	if err != nil {
		log.Errorf("failed to run tailscale login: %s", err)
		rsp.ErrRsp(c, -2, "login failed")
		return
	}

	if !utils.IsGoMemLimitExist() {
		_ = utils.SetGoMemLimit(GoMemLimit)
	}

	rsp.OkRspWithData(c, &proto.LoginTailscaleRsp{
		Url: url,
	})

	// Whoever opens the URL decides which tailnet the device joins.
	log.Debug("tailscale login url created")
}

func (s *Service) Logout(c *gin.Context) {
	var rsp proto.Response

	err := NewCli().Logout()
	if err != nil {
		rsp.ErrRsp(c, -1, "logout failed")
		log.Errorf("failed to run tailscale logout: %s", err)
		return
	}

	rsp.OkRsp(c)
	log.Debugf("tailscale logout successfully")
}

func (s *Service) GetStatus(c *gin.Context) {
	var rsp proto.Response

	if !isInstalled() {
		rsp.OkRspWithData(c, &proto.GetTailscaleStatusRsp{
			State:         proto.TailscaleNotInstall,
			UpdateVersion: defaultInstaller.release.version,
		})
		return
	}

	data := proto.GetTailscaleStatusRsp{
		State:    proto.TailscaleNotRunning,
		Updating: defaultInstaller.updating.Load(),
	}
	if version, err := defaultInstaller.versionOf(TailscaledPath); err == nil {
		data.Version = version
	}
	if defaultInstaller.isOutdated() {
		data.UpdateVersion = defaultInstaller.release.version
	}

	status, err := NewCli().Status()
	if err != nil {
		log.Debugf("failed to get tailscale status: %s", err)
		rsp.OkRspWithData(c, &data)
		return
	}

	state, ok := StateMap[status.BackendState]
	if !ok {
		log.Errorf("unknown tailscale state: %s", status.BackendState)
		rsp.ErrRsp(c, -1, "unknown state")
		return
	}

	ipv4 := ""
	for _, tailscaleIp := range status.Self.TailscaleIPs {
		ip := net.ParseIP(tailscaleIp)
		if ip != nil && ip.To4() != nil {
			ipv4 = ip.String()
		}
	}

	data.State = state
	data.IP = ipv4
	data.Name = status.Self.HostName
	data.Account = status.CurrentTailnet.Name
	data.ViaTailscale = cameTo(c.Request, status.Self.TailscaleIPs)

	rsp.OkRspWithData(c, &data)
	log.Debugf("get tailscale status successfully")
}

// cameTo reports whether the client connected to one of the given addresses of
// this device.
func cameTo(request *http.Request, addresses []string) bool {
	local, ok := request.Context().Value(http.LocalAddrContextKey).(*net.TCPAddr)
	return ok && slices.ContainsFunc(addresses, func(address string) bool {
		return local.IP.Equal(net.ParseIP(address))
	})
}
