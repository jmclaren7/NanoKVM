package middleware

// TerminalSessionCloser ends every shell an account started, including the
// detached ones no connection is left to revoke. The close code is meant for a
// page of that account that is still attached. The VM router wires it, so
// this package does not depend on the terminal service.
var TerminalSessionCloser func(username string, closeCode int)

func closeTerminalSessions(username string, closeCode int) {
	if TerminalSessionCloser != nil {
		TerminalSessionCloser(username, closeCode)
	}
}
