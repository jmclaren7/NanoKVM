package webrtc

import (
	"time"

	"NanoKVM-Server/middleware"

	"github.com/gorilla/websocket"
	"github.com/pion/webrtc/v4"
	log "github.com/sirupsen/logrus"
)

const (
	videoOfferEvent     = "video-offer"
	videoCandidateEvent = "video-candidate"

	// The offer of a browser is about 6 KB, plus roughly 100 bytes for each ICE
	// candidate in it.
	maxSignalingMessageSize = 64 * 1024
	// Every candidate is kept by the peer connection, about 2.5 KB each, so the
	// sum of all offers and candidates is limited too. The web UI sends one
	// offer per connection and a candidate, 300 bytes, for each of its
	// addresses.
	maxNegotiationSize = 128 * 1024

	signalingWriteWait = 10 * time.Second
)

type signalingTiming struct {
	// offerWait has to outlast the web UI, which gives up on a connection
	// attempt and closes it after 13 seconds.
	offerWait  time.Duration
	pongWait   time.Duration
	pingPeriod time.Duration
}

var defaultSignalingTiming = signalingTiming{
	offerWait:  15 * time.Second,
	pongWait:   45 * time.Second,
	pingPeriod: 15 * time.Second,
}

// signalingGuard ends a signaling websocket whose peer is gone, that never
// brings its video offer, or that sends more than a negotiation needs. Except
// for the ping loop it belongs to the goroutine that reads the websocket.
type signalingGuard struct {
	ws              *websocket.Conn
	slot            *middleware.ConnectionSlot
	timing          signalingTiming
	offered         bool
	negotiationSize int
	done            chan struct{}
}

func startSignalingGuard(ws *websocket.Conn, slot *middleware.ConnectionSlot) *signalingGuard {
	g := &signalingGuard{
		ws:     ws,
		slot:   slot,
		timing: defaultSignalingTiming,
		done:   make(chan struct{}),
	}

	ws.SetReadLimit(maxSignalingMessageSize)
	_ = ws.SetReadDeadline(time.Now().Add(g.timing.offerWait))
	ws.SetPongHandler(func(string) error {
		g.heard()
		return nil
	})
	go g.ping()

	return g
}

// heard extends the read deadline. Until an offer was accepted the deadline
// stays where it is, so heartbeats cannot keep an unused connection open.
func (g *signalingGuard) heard() {
	g.slot.Touch()
	if g.offered {
		_ = g.ws.SetReadDeadline(time.Now().Add(g.timing.pongWait))
	}
}

// negotiated records that an offer was answered.
func (g *signalingGuard) negotiated() {
	g.offered = true
	g.heard()
}

// allows reports whether the message fits into what one connection may send.
func (g *signalingGuard) allows(message *Message) bool {
	if message.Event != videoOfferEvent && message.Event != videoCandidateEvent {
		return true
	}
	g.negotiationSize += len(message.Data)
	return g.negotiationSize <= maxNegotiationSize
}

func (g *signalingGuard) ping() {
	ticker := time.NewTicker(g.timing.pingPeriod)
	defer ticker.Stop()

	for {
		select {
		case <-g.done:
			return
		case <-ticker.C:
			if err := g.ws.WriteControl(websocket.PingMessage, nil, time.Now().Add(signalingWriteWait)); err != nil {
				_ = g.ws.Close()
				return
			}
		}
	}
}

func (g *signalingGuard) stop() {
	close(g.done)
}

// openVideo creates the peer connection. It runs when the first offer arrives,
// because a peer connection is far more expensive than an idle websocket.
func (c *Client) openVideo(iceServers []webrtc.ICEServer) error {
	mediaEngine, err := createMediaEngine()
	if err != nil {
		log.Errorf("failed to create h264 media engine: %s", err)
		return err
	}

	c.video, err = createPeerConnection(iceServers, mediaEngine)
	if err != nil {
		log.Errorf("failed to create h264 video peer connection: %s", err)
		return err
	}

	if err := c.AddTrack(); err != nil {
		log.Errorf("failed to add track: %s", err)
		return err
	}
	return nil
}
