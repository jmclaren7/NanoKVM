package config

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"gopkg.in/yaml.v3"
)

const ownerFile = `# my KVM
proto: http
port:
    http: 8080 # behind a proxy
    https: 443
jwt:
    secretKey: "owner secret"
    revokeTokensOnLogout: false
turn:
    turnAddr: turn.example:3478
    turnCred: relay-password
# kept for a tool of mine
extra:
    list: [1, 2]
`

func apply(t *testing.T, data string, settings ...setting) (string, Config) {
	t.Helper()
	result, err := applySettings([]byte(data), settings)
	if err != nil {
		t.Fatal(err)
	}
	var conf Config
	if err = yaml.Unmarshal(result, &conf); err != nil {
		t.Fatalf("result does not parse: %v\n%s", err, result)
	}
	return string(result), conf
}

func maxSessions(value int) setting {
	return setting{[]string{"terminal", "maxSessions"}, value}
}

func TestSettingLeavesTheRestOfTheFileAlone(t *testing.T) {
	result, conf := apply(t, ownerFile, maxSessions(3))
	if result != ownerFile+"terminal:\n    maxSessions: 3\n" {
		t.Fatalf("unexpected change:\n%s", result)
	}
	if conf.Terminal.MaxSessions != 3 {
		t.Fatalf("MaxSessions = %d, want 3", conf.Terminal.MaxSessions)
	}

	result, _ = apply(t, result, maxSessions(0), setting{[]string{"proto"}, "https"})
	want := strings.Replace(ownerFile, "proto: http", "proto: https", 1) + "terminal:\n    maxSessions: 0\n"
	if result != want {
		t.Fatalf("unexpected change:\n%s", result)
	}
}

// A value that is missing from an older file keeps following the default. In
// particular, a missing session limit must not turn into 0, which is unlimited.
func TestSettingDoesNotAddValuesMissingFromOldFiles(t *testing.T) {
	result, _ := apply(t, "proto: http\nport:\n    http: 80\n    https: 443\n", setting{[]string{"proto"}, "https"})
	if result != "proto: https\nport:\n    http: 80\n    https: 443\n" {
		t.Fatalf("unexpected change:\n%s", result)
	}
}

func TestSettingFindsKeysTheWayViperDoes(t *testing.T) {
	for _, data := range []string{
		"port: {http: 80, https: 443}\nTerminal:\n    maxsessions: 5 # five\n",
		"port: {http: 80, https: 443}\nterminal:\n",
		"port: {http: 80, https: 443}\nterminal: {}\n",
	} {
		result, _ := apply(t, data, maxSessions(7))
		if strings.Count(strings.ToLower(result), "terminal") != 1 || strings.Count(result, "7") != 1 {
			t.Fatalf("unexpected result for\n%s\n\n%s", data, result)
		}
		if strings.Contains(data, "# five") && !strings.Contains(result, "7 # five") {
			t.Fatalf("comment lost:\n%s", result)
		}
	}
}

func TestSettingRefusesAFileTheServerCannotRead(t *testing.T) {
	path := filepath.Join(t.TempDir(), "server.yaml")
	for _, data := range []string{"proto: [", "proto: http\nproto: https\n", "- a\n", "terminal: 5\n"} {
		if err := os.WriteFile(path, []byte(data), 0o600); err != nil {
			t.Fatal(err)
		}
		if err := updateFile(path, []setting{maxSessions(3)}); err == nil {
			t.Fatalf("no error for %q", data)
		}
		if kept, _ := os.ReadFile(path); string(kept) != data {
			t.Fatalf("file changed from %q to %q", data, kept)
		}
	}
}

func TestUpdateCreatesAPrivateFileWithoutTheSessionSecret(t *testing.T) {
	path := filepath.Join(t.TempDir(), "server.yaml")
	for _, existing := range []string{"missing", "", "# nothing here\n", ownerFile} {
		_ = os.Remove(path)
		if existing != "missing" {
			if err := os.WriteFile(path, []byte(existing), 0o644); err != nil {
				t.Fatal(err)
			}
		}
		if err := updateFile(path, []setting{maxSessions(3)}); err != nil {
			t.Fatal(err)
		}

		info, err := os.Stat(path)
		if err != nil {
			t.Fatal(err)
		}
		if info.Mode().Perm() != 0o600 {
			t.Fatalf("mode = %o, want 600", info.Mode().Perm())
		}
		data, err := os.ReadFile(path)
		if err != nil {
			t.Fatal(err)
		}
		var conf Config
		if err = yaml.Unmarshal(data, &conf); err != nil {
			t.Fatal(err)
		}
		if conf.Port.Http == 0 || conf.Port.Https == 0 || conf.Terminal.MaxSessions != 3 {
			t.Fatalf("incomplete file:\n%s", data)
		}
		if existing != ownerFile && conf.JWT.SecretKey != "" {
			t.Fatalf("secret stored:\n%s", data)
		}
	}
	entries, err := os.ReadDir(filepath.Dir(path))
	if err != nil || len(entries) != 1 {
		t.Fatalf("leftover files: %v, %v", entries, err)
	}
}

func TestUpdateFollowsALink(t *testing.T) {
	directory := t.TempDir()
	target := filepath.Join(directory, "real.yaml")
	link := filepath.Join(directory, "server.yaml")
	if err := os.WriteFile(target, []byte(ownerFile), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(target, link); err != nil {
		t.Fatal(err)
	}
	if err := updateFile(link, []setting{maxSessions(3)}); err != nil {
		t.Fatal(err)
	}
	if info, err := os.Lstat(link); err != nil || info.Mode()&os.ModeSymlink == 0 {
		t.Fatalf("link was replaced: %v, %v", info, err)
	}
	if data, _ := os.ReadFile(target); !strings.Contains(string(data), "maxSessions: 3") {
		t.Fatalf("target not updated:\n%s", data)
	}
}
