package direct

import (
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"NanoKVM-Server/middleware"
	"NanoKVM-Server/service/stream"

	"github.com/gin-gonic/gin"
	"github.com/gorilla/websocket"
)

type directPeer struct {
	conn *websocket.Conn
	// done is closed when the handler has returned, closed carries the error
	// that ended the client's read loop.
	done   <-chan struct{}
	closed <-chan error
}

func newDirectServer(t *testing.T) func() directPeer {
	t.Helper()
	previous := stream.Connections
	stream.Connections = middleware.NewConnectionLimiter("stream", 2, 4)

	handlers := make(chan chan struct{}, 1)
	var running []chan struct{}
	gin.SetMode(gin.TestMode)
	router := gin.New()
	router.GET("/", func(c *gin.Context) {
		done := make(chan struct{})
		defer close(done)
		handlers <- done
		c.Set("principal", middleware.Principal{Username: "alice"})
		Connect(c)
	})
	server := httptest.NewServer(router)
	t.Cleanup(func() {
		server.Close()
		for _, done := range running {
			<-done
		}
		stream.Connections = previous
	})

	return func() directPeer {
		t.Helper()
		conn, _, err := websocket.DefaultDialer.Dial("ws"+strings.TrimPrefix(server.URL, "http"), nil)
		if err != nil {
			t.Fatal(err)
		}
		t.Cleanup(func() { _ = conn.Close() })
		done := <-handlers
		running = append(running, done)

		closed := make(chan error, 1)
		go func() {
			for {
				if _, _, err := conn.ReadMessage(); err != nil {
					closed <- err
					return
				}
			}
		}()
		// The handler reads this message only after it took its slot.
		waitHeard(t, conn)
		return directPeer{conn: conn, done: done, closed: closed}
	}
}

// waitHeard returns once the server answered a ping, which it does from the
// read loop of its handler.
func waitHeard(t *testing.T, conn *websocket.Conn) {
	t.Helper()
	pong := make(chan struct{}, 1)
	conn.SetPongHandler(func(string) error {
		select {
		case pong <- struct{}{}:
		default:
		}
		return nil
	})
	if err := conn.WriteControl(websocket.PingMessage, nil, time.Now().Add(time.Second)); err != nil {
		t.Fatal(err)
	}
	select {
	case <-pong:
	case <-time.After(5 * time.Second):
		t.Fatal("direct websocket does not answer")
	}
}

func expectOpen(t *testing.T, peers ...directPeer) {
	t.Helper()
	for index, peer := range peers {
		select {
		case <-peer.done:
			t.Fatalf("direct websocket %d was closed", index)
		default:
			waitHeard(t, peer.conn)
		}
	}
}

func TestDirectClosesOldestSocketOverUserLimit(t *testing.T) {
	connect := newDirectServer(t)
	first := connect()
	second := connect()
	third := connect()

	select {
	case err := <-first.closed:
		if !websocket.IsCloseError(err, websocket.CloseTryAgainLater) {
			t.Fatalf("oldest websocket ended with %v, want close code %d", err, websocket.CloseTryAgainLater)
		}
	case <-time.After(5 * time.Second):
		t.Fatal("oldest websocket was not closed")
	}
	expectOpen(t, second, third)
}

func TestDirectReleasesSlotWhenSocketEnds(t *testing.T) {
	connect := newDirectServer(t)
	first := connect()
	second := connect()

	_ = second.conn.Close()
	select {
	case <-second.done:
	case <-time.After(5 * time.Second):
		t.Fatal("handler did not return after the client left")
	}

	third := connect()
	expectOpen(t, first, third)
}
