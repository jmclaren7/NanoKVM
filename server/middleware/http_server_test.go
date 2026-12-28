package middleware

import (
	"bufio"
	"context"
	"crypto/tls"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"time"

	"NanoKVM-Server/proto"

	"github.com/gin-gonic/gin"
	"github.com/gorilla/websocket"
)

const (
	// Stands in for the real limits, which are too long to wait for.
	testTimeout = 500 * time.Millisecond
	// How long a request that has to survive the limits takes.
	testSlow = 3 * testTimeout
	// A connection that is still open by then is not going to be closed.
	testGiveUp = 10 * time.Second
)

// startTestServer runs the handler behind the server of this package with every
// limit it sets shortened. A limit it does not set stays off.
func startTestServer(t *testing.T, handler http.Handler, http2 bool, configure ...func(*http.Server)) *httptest.Server {
	t.Helper()
	config := newServer("", handler)
	for _, limit := range []*time.Duration{
		&config.ReadHeaderTimeout, &config.ReadTimeout, &config.WriteTimeout,
		&config.IdleTimeout, &config.HTTP2.WriteByteTimeout,
	} {
		if *limit > 0 {
			*limit = testTimeout
		}
	}
	for _, change := range configure {
		change(config)
	}
	server := httptest.NewUnstartedServer(nil)
	server.Config = config
	if http2 {
		server.EnableHTTP2 = true
		server.StartTLS()
	} else {
		server.Start()
	}
	t.Cleanup(server.Close)
	return server
}

func forEachProtocol(t *testing.T, test func(t *testing.T, http2 bool)) {
	t.Run("HTTP/1.1", func(t *testing.T) { test(t, false) })
	t.Run("HTTP/2", func(t *testing.T) { test(t, true) })
}

// newTimeoutTestRouter has to be called before t.Parallel, because it sets gin's
// global mode.
func newTimeoutTestRouter() *gin.Engine {
	gin.SetMode(gin.TestMode)
	r := gin.New()
	r.Use(bodyLimiter{
		limits: map[string]int64{"POST /upload": 8 << 30, "POST /denied": 8 << 30},
		stall:  testTimeout,
		drain:  testTimeout,
	}.handle)

	ok := func(c *gin.Context) { c.String(http.StatusOK, "ok") }
	r.GET("/", ok)
	r.POST("/small", ok)
	r.POST("/denied", func(c *gin.Context) { c.String(http.StatusUnauthorized, "no") })
	r.POST("/upload", func(c *gin.Context) {
		var rsp proto.Response

		// Opening a medium can take a while before the first read, and so can
		// writing to it between two reads.
		time.Sleep(testSlow)
		if _, err := io.ReadFull(c.Request.Body, make([]byte, 4)); err != nil {
			rsp.ErrRsp(c, -1, "write failed")
			return
		}
		time.Sleep(testSlow)
		rest, err := io.Copy(io.Discard, c.Request.Body)
		if err != nil {
			rsp.ErrRsp(c, -1, "write failed")
			return
		}
		rsp.OkRspWithData(c, rest+4)
	})
	r.GET("/stream", func(c *gin.Context) {
		for i := 0; i < 6; i++ {
			select {
			case <-c.Request.Context().Done():
				return
			case <-time.After(testSlow / 6):
			}
			_, _ = c.Writer.WriteString("frame\n")
			c.Writer.Flush()
		}
	})
	r.POST("/slow-handler", func(c *gin.Context) {
		select {
		case <-c.Request.Context().Done():
		case <-time.After(testSlow):
			c.String(http.StatusOK, "done")
		}
	})
	r.GET("/ws", func(c *gin.Context) {
		conn, err := (&websocket.Upgrader{}).Upgrade(c.Writer, c.Request, nil)
		if err != nil {
			return
		}
		defer conn.Close()
		if kind, message, err := conn.ReadMessage(); err == nil {
			_ = conn.WriteMessage(kind, message)
		}
	})
	return r
}

func TestServerLimits(t *testing.T) {
	server := newServer("", nil)
	if server.ReadHeaderTimeout <= 0 || server.ReadTimeout <= 0 || server.IdleTimeout <= 0 || server.MaxHeaderBytes <= 0 {
		t.Fatalf("a limit is missing: %+v", server)
	}
	if server.WriteTimeout != 0 {
		t.Fatal("a WriteTimeout ends video streams and downloads")
	}
}

