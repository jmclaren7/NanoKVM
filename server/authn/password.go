package authn

import (
	"context"
	"errors"
	"time"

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
	return compareHash([]byte(hash), []byte(password)) == nil, nil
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
		matched, err := checkPassword(ctx, maxWait, user, password)
		if err != nil || !matched {
			return nil, false, err
		}
		// Re-read, because the token version may have changed.
		current, err := s.storedUser(username)
		if err != nil {
			return nil, false, err
		}
		if sameLogin(user, current) {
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
// does not tell whether the account exists, is enabled or has a password record
// that ConvertLegacyPasswords could not read.
func checkPassword(ctx context.Context, maxWait time.Duration, user *User, password string) (bool, error) {
	finish, err := startPasswordWork(ctx, maxWait)
	if err != nil {
		return false, err
	}
	defer finish()

	hash, usable := unmatchedHash, false
	if user != nil {
		if _, costErr := bcrypt.Cost([]byte(user.PasswordHash)); costErr == nil {
			hash, usable = user.PasswordHash, user.Enabled
		}
	}
	matched := compareHash([]byte(hash), []byte(password)) == nil
	return matched && usable, nil
}

func sameLogin(checked, current *User) bool {
	return current != nil && current.Enabled && current.PasswordHash == checked.PasswordHash
}
