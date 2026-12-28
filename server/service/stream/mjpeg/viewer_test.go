package mjpeg

import (
	"bufio"
	"bytes"
	"context"
	"crypto/tls"
	"encoding/binary"
	"errors"
	"fmt"
	"io"
	"mime/multipart"
	"net"
	"net/http"
	"net/http/httptest"
	"os"
	"sync"
	"sync/atomic"
	"testing"
	"testing/synctest"
	"time"

	"NanoKVM-Server/common"

	"github.com/gin-gonic/gin"
)

const testTimeout = 10 * time.Second

// fakeCapture stands in for the capture library. Each frame starts with its
// sequence number.
type fakeCapture struct {
	frameSize int
	interval  time.Duration
	unchanged atomic.Bool

	sequence atomic.Uint64
	active   atomic.Int32
	starts   atomic.Int32
	stops    atomic.Int32
	overlaps atomic.Int32
}

func (f *fakeCapture) acquire(uint16, uint16, uint16, uint16) *common.VideoFrame {
	time.Sleep(f.interval)
	if f.unchanged.Load() {
		return common.NewVideoFrame(nil, 5, 0, nil)
	}
	data := make([]byte, f.frameSize)
	binary.BigEndian.PutUint64(data, f.sequence.Add(1))
	return common.NewVideoFrame(data, 0, 0, nil)
}

func (f *fakeCapture) stop() {
	f.active.Add(-1)
	f.stops.Add(1)
}

func newTestStreamer(capture *fakeCapture) *Streamer {
	s := NewStreamer()
	s.run = func() {
		if f := capture.active.Add(1); f != 1 {
			capture.overlaps.Add(1)
		}
		capture.starts.Add(1)
		s.streamFrames(&common.Screen{FPS: 30, Quality: 80}, capture.acquire, capture.stop)
	}
	return s
}

type testServer struct {
	*httptest.Server
	streamer *Streamer
	revoke   context.CancelFunc
}

// startServer serves Connect through gin, as the router does. The small socket
// buffer makes a viewer that stops reading block its handler at once.
func startServer(t *testing.T, capture *fakeCapture, wait time.Duration, http2 bool) *testServer {
	t.Helper()
	gin.SetMode(gin.TestMode)

	oldStreamer, oldWait := streamer, writeWait
	streamer, writeWait = newTestStreamer(capture), wait

	sessions, revoke := context.WithCancel(context.Background())
	engine := gin.New()
	engine.Use(gin.Recovery(), func(c *gin.Context) {
		ctx, cancel := context.WithCancel(c.Request.Context())
		defer cancel()
		defer context.AfterFunc(sessions, cancel)()
		c.Request = c.Request.WithContext(ctx)
		c.Next()
	})
	engine.GET("/stream", Connect)
	engine.GET("/other", func(c *gin.Context) { c.String(http.StatusOK, "other") })

	server := httptest.NewUnstartedServer(engine)
	server.Config.ConnContext = func(ctx context.Context, conn net.Conn) context.Context {
		if secure, ok := conn.(*tls.Conn); ok {
			conn = secure.NetConn()
		}
		_ = conn.(*net.TCPConn).SetWriteBuffer(16 * 1024)
		return ctx
	}
	if http2 {
		server.EnableHTTP2 = true
		server.StartTLS()
	} else {
		server.Start()
	}

	s := &testServer{Server: server, streamer: streamer, revoke: revoke}
	t.Cleanup(func() {
		revoke()
		server.CloseClientConnections()
		server.Close()
		s.waitForViewers(t, 0)
		waitFor(t, "capture to stop", func() bool { return atomic.LoadInt32(&s.streamer.running) == 0 })
		streamer, writeWait = oldStreamer, oldWait
		if starts, stops := capture.starts.Load(), capture.stops.Load(); starts != stops {
			t.Errorf("capture started %d times and stopped %d times", starts, stops)
		}
		if n := capture.overlaps.Load(); n != 0 {
			t.Errorf("%d captures ran at the same time as another", n)
		}
	})
	return s
}

