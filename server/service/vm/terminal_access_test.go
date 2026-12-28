package vm

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"NanoKVM-Server/authn"
	"NanoKVM-Server/middleware"

	"github.com/gin-gonic/gin"
	"github.com/gorilla/websocket"
)

// useTestTerminalSessions replaces the registry with one that holds the given
// sessions. They have no shell behind them.
func useTestTerminalSessions(t *testing.T, sessions ...*terminalSession) {
	t.Helper()
	previous := terminalSessions
	terminalSessions = &terminalSessionRegistry{sessions: make(map[string]*terminalSession)}
	t.Cleanup(func() {
		// Closing twice waits for a close that is still running, so none is left
		// using the registry.
		for _, session := range sessions {
			session.close()
		}
		terminalSessions = previous
	})
	for _, session := range sessions {
		if !terminalSessions.addWithLimit(session, 0) {
			t.Fatalf("register session %s", session.ID)
		}
	}
}

// newTerminalTestServer serves the terminal routes. The account comes from the
// "as" query parameter: "admin" is an administrator, any other name a regular
// user. The returned function cancels the request context of every connection the
// account opened, like the auth middleware does when it revokes a login.
func newTerminalTestServer(t *testing.T) (*httptest.Server, func(username string)) {
	t.Helper()
	gin.SetMode(gin.TestMode)

	contexts := make(map[string]context.Context)
	cancels := make(map[string]context.CancelFunc)
	for _, username := range []string{"admin", "alice", "bob"} {
		contexts[username], cancels[username] = context.WithCancel(context.Background())
	}

	var handlers sync.WaitGroup
	router := gin.New()
	router.Use(func(c *gin.Context) {
		handlers.Add(1)
		defer handlers.Done()
		username := c.Query("as")
		role := authn.RoleUser
		if username == "admin" {
			role = authn.RoleAdmin
		}
		c.Set("principal", middleware.Principal{Username: username, Role: role})
		c.Request = c.Request.WithContext(contexts[username])
		c.Next()
	})
	service := NewService()
	router.GET("/terminal", service.Terminal)
	router.GET("/terminal/sessions", service.GetTerminalSessions)
	router.DELETE("/terminal/sessions/:id", service.CloseTerminalSession)
	router.POST("/terminal/sessions/:id/rename", service.RenameTerminalSession)

	server := httptest.NewServer(router)
	t.Cleanup(func() {
		// The server does not wait for its websockets.
		for _, cancel := range cancels {
			cancel()
		}
		server.Close()
		handlers.Wait()
	})
	return server, func(username string) { cancels[username]() }
}

func dialTerminal(server *httptest.Server, username, sessionID string) (*websocket.Conn, int, error) {
	url := "ws" + strings.TrimPrefix(server.URL, "http") + "/terminal?as=" + username + "&session=" + sessionID
	connection, response, err := websocket.DefaultDialer.Dial(url, nil)
	status := 0
	if response != nil {
		status = response.StatusCode
	}
	return connection, status, err
}

// attachTerminal connects a page and waits until the session has announced
// itself, so the page is known to be attached.
func attachTerminal(t *testing.T, server *httptest.Server, username, sessionID string) *websocket.Conn {
	t.Helper()
	connection, _, err := dialTerminal(server, username, sessionID)
	if err != nil {
		t.Fatalf("%s could not attach to %s: %v", username, sessionID, err)
	}
	t.Cleanup(func() { _ = connection.Close() })
	_ = connection.SetReadDeadline(time.Now().Add(5 * time.Second))
	if _, _, err := connection.ReadMessage(); err != nil {
		t.Fatalf("%s read the session message of %s: %v", username, sessionID, err)
	}
	return connection
}

func expectCloseCode(t *testing.T, connection *websocket.Conn, code int) {
	t.Helper()
	if _, _, err := connection.ReadMessage(); !websocket.IsCloseError(err, code) {
		t.Fatalf("page closed with %v, want code %d", err, code)
	}
}

