package mcpservice

import (
	"crypto/rand"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/base64"
	"encoding/hex"
	"errors"
	"fmt"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"
)

const (
	apiKeyPrefix = "nag_mcp_"
	apiKeyBytes  = 32

	maxKeys           = 20
	maxKeyNameRunes   = 40
	maxKeyLifetimeDay = 3650

	// The one key of earlier versions, which had no name and was in the file in
	// clear text.
	sharedKeyID   = "shared"
	sharedKeyName = "Key from an earlier version"
)

var (
	errKeyExpired  = errors.New("this MCP API key has expired")
	errKeyNotFound = errors.New("there is no such MCP API key")
	errKeyNotYours = errors.New("only an administrator can revoke the key of another account")
)

// Key lets one MCP client in. The key itself is random and long, so its plain
// SHA-256 cannot be turned back, and is all that is kept.
type Key struct {
	ID        string `json:"id"`
	Name      string `json:"name"`
	Hash      string `json:"hash"`
	Owner     string `json:"owner,omitempty"` // the account that created it; empty for the shared key
	CreatedAt int64  `json:"createdAt,omitempty"`
	ExpiresAt int64  `json:"expiresAt,omitempty"` // 0: never
}

// expired also refuses a key that ends some day while the clock is far behind:
// the device has no battery for its clock and may start with an old time, which
// would make an expired key valid again.
func (k Key) expired(now time.Time) bool {
	const tolerance = 24 * 60 * 60
	return k.ExpiresAt != 0 && (now.Unix() >= k.ExpiresAt || now.Unix() < k.CreatedAt-tolerance)
}

func hashKey(token string) string {
	sum := sha256.Sum256([]byte(token))
	return hex.EncodeToString(sum[:])
}

func (cfg Config) find(token string) (Key, bool) {
	hash := hashKey(token)
	for _, key := range cfg.Keys {
		if subtle.ConstantTimeCompare([]byte(hash), []byte(key.Hash)) == 1 {
			return key, true
		}
	}
	return Key{}, false
}

func (cfg Config) has(id string) bool {
	for _, key := range cfg.Keys {
		if key.ID == id {
			return true
		}
	}
	return false
}

// addKey returns the new key in clear text, for the only time.
func addKey(name, owner string, lifetimeDays int, now time.Time) (string, Key, error) {
	name = strings.TrimSpace(name)
	if name == "" || !utf8.ValidString(name) || utf8.RuneCountInString(name) > maxKeyNameRunes ||
		strings.ContainsFunc(name, func(r rune) bool { return !unicode.IsPrint(r) }) {
		return "", Key{}, fmt.Errorf("the name must have 1 to %d printable characters", maxKeyNameRunes)
	}
	if lifetimeDays < 0 || lifetimeDays > maxKeyLifetimeDay {
		return "", Key{}, fmt.Errorf("a key can be valid for 1 to %d days, or without a limit", maxKeyLifetimeDay)
	}

	token, err := randomText(apiKeyBytes)
	if err != nil {
		return "", Key{}, err
	}
	id, err := randomText(6)
	if err != nil {
		return "", Key{}, err
	}
	token = apiKeyPrefix + token
	key := Key{ID: id, Name: name, Hash: hashKey(token), Owner: owner, CreatedAt: now.Unix()}
	if lifetimeDays > 0 {
		key.ExpiresAt = now.Add(time.Duration(lifetimeDays) * 24 * time.Hour).Unix()
	}

	_, err = updateConfig(func(cfg Config) (Config, error) {
		if len(cfg.Keys) >= maxKeys {
			return Config{}, fmt.Errorf("there are already %d keys; revoke one first", maxKeys)
		}
		for _, other := range cfg.Keys {
			if strings.EqualFold(other.Name, name) {
				return Config{}, errors.New("there is already a key with this name")
			}
		}
		cfg.Keys = append(cfg.Keys, key)
		return cfg, nil
	})
	if err != nil {
		return "", Key{}, err
	}
	return token, key, nil
}

// removeKeys revokes the keys that match and stops what their clients are doing.
// The function may refuse with an error, and then nothing changes.
func removeKeys(match func(Key) (bool, error)) ([]Key, error) {
	var removed []Key
	_, err := updateConfig(func(cfg Config) (Config, error) {
		var kept []Key
		for _, key := range cfg.Keys {
			remove, err := match(key)
			if err != nil {
				return Config{}, err
			}
			if remove {
				removed = append(removed, key)
			} else {
				kept = append(kept, key)
			}
		}
		if len(removed) == 0 {
			return Config{}, errKeyNotFound
		}
		cfg.Keys = kept
		return cfg, nil
	})
	if err != nil {
		return nil, err
	}
	for _, key := range removed {
		calls.cancel(key.ID)
	}
	return removed, nil
}

// RevokeKeysOf removes the keys that an account created, once it loses the mcp
// grant. The shared key of an earlier version goes too, because every account with
// the grant could read it. Reports how many there were.
func RevokeKeysOf(username string) (int, error) {
	removed, err := removeKeys(func(key Key) (bool, error) {
		return key.Owner == "" || key.Owner == username, nil
	})
	if errors.Is(err, errKeyNotFound) {
		return 0, nil
	}
	return len(removed), err
}

func randomText(bytes int) (string, error) {
	raw := make([]byte, bytes)
	if _, err := rand.Read(raw); err != nil {
		return "", fmt.Errorf("generate MCP API key: %w", err)
	}
	return base64.RawURLEncoding.EncodeToString(raw), nil
}
