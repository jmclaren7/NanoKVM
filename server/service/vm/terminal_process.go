package vm

import (
	"os"
	"syscall"
	"time"

	"golang.org/x/sys/unix"

	"NanoKVM-Server/config"
)

// terminalHangupGrace is how long the program in the foreground of a closed
// session has to clean up before it is killed.
const terminalHangupGrace = 2 * time.Second

// terminalSessionCeiling returns the number of sessions a configured limit
// allows. Zero means that the owner set no limit, which still ends at the number
// the device can carry.
func terminalSessionCeiling(maxSessions int) int {
	if maxSessions <= 0 || maxSessions > config.TerminalSessionsCeiling {
		return config.TerminalSessionsCeiling
	}
	return maxSessions
}

// terminalForegroundGroup returns the process group in the foreground of a
// terminal, or 0 when there is none.
func terminalForegroundGroup(ptmx *os.File) int {
	if ptmx == nil {
		return 0
	}
	conn, err := ptmx.SyscallConn()
	if err != nil {
		return 0
	}

	group := 0
	_ = conn.Control(func(fd uintptr) {
		if value, err := unix.IoctlGetInt(int(fd), unix.TIOCGPGRP); err == nil {
			group = value
		}
	})
	return group
}

// killTerminalGroups ends the process group of a session's shell and the program
// that runs in the foreground of its terminal, which an interactive shell puts
// in a group of its own. Programs started in the background with "&" keep
// running, as they do when a shell exits.
//
// The shell must not have been waited for yet, so its id is still its own.
func killTerminalGroups(shell int, foreground int) {
	if shell > 1 {
		_ = syscall.Kill(-shell, syscall.SIGKILL)
	}

	if foreground <= 1 || foreground == shell {
		return
	}

	// A serial console program restores the port and an editor saves its
	// recovery file when the terminal hangs up, so only a program that stays
	// after that is killed.
	_ = syscall.Kill(-foreground, syscall.SIGHUP)
	_ = syscall.Kill(-foreground, syscall.SIGCONT)
	go func() {
		const interval = 50 * time.Millisecond
		for waited := time.Duration(0); waited < terminalHangupGrace; waited += interval {
			time.Sleep(interval)
			if err := syscall.Kill(-foreground, 0); err != nil {
				return
			}
		}
		_ = syscall.Kill(-foreground, syscall.SIGKILL)
	}()
}
