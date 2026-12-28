package webrtc

import (
	"encoding/json"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"NanoKVM-Server/config"

	"github.com/gin-gonic/gin"
	"github.com/gorilla/websocket"
	"github.com/pion/webrtc/v4"
)

// connectSignaling opens a signaling websocket to the real handler. The
// returned channel is closed when that handler has returned.
func connectSignaling(t *testing.T, timing signalingTiming) (*websocket.Conn, <-chan struct{}) {
	t.Helper()

	conf := config.GetInstance()
	stun, turn, previousTiming := conf.Stun, conf.Turn, defaultSignalingTiming
	conf.Stun = "disable"
	conf.Turn = config.Turn{}
	defaultSignalingTiming = timing

	done := make(chan struct{})
	gin.SetMode(gin.TestMode)
	router := gin.New()
	router.GET("/", func(c *gin.Context) {
		defer close(done)
		Connect(c)
	})
	server := httptest.NewServer(router)

	client, _, err := websocket.DefaultDialer.Dial("ws"+strings.TrimPrefix(server.URL, "http"), nil)
	if err != nil {
		server.Close()
		t.Fatal(err)
	}
	t.Cleanup(func() {
		_ = client.Close()
		<-done
		server.Close()
		conf.Stun, conf.Turn, defaultSignalingTiming = stun, turn, previousTiming
	})

	return client, done
}

func sendSignal(t *testing.T, client *websocket.Conn, event string, data string) {
	t.Helper()
	if err := client.WriteJSON(Message{Event: event, Data: data}); err != nil {
		t.Fatalf("send %s: %v", event, err)
	}
}

func createOffer(t *testing.T) string {
	t.Helper()
	peer, err := webrtc.NewPeerConnection(webrtc.Configuration{})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = peer.Close() })
	if _, err = peer.AddTransceiverFromKind(webrtc.RTPCodecTypeVideo, webrtc.RTPTransceiverInit{
		Direction: webrtc.RTPTransceiverDirectionRecvonly,
	}); err != nil {
		t.Fatal(err)
	}
	offer, err := peer.CreateOffer(nil)
	if err != nil {
		t.Fatal(err)
	}
	data, err := json.Marshal(offer)
	if err != nil {
		t.Fatal(err)
	}
	return string(data)
}

func waitForEvent(t *testing.T, client *websocket.Conn, event string) {
	t.Helper()
	_ = client.SetReadDeadline(time.Now().Add(10 * time.Second))
	defer func() { _ = client.SetReadDeadline(time.Time{}) }()
	for {
		var message Message
		if err := client.ReadJSON(&message); err != nil {
			t.Fatalf("waiting for %s: %v", event, err)
		}
		if message.Event == event {
			return
		}
	}
}

func expectClosed(t *testing.T, done <-chan struct{}, within time.Duration) {
	t.Helper()
	select {
	case <-done:
	case <-time.After(within):
		t.Fatal("signaling websocket was not closed")
	}
}

func readUntilError(client *websocket.Conn) error {
	for {
		if _, _, err := client.ReadMessage(); err != nil {
			return err
		}
	}
}

func TestSignalingClosesOnOversizedMessage(t *testing.T) {
	client, done := connectSignaling(t, defaultSignalingTiming)

	sendSignal(t, client, "heartbeat", strings.Repeat("a", maxSignalingMessageSize))

	if err := readUntilError(client); !websocket.IsCloseError(err, websocket.CloseMessageTooBig) {
		t.Fatalf("connection ended with %v, want close code %d", err, websocket.CloseMessageTooBig)
	}
	expectClosed(t, done, 5*time.Second)
}

func TestSignalingClosesWithoutOffer(t *testing.T) {
	client, done := connectSignaling(t, signalingTiming{
		offerWait:  300 * time.Millisecond,
		pongWait:   time.Minute,
		pingPeriod: 20 * time.Millisecond,
	})

	// Reading answers the pings. Neither pongs nor heartbeats, a rejected offer
	// or a candidate stand in for an offer.
	go func() { _ = readUntilError(client) }()
	sendSignal(t, client, "video-candidate", `{"candidate":""}`)
	sendSignal(t, client, "video-offer", `{"type":"offer","sdp":"invalid"}`)
	for range 10 {
		if client.WriteJSON(Message{Event: "heartbeat"}) != nil {
			break
		}
		time.Sleep(20 * time.Millisecond)
	}

	expectClosed(t, done, 5*time.Second)
}

func TestSignalingStaysOpenWhilePeerAnswers(t *testing.T) {
	client, done := connectSignaling(t, signalingTiming{
		offerWait:  2 * time.Second,
		pongWait:   500 * time.Millisecond,
		pingPeriod: 50 * time.Millisecond,
	})

	sendSignal(t, client, "video-offer", createOffer(t))
	waitForEvent(t, client, "video-answer")

	go func() { _ = readUntilError(client) }()
	select {
	case <-done:
		t.Fatal("signaling websocket was closed although the peer answers pings")
	case <-time.After(2500 * time.Millisecond):
	}
}

func TestSignalingReapsHalfOpenConnection(t *testing.T) {
	client, done := connectSignaling(t, signalingTiming{
		offerWait:  10 * time.Second,
		pongWait:   300 * time.Millisecond,
		pingPeriod: 50 * time.Millisecond,
	})

	sendSignal(t, client, "video-offer", createOffer(t))
	waitForEvent(t, client, "video-answer")

	// The client stops reading, so it answers no more pings.
	expectClosed(t, done, 5*time.Second)
}

func TestSignalingLimitsNegotiationData(t *testing.T) {
	client, done := connectSignaling(t, defaultSignalingTiming)
	go func() { _ = readUntilError(client) }()

	sent := 0
	candidate := `{"candidate":"` + strings.Repeat("a", 1000) + `"}`
	for sent <= maxNegotiationSize {
		if err := client.WriteJSON(Message{Event: "video-candidate", Data: candidate}); err != nil {
			t.Fatalf("closed after %d bytes: %v", sent, err)
		}
		sent += len(candidate)
	}
	expectClosed(t, done, 10*time.Second)
}

func TestSignalingGuardAllowsBrowserNegotiation(t *testing.T) {
	guard := &signalingGuard{}
	if !guard.allows(&Message{Event: videoOfferEvent, Data: strings.Repeat("a", 20*1024)}) {
		t.Fatal("offer was rejected")
	}
	for range 200 {
		if !guard.allows(&Message{Event: videoCandidateEvent, Data: strings.Repeat("a", 300)}) {
			t.Fatal("candidate was rejected")
		}
	}
	for range 100_000 {
		if !guard.allows(&Message{Event: "heartbeat", Data: "aa"}) {
			t.Fatal("heartbeat was counted")
		}
	}
}
