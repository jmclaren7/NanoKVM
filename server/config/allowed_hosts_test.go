package config

import (
	"bytes"
	"slices"
	"testing"

	"github.com/spf13/viper"
)

// Every spelling an owner is likely to use has to be understood at startup, and
// has to survive a change of another setting.
func TestAllowedHostsSpellings(t *testing.T) {
	tests := []struct {
		name, data string
		want       []string
	}{
		{"missing", "security:\n  loginMaxFailures: 5\n", nil},
		{"empty value", "security:\n  allowedHosts:\n", nil},
		{"empty list", "security:\n  allowedHosts: []\n", nil},
		{"list", "security:\n  allowedHosts:\n    - kvm.example.com\n    - kvm.lan\n", []string{"kvm.example.com", "kvm.lan"}},
		{"single name", "security:\n  allowedHosts: kvm.example.com\n", []string{"kvm.example.com"}},
	}
	load := func(t *testing.T, data []byte) []string {
		t.Helper()
		loader := viper.New()
		loader.SetConfigType("yaml")
		if err := loader.ReadConfig(bytes.NewReader(data)); err != nil {
			t.Fatal(err)
		}
		var conf Config
		if err := loader.Unmarshal(&conf); err != nil {
			t.Fatal(err)
		}
		return conf.Security.AllowedHosts
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			if got := load(t, []byte(test.data)); !slices.Equal(got, test.want) {
				t.Errorf("at startup: %q, want %q", got, test.want)
			}

			changed, err := applySettings([]byte(test.data), []setting{{[]string{"proto"}, "https"}})
			if err != nil {
				t.Fatal(err)
			}
			if got := load(t, changed); !slices.Equal(got, test.want) {
				t.Errorf("after a change: %q, want %q", got, test.want)
			}
		})
	}
}
