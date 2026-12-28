package authn

import (
	"context"
	"errors"
	"time"

	"NanoKVM-Server/utils"

	"golang.org/x/crypto/bcrypt"
)

// ErrBusy means a password was not checked because the checks queued ahead of
// it took too long.
var ErrBusy = errors.New("too many password checks in progress")

// unmatchedHash is compared when there is no account to compare with, so that
// the answer takes as long as it does for a real one. Its result is never used.
const unmatchedHash = "$2a$10$vBc53JGzwfnbnLi8twSrg.n3yhwlqlvLE09yZZJkRXXeA5gZDInvy"

// passwordWork is held while a password is hashed. Hashing is slow on purpose
// and the device has a single core, so only one runs at a time and the rest
// wait in order. The store lock is never held while waiting for it.
var passwordWork = make(chan struct{}, 1)

// Variables so that tests can observe and hold a running hash.
var (
	compareHash  = bcrypt.CompareHashAndPassword
	generateHash = bcrypt.GenerateFromPassword
)

// startPasswordWork waits for its turn. It returns ErrBusy when ctx ends first,
// or after maxWait unless that is zero.
func startPasswordWork(ctx context.Context, maxWait time.Duration) (func(), error) {
	if ctx.Err() != nil {
		return nil, ErrBusy
	}
	if maxWait > 0 {
		var cancel context.CancelFunc
		ctx, cancel = context.WithTimeout(ctx, maxWait)
		defer cancel()
	}
	select {
	case passwordWork <- struct{}{}:
		return func() { <-passwordWork }, nil
	case <-ctx.Done():
		return nil, ErrBusy
	}
}

func hashPassword(password string) (string, error) {
	finish, err := startPasswordWork(context.Background(), 0)
	if err != nil {
		return "", err
	}
	defer finish()
	hash, err := generateHash([]byte(password), bcrypt.DefaultCost)
	return string(hash), err
}

func passwordMatches(hash, password string) (bool, error) {
	finish, err := startPasswordWork(context.Background(), 0)
	if err != nil {
		return false, err
	}
	defer finish()
	if compareHash([]byte(hash), []byte(password)) == nil {
		return true, nil
	}
	legacyPassword, err := utils.DecodeDecrypt(hash)
	return err == nil && legacyPassword == password, nil
}

// Authenticate reports whether the password belongs to the enabled account and
// returns that account.
func (s *Store) Authenticate(username, password string) (*User, bool, error) {
	return s.AuthenticateQueued(context.Background(), 0, username, password)
}

// AuthenticateQueued is Authenticate for a caller that gives up its place among
// the waiting password checks when ctx ends or, unless maxWait is zero, when
// its turn has not come after maxWait. It then returns ErrBusy. A check that has
// started always finishes.
//
// The password is checked against a copy of the account, with the store
// unlocked. The result counts only if the account did not change meanwhile;
// otherwise the check starts over with the new record.
func (s *Store) AuthenticateQueued(ctx context.Context, maxWait time.Duration, username, password string) (*User, bool, error) {
	for {
		user, err := s.storedUser(username)
		if err != nil {
			return nil, false, err
		}
		matched, upgradedHash, err := checkPassword(ctx, maxWait, user, password)
		if err != nil || !matched {
			return nil, false, err
		}
		current, unchanged, err := s.confirmLogin(user, upgradedHash)
		if err != nil {
			return nil, false, err
		}
		if unchanged {
			return current, true, nil
		}
	}
}

// storedUser returns the account, or nil if there is none. Unlike Get it writes
// a missing or single-user account file in the current format first, because a
// login needs a token version that is still there for the next request.
func (s *Store) storedUser(username string) (*User, error) {
	s.mutex.RLock()
	db, err := s.loadLocked(false)
	s.mutex.RUnlock()
	if err == nil && db.unsaved {
		s.mutex.Lock()
		db, err = s.loadLocked(true)
		s.mutex.Unlock()
	}
	if err != nil {
		return nil, err
	}
	user, err := findUser(db.Users, username)
	if errors.Is(err, ErrUserNotFound) {
		return nil, nil
	}
	return user, err
}

// checkPassword hashes once whatever the outcome, so that the time it takes
// does not tell whether the account exists, is enabled or has an old password
// record. For an old record that matches it returns the hash to replace it.
func checkPassword(ctx context.Context, maxWait time.Duration, user *User, password string) (matched bool, upgradedHash string, err error) {
	finish, err := startPasswordWork(ctx, maxWait)
	if err != nil {
		return false, "", err
	}
	defer finish()

	if user == nil {
		_ = compareHash([]byte(unmatchedHash), []byte(password))
		return false, "", nil
	}
	if _, costErr := bcrypt.Cost([]byte(user.PasswordHash)); costErr == nil {
		matched = compareHash([]byte(user.PasswordHash), []byte(password)) == nil
		return matched && user.Enabled, "", nil
	}

	// Older releases stored a reversibly encrypted password. Upgrade it after
	// the first successful login so the compatibility path is not permanent.
	legacyPassword, decodeErr := utils.DecodeDecrypt(user.PasswordHash)
	if decodeErr != nil || legacyPassword == "" || legacyPassword != password || !user.Enabled {
		_ = compareHash([]byte(unmatchedHash), []byte(password))
		return false, "", nil
	}
	hash, err := generateHash([]byte(password), bcrypt.DefaultCost)
	if err != nil {
		return false, "", err
	}
	return true, string(hash), nil
}

// confirmLogin re-reads an account whose password was found to match and
// reports whether it is still the one that was checked. The returned account
// carries the current token version. A non-empty upgradedHash replaces the
// password record that was checked.
func (s *Store) confirmLogin(checked *User, upgradedHash string) (*User, bool, error) {
	if upgradedHash == "" {
		current, err := s.storedUser(checked.Username)
		if err != nil {
			return nil, false, err
		}
		return current, sameLogin(checked, current), nil
	}

	s.mutex.Lock()
	defer s.mutex.Unlock()
	db, err := s.loadLocked(true)
	if err != nil {
		return nil, false, err
	}
	index := userIndex(db.Users, checked.Username)
	if index < 0 || !sameLogin(checked, &db.Users[index]) {
		return nil, false, nil
	}
	db.Users[index].PasswordHash = upgradedHash
	if err = s.saveLocked(db); err != nil {
		return nil, false, err
	}
	return cloneUser(&db.Users[index]), true, nil
}

func sameLogin(checked, current *User) bool {
	return current != nil && current.Enabled && current.PasswordHash == checked.PasswordHash
}
