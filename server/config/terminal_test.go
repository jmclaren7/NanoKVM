package config

import (
	"testing"

	"github.com/spf13/viper"
)

func TestSavedSessionLimitIsBounded(t *testing.T) {
	previousLimit, previousConfig := GetMaxTerminalSessions(), instance
	t.Cleanup(func() {
		viper.Set("terminal.maxSessions", nil)
		instance = previousConfig
		storeMaxTerminalSessions(previousLimit)
	})

	for saved, want := range map[int]int{
		-1:                          DefaultMaxTerminalSessions,
		0:                           0,
		8:                           8,
		TerminalSessionsCeiling:     TerminalSessionsCeiling,
		TerminalSessionsCeiling + 1: TerminalSessionsCeiling,
	} {
		viper.Set("terminal.maxSessions", saved)
		instance.Terminal.MaxSessions = saved
		checkDefaultValue()
		if got := GetMaxTerminalSessions(); got != want {
			t.Errorf("saved %d: limit = %d, want %d", saved, got, want)
		}
	}
}

func TestSetTerminalSessionsConfigRefusesOutOfRange(t *testing.T) {
	previous := GetMaxTerminalSessions()
	for _, value := range []int{-1, TerminalSessionsCeiling + 1} {
		if err := SetTerminalSessionsConfig(value); err == nil {
			t.Errorf("limit %d was accepted", value)
		}
	}
	if got := GetMaxTerminalSessions(); got != previous {
		t.Fatalf("limit changed to %d", got)
	}
}
