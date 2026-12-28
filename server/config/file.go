package config

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"sync"

	log "github.com/sirupsen/logrus"
	"github.com/spf13/viper"
	"gopkg.in/yaml.v3"
)

const ConfigurationFile = "/etc/kvm/server.yaml"

var fileMu sync.Mutex

// setting is one value of the configuration file, named by the keys that lead
// to it.
type setting struct {
	keys  []string
	value any
}

// EnableTLS makes the server use HTTPS with this certificate from its next
// start.
func EnableTLS(crt, key string) error {
	return update(
		setting{[]string{"proto"}, "https"},
		setting{[]string{"cert", "crt"}, crt},
		setting{[]string{"cert", "key"}, key},
	)
}

// SetCertificate makes the server use this certificate from its next start, if
// HTTPS is on. It changes the configuration in memory as well, which is only
// read by the handlers of the TLS settings, one at a time.
func SetCertificate(crt, key string) error {
	err := update(setting{[]string{"cert", "crt"}, crt}, setting{[]string{"cert", "key"}, key})
	if err == nil {
		GetInstance().Cert = Cert{Crt: crt, Key: key}
	}
	return err
}

// DisableTLS makes the server use plain HTTP from its next start.
func DisableTLS() error {
	return update(setting{[]string{"proto"}, "http"})
}

// FilePath returns the file the configuration was read from. Besides
// server.yaml, viper also accepts other extensions in the same directory.
func FilePath() string {
	GetInstance()
	if path := viper.ConfigFileUsed(); path != "" {
		return path
	}
	return ConfigurationFile
}

// update stores the settings and leaves the rest of the file as the owner wrote
// it. The configuration in memory is never written: it holds values that must
// not become permanent, such as the session secret generated at each start.
func update(settings ...setting) error {
	path := FilePath()

	fileMu.Lock()
	defer fileMu.Unlock()

	if err := updateFile(path, settings); err != nil {
		log.Errorf("failed to update config: %v", err)
		return err
	}

	log.Debugf("write to %s successfully", path)
	return nil
}

func updateFile(path string, settings []setting) error {
	data, err := os.ReadFile(path)
	if err != nil && !errors.Is(err, os.ErrNotExist) {
		return err
	}

	data, err = applySettings(data, settings)
	if err != nil {
		return err
	}
	return writeFile(path, data)
}

// applySettings edits the YAML tree instead of a Config, so that comments and
// keys this version does not know survive.
func applySettings(data []byte, settings []setting) ([]byte, error) {
	// A tree accepts mistakes, such as a repeated key, that make the server
	// ignore the whole file when it starts.
	var values map[string]any
	if err := yaml.Unmarshal(data, &values); err != nil {
		return nil, fmt.Errorf("invalid configuration file: %w", err)
	}

	var document yaml.Node
	if len(values) == 0 {
		defaults, err := yaml.Marshal(defaultConfig)
		if err != nil {
			return nil, err
		}
		data = defaults
	}
	if err := yaml.Unmarshal(data, &document); err != nil {
		return nil, err
	}

	for _, item := range settings {
		if err := setValue(document.Content[0], item.keys, item.value); err != nil {
			return nil, fmt.Errorf("set %s: %w", strings.Join(item.keys, "."), err)
		}
	}
	return yaml.Marshal(&document)
}

func setValue(node *yaml.Node, keys []string, value any) error {
	if len(keys) == 0 {
		var scalar yaml.Node
		if err := scalar.Encode(value); err != nil {
			return err
		}
		// Comments and anchors belong to the node and stay on it.
		node.Kind, node.Tag, node.Value, node.Style = scalar.Kind, scalar.Tag, scalar.Value, scalar.Style
		node.Content, node.Alias = nil, nil
		return nil
	}

	if node.Kind == yaml.ScalarNode && node.Tag == "!!null" {
		// A section with nothing in it, such as "terminal:".
		node.Kind, node.Tag, node.Value, node.Style = yaml.MappingNode, "!!map", "", 0
	}
	if node.Kind != yaml.MappingNode {
		return errors.New("not a section")
	}

	// Keys are matched the way viper reads them, without regard to case.
	for index := 0; index+1 < len(node.Content); index += 2 {
		if strings.EqualFold(node.Content[index].Value, keys[0]) {
			return setValue(node.Content[index+1], keys[1:], value)
		}
	}

	key := &yaml.Node{Kind: yaml.ScalarNode, Tag: "!!str", Value: keys[0]}
	child := &yaml.Node{Kind: yaml.ScalarNode, Tag: "!!null"}
	node.Content = append(node.Content, key, child)
	return setValue(child, keys[1:], value)
}

// writeFile replaces the file in one step, readable by root only: it can hold
// the session secret and TURN credentials.
func writeFile(path string, data []byte) error {
	if target, err := filepath.EvalSymlinks(path); err == nil {
		path = target
	}
	directory := filepath.Dir(path)

	// CreateTemp creates the file with mode 0600.
	temporary, err := os.CreateTemp(directory, ".server.yaml-*")
	if err != nil {
		return err
	}
	defer func() { _ = os.Remove(temporary.Name()) }()

	_, err = temporary.Write(data)
	if err == nil {
		err = temporary.Sync()
	}
	if closeErr := temporary.Close(); err == nil {
		err = closeErr
	}
	if err != nil {
		return err
	}
	if err = os.Rename(temporary.Name(), path); err != nil {
		return err
	}

	if dir, openErr := os.Open(directory); openErr == nil {
		_ = dir.Sync()
		_ = dir.Close()
	}
	return nil
}
