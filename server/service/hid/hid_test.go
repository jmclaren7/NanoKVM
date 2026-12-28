package hid

import (
	"os"
	"testing"
	"time"
)

func TestReportLengthValidation(t *testing.T) {
	h := &Hid{}
	if err := h.WriteKeyboardReport(make([]byte, 7)); err == nil {
		t.Fatal("expected keyboard length error")
	}
	if err := h.WriteRelativeMouseReport(make([]byte, 5)); err == nil {
		t.Fatal("expected relative mouse length error")
	}
	if err := h.WriteAbsoluteMouseReport(make([]byte, 7)); err == nil {
		t.Fatal("expected absolute mouse length error")
	}
}

func TestPasteDurationLeavesModeSwitchMargin(t *testing.T) {
	if maxPasteDuration >= 30*time.Second {
		t.Fatalf("maxPasteDuration = %s, want below 30s mode switch wait budget", maxPasteDuration)
	}
	if got := time.Duration(maxPasteContentRunes) * defaultPasteDelay; got > maxPasteDuration {
		t.Fatalf("max paste content duration = %s, want <= %s", got, maxPasteDuration)
	}
}

func TestOpenKeepsHandlesInUse(t *testing.T) {
	files := make([]*os.File, 3)
	for i := range files {
		file, err := os.CreateTemp(t.TempDir(), "hidg")
		if err != nil {
			t.Fatal(err)
		}
		defer file.Close()
		files[i] = file
	}

	h := &Hid{g0: files[0], g1: files[1], g2: files[2]}
	h.Open()
	if h.g0 != files[0] || h.g1 != files[1] || h.g2 != files[2] {
		t.Fatal("opening for another client replaced handles that are in use")
	}
	for _, file := range files {
		if _, err := file.Write([]byte{0}); err != nil {
			t.Fatalf("handle in use was closed: %v", err)
		}
	}
}
