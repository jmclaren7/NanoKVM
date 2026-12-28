package network

import (
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/gin-gonic/gin"
)

func TestValidateWiFiCredentials(t *testing.T) {
	const ssid = "NanoKVM"
	const password = "correct horse"

	tests := []struct {
		name     string
		ssid     string
		password string
		want     error
	}{
		{"plain", ssid, password, nil},
		{"SSID with spaces and quotes", ` Bob's "guest" #2 `, password, nil},
		{"UTF-8 SSID", "Kávézó 5G", password, nil},
		{"longest SSID", strings.Repeat("s", 32), password, nil},
		{"empty SSID", "", password, errInvalidSSID},
		{"SSID too long", strings.Repeat("s", 33), password, errInvalidSSID},
		{"SSID too long in bytes only", strings.Repeat("é", 17), password, errInvalidSSID},
		{"SSID with line break", "a\"\n}\nnetwork={", password, errInvalidSSID},
		{"SSID with carriage return", "NanoKVM\r", password, errInvalidSSID},
		{"SSID with NUL", "Nano\x00KVM", password, errInvalidSSID},
		{"SSID with DEL", "Nano\x7fKVM", password, errInvalidSSID},
		{"shortest passphrase", ssid, "12345678", nil},
		{"longest passphrase", ssid, strings.Repeat("p", 63), nil},
		{"UTF-8 passphrase", ssid, "Passwörter", nil},
		{"raw key", ssid, strings.Repeat("0aF9", 16), nil},
		{"empty passphrase", ssid, "", errInvalidPassphrase},
		{"passphrase too short", ssid, "1234567", errInvalidPassphrase},
		{"64 characters that are not hex", ssid, strings.Repeat("p", 64), errInvalidPassphrase},
		{"65 hex digits", ssid, strings.Repeat("a", 65), errInvalidPassphrase},
		{"passphrase with line break", ssid, "12345678\n}", errInvalidPassphrase},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := validateWiFiCredentials(tt.ssid, tt.password); got != tt.want {
				t.Fatalf("validateWiFiCredentials() = %v, want %v", got, tt.want)
			}
		})
	}
}

func TestConnectWifiRejectsInvalidCredentials(t *testing.T) {
	gin.SetMode(gin.TestMode)

	recorder := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(recorder)
	c.Request = httptest.NewRequest(http.MethodPost, "/api/network/wifi/connect",
		strings.NewReader(`{"ssid":"a\"\n}\nnetwork={","password":"12345678"}`))
	c.Request.Header.Set("Content-Type", "application/json")

	NewService().ConnectWifi(c)

	if body := recorder.Body.String(); !strings.Contains(body, `"code":-1`) {
		t.Fatalf("response = %s, want code -1", body)
	}
}

func TestWriteCredentialFileTightensMode(t *testing.T) {
	path := filepath.Join(t.TempDir(), "wifi.pass")
	if err := os.WriteFile(path, []byte("a longer old password"), 0o644); err != nil {
		t.Fatal(err)
	}

	if err := writeCredentialFile(path, "new password"); err != nil {
		t.Fatal(err)
	}

	assertCredentialFile(t, path, "new password")
	entries, err := os.ReadDir(filepath.Dir(path))
	if err != nil {
		t.Fatal(err)
	}
	if len(entries) != 1 {
		t.Fatalf("temporary file left behind: %v", entries)
	}
}

func assertCredentialFile(t *testing.T, path string, want string) {
	t.Helper()

	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if string(data) != want {
		t.Fatalf("%s = %q, want %q", path, data, want)
	}
	assertPrivate(t, path)
}

func assertPrivate(t *testing.T, path string) {
	t.Helper()

	info, err := os.Stat(path)
	if err != nil {
		t.Fatal(err)
	}
	if info.Mode().Perm() != 0o600 {
		t.Fatalf("mode of %s = %o, want 600", path, info.Mode().Perm())
	}
}
