package middleware

import (
	"sync"
	"time"
)

// loginTracker remembers when each login was last used, which its token cannot
// say. A login with a request in progress is in use, so an open console, video
// stream or terminal is never cut by the idle timeout. The timeout starts when
// the last one closes.
//
// The table lives in memory. With a secret key set by the owner, tokens outlive
// a restart of the server; the ones issued before it count as used at the start.
type loginTracker struct {
	started time.Time
	mutex   sync.Mutex
	logins  map[string]*trackedLogin
}

type trackedLogin struct {
	requests int
	lastUse  time.Time
}

var activeLogins = newLoginTracker()

func newLoginTracker() *loginTracker {
	return &loginTracker{started: time.Now(), logins: make(map[string]*trackedLogin)}
}

// idle compares in seconds, because a large timeout overflows a time.Duration.
// Both times carry a monotonic reading, so setting the clock ends no login.
func (l *trackedLogin) idle(now time.Time, timeout int64) bool {
	return l.requests == 0 && int64(now.Sub(l.lastUse)/time.Second) >= timeout
}

// add records a new login. The timeout is in seconds, and 0 means none.
func (t *loginTracker) add(id string, timeout int64) {
	if timeout <= 0 {
		return
	}
	t.mutex.Lock()
	defer t.mutex.Unlock()
	t.addLocked(id, &trackedLogin{lastUse: time.Now()}, timeout)
}

// addLocked also drops the logins that timed out. A dropped one that comes back
// counts as last used at the start, which is even longer ago.
func (t *loginTracker) addLocked(id string, login *trackedLogin, timeout int64) {
	now := time.Now()
	for known, other := range t.logins {
		if other.idle(now, timeout) {
			delete(t.logins, known)
		}
	}
	t.logins[id] = login
}

// begin marks the login as used until done is called. It reports false when the
// login has been idle for too long.
func (t *loginTracker) begin(id string, timeout int64) (done func(), ok bool) {
	if timeout <= 0 {
		return func() {}, true
	}
	t.mutex.Lock()
	defer t.mutex.Unlock()

	login, known := t.logins[id]
	if !known {
		login = &trackedLogin{lastUse: t.started}
	}
	if login.idle(time.Now(), timeout) {
		return nil, false
	}
	if !known {
		t.addLocked(id, login, timeout)
	}

	login.requests++
	return func() {
		t.mutex.Lock()
		defer t.mutex.Unlock()
		login.requests--
		login.lastUse = time.Now()
	}, true
}
