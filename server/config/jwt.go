package config

import (
	"crypto/rand"
	"encoding/base64"
)

const (
	defaultTokenLifetime = 7 * 24 * 60 * 60 // seconds
	defaultIdleTimeout   = 24 * 60 * 60     // seconds

	// The default of earlier releases, which wrote it into every
	// configuration file. Finding it there does not mean the owner chose it.
	legacyTokenLifetime = 2678400
)

func setJWTDefaults(jwt *JWT, idleTimeoutSet bool) {
	if jwt.SecretKey == "" {
		jwt.SecretKey = generateRandomSecretKey()
	}

	if jwt.RefreshTokenDuration == 0 || jwt.RefreshTokenDuration == legacyTokenLifetime {
		jwt.RefreshTokenDuration = defaultTokenLifetime
	}

	// 0 turns the idle timeout off, so a missing value must be told apart.
	if !idleTimeoutSet || jwt.IdleTimeout < 0 {
		jwt.IdleTimeout = defaultIdleTimeout
	}
}

// Generate random string for secret key.
func generateRandomSecretKey() string {
	b := make([]byte, 64)
	_, _ = rand.Read(b) // never returns an error

	return base64.URLEncoding.EncodeToString(b)
}