func waitForTerminal(t *testing.T, what string, condition func() bool) {
	t.Helper()
	deadline := time.Now().Add(5 * time.Second)
	for !condition() {
		if time.Now().After(deadline) {
			t.Fatalf("timed out waiting for: %s", what)
		}
		time.Sleep(5 * time.Millisecond)
	}
}

func isClosed(session *terminalSession) bool {
	session.mutex.Lock()
	defer session.mutex.Unlock()
	return session.closed
}

// callTerminalAPI sends a request and returns the code and the sessions of the response.
func callTerminalAPI(t *testing.T, server *httptest.Server, method, path, username, body string) (int, []string) {
	t.Helper()
	request, err := http.NewRequest(method, server.URL+path+"?as="+username, strings.NewReader(body))
	if err != nil {
		t.Fatal(err)
	}
	request.Header.Set("Content-Type", "application/json")
	response, err := server.Client().Do(request)
	if err != nil {
		t.Fatal(err)
	}
	defer response.Body.Close()

	var result struct {
		Code int `json:"code"`
		Data struct {
			Sessions []struct {
				ID string `json:"id"`
			} `json:"sessions"`
		} `json:"data"`
	}
	if err := json.NewDecoder(response.Body).Decode(&result); err != nil {
		t.Fatalf("decode %s %s: %v", method, path, err)
	}
	ids := make([]string, 0, len(result.Data.Sessions))
	for _, session := range result.Data.Sessions {
		ids = append(ids, session.ID)
	}
	return result.Code, ids
}

func TestTerminalSessionsAreIsolatedPerUser(t *testing.T) {
	aliceSession := &terminalSession{ID: "alice-1", Username: "alice", CreatedAt: time.Unix(1, 0)}
	bobSession := &terminalSession{ID: "bob-1", Username: "bob", Name: "bob's", CreatedAt: time.Unix(2, 0)}
	// A session without a recorded owner belongs to administrators only.
	unowned := &terminalSession{ID: "unowned", CreatedAt: time.Unix(3, 0)}
	useTestTerminalSessions(t, aliceSession, bobSession, unowned)
	server, _ := newTerminalTestServer(t)

	if _, ids := callTerminalAPI(t, server, http.MethodGet, "/terminal/sessions", "alice", ""); !slices.Equal(ids, []string{"alice-1"}) {
		t.Fatalf("alice sees sessions %v, want only her own", ids)
	}
	for _, id := range []string{"bob-1", "unowned"} {
		if _, status, err := dialTerminal(server, "alice", id); err == nil || status != http.StatusNotFound {
			t.Fatalf("alice attaching to %s: status %d, err %v, want 404", id, status, err)
		}
		if code, _ := callTerminalAPI(t, server, http.MethodPost, "/terminal/sessions/"+id+"/rename", "alice", `{"name":"taken"}`); code == 0 {
			t.Fatalf("alice renamed %s", id)
		}
		if code, _ := callTerminalAPI(t, server, http.MethodDelete, "/terminal/sessions/"+id, "alice", ""); code == 0 {
			t.Fatalf("alice closed %s", id)
		}
	}
	if bobSession.getName() != "bob's" || terminalSessions.get("bob-1") == nil || bobSession.isAttached() {
		t.Fatal("alice changed a session of bob")
	}

	attachTerminal(t, server, "alice", "alice-1")
	if code, _ := callTerminalAPI(t, server, http.MethodPost, "/terminal/sessions/alice-1/rename", "alice", `{"name":"mine"}`); code != 0 || aliceSession.getName() != "mine" {
		t.Fatalf("alice could not rename her own session: code %d", code)
	}
	if code, _ := callTerminalAPI(t, server, http.MethodDelete, "/terminal/sessions/alice-1", "alice", ""); code != 0 || terminalSessions.get("alice-1") != nil {
		t.Fatalf("alice could not close her own session: code %d", code)
	}

	if _, ids := callTerminalAPI(t, server, http.MethodGet, "/terminal/sessions", "admin", ""); !slices.Equal(ids, []string{"bob-1", "unowned"}) {
		t.Fatalf("admin sees sessions %v, want all", ids)
	}
	attachTerminal(t, server, "admin", "bob-1")
	if code, _ := callTerminalAPI(t, server, http.MethodPost, "/terminal/sessions/bob-1/rename", "admin", `{"name":"seen"}`); code != 0 || bobSession.getName() != "seen" {
		t.Fatalf("admin could not rename a session: code %d", code)
	}
	if code, _ := callTerminalAPI(t, server, http.MethodDelete, "/terminal/sessions/bob-1", "admin", ""); code != 0 || terminalSessions.get("bob-1") != nil {
		t.Fatalf("admin could not close a session: code %d", code)
	}
}

