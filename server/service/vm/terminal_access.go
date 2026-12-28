package vm

import (
	"github.com/gin-gonic/gin"
	log "github.com/sirupsen/logrus"

	"NanoKVM-Server/authn"
	"NanoKVM-Server/middleware"
)

// canUseTerminalSession reports whether the account may see, attach to, rename
// or close the session: its owner and administrators may.
//
// This separates accounts at the API. Every session is a root shell, so it does
// not contain an account that sets out to reach another one's processes.
func canUseTerminalSession(principal middleware.Principal, session *terminalSession) bool {
	if principal.Role == authn.RoleAdmin {
		return true
	}
	return principal.Username != "" && principal.Username == session.Username
}

// terminalSessionFor returns the session when the requesting account may use it.
// A session of another account is reported like one that does not exist.
func terminalSessionFor(c *gin.Context, id string) *terminalSession {
	session := terminalSessions.get(id)
	if session == nil {
		return nil
	}
	principal, ok := middleware.CurrentPrincipal(c)
	if !ok || !canUseTerminalSession(principal, session) {
		return nil
	}
	return session
}

// CloseUserTerminalSessions ends every session the account started, attached or
// not. No request can reach them anymore once this returns. The shells end in
// the background, because a stuck page may hold its close frame for seconds.
func CloseUserTerminalSessions(username string, closeCode int) {
	sessions := terminalSessions.takeByOwner(username)
	for _, session := range sessions {
		go session.closeForOwner(closeCode)
	}
	if len(sessions) > 0 {
		log.Infof("closing %d terminal session(s) of user: %s", len(sessions), username)
	}
}

// takeByOwner removes the account's sessions from the registry and returns them.
func (r *terminalSessionRegistry) takeByOwner(username string) []*terminalSession {
	r.mutex.Lock()
	defer r.mutex.Unlock()

	var sessions []*terminalSession
	for id, session := range r.sessions {
		if session.Username == username {
			sessions = append(sessions, session)
			delete(r.sessions, id)
		}
	}
	return sessions
}

// closeForOwner closes the session after its owner lost access. Only a page of
// the owner gets the given code, which tells it that its own login or grants
// changed; an administrator attached to the session just sees it end.
func (s *terminalSession) closeForOwner(closeCode int) {
	s.mutex.Lock()
	ownPage := s.wsUsername == s.Username
	s.mutex.Unlock()

	if ownPage {
		s.closeWithCode(closeCode, "terminal access revoked")
		return
	}
	s.close()
}
