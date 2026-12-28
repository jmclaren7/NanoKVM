package network

import (
	"encoding/hex"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
)

const (
	wifiScriptSource = "../../../kvmapp/system/init.d/S30wifi"
	derivedKey       = "d7fe28fba0ebcb75ab32bf4ef2d38165ed3a5ed88af450763b5c0d83bf344dc7"

	// Prints what wpa_passphrase from wpa_supplicant 2.10 prints. BusyBox has
	// hexdump, but a build machine may not.
	scriptPrelude = `
wpa_passphrase() {
    if [ "${#2}" -lt 8 ] || [ "${#2}" -gt 63 ]; then
        echo "Passphrase must be 8..63 characters"
        return 1
    fi
    printf 'network={\n\tssid="%s"\n\t#psk="%s"\n\tpsk=` + derivedKey + `\n}\n' "$1" "$2"
}
hexdump() {
    [ "$*" = '-v -e 1/1 "%02x"' ] || return 1
    od -An -v -tx1 | tr -d ' \n'
}
`
)

// runScriptFunction calls one function of S30wifi. The script itself changes
// the network, so a test must never run it: only the named functions are taken
// from it, and they must not use anything outside their arguments.
func runScriptFunction(t *testing.T, stdin string, function string, args ...string) string {
	t.Helper()

	source, err := os.ReadFile(wifiScriptSource)
	if err != nil {
		t.Fatal(err)
	}
	definition := regexp.MustCompile(`(?ms)^` + function + `\(\) \{\n.*?^\}\n`).FindString(string(source))
	if definition == "" {
		t.Fatalf("%s is not in %s", function, wifiScriptSource)
	}

	script := scriptPrelude + definition + function + ` "$@"`
	cmd := exec.Command("sh", append([]string{"-c", script, function}, args...)...)
	cmd.Stdin = strings.NewReader(stdin)
	output, err := cmd.Output()
	if err != nil {
		t.Fatalf("%s: %v", function, err)
	}

	return string(output)
}

func TestSupplicantConfigEncodesCredentials(t *testing.T) {
	rawKey := strings.Repeat("0aF9", 16)
	hostileSSID := "a\"\n\tpsk=0\n}\nnetwork={"

	tests := []struct {
		name     string
		ssid     string
		password string
		wantKey  string // empty: no network in the configuration
	}{
		{"plain", "NanoKVM", "12345678", derivedKey},
		{"spaces, quotes and shell syntax", ` Bob's "guest" $(id) #2 `, `pass "word" \n`, derivedKey},
		{"UTF-8", "Kávézó 5G", "Passwörter", derivedKey},
		{"looks like an option", "-n", "-e 345678", derivedKey},
		{"raw key", "NanoKVM", rawKey, rawKey},
		{"longest SSID", strings.Repeat("s", 32), "12345678", derivedKey},
		{"line breaks in the SSID", hostileSSID, "12345678", derivedKey},
		{"SSID too long", strings.Repeat("s", 33), "12345678", ""},
		{"no SSID", "", "12345678", ""},
		{"no password", "NanoKVM", "", ""},
		{"64 characters that are not hex", "NanoKVM", strings.Repeat("p", 64), ""},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			want := "ctrl_interface=/var/run/wpa_supplicant\n"
			if tt.wantKey != "" {
				want += "network={\n\tssid=" + hex.EncodeToString([]byte(tt.ssid)) + "\n\tpsk=" + tt.wantKey + "\n}\n"
			}

			if got := runScriptFunction(t, "", "gen_wpa_supplicant_conf", tt.ssid, tt.password); got != want {
				t.Fatalf("configuration = %q, want %q", got, want)
			}
		})
	}
}

func TestScriptTightensModeOfExistingConfig(t *testing.T) {
	path := filepath.Join(t.TempDir(), "wpa_supplicant.conf")
	if err := os.WriteFile(path, []byte("a longer old configuration"), 0o644); err != nil {
		t.Fatal(err)
	}

	runScriptFunction(t, "new configuration\n", "write_private", path)

	assertCredentialFile(t, path, "new configuration\n")
}

func TestSetupAccessPointUsesOnlyWPA2WithCCMP(t *testing.T) {
	config := runScriptFunction(t, "", "gen_hostapd_conf", "NanoKVM", "ABCDEFGH2345")

	for _, line := range []string{
		"ssid=NanoKVM", "wpa_passphrase=ABCDEFGH2345",
		"auth_algs=1", "wpa=2", "wpa_key_mgmt=WPA-PSK", "rsn_pairwise=CCMP",
	} {
		if !strings.Contains("\n"+config, "\n"+line+"\n") {
			t.Errorf("%s is missing from hostapd.conf:\n%s", line, config)
		}
	}
}
