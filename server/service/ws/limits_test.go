package ws

import (
	"encoding/json"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"NanoKVM-Server/authn"
	"NanoKVM-Server/middleware"
	"NanoKVM-Server/service/stream"

	"github.com/gin-gonic/gin"
	"github.com/gorilla/websocket"
)

// connectConsole opens a console websocket to the real handler and returns it
// with the server side client. The channel is closed when the handler returned.
func connectConsole(t *testing.T, principal middleware.Principal) (*websocket.Conn, *Client, <-chan struct{}) {
	t.Helper()
	known := make(map[*Client]bool)
	for _, client := range GetManager().GetClients() {
		known[client] = true
	}

	done := make(chan struct{})
	gin.SetMode(gin.TestMode)
	router := gin.New()
	router.GET("/", func(c *gin.Context) {
		defer close(done)
		c.Set("principal", principal)
		NewService().Connect(c)
	})
	server := httptest.NewServer(router)
	conn, _, err := websocket.DefaultDialer.Dial("ws"+strings.TrimPrefix(server.URL, "http"), nil)
	if err != nil {
		server.Close()
		t.Fatal(err)
	}
	t.Cleanup(func() {
		_ = conn.Close()
		<-done
		server.Close()
	})

	deadline := time.Now().Add(5 * time.Second)
	for time.Now().Before(deadline) {
		for _, client := range GetManager().GetClients() {
			if !known[client] {
				return conn, client, done
			}
		}
		time.Sleep(time.Millisecond)
	}
	t.Fatal("console client was not registered")
	return nil, nil, nil
}

var (
	controller = middleware.Principal{Username: "controller", Permissions: []authn.Permission{authn.PermConsoleView, authn.PermConsoleControl}}
	viewer     = middleware.Principal{Username: "viewer", Permissions: []authn.Permission{authn.PermConsoleView}}
)

func TestConsoleClosesOnOversizedMessage(t *testing.T) {
	conn, _, done := connectConsole(t, viewer)

	if err := conn.WriteMessage(websocket.BinaryMessage, make([]byte, maxClientMessageSize+1)); err != nil {
		t.Fatal(err)
	}
	_ = conn.SetReadDeadline(time.Now().Add(5 * time.Second))
	for {
		if _, _, err := conn.ReadMessage(); err != nil {
			if !websocket.IsCloseError(err, websocket.CloseMessageTooBig) {
				t.Fatalf("connection ended with %v, want close code %d", err, websocket.CloseMessageTooBig)
			}
			break
		}
	}
	select {
	case <-done:
	case <-time.After(5 * time.Second):
		t.Fatal("handler did not return")
	}
}

func TestOnlyControllingClientGetsInputQueues(t *testing.T) {
	_, client, _ := connectConsole(t, controller)
	if client.keyboard == nil || client.mouse == nil {
		t.Fatal("controlling client has no input queues")
	}
	_, client, _ = connectConsole(t, viewer)
	if client.keyboard != nil || client.mouse != nil {
		t.Fatal("view-only client has input queues")
	}
}

func TestBroadcastDoesNotWaitForSlowClient(t *testing.T) {
	_, slow, _ := connectConsole(t, viewer)
	conn, _, _ := connectConsole(t, controller)

	// A write that is stuck on a peer which stopped reading holds this lock.
	slow.mutex.Lock()
	defer slow.mutex.Unlock()

	broadcasts := make(chan struct{})
	go func() {
		defer close(broadcasts)
		for range 3 {
			broadcastCaptureStatus(stream.CaptureStatus{Mode: "test", Result: -1})
			broadcastH264ModeStatus(stream.H264ModeStatus{})
			broadcastStorageChanged()
			GetManager().NotifyUser(slow.username, "auth", "refresh")
		}
	}()
	select {
	case <-broadcasts:
	case <-time.After(5 * time.Second):
		t.Fatal("broadcast waits for a client that does not read")
	}

	_ = conn.SetReadDeadline(time.Now().Add(5 * time.Second))
	for {
		_, data, err := conn.ReadMessage()
		if err != nil {
			t.Fatalf("other client did not get the broadcast: %v", err)
		}
		var message Message
		if err := json.Unmarshal(data, &message); err != nil {
			t.Fatal(err)
		}
		if message.Type == StorageEvent {
			break
		}
	}

	slow.statuses.mutex.Lock()
	defer slow.statuses.mutex.Unlock()
	if len(slow.statuses.keys) > 4 {
		t.Fatalf("%d statuses wait for the slow client, want one of each kind", len(slow.statuses.keys))
	}
}

func TestStatusQueueKeepsNewestOfEachKey(t *testing.T) {
	var queue statusQueue
	if !queue.add("a", Message{Data: "1"}) {
		t.Fatal("first status did not ask for a sender")
	}
	if queue.add("b", Message{Data: "2"}) || queue.add("a", Message{Data: "3"}) {
		t.Fatal("a second sender was asked for")
	}
	for _, want := range []string{"3", "2"} {
		if message, ok := queue.take(); !ok || message.Data != want {
			t.Fatalf("status = %q, %v, want %q", message.Data, ok, want)
		}
	}
	if _, ok := queue.take(); ok {
		t.Fatal("empty queue returned a status")
	}
	if !queue.add("a", Message{}) {
		t.Fatal("queue did not ask for a sender after the last one stopped")
	}
	queue.close()
	if _, ok := queue.take(); ok || queue.add("a", Message{}) {
		t.Fatal("closed queue is still in use")
	}
}
