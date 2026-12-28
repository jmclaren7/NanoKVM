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
	limits := func(security Security) [2]int {
		return [2]int{security.LoginLockoutDuration, security.LoginMaxFailures}
	}
	for _, test := range []struct {
		file string
		want [2]int // lockout, failures
	}{
		{ports, [2]int{300, 5}},
		{oldDefault, [2]int{300, 5}},
		{ports + "security: {loginLockoutDuration: 0, loginMaxFailures: 0}\n", [2]int{300, 5}},
		{ports + "security: {loginLockoutDuration: 60, loginMaxFailures: 3}\n", [2]int{60, 3}},
		{ports + "security: {loginLockoutDuration: 3600}\n", [2]int{3600, 5}},
		{ports + "security: {loginLockoutDuration: -1}\n", [2]int{-1, 5}},
	} {
		var conf Config
		if err := yaml.Unmarshal([]byte(test.file), &conf); err != nil {
			t.Fatal(err)
		}
		setSecurityDefaults(&conf.Security)
		if got := limits(conf.Security); got != test.want {
			t.Errorf("limits = %v, want %v, for\n%s", got, test.want, test.file)
		}
	}
	if fresh := limits(defaultConfig.Security); fresh != [2]int{300, 5} {
		t.Errorf("a new device gets %v", fresh)
	}
}
