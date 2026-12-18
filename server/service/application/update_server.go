package application

import (
	"encoding/json"
	"errors"
	"fmt"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"sync"

	"NanoKVM-Server/proto"

	"github.com/gin-gonic/gin"
	log "github.com/sirupsen/logrus"
)

const (
	UpdateServerConfigFile = "/etc/kvm/application-update.json"
	maxUpdateServerURLSize = 2048
)

var (
	updateServerConfigMu   sync.Mutex
	updateServerConfigPath = UpdateServerConfigFile

	errInsecureUpdateServer = errors.New("custom update server must use https")
)

type UpdateServerConfig struct {
	Enabled bool   `json:"enabled"`
	URL     string `json:"url"`
}

func defaultUpdateServerConfig() UpdateServerConfig {
	return UpdateServerConfig{URL: StableURL}
}

func (s *Service) GetUpdateServer(c *gin.Context) {
	var rsp proto.Response

	cfg, err := loadUpdateServerConfig()
	if err != nil {
		log.Errorf("failed to load update server config: %s", err)
		rsp.ErrRsp(c, -1, "failed to load update server config")
		return
	}

	rsp.OkRspWithData(c, &proto.GetUpdateServerRsp{
		Enabled: cfg.Enabled,
		URL:     cfg.URL,
	})
}

func (s *Service) SetUpdateServer(c *gin.Context) {
	var req proto.SetUpdateServerReq
	var rsp proto.Response

	// Avoid the shared request logger because the URL may contain credentials.
	if err := c.ShouldBind(&req); err != nil || req.Enabled == nil {
		rsp.ErrRsp(c, -1, "invalid arguments")
		return
	}

	cfg, err := updateServerConfigFromRequest(*req.Enabled, req.URL)
	if err != nil {
		rsp.ErrRsp(c, -2, err.Error())
		return
	}
	if err := saveUpdateServerConfig(cfg); err != nil {
		log.Errorf("failed to save update server config: %s", err)
		rsp.ErrRsp(c, -3, "failed to save update server config")
		return
	}

	rsp.OkRspWithData(c, &proto.GetUpdateServerRsp{
		Enabled: cfg.Enabled,
		URL:     cfg.URL,
	})
}

// updateServerConfigFromRequest turns a settings request into the
// configuration to store. Enabling needs a valid HTTPS URL. Switching the
// custom server off always succeeds: the settings page sends back the stored
// URL, which may be an http:// one saved by an older build, and that must not
// stop the owner from turning it off.
func updateServerConfigFromRequest(enabled bool, rawURL string) (UpdateServerConfig, error) {
	normalizedURL, err := normalizeUpdateServerURL(rawURL)
	if err != nil {
		if enabled {
			return UpdateServerConfig{}, err
		}
		normalizedURL = ""
	}
	if enabled && normalizedURL == "" {
		return UpdateServerConfig{}, errors.New("update server URL is required")
	}
	if normalizedURL == "" || (!enabled && normalizedURL == legacyUpstreamURL) {
		normalizedURL = StableURL
	}
	return UpdateServerConfig{Enabled: enabled, URL: normalizedURL}, nil
}

func resolveUpdateBaseURL() (string, error) {
	cfg, err := loadUpdateServerConfig()
	if err != nil {
		return "", err
	}
	if cfg.Enabled {
		// A configuration saved by an older build may still name an http://
		// server. It keeps loading so the owner can see and replace it, but it
		// is never used.
		if !isHTTPSURL(cfg.URL) {
			return "", errInsecureUpdateServer
		}
		return cfg.URL, nil
	}
	return StableURL, nil
}

func isHTTPSURL(raw string) bool {
	parsed, err := url.Parse(raw)
	return err == nil && parsed.Scheme == "https" && parsed.Host != ""
}

// normalizeUpdateServerURL validates a URL the owner is saving: HTTPS only.
func normalizeUpdateServerURL(raw string) (string, error) {
	return normalizeUpdateServerURLWith(raw, false)
}

