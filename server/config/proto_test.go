package config

import (
	"os"
	"path/filepath"
	"testing"

	"gopkg.in/yaml.v3"
)

// An update must never change the protocol by itself, and only a device that
// has no configuration yet starts with HTTPS.
func TestProtocolOfADeviceWithoutAUsableFile(t *testing.T) {
	const missing = "missing"
	for data, want := range map[string]string{
		missing:                            "https",
		"":                                 "http", // cut off by a power cut
		"proto: http\nport: [":             "http",
		"host: \"\"\nport: [":              "http",
		"# proto: https\nport: [":          "http",
		"proto: https\nport: [":            "https",
		"Proto : 'https' # mine\nport: [":  "https",
		"proto: \"https\"\r\nport:\r\n  a": "https",
		"other:\n  proto: https\nport: [":  "http",
	} {
		path := filepath.Join(t.TempDir(), "server.yaml")
		if data != missing {
			if err := os.WriteFile(path, []byte(data), 0o600); err != nil {
				t.Fatal(err)
			}
		}
		if got := fallbackProto(path); got != want {
			t.Errorf("%q: proto = %q, want %q", data, got, want)
		}
	}

	// Something is there, so the device is not new.
	if got := fallbackProto(t.TempDir()); got != "http" {
		t.Errorf("unreadable file: proto = %q, want http", got)
	}
}

// Everything that falls back to the defaults, other than a new device, relies
// on this.
func TestDefaultProtocolIsHTTP(t *testing.T) {
	if GetInstance().Proto == "https" {
		t.Skip("this machine has a configuration with HTTPS")
	}
	result, conf := apply(t, "", maxSessions(3))
	if conf.Proto != "http" {
		t.Fatalf("a file written again changes the protocol:\n%s", result)
	}
}

// A file without the key keeps plain HTTP, also after another setting is saved.
func TestMissingProtocolStaysMissing(t *testing.T) {
	result, _ := apply(t, "port:\n    http: 80\n    https: 443\n", maxSessions(3))
	var values map[string]any
	if err := yaml.Unmarshal([]byte(result), &values); err != nil {
		t.Fatal(err)
	}
	if _, found := values["proto"]; found {
		t.Fatalf("the protocol was added:\n%s", result)
	}
}