func (s *testServer) waitForViewers(t *testing.T, count int) {
	t.Helper()
	waitFor(t, fmt.Sprintf("%d viewers", count), func() bool { return len(s.streamer.getClients()) == count })
}

func waitFor(t *testing.T, what string, done func() bool) {
	t.Helper()
	for deadline := time.Now().Add(testTimeout); !done(); time.Sleep(time.Millisecond) {
		if time.Now().After(deadline) {
			t.Fatalf("timed out waiting for %s", what)
		}
	}
}

type reader struct {
	body  io.ReadCloser
	parts *multipart.Reader
}

func (s *testServer) connect(t *testing.T) *reader {
	t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), testTimeout)
	t.Cleanup(cancel)
	request, err := http.NewRequestWithContext(ctx, http.MethodGet, s.URL+"/stream", nil)
	if err != nil {
		t.Fatal(err)
	}
	response, err := s.Client().Do(request)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = response.Body.Close() })
	if s.EnableHTTP2 && response.ProtoMajor != 2 {
		t.Fatalf("connected over %s, want HTTP/2", response.Proto)
	}
	if got := response.Header.Get("Content-Type"); got != "multipart/x-mixed-replace; boundary=frame" {
		t.Fatalf("Content-Type = %q", got)
	}
	return &reader{body: response.Body, parts: multipart.NewReader(response.Body, "frame")}
}

func (r *reader) next(size int) (uint64, error) {
	part, err := r.parts.NextPart()
	if err != nil {
		return 0, err
	}
	data := make([]byte, size)
	if _, err = io.ReadFull(part, data); err != nil {
		return 0, err
	}
	return binary.BigEndian.Uint64(data), nil
}

// connectStalled opens a viewer that never reads its response.
func (s *testServer) connectStalled(t *testing.T) net.Conn {
	t.Helper()
	conn, err := net.Dial("tcp", s.Listener.Addr().String())
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = conn.Close() })
	_ = conn.(*net.TCPConn).SetReadBuffer(4 * 1024)
	if _, err = io.WriteString(conn, "GET /stream HTTP/1.1\r\nHost: kvm\r\n\r\n"); err != nil {
		t.Fatal(err)
	}
	return conn
}

func forEachProtocol(t *testing.T, test func(t *testing.T, http2 bool)) {
	t.Run("HTTP1", func(t *testing.T) { test(t, false) })
	t.Run("HTTP2", func(t *testing.T) { test(t, true) })
}

func TestStalledViewerDoesNotDelayOthers(t *testing.T) {
	capture := &fakeCapture{frameSize: 256 * 1024, interval: 5 * time.Millisecond}
	server := startServer(t, capture, time.Minute, false)

	server.connectStalled(t)
	server.waitForViewers(t, 1)
	healthy := server.connect(t)

	last := uint64(0)
	for range 100 {
		sequence, err := healthy.next(capture.frameSize)
		if err != nil {
			t.Fatal(err)
		}
		if sequence <= last {
			t.Fatalf("frame %d arrived after frame %d", sequence, last)
		}
		last = sequence
	}
	if n := len(server.streamer.getClients()); n != 2 {
		t.Fatalf("%d viewers connected, want the stalled one to still be there", n)
	}
}

func TestStalledViewerIsDropped(t *testing.T) {
	forEachProtocol(t, func(t *testing.T, http2 bool) {
		capture := &fakeCapture{frameSize: 512 * 1024, interval: time.Millisecond}
		server := startServer(t, capture, 200*time.Millisecond, http2)
		if http2 {
			server.connect(t)
		} else {
			server.connectStalled(t)
		}
		waitFor(t, "the viewer to connect", func() bool { return capture.starts.Load() == 1 })
		server.waitForViewers(t, 0)
		waitFor(t, "capture to stop", func() bool { return capture.stops.Load() == 1 })
	})
}

