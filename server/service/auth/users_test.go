package auth

import (
	"errors"
	"testing"

	"NanoKVM-Server/authn"
)

func TestRevokeMCPKeysOnlyWhenLostAndRequested(t *testing.T) {
	var asked []string
	failing := false
	original := MCPKeyRevoker
	MCPKeyRevoker = func(username string) (int, error) {
		asked = append(asked, username)
		if failing {
			return 0, errors.New("disk full")
		}
		return 2, nil
	}
	defer func() { MCPKeyRevoker = original }()

	withMcp := []authn.Permission{authn.PermConsoleView, authn.PermMcp}
	without := []authn.Permission{authn.PermConsoleView}

	cases := []struct {
		name              string
		previous, current []authn.Permission
		requested         bool
		want              int
	}{
		{"kept grant", withMcp, withMcp, true, 0},
		{"never held", without, without, true, 0},
		{"lost, kept by request", withMcp, without, false, 0},
		{"lost, revocation requested", withMcp, without, true, 2},
		{"deleted, revocation requested", withMcp, nil, true, 2},
	}
	for _, tc := range cases {
		asked = nil
		count, err := revokeMCPKeysIfLost("alice", tc.previous, tc.current, tc.requested)
		if err != nil {
			t.Fatalf("%s: %v", tc.name, err)
		}
		if count != tc.want || (len(asked) == 1 && asked[0] == "alice") != (tc.want > 0) {
			t.Fatalf("%s: revoked %d, asked for %v", tc.name, count, asked)
		}
	}

	failing = true
	if count, err := revokeMCPKeysIfLost("alice", withMcp, without, true); count != 0 || !errors.Is(err, errMCPKeysNotRevoked) {
		t.Fatalf("failed revocation: count=%d err=%v", count, err)
	}
}
