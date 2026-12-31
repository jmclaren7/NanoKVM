package mcpservice

import (
	"time"

	"NanoKVM-Server/authn"
	"NanoKVM-Server/middleware"
	"NanoKVM-Server/proto"
	"NanoKVM-Server/service/controlmode"
	"NanoKVM-Server/service/hid"
	"NanoKVM-Server/service/inputcontrol"

	"github.com/gin-gonic/gin"
	log "github.com/sirupsen/logrus"
)

type Service struct {
	control    *controlmode.Manager
	releaseHID func() error
}

func NewService(control *controlmode.Manager, releaseHID func() error) *Service {
	if control == nil {
		control = controlmode.GetManager()
	}
	if releaseHID == nil {
		releaseHID = hid.ReleaseAllHIDState
	}
	return &Service{
		control:    control,
		releaseHID: releaseHID,
	}
}

func (s *Service) GetConfig(c *gin.Context) {
	var rsp proto.Response
	c.Header("Cache-Control", "no-store")

	cfg, err := loadConfig()
	if err != nil {
		log.Errorf("failed to load MCP config: %v", err)
		rsp.ErrRsp(c, -1, "get MCP config failed")
		return
	}
	status, err := s.control.Status()
	if err != nil {
		log.Errorf("failed to load AI control mode: %v", err)
		rsp.ErrRsp(c, -1, "get MCP config failed")
		return
	}

	rsp.OkRspWithData(c, mcpConfigResponse(cfg, status, currentPrincipal(c)))
}

func (s *Service) SetConfig(c *gin.Context) {
	var req proto.SetMCPConfigReq
	var rsp proto.Response
	c.Header("Cache-Control", "no-store")

	if err := proto.ParseFormRequest(c, &req); err != nil {
		rsp.ErrRsp(c, -1, "invalid arguments")
		return
	}

	var err error
	cancelMCP := func() error {
		inputcontrol.GetCoordinator().CancelMCP()
		return nil
	}
	if *req.Enabled {
		err = s.control.SwitchWithCleanup(
			controlmode.ModeMCP,
			cancelMCP,
			s.releaseHID,
		)
	} else {
		_, err = s.control.SwitchIfWithCleanup(
			controlmode.ModeMCP,
			controlmode.ModeOff,
			cancelMCP,
			s.releaseHID,
		)
	}
	if err != nil {
		log.Errorf("failed to switch MCP control mode: %v", err)
		rsp.ErrRsp(c, -2, "operation failed: "+err.Error())
		return
	}
	log.Infof("MCP: turned %s by %s", map[bool]string{true: "on", false: "off"}[*req.Enabled], currentPrincipal(c).Username)

	s.GetConfig(c)
}

// CreateKey answers with the new key in clear text. It cannot be read again.
func (s *Service) CreateKey(c *gin.Context) {
	var req proto.CreateMCPKeyReq
	var rsp proto.Response
	c.Header("Cache-Control", "no-store")

	if err := proto.ParseFormRequest(c, &req); err != nil {
		rsp.ErrRsp(c, -1, "invalid arguments")
		return
	}
	username := currentPrincipal(c).Username
	token, key, err := addKey(req.Name, username, req.ExpiresInDays, time.Now())
	if err != nil {
		log.Errorf("failed to create an MCP API key: %v", err)
		rsp.ErrRsp(c, -2, err.Error())
		return
	}

	log.Infof("MCP: key %q created by %s", key.Name, username)
	rsp.OkRspWithData(c, &proto.CreateMCPKeyRsp{Key: token})
}

func (s *Service) RevokeKey(c *gin.Context) {
	var rsp proto.Response
	id, principal := c.Param("id"), currentPrincipal(c)
	removed, err := removeKeys(func(key Key) (bool, error) {
		if key.ID != id {
			return false, nil
		}
		if !mayRevoke(principal, key) {
			return false, errKeyNotYours
		}
		return true, nil
	})
	if err != nil {
		log.Errorf("failed to revoke an MCP API key: %v", err)
		rsp.ErrRsp(c, -1, err.Error())
		return
	}

	log.Infof("MCP: key %q revoked by %s", removed[0].Name, principal.Username)
	rsp.OkRsp(c)
}

func (s *Service) GetActivity(c *gin.Context) {
	var rsp proto.Response
	c.Header("Cache-Control", "no-store")

	entries := activities.latest()
	result := make([]proto.MCPActivity, 0, len(entries))
	for _, entry := range entries {
		result = append(result, proto.MCPActivity{
			Time: entry.Time.Unix(), Count: entry.Count, Client: entry.Client,
			Key: entry.Key, Tool: entry.Tool, Result: entry.Result,
		})
	}
	rsp.OkRspWithData(c, &proto.GetMCPActivityRsp{Activities: result})
}

func currentPrincipal(c *gin.Context) middleware.Principal {
	principal, _ := middleware.CurrentPrincipal(c)
	return principal
}

// Every account with the mcp grant could read and replace the shared key of an
// earlier version, so each of them may also revoke it.
func mayRevoke(principal middleware.Principal, key Key) bool {
	return key.Owner == "" || key.Owner == principal.Username || principal.Role == authn.RoleAdmin
}

func mcpConfigResponse(cfg Config, status controlmode.Status, principal middleware.Principal) *proto.GetMCPConfigRsp {
	now := time.Now()
	keys := make([]proto.MCPKey, 0, len(cfg.Keys))
	for _, key := range cfg.Keys {
		keys = append(keys, proto.MCPKey{
			ID: key.ID, Name: key.Name, Owner: key.Owner,
			CreatedAt: key.CreatedAt, ExpiresAt: key.ExpiresAt, Expired: key.expired(now),
			CanRevoke: mayRevoke(principal, key),
		})
	}
	return &proto.GetMCPConfigRsp{
		Enabled:       status.Mode == controlmode.ModeMCP && !status.Transitioning,
		Keys:          keys,
		ControlMode:   string(status.Mode),
		Transitioning: status.Transitioning,
	}
}
