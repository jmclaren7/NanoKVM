package utils

import (
	"errors"
	"testing"
)

// The hashes were made with "openssl passwd".
func TestUnixPasswordMatches(t *testing.T) {
	const long = "correct-horse-battery-staple-correct-horse-battery-staple-0123456789"

	tests := []struct {
		name, field, password string
	}{
		{"md5", "$1$8sFt66rZ$yRr6hNLeeE0JBMlZvESBF/", "root"},
		{"md5, long password", "$1$ab$JvJAtZ.DQHwARgaHta/Jl1", "correct-horse-battery-staple"},
		{"sha256", "$5$oX2bqb1zN9fJvQeR$BjI2eHObqQrr2PD50Cabyzuyzab9kUedZmwIQ5eAUF/", "root"},
		{"sha256, long password", "$5$short$QgKW1DUKCSy/CQ70h07xSYulqQWqpaB4VPvNX/PcQ6B", long},
		{"sha256, own rounds", "$5$rounds=1234$abcdefgh$FrstiQbdRC3J8hBSPOaCKucW96at4VmN/vGT//FIgf/", "root"},
		{"sha512", "$6$oX2bqb1zN9fJvQeR$guvhLjix5yn8JJhFFUE3PbNumy9596UgYhQlBQBAjKvW7/At2LuTv7l3ia1qNhIrbHX6NTZWMR66Udff28UCo0", "root"},
		{"sha512, long password", "$6$s$hCdZ.V2uUBuAq2HcQG0t.dxtPCVPXwSUxq4CzhWPlKvQ9ekgKAJJErOfQPvTcS273H/jaGpNfiBq9MqIv2InN0", long},
		{"sha512, fewest rounds", "$6$rounds=1000$abcdefgh$U50SrF038EG9N3yOzCh5IWjk1rhNJqpHgn7Htp/jRbtKZiK8DemMsNAfOhDfYaSg6OBWaeDclRBVNW6qgPPOu1", "root"},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			if matches, err := UnixPasswordMatches(test.field, test.password); err != nil || !matches {
				t.Fatalf("own password: matches = %v, err = %v", matches, err)
			}
			if matches, err := UnixPasswordMatches(test.field, test.password+"x"); err != nil || matches {
				t.Fatalf("other password: matches = %v, err = %v", matches, err)
			}
		})
	}
}

func TestUnixPasswordMatchesSpecialFields(t *testing.T) {
	if matches, err := UnixPasswordMatches("", "root"); err != nil || !matches {
		t.Fatalf("empty field: matches = %v, err = %v", matches, err)
	}
	for _, field := range []string{"*", "!", "!!", "!$1$8sFt66rZ$yRr6hNLeeE0JBMlZvESBF/"} {
		if matches, err := UnixPasswordMatches(field, "root"); err != nil || matches {
			t.Fatalf("locked field %q: matches = %v, err = %v", field, matches, err)
		}
	}
	for _, field := range []string{
		"x",
		"kqIzvVY0CwhlY", // DES
		"$y$j9T$salt$hash",
		"$5$onlysalt",
		"$5$rounds=many$salt$hash",
		"$5$rounds=999999999$salt$hash",
		"$1$rounds=1000$salt$hash",
	} {
		if _, err := UnixPasswordMatches(field, "root"); !errors.Is(err, ErrUnknownCryptScheme) {
			t.Fatalf("field %q: err = %v, want ErrUnknownCryptScheme", field, err)
		}
	}
}
