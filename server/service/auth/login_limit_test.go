package auth

import (
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"NanoKVM-Server/authn"
	"NanoKVM-Server/config"
	"NanoKVM-Server/middleware"

	"github.com/gin-gonic/gin"
)

type loginResult struct {
	Code int
	Msg  string
	Data *struct{ RetryAfter int }

	knownClient *http.Cookie
}

type loginTester struct {
	t       *testing.T
	store   *authn.Store
	handler http.Handler
}

func newLoginTester(t *testing.T) *loginTester {
	t.Helper()
	gin.SetMode(gin.TestMode)
	store := authn.NewStore(filepath.Join(t.TempDir(), "pwd"))
	t.Cleanup(useTestStore(store))

	security, throttle, updater := config.GetInstance().Security, logins, systemPasswordUpdater
	delay, queueTimeout := failedLoginDelay, loginQueueTimeout
	config.GetInstance().Security = config.Security{LoginLockoutDuration: 300, LoginMaxFailures: 5}
	failedLoginDelay, loginQueueTimeout = 0, 10*time.Minute
	logins, _ = newTestThrottle() // time stands still
	systemPasswordUpdater = func(string) error { return errors.New("not in a test") }
	t.Cleanup(func() {
		config.GetInstance().Security = security
		logins, systemPasswordUpdater = throttle, updater
		failedLoginDelay, loginQueueTimeout = delay, queueTimeout
	})

	service := NewService()
	router := gin.New()
	router.POST(knownClientPath, service.Login)
	router.Group("/").Use(middleware.CheckToken()).POST("/password", service.ChangePassword)
	return &loginTester{t, store, router}
}

func (l *loginTester) login(address, username, password string, change ...func(*http.Request)) loginResult {
	l.t.Helper()
	request := jsonRequest(http.MethodPost, knownClientPath, map[string]any{
		"username": username, "password": encryptForRequest(password),
	})
	request.RemoteAddr = address + ":40000"
	for _, apply := range change {
		apply(request)
	}
	recorder := httptest.NewRecorder()
	l.handler.ServeHTTP(recorder, request)

	var result loginResult
	if err := json.Unmarshal(recorder.Body.Bytes(), &result); err != nil {
		l.t.Errorf("decode %q: %v", recorder.Body, err)
	}
	result.knownClient = findKnownClientCookie(recorder)
	return result
}

func findKnownClientCookie(recorder *httptest.ResponseRecorder) *http.Cookie {
	for _, cookie := range recorder.Result().Cookies() {
		if cookie.Name == knownClientCookie {
			return cookie
		}
	}
	return nil
}

func withCookie(cookie *http.Cookie) func(*http.Request) {
	return func(request *http.Request) {
		request.AddCookie(&http.Cookie{Name: cookie.Name, Value: cookie.Value})
	}
}

func (l *loginTester) want(code int, result loginResult) loginResult {
	l.t.Helper()
	if result.Code != code {
		l.t.Fatalf("login = %+v, want code %d", result, code)
	}
	return result
}

func (l *loginTester) lockOut(address, username string, change ...func(*http.Request)) {
	l.t.Helper()
	for range 5 {
		l.want(-2, l.login(address, username, "wrong-password", change...))
	}
	l.want(-5, l.login(address, username, "wrong-password", change...))
}

func TestFailedLoginsLockOutTheAddress(t *testing.T) {
	l := newLoginTester(t)
	forwardedFor := func(address string) func(*http.Request) {
		return func(request *http.Request) {
			request.Header.Set("X-Forwarded-For", address)
			request.Header.Set("X-Real-Ip", address)
		}
	}
	for _, address := range []string{"1", "2", "3", "4", "5"} {
		l.want(-2, l.login("192.0.2.1", "admin", "wrong-password", forwardedFor("198.51.100."+address)))
	}
	result := l.want(-5, l.login("192.0.2.1", "admin", "admin", forwardedFor("198.51.100.6")))
	if result.Data == nil || result.Data.RetryAfter != 300 {
		t.Fatalf("unexpected wait: %+v", result.Data)
	}
	if !strings.Contains(result.Msg, "try again in") {
		t.Fatalf("unhelpful message: %q", result.Msg)
	}
	l.want(0, l.login("192.0.2.2", "admin", "admin"))
}

func TestThrottlingDoesNotRevealAccounts(t *testing.T) {
	l := newLoginTester(t)
	for _, username := range []string{"admin", "nobody"} {
		for index := range 10 {
			address := []string{"192.0.2.1", "192.0.2.2"}[index/5]
			l.want(-2, l.login(address, username, "wrong-password"))
		}
		result := l.want(-5, l.login("192.0.2.3", username, "wrong-password"))
		if result.Data.RetryAfter != 1 {
			t.Fatalf("%s: wait = %d, want 1", username, result.Data.RetryAfter)
		}
		logins.sources = map[string]*loginRecord{}
	}
}

func TestParallelGuessesShareOneLimit(t *testing.T) {
	l := newLoginTester(t)
	var workers sync.WaitGroup
	results := make(chan int, 40)
	for range cap(results) {
		workers.Add(1)
		go func() {
			defer workers.Done()
			results <- l.login("192.0.2.1", "admin", "wrong-password").Code
		}()
	}
	workers.Wait()
	close(results)
	checked := 0
	for code := range results {
		if code == -2 {
			checked++
		} else if code != -5 {
			t.Errorf("unexpected code %d", code)
		}
	}
	if checked != 5 {
		t.Fatalf("%d passwords were checked, want 5", checked)
	}
}

