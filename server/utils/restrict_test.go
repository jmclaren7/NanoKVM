package utils

import (
	"os"
	"path/filepath"
	"testing"
)

func TestRestrictToOwner(t *testing.T) {
	path := filepath.Join(t.TempDir(), "secret")
	for before, want := range map[os.FileMode]os.FileMode{0o644: 0o600, 0o666: 0o600, 0o755: 0o700, 0o600: 0o600, 0o400: 0o400} {
		if err := os.WriteFile(path, []byte("secret"), 0o600); err != nil {
			t.Fatal(err)
		}
		if err := os.Chmod(path, before); err != nil {
			t.Fatal(err)
		}
		if err := RestrictToOwner(path); err != nil {
			t.Fatal(err)
		}
		info, err := os.Stat(path)
		if err != nil {
			t.Fatal(err)
		}
		if info.Mode().Perm() != want {
			t.Errorf("mode %o became %o, want %o", before, info.Mode().Perm(), want)
		}
		_ = os.Remove(path)
	}
}

func TestRestrictToOwnerSkipsWhatIsNotAFile(t *testing.T) {
	directory := t.TempDir()
	if err := os.Chmod(directory, 0o755); err != nil {
		t.Fatal(err)
	}
	for _, path := range []string{directory, filepath.Join(directory, "missing")} {
		if err := RestrictToOwner(path); err != nil {
			t.Fatalf("%s: %v", path, err)
		}
	}
	info, err := os.Stat(directory)
	if err != nil {
		t.Fatal(err)
	}
	if info.Mode().Perm() != 0o755 {
		t.Fatalf("directory mode became %o", info.Mode().Perm())
	}
}
