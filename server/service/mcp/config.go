package mcpservice

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"sync"
)

const ConfigFile = "/etc/kvm/mcp.json"

var (
	configMu       sync.Mutex
	configFilePath = ConfigFile
)

type Config struct {
	Keys []Key `json:"keys"`

	// SharedKey is how earlier versions stored their only key. Reading the file
	// turns it into an entry of Keys, so that its clients keep working.
	SharedKey string `json:"apiKey,omitempty"`
	outdated  bool
}

func loadConfig() (Config, error) {
	configMu.Lock()
	defer configMu.Unlock()

	return loadConfigFromPath(configFilePath)
}

// HashSharedKey removes the clear text of a key from an earlier version from the
// file, which otherwise only happens at the next change.
func HashSharedKey() error {
	configMu.Lock()
	defer configMu.Unlock()

	cfg, err := loadConfigFromPath(configFilePath)
	if err != nil || !cfg.outdated {
		return err
	}
	return saveConfigToPath(configFilePath, cfg)
}

func updateConfig(update func(Config) (Config, error)) (Config, error) {
	configMu.Lock()
	defer configMu.Unlock()

	cfg, err := loadConfigFromPath(configFilePath)
	if err != nil {
		return Config{}, err
	}

	updated, err := update(cfg)
	if err != nil {
		return Config{}, err
	}
	if err := saveConfigToPath(configFilePath, updated); err != nil {
		return Config{}, err
	}

	return updated, nil
}

func loadConfigFromPath(path string) (Config, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return Config{}, nil
		}
		return Config{}, err
	}

	var cfg Config
	if err := json.Unmarshal(data, &cfg); err != nil {
		return Config{}, fmt.Errorf("decode MCP config: %w", err)
	}
	if cfg.SharedKey != "" {
		cfg.Keys = append(cfg.Keys, Key{ID: sharedKeyID, Name: sharedKeyName, Hash: hashKey(cfg.SharedKey)})
		cfg.SharedKey = ""
		cfg.outdated = true
	}
	return cfg, nil
}

func saveConfigToPath(path string, cfg Config) error {
	dir := filepath.Dir(path)
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return fmt.Errorf("create MCP config directory: %w", err)
	}

	data, err := json.MarshalIndent(cfg, "", "  ")
	if err != nil {
		return fmt.Errorf("encode MCP config: %w", err)
	}
	data = append(data, '\n')

	tmp, err := os.CreateTemp(dir, ".mcp.json.*")
	if err != nil {
		return fmt.Errorf("create temporary MCP config: %w", err)
	}
	tmpPath := tmp.Name()
	defer func() { _ = os.Remove(tmpPath) }()

	if err := tmp.Chmod(0o600); err != nil {
		_ = tmp.Close()
		return fmt.Errorf("set temporary MCP config permissions: %w", err)
	}
	if _, err := tmp.Write(data); err != nil {
		_ = tmp.Close()
		return fmt.Errorf("write temporary MCP config: %w", err)
	}
	if err := tmp.Sync(); err != nil {
		_ = tmp.Close()
		return fmt.Errorf("sync temporary MCP config: %w", err)
	}
	if err := tmp.Close(); err != nil {
		return fmt.Errorf("close temporary MCP config: %w", err)
	}
	if err := os.Rename(tmpPath, path); err != nil {
		return fmt.Errorf("replace MCP config: %w", err)
	}
	if err := os.Chmod(path, 0o600); err != nil {
		return fmt.Errorf("set MCP config permissions: %w", err)
	}

	directory, err := os.Open(dir)
	if err == nil {
		if syncErr := directory.Sync(); syncErr != nil {
			_ = directory.Close()
			return fmt.Errorf("sync MCP config directory: %w", syncErr)
		}
		_ = directory.Close()
	}

	return nil
}
