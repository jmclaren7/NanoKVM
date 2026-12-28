package config

import (
	"strings"
	"testing"

	"github.com/spf13/viper"
	"gopkg.in/yaml.v3"
)

func TestTokenLifetimeOfExistingFiles(t *testing.T) {
	tests := map[string]struct {
		stored, want uint64
	}{
		"missing":                         {0, defaultTokenLifetime},
		"default written by old releases": {2678400, defaultTokenLifetime},
		"shorter, set by the owner":       {3600, 3600},
		"longer, set by the owner":        {31536000, 31536000},
	}
	for name, test := range tests {
		jwt := JWT{RefreshTokenDuration: test.stored}
		setJWTDefaults(&jwt, false)
		if jwt.RefreshTokenDuration != test.want {
			t.Errorf("%s: lifetime = %d, want %d", name, jwt.RefreshTokenDuration, test.want)
		}
	}
}

func TestIdleTimeoutOfExistingFiles(t *testing.T) {
	tests := map[string]struct {
		file string
		want int64
	}{
		"missing":  {"jwt:\n    secretKey: a\n", defaultIdleTimeout},
		"empty":    {"jwt:\n    idleTimeout:\n", defaultIdleTimeout},
		"negative": {"jwt:\n    idleTimeout: -5\n", defaultIdleTimeout},
		"off":      {"jwt:\n    idleTimeout: 0\n", 0},
		"set":      {"jwt:\n    idleTimeout: 600\n", 600},
		// Still found in files written by older releases.
		"old logout key": {"jwt:\n    revokeTokensOnLogout: false\n    idleTimeout: 600\n", 600},
	}
	for name, test := range tests {
		reader := viper.New()
		reader.SetConfigType("yaml")
		if err := reader.ReadConfig(strings.NewReader(test.file)); err != nil {
			t.Fatal(err)
		}
		var conf Config
		if err := reader.Unmarshal(&conf); err != nil {
			t.Fatalf("%s: %v", name, err)
		}
		setJWTDefaults(&conf.JWT, reader.IsSet("jwt.idleTimeout"))
		if conf.JWT.IdleTimeout != test.want {
			t.Errorf("%s: idle timeout = %d, want %d", name, conf.JWT.IdleTimeout, test.want)
		}
	}
}

func TestSecretKeyIsOnlyGeneratedWhenMissing(t *testing.T) {
	first, second := JWT{}, JWT{}
	setJWTDefaults(&first, false)
	setJWTDefaults(&second, false)
	if len(first.SecretKey) < 64 || first.SecretKey == second.SecretKey {
		t.Fatalf("weak secrets: %q, %q", first.SecretKey, second.SecretKey)
	}

	owner := JWT{SecretKey: "owner secret"}
	setJWTDefaults(&owner, false)
	if owner.SecretKey != "owner secret" {
		t.Fatalf("secret replaced by %q", owner.SecretKey)
	}
}

func TestNewFileHasNoSecretAndNoLogoutKey(t *testing.T) {
	data, err := yaml.Marshal(defaultConfig)
	if err != nil {
		t.Fatal(err)
	}
	var values map[string]map[string]any
	_ = yaml.Unmarshal(data, &values)
	jwt := values["jwt"]
	if jwt["secretKey"] != "" || jwt["idleTimeout"] != defaultIdleTimeout {
		t.Fatalf("unexpected session settings: %v", jwt)
	}
	if _, found := jwt["revokeTokensOnLogout"]; found {
		t.Fatal("new files still contain revokeTokensOnLogout")
	}
}