func TestWriteDeadlineFollowsProgress(t *testing.T) {
	serve := func(t *testing.T, chunkTime time.Duration) (*slowResponse, time.Duration, error) {
		v := newViewer()
		v.offer(make([]byte, 100*writeChunkSize))
		ctx, cancel := context.WithCancel(t.Context())
		response := &slowResponse{ResponseRecorder: httptest.NewRecorder(), chunkTime: chunkTime}
		response.flushed = func() { time.AfterFunc(time.Minute, cancel) }
		start := time.Now()
		err := v.serve(ctx, response)
		return response, time.Since(start), err
	}

	t.Run("a slow viewer stays connected", func(t *testing.T) {
		synctest.Test(t, func(t *testing.T) {
			response, elapsed, err := serve(t, writeWait/2)
			if !errors.Is(err, context.Canceled) {
				t.Fatalf("stream ended after %s: %v", elapsed, err)
			}
			if response.Body.Len() <= 100*writeChunkSize {
				t.Fatalf("only %d bytes were written", response.Body.Len())
			}
			if !response.idle {
				t.Fatal("the deadline was still set while there was nothing to write")
			}
			if left := time.Until(response.deadline); left != writeWait {
				t.Fatalf("the server has %s to end the response, want %s", left, writeWait)
			}
		})
	})
	t.Run("a stalled viewer is dropped", func(t *testing.T) {
		synctest.Test(t, func(t *testing.T) {
			_, elapsed, err := serve(t, time.Hour)
			if !errors.Is(err, os.ErrDeadlineExceeded) || elapsed != writeWait {
				t.Fatalf("stream ended after %s: %v", elapsed, err)
			}
		})
	})
}

func TestUnchangedScreenKeepsViewer(t *testing.T) {
	forEachProtocol(t, func(t *testing.T, http2 bool) {
		capture := &fakeCapture{frameSize: 1024, interval: 20 * time.Millisecond}
		server := startServer(t, capture, 200*time.Millisecond, http2)
		viewer := server.connect(t)
		if _, err := viewer.next(capture.frameSize); err != nil {
			t.Fatal(err)
		}

		capture.unchanged.Store(true)
		time.Sleep(4 * writeWait)
		shown := capture.sequence.Load()
		capture.unchanged.Store(false)

		for {
			sequence, err := viewer.next(capture.frameSize)
			if err != nil {
				t.Fatalf("stream ended while the screen was unchanged: %s", err)
			}
			if sequence > shown {
				return
			}
		}
	})
}

func TestRevokedSessionEndsStream(t *testing.T) {
	forEachProtocol(t, func(t *testing.T, http2 bool) {
		capture := &fakeCapture{frameSize: 1024, interval: time.Millisecond}
		server := startServer(t, capture, time.Minute, http2)
		viewer := server.connect(t)
		if _, err := viewer.next(capture.frameSize); err != nil {
			t.Fatal(err)
		}

		server.revoke()
		server.waitForViewers(t, 0)
		if _, err := io.Copy(io.Discard, viewer.body); err != nil {
			t.Fatalf("stream did not end cleanly: %s", err)
		}
	})
}

func TestRevokedSessionEndsStreamWithoutFrames(t *testing.T) {
	capture := &fakeCapture{interval: time.Millisecond}
	capture.unchanged.Store(true)
	server := startServer(t, capture, time.Minute, false)
	server.connectStalled(t)
	server.waitForViewers(t, 1)

	server.revoke()
	server.waitForViewers(t, 0)
}

