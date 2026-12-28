package utils

import (
	"math"
	"os"
	"path/filepath"
	"runtime/debug"
	"testing"
)

const megabyte = 1024 * 1024

func useMemoryLimitFile(t *testing.T) {
	t.Helper()
	previousFile, previousLimit := GoMemLimitFile, debug.SetMemoryLimit(-1)
	GoMemLimitFile = filepath.Join(t.TempDir(), "GOMEMLIMIT")
	t.Cleanup(func() {
		GoMemLimitFile = previousFile
		debug.SetMemoryLimit(previousLimit)
	})
}

func TestInitGoMemLimitAppliesTheSavedLimit(t *testing.T) {
	useMemoryLimitFile(t)

	for content, want := range map[string]int64{
		"75":                      75 * megabyte,
		"75\n":                    75 * megabyte,
		"10":                      MinGoMemLimit * megabyte,
		"0":                       MinGoMemLimit * megabyte,
		"-5":                      MinGoMemLimit * megabyte,
		"9223372036854775807":     MaxGoMemLimit * megabyte,
		"99999999999999999999999": math.MaxInt64,
		"":                        math.MaxInt64,
		"junk":                    math.MaxInt64,
	} {
		debug.SetMemoryLimit(math.MaxInt64)
		if err := os.WriteFile(GoMemLimitFile, []byte(content), 0o644); err != nil {
			t.Fatal(err)
		}
		InitGoMemLimit()
		if got := debug.SetMemoryLimit(-1); got != want {
			t.Errorf("saved %q: limit = %d, want %d", content, got, want)
		}
	}
}

func TestInitGoMemLimitWithoutASavedLimit(t *testing.T) {
	useMemoryLimitFile(t)

	debug.SetMemoryLimit(math.MaxInt64)
	InitGoMemLimit()
	if got := debug.SetMemoryLimit(-1); got != math.MaxInt64 {
		t.Fatalf("limit = %d", got)
	}
}

func TestSetGoMemLimit(t *testing.T) {
	useMemoryLimitFile(t)

	for _, limit := range []int64{math.MinInt64, -1, 0, MinGoMemLimit - 1, MaxGoMemLimit + 1, math.MaxInt64} {
		if err := SetGoMemLimit(limit); err == nil {
			t.Errorf("limit %d was accepted", limit)
		}
	}
	if IsGoMemLimitExist() {
		t.Fatal("a refused limit was saved")
	}

	// 75 is what the web UI and the Tailscale service set.
	for _, limit := range []int64{MinGoMemLimit, 75, MaxGoMemLimit} {
		if err := SetGoMemLimit(limit); err != nil {
			t.Fatal(err)
		}
		if saved, err := GetGoMemLimit(); err != nil || saved != limit {
			t.Errorf("saved %d, %v, want %d", saved, err, limit)
		}
		if got := debug.SetMemoryLimit(-1); got != limit*megabyte {
			t.Errorf("applied %d, want %d", got, limit*megabyte)
		}
	}
}
