package auth

import (
	"os"
	"path/filepath"
	"testing"
)

// A power cut while passwd runs leaves its copy of /etc/shadow behind, and
// passwd refuses to work as long as that exists.
func TestRootPasswordChangeSurvivesAnUnfinishedOne(t *testing.T) {
	root := t.TempDir()
	unfinished, result := filepath.Join(root, "shadow+"), filepath.Join(root, "result")
	script := "#!/bin/sh\nread -r first; read -r second\n" +
		"[ ! -e '" + unfinished + "' ] && [ \"$first\" = \"$second\" ] && echo \"$1 $first\" > '" + result + "'\n"
	if err := os.WriteFile(filepath.Join(root, "passwd"), []byte(script), 0o755); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", root+":"+os.Getenv("PATH"))
	defer func(previous string) { unfinishedShadow = previous }(unfinishedShadow)
	unfinishedShadow = unfinished

	for _, left := range []bool{false, true} {
		_ = os.Remove(result)
		if left {
			if err := os.WriteFile(unfinished, nil, 0o600); err != nil {
				t.Fatal(err)
			}
		}
		if err := changeRootPassword("new-password"); err != nil {
			t.Fatalf("unfinished copy = %v: %v", left, err)
		}
		if got, _ := os.ReadFile(result); string(got) != "root new-password\n" {
			t.Fatalf("unfinished copy = %v: passwd got %q", left, got)
		}
	}

	// Without such a copy a failure is a failure.
	if err := os.WriteFile(filepath.Join(root, "passwd"), []byte("#!/bin/sh\nread -r a; read -r b\nexit 1\n"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := changeRootPassword("new-password"); err == nil {
		t.Fatal("a failing passwd counts as a changed password")
	}
}
