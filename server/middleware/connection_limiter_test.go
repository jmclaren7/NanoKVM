package middleware

import (
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/gorilla/websocket"
)

// limiterPeer is one websocket: the slot the server holds for it and the
// client end, which sees the close code.
type limiterPeer struct {
	slot   *ConnectionSlot
	client *websocket.Conn
}

func newLimiterPeers(t *testing.T, limiter *ConnectionLimiter) func(username string) limiterPeer {
	t.Helper()
	slots := make(chan *ConnectionSlot, 1)
	upgrader := websocket.Upgrader{}
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		connection, err := upgrader.Upgrade(w, r, nil)
		if err != nil {
			t.Errorf("upgrade websocket: %v", err)
			return
		}
		slots <- limiter.Acquire(r.URL.Query().Get("user"), connection)
	}))
	t.Cleanup(server.Close)

	return func(username string) limiterPeer {
		t.Helper()
		client, _, err := websocket.DefaultDialer.Dial("ws"+server.URL[len("http"):]+"/?user="+username, nil)
		if err != nil {
			t.Fatal(err)
		}
		t.Cleanup(func() { _ = client.Close() })
		return limiterPeer{slot: <-slots, client: client}
	}
}

func (p limiterPeer) expectDisplaced(t *testing.T) {
	t.Helper()
	_ = p.client.SetReadDeadline(time.Now().Add(2 * time.Second))
	_, _, err := p.client.ReadMessage()
	if !websocket.IsCloseError(err, websocket.CloseTryAgainLater) {
		t.Fatalf("displaced connection ended with %v, want close code %d", err, websocket.CloseTryAgainLater)
	}
}

func (p limiterPeer) counted() bool {
	p.slot.limiter.mutex.Lock()
	defer p.slot.limiter.mutex.Unlock()
	_, ok := p.slot.limiter.byUser[p.slot.username][p.slot]
	return ok
}

func expectCounted(t *testing.T, peers ...limiterPeer) {
	t.Helper()
	for index, peer := range peers {
		if !peer.counted() {
			t.Fatalf("connection %d of user %q was displaced", index, peer.slot.username)
		}
	}
}

func TestConnectionLimiterClosesOldestConnectionOfTheUser(t *testing.T) {
	limiter := NewConnectionLimiter("test", 2, 10)
	open := newLimiterPeers(t, limiter)

	other := open("bob")
	first := open("alice")
	second := open("alice")
	third := open("alice")

	first.expectDisplaced(t)
	expectCounted(t, other, second, third)
}

func TestConnectionLimiterPrefersHalfOpenConnection(t *testing.T) {
	limiter := NewConnectionLimiter("test", 2, 10)
	open := newLimiterPeers(t, limiter)

	inUse := open("alice")
	halfOpen := open("alice")
	inUse.slot.Touch()
	reconnected := open("alice")

	halfOpen.expectDisplaced(t)
	expectCounted(t, inUse, reconnected)
}

func TestConnectionLimiterTotalSparesSmallerUsers(t *testing.T) {
	limiter := NewConnectionLimiter("test", 3, 4)
	open := newLimiterPeers(t, limiter)

	owner := open("owner")
	viewer := []limiterPeer{open("viewer"), open("viewer"), open("viewer")}

	// The owner is the quietest user, but the viewer holds the most.
	guest := open("guest")
	viewer[0].expectDisplaced(t)
	expectCounted(t, owner, guest, viewer[1], viewer[2])

	// Opening more only costs the viewer its own connections.
	again := open("viewer")
	viewer[1].expectDisplaced(t)
	expectCounted(t, owner, guest, viewer[2], again)
}

func TestConnectionLimiterNeverRefusesNewUser(t *testing.T) {
	limiter := NewConnectionLimiter("test", 2, 2)
	open := newLimiterPeers(t, limiter)

	first := open("a")
	second := open("b")
	third := open("c")

	first.expectDisplaced(t)
	expectCounted(t, second, third)
}

func TestConnectionSlotReleaseMakesRoom(t *testing.T) {
	limiter := NewConnectionLimiter("test", 2, 2)
	open := newLimiterPeers(t, limiter)

	first := open("alice")
	second := open("alice")
	second.slot.Release()
	second.slot.Release()
	third := open("alice")
	expectCounted(t, first, third)

	// A displaced connection is released by its handler as well, which must
	// not free the place of another one.
	fourth := open("alice")
	first.expectDisplaced(t)
	first.slot.Release()
	if limiter.count != 2 {
		t.Fatalf("limiter counts %d connections, want 2", limiter.count)
	}
	expectCounted(t, third, fourth)

	third.slot.Release()
	fourth.slot.Release()
	if limiter.count != 0 || len(limiter.byUser) != 0 {
		t.Fatalf("limiter still holds %d connections of %d users", limiter.count, len(limiter.byUser))
	}
}
