package config

import (
	"testing"

	"gopkg.in/yaml.v3"
)

func TestNewConfigurationFileTurnsSTUNOff(t *testing.T) {
	data, err := yaml.Marshal(defaultConfig)
	if err != nil {
		t.Fatal(err)
	}

	var written struct {
		Stun string `yaml:"stun"`
	}
	if err := yaml.Unmarshal(data, &written); err != nil {
		t.Fatal(err)
	}

	// An empty value would turn into a public server on upstream firmware.
	if written.Stun != "disable" {
		t.Fatalf("stun = %q, want %q", written.Stun, "disable")
	}
}

func TestSTUNValueFromExistingConfiguration(t *testing.T) {
	saved := instance
	t.Cleanup(func() {
		instance = saved
		storeMaxTerminalSessions(DefaultMaxTerminalSessions)
	})

	tests := []struct {
		name string
		stun string
		want string
	}{
		{"missing or empty", "", "disable"},
		{"turned off", "disable", "disable"},
		{"default of earlier versions", "stun.l.google.com:19302", "stun.l.google.com:19302"},
		{"own server", "stun.example.com:3478", "stun.example.com:3478"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			instance = Config{Stun: tt.stun}
			checkDefaultValue()
			if instance.Stun != tt.want {
				t.Fatalf("Stun = %q, want %q", instance.Stun, tt.want)
			}
		})
	}
}
