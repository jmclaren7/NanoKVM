package webrtc

import (
	"testing"

	"NanoKVM-Server/config"
)

func TestICEServersFollowConfiguration(t *testing.T) {
	conf := config.GetInstance()
	savedStun, savedTurn := conf.Stun, conf.Turn
	t.Cleanup(func() { conf.Stun, conf.Turn = savedStun, savedTurn })

	relay := config.Turn{TurnAddr: "turn.example.com:3478", TurnUser: "user", TurnCred: "cred"}
	tests := []struct {
		name string
		stun string
		turn config.Turn
		want []string
	}{
		{"off", "disable", config.Turn{}, nil},
		{"empty", "", config.Turn{}, nil},
		{"own STUN server", "stun.example.com:3478", config.Turn{}, []string{"stun:stun.example.com:3478"}},
		{"TURN without STUN", "disable", relay, []string{"turn:turn.example.com:3478"}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			conf.Stun, conf.Turn = tt.stun, tt.turn

			var got []string
			for _, server := range createICEServers() {
				got = append(got, server.URLs...)
			}
			if len(got) != len(tt.want) {
				t.Fatalf("ICE servers = %v, want %v", got, tt.want)
			}
			for i := range got {
				if got[i] != tt.want[i] {
					t.Fatalf("ICE servers = %v, want %v", got, tt.want)
				}
			}
		})
	}
}