func TestServerClosesSlowAndIdleConnections(t *testing.T) {
	const post = "Host: kvm\r\nContent-Type: application/json\r\nContent-Length: 1000\r\n\r\n"
	tests := []struct {
		name, send string
		want       int
	}{
		{"nothing sent", "", 0},
		{"unfinished header", "GET / HTTP/1.1\r\nHost: kvm\r\nX-Slow: ", 0},
		{"idle after a response", "GET / HTTP/1.1\r\nHost: kvm\r\n\r\n", http.StatusOK},
		{"unfinished body", "POST /small HTTP/1.1\r\n" + post + "{", http.StatusRequestTimeout},
		{"unfinished body, unknown path", "POST /nothing HTTP/1.1\r\n" + post + "{", http.StatusRequestTimeout},
		// gin answers this one before any middleware runs.
		{"unfinished body, redirected path", "POST /small/ HTTP/1.1\r\n" + post + "{", http.StatusTemporaryRedirect},
		{"unfinished upload that was refused", "POST /denied HTTP/1.1\r\n" + post + "{", http.StatusUnauthorized},
		{"stalled upload", "POST /upload HTTP/1.1\r\n" + post + "12345", http.StatusRequestTimeout},
	}
	router := newTimeoutTestRouter()
	t.Parallel()
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			server := startTestServer(t, router, false)
			conn, err := net.Dial("tcp", server.Listener.Addr().String())
			if err != nil {
				t.Fatal(err)
			}
			defer conn.Close()
			_ = conn.SetReadDeadline(time.Now().Add(testGiveUp))
			if _, err = io.WriteString(conn, tt.send); err != nil {
				t.Fatal(err)
			}

			reader := bufio.NewReader(conn)
			if tt.want != 0 {
				rsp, err := http.ReadResponse(reader, nil)
				if err != nil {
					t.Fatal(err)
				}
				_, _ = io.Copy(io.Discard, rsp.Body)
				if rsp.StatusCode != tt.want {
					t.Fatalf("status = %d, want %d", rsp.StatusCode, tt.want)
				}
			}
			if _, err = io.Copy(io.Discard, reader); err != nil {
				t.Fatalf("the connection was not closed: %v", err)
			}
		})
	}
}

func TestServerRejectsLargeHeader(t *testing.T) {
	server := startTestServer(t, newTimeoutTestRouter(), false)
	req, _ := http.NewRequest(http.MethodGet, server.URL, nil)
	req.Header.Set("X-Large", strings.Repeat("a", 2*maxHeaderBytes))
	if status, _ := doTestRequest(t, server, req); status != http.StatusRequestHeaderFieldsTooLarge {
		t.Fatalf("status = %d, want 431", status)
	}
}

func doTestRequest(t *testing.T, server *httptest.Server, req *http.Request) (int, string) {
	t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), 2*testGiveUp)
	defer cancel()
	rsp, err := server.Client().Do(req.WithContext(ctx))
	if err != nil {
		t.Fatal(err)
	}
	defer rsp.Body.Close()
	body, err := io.ReadAll(rsp.Body)
	if err != nil {
		t.Fatal(err)
	}
	if server.EnableHTTP2 != (rsp.ProtoMajor == 2) {
		t.Fatalf("unexpected protocol %s", rsp.Proto)
	}
	return rsp.StatusCode, string(body)
}

func TestServerKeepsLongResponses(t *testing.T) {
	router := newTimeoutTestRouter()
	t.Parallel()
	forEachProtocol(t, func(t *testing.T, http2 bool) {
		server := startTestServer(t, router, http2)

		req, _ := http.NewRequest(http.MethodGet, server.URL+"/stream", nil)
		if status, body := doTestRequest(t, server, req); status != http.StatusOK || strings.Count(body, "frame\n") != 6 {
			t.Fatalf("stream: %d %q", status, body)
		}

		req, _ = http.NewRequest(http.MethodPost, server.URL+"/slow-handler", strings.NewReader(`{"a":1}`))
		if status, body := doTestRequest(t, server, req); status != http.StatusOK || body != "done" {
			t.Fatalf("slow handler: %d %q", status, body)
		}
	})
}

