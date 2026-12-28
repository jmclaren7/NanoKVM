package authn

import (
	"context"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"golang.org/x/crypto/bcrypt"
)

// onHash runs the hook before every hash or comparison and makes new hashes
// cheap.
func onHash(t *testing.T, hook func()) {
	t.Helper()
	compareHash = func(hash, password []byte) error {
		hook()
		return bcrypt.CompareHashAndPassword(hash, password)
	}
	generateHash = func(password []byte, _ int) ([]byte, error) {
		hook()
		return bcrypt.GenerateFromPassword(password, bcrypt.MinCost)
	}
	t.Cleanup(func() {
		compareHash = bcrypt.CompareHashAndPassword
		generateHash = bcrypt.GenerateFromPassword
	})
}

func writeSingleUserFile(t *testing.T, path, username, password string) {
	t.Helper()
	data, err := json.Marshal(legacyAccount{Username: username, Password: password})
	if err != nil {
		t.Fatal(err)
	}
	if err = os.WriteFile(path, data, 0o600); err != nil {
		t.Fatal(err)
	}
}

func TestPasswordsAreHashedWithTheStoreUnlocked(t *testing.T) {
	bcryptHash, err := bcrypt.GenerateFromPassword([]byte("admin"), bcrypt.MinCost)
	if err != nil {
		t.Fatal(err)
	}
	files := map[string]func(t *testing.T, path string){
		"missing file": func(*testing.T, string) {},
		"single user, hashed": func(t *testing.T, path string) {
			writeSingleUserFile(t, path, "admin", string(bcryptHash))
		},
		"single user, encrypted": func(t *testing.T, path string) {
			writeSingleUserFile(t, path, "admin", encryptedPassword(t, "admin"))
		},
	}
	actions := map[string]func(s *Store) error{
		"list":           func(s *Store) error { _, err := s.List(); return err },
		"get":            func(s *Store) error { _, err := s.Get("admin"); return err },
		"revoke":         func(s *Store) error { _, err := s.Revoke("admin"); return err },
		"create":         func(s *Store) error { return s.Create("alice", "alice-password", RoleUser) },
		"set password":   func(s *Store) error { _, err := s.SetPassword("admin", "new-password"); return err },
		"login":          func(s *Store) error { return expectLogin(s, "admin", "admin", true) },
		"wrong password": func(s *Store) error { return expectLogin(s, "admin", "wrong", false) },
		"unknown user":   func(s *Store) error { return expectLogin(s, "nobody", "admin", false) },
	}
	for fileName, prepare := range files {
		for actionName, action := range actions {
			t.Run(fileName+"/"+actionName, func(t *testing.T) {
				path := filepath.Join(t.TempDir(), "pwd")
				prepare(t, path)
				store := NewStore(path)
				hashes := 0
				onHash(t, func() {
					hashes++
					if !store.mutex.TryLock() {
						t.Error("a password was hashed with the store locked")
						return
					}
					store.mutex.Unlock()
				})
				if err := store.ConvertLegacyPasswords(); err != nil {
					t.Fatal(err)
				}
				if err := action(store); err != nil {
					t.Fatal(err)
				}
				if hashes == 0 {
					t.Fatal("the case hashes nothing, so it proves nothing")
				}
			})
		}
	}
}

func expectLogin(store *Store, username, password string, want bool) error {
	_, ok, err := store.Authenticate(username, password)
	if err == nil && ok != want {
		err = errors.New("unexpected login result")
	}
	return err
}

