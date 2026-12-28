package vm

import (
	"bufio"
	"errors"
	"fmt"
	"os"
	"strings"

	log "github.com/sirupsen/logrus"

	"NanoKVM-Server/utils"
)

// The web UI has its own text for this error of EnableSSH.
const errCodeKnownRootPassword = -2

// Passwords anyone can look up: the one of the base system and the one of the
// web account.
var knownRootPasswords = []string{"root", "admin"}

// rootHasKnownPassword reports whether anyone could log in as root over SSH. It
// looks at the password itself: root gets the password of the device owner
// account only when that one is changed, and versions before 2.1.4 did not do
// that, so a changed web password proves nothing about root.
//
// It also answers yes when it cannot tell, because the caller then only asks for
// a password change. A hash it cannot check was not set by the base system.
func rootHasKnownPassword(shadowPath string) bool {
	field, err := rootPasswordField(shadowPath)
	if err != nil {
		log.Errorf("check root password: %s", err)
		return true
	}

	for _, password := range knownRootPasswords {
		matches, err := utils.UnixPasswordMatches(field, password)
		if errors.Is(err, utils.ErrUnknownCryptScheme) {
			return false
		}
		if matches {
			return true
		}
	}
	return false
}

func rootPasswordField(shadowPath string) (string, error) {
	file, err := os.Open(shadowPath)
	if err != nil {
		return "", err
	}
	defer func() { _ = file.Close() }()

	scanner := bufio.NewScanner(file)
	for scanner.Scan() {
		fields := strings.Split(scanner.Text(), ":")
		if len(fields) > 1 && fields[0] == "root" {
			return fields[1], nil
		}
	}
	if err = scanner.Err(); err != nil {
		return "", err
	}
	return "", fmt.Errorf("no root entry in %s", shadowPath)
}