// After a stream ends, the same connection serves other requests, and nothing
// of the stream may reach their responses.
func TestConnectionIsReusableAfterStream(t *testing.T) {
	capture := &fakeCapture{frameSize: 1024, interval: 20 * time.Millisecond}
	server := startServer(t, capture, 200*time.Millisecond, false)
	conn, err := net.Dial("tcp", server.Listener.Addr().String())
	if err != nil {
		t.Fatal(err)
	}
	defer conn.Close()
	_ = conn.SetDeadline(time.Now().Add(testTimeout))
	input := bufio.NewReader(conn)

	get := func(path string) *http.Response {
		if _, err := fmt.Fprintf(conn, "GET %s HTTP/1.1\r\nHost: kvm\r\n\r\n", path); err != nil {
			t.Fatal(err)
		}
		response, err := http.ReadResponse(input, nil)
		if err != nil {
			t.Fatal(err)
		}
		return response
	}

	stream := get("/stream")
	server.revoke()
	if _, err = io.Copy(io.Discard, stream.Body); err != nil {
		t.Fatal(err)
	}
	time.Sleep(2 * writeWait)

	body, err := io.ReadAll(get("/other").Body)
	if err != nil || string(body) != "other" {
		t.Fatalf("next response = %q, %v", body, err)
	}
}

func TestViewersComeAndGo(t *testing.T) {
	capture := &fakeCapture{frameSize: 256 * 1024, interval: time.Millisecond}
	server := startServer(t, capture, time.Minute, false)

	var wait sync.WaitGroup
	for range 8 {
		wait.Go(func() {
			for range 10 {
				// Leaves in the middle of a frame, with more waiting to be written.
				conn, err := net.Dial("tcp", server.Listener.Addr().String())
				if err != nil {
					t.Error(err)
					return
				}
				_, _ = io.WriteString(conn, "GET /stream HTTP/1.1\r\nHost: kvm\r\n\r\n")
				_, _ = io.ReadFull(conn, make([]byte, 100*1024))
				_ = conn.Close()
			}
		})
	}
	wait.Wait()
	server.waitForViewers(t, 0)
	waitFor(t, "capture to stop", func() bool { return capture.starts.Load() == capture.stops.Load() })
}

func TestFrameFormat(t *testing.T) {
	v := newViewer()
	jpeg := bytes.Repeat([]byte("x"), writeChunkSize+1)
	v.offer(jpeg)

	ctx, cancel := context.WithCancel(t.Context())
	response := &slowResponse{ResponseRecorder: httptest.NewRecorder(), flushed: cancel}
	if err := v.serve(ctx, response); !errors.Is(err, context.Canceled) {
		t.Fatal(err)
	}
	want := fmt.Sprintf("--frame\r\nContent-Type: image/jpeg\r\nContent-Length: %d\r\n\r\n%s\r\n", len(jpeg), jpeg)
	if response.Body.String() != want {
		t.Fatalf("unexpected frame encoding: %.80q...", response.Body.String())
	}
}

// slowResponse is a connection on which every write takes chunkTime.
type slowResponse struct {
	*httptest.ResponseRecorder
	chunkTime time.Duration
	deadline  time.Time
	idle      bool
	flushed   func()
}

func (r *slowResponse) SetWriteDeadline(deadline time.Time) error {
	r.idle = r.idle || deadline.IsZero()
	r.deadline = deadline
	return nil
}

func (r *slowResponse) Write(data []byte) (int, error) {
	if left := time.Until(r.deadline); left < r.chunkTime {
		time.Sleep(left)
		return 0, os.ErrDeadlineExceeded
	}
	time.Sleep(r.chunkTime)
	return r.ResponseRecorder.Write(data)
}

func (r *slowResponse) Flush() { r.flushed() }

func TestOfferKeepsNewestFrame(t *testing.T) {
	v := newViewer()
	for i := range byte(5) {
		v.offer([]byte{i})
	}
	if frame := <-v.frames; frame[0] != 4 {
		t.Fatalf("got frame %d, want the newest", frame[0])
	}
	if len(v.frames) != 0 {
		t.Fatal("an older frame is still queued")
	}
}