func TestSessionChecksRunDuringAPasswordCheck(t *testing.T) {
	store := NewStore(filepath.Join(t.TempDir(), "pwd"))
	admin, ok, err := store.Authenticate("admin", "admin")
	if err != nil || !ok {
		t.Fatalf("default login: ok=%v err=%v", ok, err)
	}

	started := make(chan struct{})
	release := make(chan struct{})
	onHash(t, func() {
		started <- struct{}{}
		<-release
	})
	loggedIn := make(chan error, 1)
	go func() { loggedIn <- expectLogin(store, "admin", "admin", true) }()
	<-started

	checked := make(chan error, 1)
	go func() {
		// The write in between matters too: a waiting writer blocks new readers.
		_, err := store.ValidateToken("admin", admin.TokenVersion)
		if err == nil {
			_, _, err = store.Update("admin", "admin", UserPatch{Permissions: &[]Permission{PermPower}})
		}
		if err == nil {
			_, err = store.ValidateToken("admin", admin.TokenVersion)
		}
		checked <- err
	}()
	select {
	case err = <-checked:
		if err != nil {
			t.Fatal(err)
		}
	case <-time.After(5 * time.Second):
		t.Fatal("a session check waited for a password check")
	}

	close(release)
	if err = <-loggedIn; err != nil {
		t.Fatal(err)
	}
}

func TestConcurrentLoginsHashOneAtATime(t *testing.T) {
	path := filepath.Join(t.TempDir(), "pwd")
	writeSingleUserFile(t, path, "owner", encryptedPassword(t, "legacy-password"))
	store := NewStore(path)

	var running, overlaps atomic.Int32
	onHash(t, func() {
		if running.Add(1) > 1 {
			overlaps.Add(1)
		}
		time.Sleep(time.Millisecond)
		running.Add(-1)
	})

	if err := store.ConvertLegacyPasswords(); err != nil {
		t.Fatal(err)
	}

	var workers sync.WaitGroup
	results := make(chan error, 40)
	for range 10 {
		for _, login := range []struct {
			username, password string
			want               bool
		}{
			{"owner", "legacy-password", true},
			{"owner", "wrong-password", false},
			{"nobody", "legacy-password", false},
		} {
			workers.Add(1)
			go func() {
				defer workers.Done()
				results <- expectLogin(store, login.username, login.password, login.want)
			}()
		}
		workers.Add(1)
		go func() {
			defer workers.Done()
			_, err := store.Get("owner")
			results <- err
		}()
	}
	workers.Wait()
	close(results)
	for err := range results {
		if err != nil {
			t.Error(err)
		}
	}
	if overlaps.Load() != 0 {
		t.Errorf("%d password hashes overlapped", overlaps.Load())
	}
	owner, err := store.Get("owner")
	if err != nil {
		t.Fatal(err)
	}
	if bcrypt.CompareHashAndPassword([]byte(owner.PasswordHash), []byte("legacy-password")) != nil {
		t.Fatal("the encrypted password was not replaced by a hash")
	}
}

func TestLoginUsesTheAccountAsItIsAfterTheCheck(t *testing.T) {
	disabled := false
	tests := map[string]struct {
		during func(s *Store) error
		want   bool
	}{
		"password changed": {func(s *Store) error { _, err := s.SetPassword("alice", "new-password"); return err }, false},
		"disabled": {func(s *Store) error {
			_, _, err := s.Update("admin", "alice", UserPatch{Enabled: &disabled})
			return err
		}, false},
		"deleted":    {func(s *Store) error { return s.Delete("admin", "alice") }, false},
		"logged out": {func(s *Store) error { _, err := s.Revoke("alice"); return err }, true},
	}
	for name, test := range tests {
		for _, stored := range []string{"hashed", "converted"} {
			t.Run(name+"/"+stored, func(t *testing.T) {
				onHash(t, func() {})
				store := NewStore(filepath.Join(t.TempDir(), "pwd"))
				if err := store.Create("alice", "old-password", RoleUser); err != nil {
					t.Fatal(err)
				}
				if stored == "converted" {
					storePassword(t, store, "alice", encryptedPassword(t, "old-password"))
					if err := store.ConvertLegacyPasswords(); err != nil {
						t.Fatal(err)
					}
				}

				changed := false
				onHash(t, func() {
					if changed {
						return
					}
					changed = true
					// This stands for a change whose own hash was done before.
					<-passwordWork
					defer func() { passwordWork <- struct{}{} }()
					if err := test.during(store); err != nil {
						t.Error(err)
					}
				})
				user, ok, err := store.Authenticate("alice", "old-password")
				if err != nil {
					t.Fatal(err)
				}
				if ok != test.want {
					t.Fatalf("login = %v, want %v", ok, test.want)
				}
				if ok {
					if _, err = store.ValidateToken("alice", user.TokenVersion); err != nil {
						t.Fatalf("login returned an outdated token version: %v", err)
					}
				}
			})
		}
	}
}

