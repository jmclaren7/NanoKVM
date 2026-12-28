package config

import (
	"testing"

	"gopkg.in/yaml.v3"
)

func TestLoginLimitIsOnUnlessTurnedOff(t *testing.T) {
	const (
		ports = "port: {http: 80, https: 443}\n"
		// What earlier releases store on every device.
		oldDefault = ports + "security:\n    loginLockoutDuration: 0\n    loginMaxFailures: 5\n"
	)
	for _, test := range []struct {
		file string
		want Security
	}{
		{ports, Security{300, 5}},
		{oldDefault, Security{300, 5}},
		{ports + "security: {loginLockoutDuration: 0, loginMaxFailures: 0}\n", Security{300, 5}},
		{ports + "security: {loginLockoutDuration: 60, loginMaxFailures: 3}\n", Security{60, 3}},
		{ports + "security: {loginLockoutDuration: 3600}\n", Security{3600, 5}},
		{ports + "security: {loginLockoutDuration: -1}\n", Security{-1, 5}},
	} {
		var conf Config
		if err := yaml.Unmarshal([]byte(test.file), &conf); err != nil {
			t.Fatal(err)
		}
		setSecurityDefaults(&conf.Security)
		if conf.Security != test.want {
			t.Errorf("security = %+v, want %+v, for\n%s", conf.Security, test.want, test.file)
		}
	}
	if fresh := defaultConfig.Security; fresh != (Security{300, 5}) {
		t.Errorf("a new device gets %+v", fresh)
	}
}
