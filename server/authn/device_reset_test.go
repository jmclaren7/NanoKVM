package authn

import (
	"os"
	"path/filepath"
	"testing"
)

// The reset button is handled by kvm_system, which writes the account file
// itself: see reset_to_password() in
// support/sg2002/kvm_system/main/lib/system_ctrl/password_reset.cpp. This is the
// content it writes, with a hash made by the C library's crypt().
const (
	resetPassword    = "cdfh-jkmp-rtwx-y234"
	resetAccountFile = `{"username":"admin","password":"$2a$10$abcdefghijklmnopqrstuuU2R8Z9ShA.97CdxGg/Ap1quK6kEhZCy"}` + "\n"
)

func TestResetButtonPasswordReplacesAllAccounts(t *testing.T) {
	path := filepath.Join(t.TempDir(), "pwd")
	store := NewStore(path)
	if err := store.Create("guest", "guest-password", RoleAdmin); err != nil {
		t.Fatal(err)
	}
	before, err := store.Get("admin")
	if err != nil {
		t.Fatal(err)
	}

	if err = os.WriteFile(path, []byte(resetAccountFile), 0o600); err != nil {
		t.Fatal(err)
	}

	// Both checks run on a request of a browser that is still open, before
	// anybody has logged in with the new password.
	if _, err = store.ValidateToken("admin", before.TokenVersion); err == nil {
		t.Fatal("a session from before the reset is still valid")
	}
	if _, err = store.Get("guest"); err == nil {
		t.Fatal("an account from before the reset still exists")
	}
	if _, ok, _ := store.Authenticate("admin", defaultPassword); ok {
		t.Fatal("the default password works after a reset to a random one")
	}

	user, ok, err := store.Authenticate("admin", resetPassword)
	if err != nil || !ok {
		t.Fatalf("log in with the password from the screen: ok=%v err=%v", ok, err)
	}
	if user.Role != RoleAdmin || !user.Enabled || !user.SystemAccount || user.MustChangePassword {
		t.Fatalf("unexpected account after a reset: %+v", user)
	}
	if err = ValidatePassword(resetPassword); err != nil {
		t.Fatalf("the reset password breaks the password rules: %s", err)
	}
	if _, err = store.ValidateToken("admin", user.TokenVersion); err != nil {
		t.Fatalf("the new session is not valid: %s", err)
	}
}

// Without a screen the reset button removes the account file.
func TestResetButtonDefaultLoginMustChangePassword(t *testing.T) {
	path := filepath.Join(t.TempDir(), "pwd")
	store := NewStore(path)
	if _, err := store.SetPassword("admin", "owner-password"); err != nil {
		t.Fatal(err)
	}
	if err := os.Remove(path); err != nil {
		t.Fatal(err)
	}

	user, ok, err := store.Authenticate(defaultUsername, defaultPassword)
	if err != nil || !ok {
		t.Fatalf("log in after a reset: ok=%v err=%v", ok, err)
	}
	if !user.MustChangePassword {
		t.Fatal("the default account does not have to change its password")
	}
}