func TestServerKeepsSlowUploads(t *testing.T) {
	router := newTimeoutTestRouter()
	t.Parallel()
	forEachProtocol(t, func(t *testing.T, http2 bool) {
		server := startTestServer(t, router, http2)

		const chunks, chunk = 12, 1 << 10
		reader, writer := io.Pipe()
		go func() {
			for i := 0; i < chunks; i++ {
				_, _ = writer.Write(make([]byte, chunk))
				time.Sleep(testTimeout / 5)
			}
			_ = writer.Close()
		}()
		req, _ := http.NewRequest(http.MethodPost, server.URL+"/upload", reader)
		status, body := doTestRequest(t, server, req)
		if status != http.StatusOK || !strings.Contains(body, fmt.Sprintf(`"data":%d`, chunks*chunk)) {
			t.Fatalf("upload: %d %q", status, body)
		}
	})
}

func TestServerEndsStalledHTTP2Bodies(t *testing.T) {
	router := newTimeoutTestRouter()
	t.Parallel()
	server := startTestServer(t, router, true)
	for _, path := range []string{"/small", "/upload"} {
		reader, writer := io.Pipe()
		go func() { _, _ = writer.Write([]byte("12345")) }()
		req, _ := http.NewRequest(http.MethodPost, server.URL+path, reader)
		if status, body := doTestRequest(t, server, req); status != http.StatusRequestTimeout {
			t.Fatalf("%s: %d %q, want 408", path, status, body)
		}
		_ = writer.Close()
	}
}

// stuckConn stops reading once it is stuck, as a client that lost its network
// does: the server's writes fill the socket buffers and then block.
type stuckConn struct {
	net.Conn
	stuck  chan struct{}
	closed chan struct{}
	once   sync.Once
}

func (c *stuckConn) Read(p []byte) (int, error) {
	select {
	case <-c.stuck:
		<-c.closed
		return 0, net.ErrClosed
	default:
		return c.Conn.Read(p)
	}
}

func (c *stuckConn) Close() error {
	c.once.Do(func() { close(c.closed) })
	return c.Conn.Close()
}

func TestServerClosesStuckHTTP2Connection(t *testing.T) {
	gin.SetMode(gin.TestMode)
	ended := make(chan struct{})
	r := gin.New()
	r.GET("/endless", func(c *gin.Context) {
		defer close(ended)
		frame := make([]byte, 64<<10)
		for c.Request.Context().Err() == nil {
			if _, err := c.Writer.Write(frame); err != nil {
				return
			}
			c.Writer.Flush()
		}
	})
	server := startTestServer(t, r, true, func(config *http.Server) {
		// Small enough to fill up before HTTP/2 flow control stops the server.
		config.ConnContext = func(ctx context.Context, conn net.Conn) context.Context {
			_ = conn.(*tls.Conn).NetConn().(*net.TCPConn).SetWriteBuffer(64 << 10)
			return ctx
		}
	})

	stuck := make(chan struct{})
	client := server.Client()
	transport := client.Transport.(*http.Transport)
	transport.DialContext = func(ctx context.Context, network, addr string) (net.Conn, error) {
		conn, err := (&net.Dialer{}).DialContext(ctx, network, addr)
		if err != nil {
			return nil, err
		}
		_ = conn.(*net.TCPConn).SetReadBuffer(64 << 10)
		return &stuckConn{Conn: conn, stuck: stuck, closed: make(chan struct{})}, nil
	}
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	req, _ := http.NewRequestWithContext(ctx, http.MethodGet, server.URL+"/endless", nil)
	rsp, err := client.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer rsp.Body.Close()
	if rsp.ProtoMajor != 2 {
		t.Fatalf("unexpected protocol %s", rsp.Proto)
	}
	go func() { _, _ = io.Copy(io.Discard, rsp.Body) }()
	close(stuck)

	select {
	case <-ended:
	case <-time.After(testGiveUp):
		t.Fatal("the handler still waits for a stuck client")
	}
}

func TestServerKeepsWebSockets(t *testing.T) {
	router := newTimeoutTestRouter()
	t.Parallel()
	server := startTestServer(t, router, false)
	conn, _, err := websocket.DefaultDialer.Dial("ws"+strings.TrimPrefix(server.URL, "http")+"/ws", nil)
	if err != nil {
		t.Fatal(err)
	}
	defer conn.Close()
	time.Sleep(testSlow)
	if err = conn.WriteMessage(websocket.TextMessage, []byte("late")); err != nil {
		t.Fatal(err)
	}
	_ = conn.SetReadDeadline(time.Now().Add(testGiveUp))
	if _, message, err := conn.ReadMessage(); err != nil || string(message) != "late" {
		t.Fatalf("echo = %q, %v", message, err)
	}
}
