package config

import (
	"bytes"
	"errors"
	"fmt"
	"log"
	"os"
	"sync"
	"sync/atomic"

	"github.com/spf13/viper"
	"gopkg.in/yaml.v3"
)

var (
	instance            Config
	once                sync.Once
	terminalConfigMu    sync.Mutex
	maxTerminalSessions atomic.Int64
)

const (
	DefaultMaxTerminalSessions = 8
	MinTerminalSessions        = 0
	// TerminalSessionsCeiling is the most sessions the device carries. It also
	// ends a limit of 0, which means that the owner set none.
	TerminalSessionsCeiling = 64
)

func init() {
	maxTerminalSessions.Store(DefaultMaxTerminalSessions)
}

func GetInstance() *Config {
	once.Do(initialize)

	return &instance
}

func GetMaxTerminalSessions() int {
	return int(maxTerminalSessions.Load())
}

func SetTerminalSessionsConfig(value int) error {
	if value < MinTerminalSessions || value > TerminalSessionsCeiling {
		return fmt.Errorf("maximum terminal sessions must be between %d and %d", MinTerminalSessions, TerminalSessionsCeiling)
	}

	terminalConfigMu.Lock()
	defer terminalConfigMu.Unlock()

	if err := update(setting{[]string{"terminal", "maxSessions"}, value}); err != nil {
		return err
	}
	instance.Terminal.MaxSessions = value
	storeMaxTerminalSessions(value)
	return nil
}

func storeMaxTerminalSessions(value int) {
	maxTerminalSessions.Store(int64(value))
}

func initialize() {
	if err := readByFile(); err != nil {
		defaultConfig.Proto = protoWithoutFile()
		if errors.As(err, &viper.ConfigFileNotFoundError{}) {
			create()
		}

		if err = readByDefault(); err != nil {
			log.Fatalf("Failed to read default configuration!")
		}

		log.Println("using default configuration")
	}

	if err := validate(); err != nil {
		log.Fatalf("Failed to validate configuration!")
	}

	if err := viper.Unmarshal(&instance); err != nil {
		log.Fatalf("Failed to parse configuration: %s", err)
	}

	checkDefaultValue()
	if instance.Proto == "https" {
		// For a file that is deleted and written again while the server runs.
		defaultConfig.Proto = instance.Proto
	}

	if instance.Authentication == "disable" {
		log.Println("NOTICE: Authentication is disabled! Please ensure your service is secure!")
	}

	log.Println("config loaded successfully")
}

func readByFile() error {
	viper.SetConfigName("server")
	viper.SetConfigType("yaml")
	viper.AddConfigPath("/etc/kvm/")

	return viper.ReadInConfig()
}

func readByDefault() error {
	data, err := yaml.Marshal(defaultConfig)
	if err != nil {
		log.Printf("failed to marshal default config: %s", err)
		return err
	}

	return viper.ReadConfig(bytes.NewBuffer(data))
}

// Create configuration file.
func create() {
	_ = os.MkdirAll("/etc/kvm", 0o755)

	data, err := yaml.Marshal(defaultConfig)
	if err != nil {
		log.Printf("failed to marshal default config: %s", err)
		return
	}

	if err = writeFile(ConfigurationFile, data); err != nil {
		log.Printf("failed to save config: %s", err)
		return
	}

	log.Println("create file /etc/kvm/server.yaml with default configuration")
}

// Validate the configuration. This is to ensure compatibility with earlier versions.
func validate() error {
	if viper.GetInt("port.http") > 0 && viper.GetInt("port.https") > 0 {
		return nil
	}

	defaultConfig.Proto = protoWithoutFile()
	_ = os.Remove("/etc/kvm/server.yaml")
	log.Println("delete empty configuration file")

	create()

	return readByDefault()
}
