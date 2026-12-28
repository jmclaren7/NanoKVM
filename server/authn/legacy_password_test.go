package authn

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"golang.org/x/crypto/bcrypt"
)

// encryptedPasswords were made with the code of the old web UI (crypto-js).
var encryptedPasswords = map[string]string{
	"admin":            "U2FsdGVkX1%2F8iUWfKLEODwzFrVh%2FN9XZkR3hwNGic%2FY%3D",
	"legacy-password":  "U2FsdGVkX1%2FRqTia3miQwFy6T1on2BxiRz205yudkZk%3D",
	"old-password":     "U2FsdGVkX1%2Fm5EXsytiEYEhILYVt2ib67TCyXc0C28I%3D",
	"right-password":   "U2FsdGVkX18SfyjuFjm4Jpf2NZKoZUp5MMvkLDocX%2Fk%3D",
	"valid-password":   "U2FsdGVkX1%2F7%2FHsL93QP7nC8vzQw3jYm1xKwyEKOo0Q%3D",
	"sixteen bytes ok": "U2FsdGVkX1%2BMxe7A9Sk%2FXuMAXyadjhnvl3z3ANsgSsaS9oolrvb7iEEeT0xoxsFO",
	"pässwörd 100%+/=": "U2FsdGVkX19dUZ%2BES9kWVYK0UQkysyfMXnub9qQn6BTFmvyYdazNAW03YF%2FQlm5k",
	"01234567890123456789012345678901234567890123456789012345678901234567890123456789": "U2FsdGVkX19YY0%2FHezw0RIABT5S0%2FuvqKilC759KoV9H4XGR%2F%2BP%2F0wKdlwT%2FN51DHmM8qyqbEKAvcQXXXb6tjdQYH0u%2Bk%2FAimMr3UH3S2Q%2Fyhr9MHxBqO3zx%2BhWVaua2AoSy8B9fyokTTiHvG%2BcWng%3D%3D",
}

func encryptedPassword(t *testing.T, password string) string {
	t.Helper()
	encrypted, found := encryptedPasswords[password]
	if !found {
		t.Fatalf("no encrypted form of %q", password)
	}
	return encrypted
}

func TestLegacyPasswordsAreDecrypted(t *testing.T) {
	for want, encrypted := range encryptedPasswords {
		if got, err := decryptLegacyPassword(encrypted); err != nil || got != want {
			t.Errorf("got %q, %v, want %q", got, err, want)
		}
	}
}

func TestDamagedLegacyPasswordsAreRefused(t *testing.T) {
	good := encryptedPasswords["legacy-password"]
	for name, stored := range map[string]string{
		"empty":                "",
		"not base64":           "legacy-password",
		"bad escape":           good[:len(good)-1],
		"cut off":              good[:len(good)/2],
		"other header":         "AAAA" + good[4:],
		"header only":          "U2FsdGVkX18=",
		"no text":              "U2FsdGVkX18AAAAAAAAAAA==",
		"half a block":         "U2FsdGVkX18AAAAAAAAAAAAAAAAAAAAA",
		"wrong padding":        "U2FsdGVkX18AAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAA=",
		"changed block":        good[:30] + "A" + good[31:],
		"encrypted empty text": "U2FsdGVkX198JTxDkDKzFHzXBE/PEmiELB+mnrOS2dE=",
	} {
		if password, err := decryptLegacyPassword(stored); err == nil {
			t.Errorf("%s: decrypted to %q", name, password)
		}
	}
}

func FuzzDecryptLegacyPassword(f *testing.F) {
	for _, encrypted := range encryptedPasswords {
		f.Add(encrypted)
	}
	f.Fuzz(func(_ *testing.T, stored string) { _, _ = decryptLegacyPassword(stored) })
}