func TestEveryFailedLoginHashesOnce(t *testing.T) {
	onHash(t, func() {})
	store := NewStore(filepath.Join(t.TempDir(), "pwd"))
	for _, username := range []string{"alice", "disabled", "encrypted"} {
		if err := store.Create(username, "right-password", RoleUser); err != nil {
			t.Fatal(err)
		}
	}
	disabled := false
	if _, _, err := store.Update("admin", "disabled", UserPatch{Enabled: &disabled}); err != nil {
		t.Fatal(err)
	}
	storePassword(t, store, "encrypted", encryptedPassword(t, "right-password"))

	for _, login := range []struct{ username, password string }{
		{"alice", "wrong-password"},
		{"disabled", "wrong-password"},
		{"disabled", "right-password"},
		{"encrypted", "wrong-password"},
		{"encrypted", "right-password"}, // converted at the next start
		{"nobody", "wrong-password"},
		{"", "wrong-password"},
	} {
		hashes := 0
		onHash(t, func() { hashes++ })
		if err := expectLogin(store, login.username, login.password, false); err != nil {
			t.Fatalf("%+v: %v", login, err)
		}
		if hashes != 1 {
			t.Errorf("%+v ran %d hashes, want 1", login, hashes)
		}
	}
	if cost, err := bcrypt.Cost([]byte(unmatchedHash)); err != nil || cost != bcrypt.DefaultCost {
		t.Errorf("cost of the placeholder hash = %d (%v), want %d like a real one", cost, err, bcrypt.DefaultCost)
	}
}

func TestPasswordCheckGivesUpWaiting(t *testing.T) {
	store := NewStore(filepath.Join(t.TempDir(), "pwd"))
	if err := expectLogin(store, "admin", "admin", true); err != nil {
		t.Fatal(err)
	}
	onHash(t, func() { t.Error("a password was hashed after the caller gave up") })
	passwordWork <- struct{}{}
	defer func() { <-passwordWork }()

	if _, ok, err := store.AuthenticateQueued(context.Background(), 20*time.Millisecond, "admin", "admin"); ok || !errors.Is(err, ErrBusy) {
		t.Fatalf("after the longest wait: ok=%v err=%v, want ErrBusy", ok, err)
	}
	ctx, cancel := context.WithCancel(context.Background())
	time.AfterFunc(20*time.Millisecond, cancel)
	if _, ok, err := store.AuthenticateQueued(ctx, 0, "admin", "admin"); ok || !errors.Is(err, ErrBusy) {
		t.Fatalf("after the caller left: ok=%v err=%v, want ErrBusy", ok, err)
	}
}

// The first login on a new device also hashes the default password, which must
// not use up the time that the login may spend waiting for others.
func TestOnlyWaitingForOthersCountsAsWaiting(t *testing.T) {
	const maxWait = 50 * time.Millisecond
	onHash(t, func() { time.Sleep(2 * maxWait) })
	store := NewStore(filepath.Join(t.TempDir(), "pwd"))
	if _, ok, err := store.AuthenticateQueued(context.Background(), maxWait, "admin", "admin"); !ok || err != nil {
		t.Fatalf("ok=%v err=%v", ok, err)
	}
}

func storePassword(t *testing.T, store *Store, username, passwordHash string) {
	t.Helper()
	store.mutex.Lock()
	defer store.mutex.Unlock()
	db, err := store.loadLocked(true)
	if err != nil {
		t.Fatal(err)
	}
	db.Users[userIndex(db.Users, username)].PasswordHash = passwordHash
	if err = store.saveLocked(db); err != nil {
		t.Fatal(err)
	}
}
