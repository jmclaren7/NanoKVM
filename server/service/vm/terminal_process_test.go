package vm

import (
	"fmt"
	"net/http/httptest"
	"path/filepath"
	"testing"
	"time"

	"github.com/gin-gonic/gin"

	"NanoKVM-Server/config"
)

func startTerminal(t *testing.T) *terminalSession {
	t.Helper()
	previousRegistry := terminalSessions
	terminalSessions = &terminalSessionRegistry{sessions: make(map[string]*terminalSession)}
	t.Cleanup(func() { terminalSessions = previousRegistry })

	c, _ := gin.CreateTestContext(httptest.NewRecorder())
	c.Request = httptest.NewRequest("GET", "/", nil)
	session, err := newTerminalSession(c)
	if err != nil {
		t.Skipf("no terminal available: %v", err)
	}
	t.Cleanup(func() { session.closeWithCode(0, "") })
	return session
}

func TestClosingATerminalEndsItsForegroundProgram(t *testing.T) {
	session := startTerminal(t)
	dir := t.TempDir()
	foreground, background := filepath.Join(dir, "foreground"), filepath.Join(dir, "background")

	// The program in the foreground ignores the hangup, like one that hangs.
	command := fmt.Sprintf("sh -c 'echo $$ > \"%s\"; exec sleep 60' &\n"+
		"sh -c 'trap \"\" HUP; echo $$ > \"%s\"; while :; do sleep 1; done'\n", background, foreground)
	if _, err := session.ptmx.Write([]byte(command)); err != nil {
		t.Fatal(err)
	}
	foregroundPid, backgroundPid := readPid(t, foreground), readPid(t, background)
	waitFor(t, "the program to be in the foreground", func() bool {
		return terminalForegroundGroup(session.ptmx) == foregroundPid
	})

	started := time.Now()
	session.closeWithCode(0, "")
	if elapsed := time.Since(started); elapsed > terminalHangupGrace {
		t.Errorf("closing took %s", elapsed)
	}
	waitFor(t, "the program in the foreground to end", func() bool { return !isRunning(foregroundPid) })
	if !isRunning(backgroundPid) {
		t.Error("the program in the background was killed")
	}
}

func TestTerminalSessionCeiling(t *testing.T) {
	for configured, want := range map[int]int{
		0:                              config.TerminalSessionsCeiling,
		1:                              1,
		8:                              8,
		config.TerminalSessionsCeiling: config.TerminalSessionsCeiling,
		1000:                           config.TerminalSessionsCeiling,
	} {
		if got := terminalSessionCeiling(configured); got != want {
			t.Errorf("terminalSessionCeiling(%d) = %d, want %d", configured, got, want)
		}
	}

	registry := &terminalSessionRegistry{sessions: make(map[string]*terminalSession)}
	for i := range config.TerminalSessionsCeiling {
		if !registry.addWithLimit(&terminalSession{ID: fmt.Sprint(i)}, 0) {
			t.Fatalf("session %d was rejected without a limit", i)
		}
	}
	if registry.addWithLimit(&terminalSession{ID: "one-too-many"}, 0) {
		t.Fatal("a limit of 0 let more sessions in than the device carries")
	}
}

func TestParsePidRefusesProcessGroups(t *testing.T) {
	for _, content := range []string{"", "0", "1", "-1", "-5", "12; 13", "12 13"} {
		if pid, err := parsePid(content); err == nil {
			t.Errorf("parsePid(%q) = %d, want an error", content, pid)
		}
	}
	if pid, err := parsePid(" 1234\n"); err != nil || pid != 1234 {
		t.Errorf("parsePid = %d, %v", pid, err)
	}
}