func TestSingleAccountFileIsConverted(t *testing.T) {
	for _, test := range []struct {
		username, password string
		mustChange         bool
	}{
		{"owner", "legacy-password", false},
		{"admin", "admin", true},
		{"owner", "admin", true},
		// Longer than bcrypt accepts, but accepted by the releases it is from.
		{"owner", strings.Repeat("0123456789", 8), false},
	} {
		path := filepath.Join(t.TempDir(), "pwd")
		writeSingleUserFile(t, path, test.username, encryptedPassword(t, test.password))
		store := NewStore(path)
		if err := store.ConvertLegacyPasswords(); err != nil {
			t.Fatal(err)
		}

		// Nothing that opens the account is left in the file, also not in the
		// copy for older releases.
		data, err := os.ReadFile(path)
		if err != nil {
			t.Fatal(err)
		}
		if strings.Contains(string(data), "U2FsdGVkX1") {
			t.Fatalf("an encrypted password is still there:\n%s", data)
		}
		var mirror legacyAccount
		if err = json.Unmarshal(data, &mirror); err != nil || mirror.Username != test.username ||
			bcrypt.CompareHashAndPassword([]byte(mirror.Password), []byte(test.password)) != nil {
			t.Fatalf("mirror for older releases: %+v, %v", mirror, err)
		}

		user, ok, err := store.Authenticate(test.username, test.password)
		if err != nil || !ok {
			t.Fatalf("%s: login after the conversion: ok=%v err=%v", test.username, ok, err)
		}
		if user.MustChangePassword != test.mustChange || !user.SystemAccount || user.Role != RoleAdmin {
			t.Fatalf("unexpected account: %+v", user)
		}
		if _, ok, _ = store.Authenticate(test.username, encryptedPassword(t, test.password)); ok {
			t.Fatal("the encrypted form works as a password")
		}
	}
}

func TestMultiUserFileIsConverted(t *testing.T) {
	onHash(t, func() {})
	path := filepath.Join(t.TempDir(), "pwd")
	store := NewStore(path)
	for _, username := range []string{"alice", "bob", "carol"} {
		if err := store.Create(username, "valid-password", RoleUser, PermPower); err != nil {
			t.Fatal(err)
		}
	}
	storePassword(t, store, "alice", encryptedPassword(t, "legacy-password"))
	storePassword(t, store, "bob", "damaged")
	before, err := store.readForTest()
	if err != nil {
		t.Fatal(err)
	}

	if err = store.ConvertLegacyPasswords(); err != nil {
		t.Fatal(err)
	}
	after, err := store.readForTest()
	if err != nil {
		t.Fatal(err)
	}
	for index := range before.Users {
		old, now := before.Users[index], after.Users[index]
		if old.Username == "alice" {
			if now.PasswordHash == old.PasswordHash {
				t.Fatal("alice was not converted")
			}
			now.PasswordHash = old.PasswordHash
		}
		oldJSON, _ := json.Marshal(old)
		nowJSON, _ := json.Marshal(now)
		if string(oldJSON) != string(nowJSON) {
			t.Errorf("%s changed:\n%s\n%s", old.Username, oldJSON, nowJSON)
		}
	}
	if err = expectLogin(store, "alice", "legacy-password", true); err != nil {
		t.Error(err)
	}
	if err = expectLogin(store, "carol", "valid-password", true); err != nil {
		t.Error(err)
	}
}

func TestConversionLeavesOtherFilesAlone(t *testing.T) {
	directory := t.TempDir()
	store := NewStore(filepath.Join(directory, "pwd"))
	if err := store.ConvertLegacyPasswords(); err != nil {
		t.Fatal(err)
	}
	if entries, _ := os.ReadDir(directory); len(entries) != 0 {
		t.Fatalf("a file was created: %v", entries)
	}

	hash, _ := bcrypt.GenerateFromPassword([]byte("valid-password"), bcrypt.MinCost)
	hashed, _ := json.Marshal(legacyAccount{Username: "admin", Password: string(hash)})
	for name, content := range map[string]string{
		"from the reset button": string(hashed) + "\n",
		"unreadable password":   `{"username":"admin","password":"damaged"}`,
		"not JSON":              "admin",
		"empty":                 "",
	} {
		if err := os.WriteFile(store.path, []byte(content), 0o600); err != nil {
			t.Fatal(err)
		}
		_ = store.ConvertLegacyPasswords()
		if data, _ := os.ReadFile(store.path); string(data) != content {
			t.Errorf("%s: changed to %q", name, data)
		}
	}
}

// Holding the reset button replaces the file at any time. The conversion must
// not bring the old accounts back.
func TestConversionKeepsAResetThatHappensMeanwhile(t *testing.T) {
	path := filepath.Join(t.TempDir(), "pwd")
	writeSingleUserFile(t, path, "owner", encryptedPassword(t, "legacy-password"))
	store := NewStore(path)
	onHash(t, func() {
		if err := os.WriteFile(path, []byte(resetAccountFile), 0o600); err != nil {
			t.Error(err)
		}
	})
	if err := store.ConvertLegacyPasswords(); err != nil {
		t.Fatal(err)
	}
	if data, _ := os.ReadFile(path); string(data) != resetAccountFile {
		t.Fatalf("the reset was undone:\n%s", data)
	}
}

func (s *Store) readForTest() (*database, error) {
	s.mutex.RLock()
	defer s.mutex.RUnlock()
	return s.loadLocked(false)
}
