package jiggler

import (
	"os"
	"path/filepath"
	"sync"
	"testing"
	"time"
)

func newTestJiggler(t *testing.T) *Jiggler {
	t.Helper()
	previous := ConfigFile
	ConfigFile = filepath.Join(t.TempDir(), "mouse-jiggler")
	t.Cleanup(func() { ConfigFile = previous })

	return &Jiggler{mode: modeRelative}
}

// Run it with -race: every method is called from a different goroutine in the
// server.
func TestJigglerIsSafeForConcurrentUse(t *testing.T) {
	j := newTestJiggler(t)

	var group sync.WaitGroup
	for _, call := range []func(){
		func() { _ = j.Enable("absolute") },
		func() { _ = j.Disable() },
		func() { j.Run() },
		func() { j.tick() },
		func() { j.Update() },
		func() { j.IsEnabled() },
		func() { j.GetMode() },
	} {
		group.Go(func() {
			for range 100 {
				call()
			}
		})
	}
	group.Wait()

	// The saved setting and the state have to agree, whichever call was last.
	_, err := os.Stat(ConfigFile)
	if saved := err == nil; saved != j.IsEnabled() {
		t.Fatalf("saved = %t, enabled = %t", saved, j.IsEnabled())
	}
	_ = os.Remove(ConfigFile)
	j.setState(false, modeRelative)
}

func TestJigglerTick(t *testing.T) {
	j := &Jiggler{enabled: true, running: true, mode: modeAbsolute, lastUpdated: time.Now()}
	if mode, due, running := j.tick(); mode != modeAbsolute || due || !running {
		t.Fatalf("fresh: %q, %t, %t", mode, due, running)
	}

	j.lastUpdated = time.Now().Add(-2 * Interval)
	if _, due, running := j.tick(); !due || !running {
		t.Fatalf("idle: %t, %t", due, running)
	}

	j.setState(false, modeRelative)
	if _, _, running := j.tick(); running || j.running {
		t.Fatal("the loop goes on after it was disabled")
	}
}

func TestJigglerSavesOnlyKnownModes(t *testing.T) {
	for mode, want := range map[string]string{
		"relative": "relative",
		"absolute": "absolute",
		"":         "relative",
		"other":    "relative",
	} {
		j := newTestJiggler(t)
		if err := j.Enable(mode); err != nil {
			t.Fatal(err)
		}
		content, err := os.ReadFile(ConfigFile)
		if err != nil || string(content) != want || j.GetMode() != want {
			t.Errorf("Enable(%q): saved %q, mode %q, %v", mode, content, j.GetMode(), err)
		}
		j.setState(false, modeRelative)
	}
}