func TestKnownClientIsNotLockedOutByOthers(t *testing.T) {
	l := newLoginTester(t)
	if err := l.store.Create("alice", "alice-password", authn.RoleUser); err != nil {
		t.Fatal(err)
	}
	const shared = "192.0.2.1"
	cookie := l.want(0, l.login(shared, "admin", "admin")).knownClient
	if cookie == nil || !cookie.HttpOnly || cookie.SameSite != http.SameSiteStrictMode || cookie.Path != knownClientPath {
		t.Fatalf("unexpected cookie: %+v", cookie)
	}
	for _, address := range []string{shared, "192.0.2.2", "192.0.2.3"} {
		for range 5 {
			l.login(address, "admin", "wrong-password")
		}
	}
	l.want(-5, l.login(shared, "admin", "admin"))
	l.want(0, l.login(shared, "admin", "admin", withCookie(cookie)))

	// The cookie counts for the account it came from, and only unchanged.
	l.want(-5, l.login(shared, "alice", "alice-password", withCookie(cookie)))
	for _, value := range []string{"", ".", "AAAA.AAAA", "AAAAAAAAAAAAAAAAAAAAAA", "A" + cookie.Value, cookie.Value + "A"} {
		forged := *cookie
		forged.Value = value
		l.want(-5, l.login(shared, "admin", "admin", withCookie(&forged)))
		l.want(-5, l.login(shared, "nobody", "admin", withCookie(&forged)))
	}

	// It does not make guessing free.
	l.lockOut(shared, "admin", withCookie(cookie))
	l.want(-5, l.login(shared, "admin", "admin", withCookie(cookie)))
}

// Browsers let no HTTP answer replace the cookie of an HTTPS login, and do not
// send that one over HTTP.
func TestClientStaysKnownAfterHTTPSWasTurnedOff(t *testing.T) {
	l := newLoginTester(t)
	recorder := httptest.NewRecorder()
	request := jsonRequest(http.MethodPost, knownClientPath, map[string]any{"username": "admin", "password": encryptForRequest("admin")})
	l.handler.ServeHTTP(recorder, request)
	var kept *http.Cookie
	for _, cookie := range recorder.Result().Cookies() {
		if cookie.Path == knownClientPath && cookie.Name != knownClientCookie {
			kept = cookie
		}
	}
	if kept == nil {
		t.Fatal("a login over HTTP leaves the browser without a cookie it accepts")
	}

	l.lockOut("192.0.2.1", "admin")
	l.want(0, l.login("192.0.2.1", "admin", "admin", withCookie(kept)))
}

func TestPasswordChangeReplacesTheKnownClientCookie(t *testing.T) {
	l := newLoginTester(t)
	if err := l.store.Create("alice", "alice-password", authn.RoleUser); err != nil {
		t.Fatal(err)
	}
	const address = "192.0.2.1"
	old := l.want(0, l.login(address, "alice", "alice-password")).knownClient

	user, err := l.store.Get("alice")
	if err != nil {
		t.Fatal(err)
	}
	token, err := middleware.GenerateJWT(user.Username, user.TokenVersion)
	if err != nil {
		t.Fatal(err)
	}
	recorder := requestJSONRecorder(l.handler, http.MethodPost, "/password", map[string]any{
		"currentPassword": encryptForRequest("alice-password"),
		"password":        encryptForRequest("new-password"),
	}, &http.Cookie{Name: middleware.CookieName, Value: token})
	current := findKnownClientCookie(recorder)
	if current == nil {
		t.Fatalf("no new cookie after a password change: %s", recorder.Body)
	}

	l.lockOut(address, "admin")
	l.want(-5, l.login(address, "alice", "new-password", withCookie(old)))
	l.want(0, l.login(address, "alice", "new-password", withCookie(current)))
}

// The reset button is pressed after the password was forgotten, so usually after
// too many failed logins. kvm_system replaces or removes the account file.
func TestResetButtonEndsLockout(t *testing.T) {
	const address = "192.0.2.1"
	for name, reset := range map[string]struct{ content, password string }{
		"password on the screen": {`{"username":"admin","password":"$2a$10$abcdefghijklmnopqrstuuU2R8Z9ShA.97CdxGg/Ap1quK6kEhZCy"}`, "cdfh-jkmp-rtwx-y234"},
		"default login":          {"", "admin"},
	} {
		t.Run(name, func(t *testing.T) {
			l := newLoginTester(t)
			path := filepath.Join(t.TempDir(), "pwd")
			authn.DefaultStore = authn.NewStore(path) // newLoginTester puts it back
			if _, err := authn.DefaultStore.SetPassword("admin", "forgotten-password"); err != nil {
				t.Fatal(err)
			}
			l.lockOut(address, "admin")

			err := os.Remove(path)
			if err == nil && reset.content != "" {
				err = os.WriteFile(path, []byte(reset.content), 0o600)
			}
			if err != nil {
				t.Fatal(err)
			}
			l.want(0, l.login(address, "admin", reset.password))
			l.lockOut(address, "admin")
		})
	}
}
