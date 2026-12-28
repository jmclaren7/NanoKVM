package authn

import (
	"errors"
	"sync"
)

// firstRead keeps the results of the password hashing that it takes to read an
// account file that is missing or still has the single-user format. Each result
// is computed once, with the store unlocked.
type firstRead struct {
	// hashing makes readers that need the same result wait for the first one.
	hashing sync.Mutex
	mutex   sync.Mutex

	defaultHash string

	checkedHash    string
	checkedDefault bool
}

// hashingNeeded is returned by readLocked when it cannot read the accounts
// before run has hashed a password.
type hashingNeeded struct {
	run func() error
}

func (h *hashingNeeded) Error() string {
	return "a password has to be hashed first"
}

// loadLocked reads the accounts. The caller holds the store lock: for writing
// if migrate is set, for reading otherwise. The lock is released and taken
// again when a password has to be hashed, so a caller must not rely on anything
// it read before this call.
func (s *Store) loadLocked(migrate bool) (*database, error) {
	for {
		db, err := s.readLocked(migrate)
		var needed *hashingNeeded
		if !errors.As(err, &needed) {
			return db, err
		}
		if err = s.runUnlocked(migrate, needed.run); err != nil {
			return nil, err
		}
	}
}

// WasReset reports whether the account file is missing or has the single-user
// format. The reset button leaves it like that while the server runs. The next
// login that is let through writes the current format.
func (s *Store) WasReset() bool {
	s.mutex.RLock()
	defer s.mutex.RUnlock()
	db, err := s.loadLocked(false)
	return err == nil && db.unsaved
}

func (s *Store) runUnlocked(writing bool, run func() error) error {
	if writing {
		s.mutex.Unlock()
		defer s.mutex.Lock()
	} else {
		s.mutex.RUnlock()
		defer s.mutex.RLock()
	}
	return run()
}

func (f *firstRead) defaultPasswordHash() (string, bool) {
	f.mutex.Lock()
	defer f.mutex.Unlock()
	return f.defaultHash, f.defaultHash != ""
}

func (f *firstRead) hashDefaultPassword() error {
	f.hashing.Lock()
	defer f.hashing.Unlock()
	if _, ok := f.defaultPasswordHash(); ok {
		return nil
	}
	hash, err := hashPassword(defaultPassword)
	if err != nil {
		return err
	}
	f.mutex.Lock()
	defer f.mutex.Unlock()
	f.defaultHash = hash
	return nil
}

func (f *firstRead) isDefaultPassword(hash string) (isDefault, known bool) {
	f.mutex.Lock()
	defer f.mutex.Unlock()
	return f.checkedDefault, f.checkedHash == hash
}

func (f *firstRead) compareDefaultPassword(hash string) error {
	f.hashing.Lock()
	defer f.hashing.Unlock()
	if _, ok := f.isDefaultPassword(hash); ok {
		return nil
	}
	isDefault, err := passwordMatches(hash, defaultPassword)
	if err != nil {
		return err
	}
	f.mutex.Lock()
	defer f.mutex.Unlock()
	f.checkedHash, f.checkedDefault = hash, isDefault
	return nil
}
