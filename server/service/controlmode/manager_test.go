package controlmode

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestManagerDefaultsToOff(t *testing.T) {
	if got := GetManager().defaultMode; got != ModeOff {
		t.Fatalf("device default mode = %q, want %q", got, ModeOff)
	}
	manager := NewManager(filepath.Join(t.TempDir(), "mode"), ModeOff)
	if got := manager.Current(); got != ModeOff {
		t.Fatalf("mode = %q, want %q", got, ModeOff)
	}
}

func TestSwitchPreemptsBeforeWaitingForActiveWrite(t *testing.T) {
	manager := NewManager(filepath.Join(t.TempDir(), "mode"), ModeMCP)
	release, err := manager.AcquireWrite(ModeMCP)
	if err != nil {
		t.Fatal(err)
	}

	preempted := make(chan struct{})
	done := make(chan error, 1)
	go func() {
		done <- manager.Switch(ModeOff, func() error {
			close(preempted)
			return nil
		})
	}()

	select {
	case <-preempted:
	case <-time.After(time.Second):
		t.Fatal("preempt callback was not called before waiting")
	}
	if _, err := manager.AcquireWrite(ModeMCP); err == nil {
		t.Fatal("new write acquired control during transition")
	}

	release()
	select {
	case err := <-done:
		if err != nil {
			t.Fatal(err)
		}
	case <-time.After(time.Second):
		t.Fatal("switch did not resume after active write was released")
	}
	if got := manager.Current(); got != ModeOff {
		t.Fatalf("mode = %q, want off", got)
	}
}

func TestSwitchRunsCleanupAfterActiveWritesDrain(t *testing.T) {
	manager := NewManager(filepath.Join(t.TempDir(), "mode"), ModeOff)
	release, err := manager.AcquireWrite(ModeOff)
	if err != nil {
		t.Fatal(err)
	}

	cleanupCalled := make(chan struct{})
	done := make(chan error, 1)
	go func() {
		done <- manager.SwitchWithCleanup(ModeMCP, nil, func() error {
			close(cleanupCalled)
			return nil
		})
	}()

	select {
	case <-cleanupCalled:
		t.Fatal("cleanup ran before active write drained")
	case <-time.After(20 * time.Millisecond):
	}

	release()
	select {
	case err := <-done:
		if err != nil {
			t.Fatal(err)
		}
	case <-time.After(time.Second):
		t.Fatal("switch did not finish")
	}
	select {
	case <-cleanupCalled:
	default:
		t.Fatal("cleanup was not called")
	}
}

func TestSwitchCleanupFailureFailsClosed(t *testing.T) {
	path := filepath.Join(t.TempDir(), "mode")
	manager := NewManager(path, ModeOff)
	wantErr := errors.New("hid release failed")

	if err := manager.SwitchWithCleanup(ModeMCP, nil, func() error { return wantErr }); !errors.Is(err, wantErr) {
		t.Fatalf("error = %v, want %v", err, wantErr)
	}
	if got := manager.Current(); got != ModeOff {
		t.Fatalf("mode = %q, want off after cleanup failure", got)
	}
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if string(data) != "off\n" {
		t.Fatalf("mode file = %q, want off", data)
	}
}

func TestSwitchIfKeepsDifferentMode(t *testing.T) {
	manager := NewManager(filepath.Join(t.TempDir(), "mode"), ModeOff)
	switched, err := manager.SwitchIf(ModeMCP, ModeOff, nil)
	if err != nil {
		t.Fatal(err)
	}
	if switched || manager.Current() != ModeOff {
		t.Fatalf("switched=%v mode=%q, want unchanged off", switched, manager.Current())
	}
}

func TestSwitchTimeoutDoesNotLeaveManagerTransitioning(t *testing.T) {
	manager := NewManager(filepath.Join(t.TempDir(), "mode"), ModeOff)
	manager.activityWaitTimeout = 20 * time.Millisecond
	cleanupCalled := false

	_, release, err := manager.AcquireStable()
	if err != nil {
		t.Fatal(err)
	}

	err = manager.SwitchWithCleanup(ModeMCP, nil, func() error {
		cleanupCalled = true
		return nil
	})
	if !errors.Is(err, ErrActivityWaitTimeout) {
		t.Fatalf("switch error = %v, want %v", err, ErrActivityWaitTimeout)
	}
	if cleanupCalled {
		t.Fatal("cleanup ran even though exclusive activity lease was not acquired")
	}
	status, err := manager.Status()
	if err != nil {
		t.Fatal(err)
	}
	if status.Mode != ModeOff || status.Transitioning {
		t.Fatalf("status after timeout = %+v, want stable off", status)
	}

	release()
	if err := manager.Switch(ModeMCP, nil); err != nil {
		t.Fatalf("switch after lease release failed: %v", err)
	}
}