// normalizeStoredUpdateServerURL validates a URL read back from disk. It also
// accepts http:// so a configuration written by an older build still loads.
func normalizeStoredUpdateServerURL(raw string) (string, error) {
	return normalizeUpdateServerURLWith(raw, true)
}

func normalizeUpdateServerURLWith(raw string, allowHTTP bool) (string, error) {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return "", nil
	}
	if len(raw) > maxUpdateServerURLSize {
		return "", errors.New("update server URL is too long")
	}

	parsed, err := url.Parse(raw)
	if err != nil || parsed.Host == "" {
		return "", errors.New("invalid update server URL")
	}
	switch parsed.Scheme {
	case "https":
	case "http":
		if !allowHTTP {
			return "", errors.New("update server URL must use https")
		}
	default:
		return "", errors.New("invalid update server URL")
	}
	if parsed.RawQuery != "" || parsed.Fragment != "" {
		return "", errors.New("update server URL must not contain a query or fragment")
	}
	if strings.HasSuffix(strings.TrimRight(parsed.Path, "/"), "/latest.json") {
		return "", errors.New("enter the update server directory, not latest.json")
	}

	parsed.Path = strings.TrimRight(parsed.Path, "/")
	return parsed.String(), nil
}

func loadUpdateServerConfig() (UpdateServerConfig, error) {
	updateServerConfigMu.Lock()
	defer updateServerConfigMu.Unlock()

	return loadUpdateServerConfigFromPath(updateServerConfigPath)
}

func loadUpdateServerConfigFromPath(path string) (UpdateServerConfig, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return defaultUpdateServerConfig(), nil
		}
		return UpdateServerConfig{}, err
	}

	var cfg UpdateServerConfig
	if err := json.Unmarshal(data, &cfg); err != nil {
		return UpdateServerConfig{}, fmt.Errorf("decode update server config: %w", err)
	}

	normalizedURL, err := normalizeStoredUpdateServerURL(cfg.URL)
	if err != nil {
		return UpdateServerConfig{}, err
	}
	// While the custom server is off, the stored URL is only what the settings
	// page pre-fills. Do not offer the upstream server there.
	if normalizedURL == "" || (!cfg.Enabled && normalizedURL == legacyUpstreamURL) {
		normalizedURL = StableURL
	}
	cfg.URL = normalizedURL
	return cfg, nil
}

func saveUpdateServerConfig(cfg UpdateServerConfig) error {
	updateServerConfigMu.Lock()
	defer updateServerConfigMu.Unlock()

	return saveUpdateServerConfigToPath(updateServerConfigPath, cfg)
}

func saveUpdateServerConfigToPath(path string, cfg UpdateServerConfig) error {
	dir := filepath.Dir(path)
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return fmt.Errorf("create update server config directory: %w", err)
	}

	data, err := json.MarshalIndent(cfg, "", "  ")
	if err != nil {
		return fmt.Errorf("encode update server config: %w", err)
	}
	data = append(data, '\n')

	tmp, err := os.CreateTemp(dir, ".application-update.json.*")
	if err != nil {
		return fmt.Errorf("create temporary update server config: %w", err)
	}
	tmpPath := tmp.Name()
	defer func() { _ = os.Remove(tmpPath) }()

	if err := tmp.Chmod(0o600); err != nil {
		_ = tmp.Close()
		return fmt.Errorf("set update server config permissions: %w", err)
	}
	if _, err := tmp.Write(data); err != nil {
		_ = tmp.Close()
		return fmt.Errorf("write update server config: %w", err)
	}
	if err := tmp.Sync(); err != nil {
		_ = tmp.Close()
		return fmt.Errorf("sync update server config: %w", err)
	}
	if err := tmp.Close(); err != nil {
		return fmt.Errorf("close update server config: %w", err)
	}
	if err := os.Rename(tmpPath, path); err != nil {
		return fmt.Errorf("replace update server config: %w", err)
	}

	directory, err := os.Open(dir)
	if err == nil {
		_ = directory.Sync()
		_ = directory.Close()
	}

	return nil
}
