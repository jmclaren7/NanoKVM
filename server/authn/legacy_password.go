package authn

import (
	"bytes"
	"crypto/aes"
	"crypto/cipher"
	"crypto/md5"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"net/url"
	"os"
	"unicode/utf8"

	log "github.com/sirupsen/logrus"
	"golang.org/x/crypto/bcrypt"
)

// Early releases stored a password in the form the browser sent it: encrypted
// with this key, which is the same on every device and therefore protects
// nothing. It is here only to convert those records.
const legacyPasswordKey = "nanokvm-sipeed-2024"

// The part of a password that bcrypt uses. It refuses to hash a longer one, but
// ignores the rest when it compares.
const maxHashedPassword = 72

// ConvertLegacyPasswords replaces reversibly encrypted passwords in the account
// file by hashes. It has to run before the server accepts logins, because a
// login only knows hashes. A file without such passwords is not written.
//
// A power cut leaves the old or the new file, and the next start continues. A
// record that cannot be decrypted is left alone; nobody can log in with it.
func (s *Store) ConvertLegacyPasswords() error {
	for {
		data, err := os.ReadFile(s.path)
		if errors.Is(err, os.ErrNotExist) {
			return nil
		}
		if err != nil {
			return err
		}
		db, err := convertLegacyPasswords(data)
		if err != nil || db == nil {
			return err
		}
		replaced, err := s.replaceFile(data, db)
		if err != nil || replaced {
			return err
		}
	}
}

// convertLegacyPasswords returns the accounts with hashed passwords, or nil if
// there is nothing to convert.
func convertLegacyPasswords(data []byte) (*database, error) {
	var db database
	if err := json.Unmarshal(data, &db); err != nil {
		return nil, fmt.Errorf("invalid account file: %w", err)
	}
	if db.Version == 0 {
		// The single-account format. The reset button writes it too, with a hash.
		tokenVersion, err := newTokenVersion()
		if err != nil {
			return nil, err
		}
		db = database{
			Version: currentFileVersion,
			Users: []User{{
				Username:      db.LegacyUsername,
				PasswordHash:  db.LegacyPassword,
				Role:          RoleAdmin,
				Enabled:       true,
				TokenVersion:  tokenVersion,
				SystemAccount: true,
			}},
		}
	}

	converted := false
	for index := range db.Users {
		user := &db.Users[index]
		if _, err := bcrypt.Cost([]byte(user.PasswordHash)); err == nil {
			continue
		}
		password, err := decryptLegacyPassword(user.PasswordHash)
		if err != nil {
			log.Errorf("the stored password of %q cannot be read: %s", user.Username, err)
			continue
		}
		hash, err := hashPassword(password[:min(len(password), maxHashedPassword)])
		if err != nil {
			return nil, err
		}
		user.PasswordHash = hash
		// The same as for an account that starts with the default password.
		if password == defaultPassword {
			user.MustChangePassword = true
		}
		converted = true
	}
	if !converted {
		return nil, nil
	}
	materializePermissions(&db)
	return &db, nil
}

// replaceFile stores the accounts unless the file changed since it was read.
// The reset button replaces it from another process.
func (s *Store) replaceFile(read []byte, db *database) (bool, error) {
	s.mutex.Lock()
	defer s.mutex.Unlock()

	current, err := os.ReadFile(s.path)
	if errors.Is(err, os.ErrNotExist) || (err == nil && !bytes.Equal(current, read)) {
		return false, nil
	}
	if err != nil {
		return false, err
	}
	return true, s.saveLocked(db)
}

// decryptLegacyPassword reads the format of "openssl enc -aes-256-cbc -md md5
// -a": "Salted__", eight bytes of salt, and the encrypted text.
func decryptLegacyPassword(stored string) (string, error) {
	encoded, err := url.PathUnescape(stored)
	if err != nil {
		return "", err
	}
	data, err := base64.StdEncoding.DecodeString(encoded)
	if err != nil {
		return "", err
	}
	data, found := bytes.CutPrefix(data, []byte("Salted__"))
	if !found || len(data) < 8+aes.BlockSize || (len(data)-8)%aes.BlockSize != 0 {
		return "", errors.New("unknown format")
	}
	salt, text := data[:8], data[8:]

	var derived, digest []byte
	for len(derived) < 32+aes.BlockSize {
		sum := md5.Sum(bytes.Join([][]byte{digest, []byte(legacyPasswordKey), salt}, nil))
		digest = sum[:]
		derived = append(derived, digest...)
	}
	block, err := aes.NewCipher(derived[:32])
	if err != nil {
		return "", err
	}
	cipher.NewCBCDecrypter(block, derived[32:32+aes.BlockSize]).CryptBlocks(text, text)

	padding := int(text[len(text)-1])
	if padding == 0 || padding > aes.BlockSize ||
		!bytes.Equal(text[len(text)-padding:], bytes.Repeat([]byte{byte(padding)}, padding)) {
		return "", errors.New("damaged")
	}
	text = text[:len(text)-padding]
	if len(text) == 0 || !utf8.Valid(text) {
		return "", errors.New("damaged")
	}
	return string(text), nil
}