func TestTurningOffDoesNotWaitForHeldInput(t *testing.T) {
	manager := NewManager(filepath.Join(t.TempDir(), "mode"), ModeMCP)
	manager.activityWaitTimeout = 5 * time.Second
	_, release, err := manager.AcquireStable() // a key is held in a console
	if err != nil {
		t.Fatal(err)
	}
	defer release()

	cleanupCalled := false
	started := time.Now()
	switched, err := manager.SwitchIfWithCleanup(ModeMCP, ModeOff, nil, func() error {
		cleanupCalled = true
		return nil
	})
	if err != nil || !switched || !cleanupCalled {
		t.Fatalf("switched = %v, cleanup = %v, %v", switched, cleanupCalled, err)
	}
	if waited := time.Since(started); waited > time.Second {
		t.Fatalf("turning off took %s", waited)
	}
	if got := manager.Current(); got != ModeOff {
		t.Fatalf("mode = %q, want off", got)
	}
}

func TestTurningOffTakesEffectEvenIfTheAIDoesNotFinish(t *testing.T) {
	path := filepath.Join(t.TempDir(), "mode")
	manager := NewManager(path, ModeMCP)
	manager.activityWaitTimeout = 20 * time.Millisecond
	release, err := manager.AcquireWrite(ModeMCP)
	if err != nil {
		t.Fatal(err)
	}
	defer release()

	if _, err := manager.SwitchIf(ModeMCP, ModeOff, nil); !errors.Is(err, ErrActivityWaitTimeout) {
		t.Fatalf("switch error = %v, want %v", err, ErrActivityWaitTimeout)
	}
	status, err := manager.Status()
	if err != nil || status.Mode != ModeOff || status.Transitioning {
		t.Fatalf("status = %+v, %v, want off", status, err)
	}
	if data, err := os.ReadFile(path); err != nil || string(data) != "off\n" {
		t.Fatalf("mode file = %q, %v", data, err)
	}
	if _, err := manager.AcquireWrite(ModeMCP); !errors.Is(err, ErrModeConflict) {
		t.Fatalf("new operation: %v, want %v", err, ErrModeConflict)
	}
}

func TestInvalidModeFailsClosed(t *testing.T) {
	path := filepath.Join(t.TempDir(), "mode")
	if err := os.WriteFile(path, []byte("invalid\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	manager := NewManager(path, ModeOff)
	status, err := manager.Status()
	if err != nil {
		t.Fatal(err)
	}
	if status.Mode != ModeOff {
		t.Fatalf("mode = %q, want off", status.Mode)
	}
	if !strings.Contains(status.LastError, "invalid") {
		t.Fatalf("last_error = %q, want invalid mode detail", status.LastError)
	}
}

func TestStatusReloadsExternallyModifiedModeFile(t *testing.T) {
	path := filepath.Join(t.TempDir(), "mode")
	if err := os.WriteFile(path, []byte("off\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	manager := NewManager(path, ModeOff)
	if got := manager.Current(); got != ModeOff {
		t.Fatalf("initial mode = %q, want off", got)
	}

	if err := os.WriteFile(path, []byte("mcp\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	modTime := time.Now().Add(time.Second)
	if err := os.Chtimes(path, modTime, modTime); err != nil {
		t.Fatal(err)
	}
	if got := manager.Current(); got != ModeMCP {
		t.Fatalf("mode after external write = %q, want MCP", got)
	}
}

func TestLegacyPicoclawModeIsMigratedToOff(t *testing.T) {
	path := filepath.Join(t.TempDir(), "mode")
	if err := os.WriteFile(path, []byte("picoclaw\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	manager := NewManager(path, ModeOff)
	status, err := manager.Status()
	if err != nil {
		t.Fatal(err)
	}
	if status.Mode != ModeOff || status.LastError != "" {
		t.Fatalf("status = %+v, want off without an error", status)
	}
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if string(data) != "off\n" {
		t.Fatalf("mode file = %q, want it rewritten to off", data)
	}
	if err := manager.SwitchToMCP(nil); err != nil {
		t.Fatalf("switch to MCP after migration: %v", err)
	}
}

func TestLegacyPicoclawModeIsOffWhenItCannotBeRewritten(t *testing.T) {
	if os.Geteuid() == 0 {
		t.Skip("root can write to a read-only directory")
	}
	dir := t.TempDir()
	path := filepath.Join(dir, "mode")
	if err := os.WriteFile(path, []byte("picoclaw\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	manager := NewManager(path, ModeOff)
	if err := os.Chmod(dir, 0o500); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = os.Chmod(dir, 0o700) })
	status, err := manager.Status()
	if err != nil || status.Mode != ModeOff || status.LastError != "" {
		t.Fatalf("status = %+v err = %v, want off without an error", status, err)
	}
}
