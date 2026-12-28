package network

import (
	"errors"
	"os"
	"path/filepath"
)

const (
	maxSSIDBytes       = 32
	minPassphraseBytes = 8
	maxPassphraseBytes = 63
	rawPSKDigits       = 64
)

var (
	errInvalidSSID       = errors.New("invalid SSID")
	errInvalidPassphrase = errors.New("invalid Wi-Fi password")
)

// validateWiFiCredentials reports whether S30wifi can build a WPA network from
// the credentials. Lengths are in bytes, as in the 802.11 frames. Bytes above
// ASCII are allowed in both values: access points accept UTF-8 names, and many
// accept UTF-8 passphrases.
func validateWiFiCredentials(ssid string, password string) error {
	if len(ssid) == 0 || len(ssid) > maxSSIDBytes || hasControlByte(ssid) {
		return errInvalidSSID
	}

	if len(password) == rawPSKDigits && isHex(password) {
		return nil
	}

	if len(password) < minPassphraseBytes || len(password) > maxPassphraseBytes || hasControlByte(password) {
		return errInvalidPassphrase
	}

	return nil
}

func hasControlByte(value string) bool {
	for i := range len(value) {
		if value[i] < ' ' || value[i] == 0x7f {
			return true
		}
	}

	return false
}

func isHex(value string) bool {
	for i := range len(value) {
		switch b := value[i]; {
		case b >= '0' && b <= '9', b >= 'a' && b <= 'f', b >= 'A' && b <= 'F':
		default:
			return false
		}
	}

	return true
}

// writeCredentialFile replaces the file instead of rewriting it, so that one
// left world-readable by an older version does not keep its mode.
func writeCredentialFile(path string, value string) error {
	// os.CreateTemp creates the file with mode 0600.
	temporary, err := os.CreateTemp(filepath.Dir(path), "."+filepath.Base(path)+"-*")
	if err != nil {
		return err
	}
	defer func() { _ = os.Remove(temporary.Name()) }()

	_, err = temporary.WriteString(value)
	if err == nil {
		err = temporary.Sync()
	}
	if closeErr := temporary.Close(); err == nil {
		err = closeErr
	}
	if err != nil {
		return err
	}

	return os.Rename(temporary.Name(), path)
}