func TestCloseUserTerminalSessionsEndsAttachedAndDetached(t *testing.T) {
	attached := &terminalSession{ID: "attached", Username: "alice"}
	detached := &terminalSession{ID: "detached", Username: "alice"}
	watched := &terminalSession{ID: "watched", Username: "alice"}
	other := &terminalSession{ID: "other", Username: "bob"}
	useTestTerminalSessions(t, attached, detached, watched, other)
	server, _ := newTerminalTestServer(t)
	alicePage := attachTerminal(t, server, "alice", "attached")
	adminPage := attachTerminal(t, server, "admin", "watched")

	CloseUserTerminalSessions("alice", middleware.SessionRevokedCloseCode)

	if sessions := terminalSessions.list(); len(sessions) != 1 || sessions[0] != other {
		t.Fatalf("%d sessions are still reachable, want only bob's", len(sessions))
	}
	expectCloseCode(t, alicePage, middleware.SessionRevokedCloseCode)
	// The administrator's own login is fine, so its page must not be told
	// otherwise.
	expectCloseCode(t, adminPage, terminalSessionEndedCode)
	waitForTerminal(t, "every shell of alice to end", func() bool {
		return isClosed(attached) && isClosed(detached) && isClosed(watched)
	})
	if isClosed(other) {
		t.Fatal("a session of bob was closed")
	}
}

func TestRevokedPageEndsOnlyItsOwnShell(t *testing.T) {
	aliceSession := &terminalSession{ID: "alice-1", Username: "alice"}
	bobSession := &terminalSession{ID: "bob-1", Username: "bob"}
	useTestTerminalSessions(t, aliceSession, bobSession)
	server, revoke := newTerminalTestServer(t)

	alicePage := attachTerminal(t, server, "alice", "alice-1")
	revoke("alice")
	expectCloseCode(t, alicePage, middleware.SessionRevokedCloseCode)
	waitForTerminal(t, "the shell of the revoked owner to end", func() bool { return isClosed(aliceSession) })

	adminPage := attachTerminal(t, server, "admin", "bob-1")
	revoke("admin")
	expectCloseCode(t, adminPage, middleware.SessionRevokedCloseCode)
	waitForTerminal(t, "the administrator's page to detach", func() bool { return !bobSession.isAttached() })
	if terminalSessions.get("bob-1") == nil || isClosed(bobSession) {
		t.Fatal("revoking an administrator ended the shell of another account")
	}
}

// A login revoked while its page is still connecting must not leave a shell
// behind, whichever step notices it.
func TestPageRevokedBeforeAttachingLeavesNoShell(t *testing.T) {
	session := &terminalSession{ID: "alice-1", Username: "alice"}
	useTestTerminalSessions(t, session)
	server, revoke := newTerminalTestServer(t)
	revoke("alice")

	connection, _, err := dialTerminal(server, "alice", "alice-1")
	if err == nil {
		defer connection.Close()
	}
	waitForTerminal(t, "the shell to end", func() bool { return isClosed(session) })
}
