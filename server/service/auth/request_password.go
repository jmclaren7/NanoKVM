package auth

import (
	"errors"
	"strings"

	"NanoKVM-Server/authn"
)

// Clients made for earlier releases encrypt a password with a key that was the
// same everywhere. The result always starts like this, which is "Salted__" in
// base64, and has room for at least the salt and one block.
const (
	encryptedPasswordPrefix = "U2FsdGVkX1"
	encryptedPasswordLength = 44
)

// codeOutdatedClient tells a script what is wrong. The web UI of an earlier
// release, open since before the update, shows it as an unexpected error.
const codeOutdatedClient = -7

var errOutdatedClient = errors.New("the password is encrypted, which is no longer supported: " +
	"reload the page, or send the password as it is")

// fromOutdatedClient has to be asked before a password is used. Otherwise a
// login counts as a failed one, and a new password becomes the encrypted text,
// which nobody knows.
func fromOutdatedClient(password string) bool {
	return len(password) >= encryptedPasswordLength && strings.HasPrefix(password, encryptedPasswordPrefix)
}

// checkNewPassword reports why a password from a request cannot be set.
func checkNewPassword(password string) error {
	if password == "" {
		return errInvalidPassword
	}
	if fromOutdatedClient(password) {
		return errOutdatedClient
	}
	return authn.ValidatePassword(password)
}
