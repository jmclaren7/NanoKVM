package network

import "testing"

func TestSanitizeWolMacName(t *testing.T) {
	for name, want := range map[string]string{
		"  living   room ":       "living room",
		"größe 电脑":               "größe 电脑",
		"a\nAA:BB:CC:DD:EE:FF b": "a AA:BB:CC:DD:EE:FF b",
		"a\x1b[31mb\x00":         "a[31mb",
		"\x00 \x07":              "",
	} {
		if got := sanitizeWolMacName(name); got != want {
			t.Errorf("sanitizeWolMacName(%q) = %q, want %q", name, got, want)
		}
	}
}
