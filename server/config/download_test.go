package config

import (
	"strings"
	"testing"

	"github.com/spf13/viper"
)

func TestPrivateDownloadsAreOptIn(t *testing.T) {
	for data, want := range map[string]bool{
		"proto: http\n": false,
		"download:\n  allowPrivateNetworks: false\n": false,
		"download:\n  allowPrivateNetworks: true\n":  true,
	} {
		reader := viper.New()
		reader.SetConfigType("yaml")
		if err := reader.ReadConfig(strings.NewReader(data)); err != nil {
			t.Fatal(err)
		}
		var conf Config
		if err := reader.Unmarshal(&conf); err != nil {
			t.Fatal(err)
		}
		if conf.Download.AllowPrivateNetworks != want {
			t.Errorf("%q: AllowPrivateNetworks = %v, want %v", data, conf.Download.AllowPrivateNetworks, want)
		}
	}
}
