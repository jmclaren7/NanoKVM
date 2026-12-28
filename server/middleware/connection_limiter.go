package middleware

import (
	"sync"
	"sync/atomic"
	"time"

	"github.com/gorilla/websocket"
	log "github.com/sirupsen/logrus"
)

const displacedCloseWait = 2 * time.Second

// ConnectionLimiter bounds how many websockets of one kind are open, per user
// and in total.
//
// A new connection is never refused. After a network drop the server still
// counts the old, half-open sockets, so refusing would lock users out of their
// own console. The connection that has been silent longest is closed instead,
// which picks a half-open socket before one that is in use. When the total is
// reached, the user holding the most connections gives one up, so one account
// cannot push out the others.
type ConnectionLimiter struct {
	name    string
	perUser int
	total   int

	clock atomic.Uint64

	mutex  sync.Mutex
	count  int
	byUser map[string]map[*ConnectionSlot]struct{}
}

// ConnectionSlot is one connection counted by a ConnectionLimiter.
type ConnectionSlot struct {
	limiter    *ConnectionLimiter
	username   string
	connection *websocket.Conn
	lastHeard  atomic.Uint64
}

func NewConnectionLimiter(name string, perUser int, total int) *ConnectionLimiter {
	return &ConnectionLimiter{
		name:    name,
		perUser: perUser,
		total:   total,
		byUser:  make(map[string]map[*ConnectionSlot]struct{}),
	}
}

// Acquire counts the connection and closes another one if that exceeds a limit.
// The caller releases the slot when its handler returns.
func (l *ConnectionLimiter) Acquire(username string, connection *websocket.Conn) *ConnectionSlot {
	slot := &ConnectionSlot{limiter: l, username: username, connection: connection}
	slot.Touch()

	l.mutex.Lock()
	displaced := l.displacedByLocked(username)
	if displaced != nil {
		l.removeLocked(displaced)
	}
	if l.byUser[username] == nil {
		l.byUser[username] = make(map[*ConnectionSlot]struct{})
	}
	l.byUser[username][slot] = struct{}{}
	l.count++
	l.mutex.Unlock()

	if displaced != nil {
		log.Warnf("%s connection limit reached, closing the quietest connection of user %q", l.name, displaced.username)
		// A peer that stopped reading can hold up the close; the new connection
		// must not wait for it.
		go displaced.closeConnection()
	}

	return slot
}

// displacedByLocked returns the connection that has to go before the user can
// open another one, or nil while there is room.
func (l *ConnectionLimiter) displacedByLocked(username string) *ConnectionSlot {
	if len(l.byUser[username]) >= l.perUser {
		return quietest(nil, l.byUser[username])
	}
	if l.count < l.total {
		return nil
	}

	// The new connection counts towards its user's share.
	share := func(name string) int {
		if name == username {
			return len(l.byUser[name]) + 1
		}
		return len(l.byUser[name])
	}
	largest := 0
	for name := range l.byUser {
		largest = max(largest, share(name))
	}

	var displaced *ConnectionSlot
	for name, slots := range l.byUser {
		if share(name) == largest {
			displaced = quietest(displaced, slots)
		}
	}
	return displaced
}

func quietest(current *ConnectionSlot, slots map[*ConnectionSlot]struct{}) *ConnectionSlot {
	for slot := range slots {
		if current == nil || slot.lastHeard.Load() < current.lastHeard.Load() {
			current = slot
		}
	}
	return current
}

func (l *ConnectionLimiter) removeLocked(slot *ConnectionSlot) {
	slots := l.byUser[slot.username]
	if _, ok := slots[slot]; !ok {
		return
	}
	delete(slots, slot)
	l.count--
	if len(slots) == 0 {
		delete(l.byUser, slot.username)
	}
}

// Touch records that the peer was just heard from. It does nothing on a nil
// slot.
func (s *ConnectionSlot) Touch() {
	if s == nil {
		return
	}
	s.lastHeard.Store(s.limiter.clock.Add(1))
}

// Release stops counting the connection. It may be called more than once.
func (s *ConnectionSlot) Release() {
	s.limiter.mutex.Lock()
	defer s.limiter.mutex.Unlock()
	s.limiter.removeLocked(s)
}

func (s *ConnectionSlot) closeConnection() {
	err := s.connection.WriteControl(
		websocket.CloseMessage,
		websocket.FormatCloseMessage(websocket.CloseTryAgainLater, "too many connections"),
		time.Now().Add(displacedCloseWait),
	)
	if err == nil {
		// Closing at once can reset the connection, and the peer then misses the
		// close code. A live peer confirms the close, which ends the handler
		// before this wait is over.
		time.Sleep(displacedCloseWait)
	}
	_ = s.connection.Close()
}
