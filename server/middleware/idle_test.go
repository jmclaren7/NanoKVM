package middleware

import (
	"math"
	"net/http"
	"path/filepath"
	"testing"
	"time"

	"NanoKVM-Server/authn"
	"NanoKVM-Server/config"

	"github.com/gin-gonic/gin"
)

const testIdleTimeout = 3600

// pretendIdle moves the last use of every login into the past.
func (t *loginTracker) pretendIdle(duration time.Duration) {
	t.mutex.Lock()
	defer t.mutex.Unlock()
	t.started = t.started.Add(-duration)
	for _, login := range t.logins {
		login.lastUse = login.lastUse.Add(-duration)
	}
}

func useTestLogins(t *testing.T, timeout int64) *loginTracker {
	t.Helper()
	gin.SetMode(gin.TestMode)
	store := authn.NewStore(filepath.Join(t.TempDir(), "pwd"))
	if _, ok, err := store.Authenticate("admin", "admin"); err != nil || !ok {
		t.Fatalf("default login: ok=%v err=%v", ok, err)
	}
	// An account that still has the default password reaches no test route.
	if _, err := store.SetPassword("admin", "admin-password"); err != nil {
		t.Fatal(err)
	}
	restore := useTestAuthStore(t, store)
	conf := config.GetInstance()
	originalTimeout, originalLogins := conf.JWT.IdleTimeout, activeLogins
	conf.JWT.IdleTimeout = timeout
	activeLogins = newLoginTracker()
	t.Cleanup(func() {
		conf.JWT.IdleTimeout, activeLogins = originalTimeout, originalLogins
		restore()
	})
	return activeLogins
}

func newTestToken(t *testing.T) string {
	t.Helper()
	admin, err := authn.DefaultStore.Get("admin")
	if err != nil {
		t.Fatal(err)
	}
	token, err := GenerateJWT(admin.Username, admin.TokenVersion)
	if err != nil {
		t.Fatal(err)
	}
	return token
}

func TestIdleLoginExpires(t *testing.T) {
	logins := useTestLogins(t, testIdleTimeout)
	router := gin.New()
	router.GET("/", CheckToken(), func(c *gin.Context) { c.Status(http.StatusNoContent) })

	idle := newTestToken(t)
	for range 3 {
		// Every request starts the timeout again.
		logins.pretendIdle(50 * time.Minute)
		if status := requestWithToken(router, "/", idle); status != http.StatusNoContent {
			t.Fatalf("used login: status = %d", status)
		}
	}

	logins.pretendIdle(61 * time.Minute)
	other := newTestToken(t) // drops the idle login from the table
	for range 2 {
		if status := requestWithToken(router, "/", idle); status != http.StatusUnauthorized {
			t.Fatalf("idle login: status = %d", status)
		}
	}
	if status := requestWithToken(router, "/", other); status != http.StatusNoContent {
		t.Fatalf("new login: status = %d", status)
	}
	if len(logins.logins) != 1 {
		t.Fatalf("%d logins in the table, want 1", len(logins.logins))
	}
}

func TestOpenConnectionIsNeverIdle(t *testing.T) {
	logins := useTestLogins(t, testIdleTimeout)
	opened, closing := make(chan struct{}), make(chan struct{})
	router := gin.New()
	router.GET("/api/ws", CheckToken(), func(c *gin.Context) {
		close(opened)
		<-closing
		if c.Request.Context().Err() != nil {
			c.Status(http.StatusGone)
			return
		}
		c.Status(http.StatusNoContent)
	})
	router.GET("/", CheckToken(), func(c *gin.Context) { c.Status(http.StatusNoContent) })

	token := newTestToken(t)
	console := make(chan int, 1)
	go func() { console <- requestWithToken(router, "/api/ws", token) }()
	<-opened

	logins.pretendIdle(72 * time.Hour)
	_ = newTestToken(t) // must not drop the login in use
	if status := requestWithToken(router, "/", token); status != http.StatusNoContent {
		t.Fatalf("request next to an open console: status = %d", status)
	}
	logins.pretendIdle(72 * time.Hour)
	close(closing)
	if status := <-console; status != http.StatusNoContent {
		t.Fatalf("open console was cut: status = %d", status)
	}

	// The timeout starts when the console closes.
	logins.pretendIdle(50 * time.Minute)
	if status := requestWithToken(router, "/", token); status != http.StatusNoContent {
		t.Fatalf("shortly after closing: status = %d", status)
	}
	logins.pretendIdle(61 * time.Minute)
	if status := requestWithToken(router, "/", token); status != http.StatusUnauthorized {
		t.Fatalf("long after closing: status = %d", status)
	}
}

func TestLoginFromBeforeARestart(t *testing.T) {
	useTestLogins(t, testIdleTimeout)
	router := gin.New()
	router.GET("/", CheckToken(), func(c *gin.Context) { c.Status(http.StatusNoContent) })
	first, second := newTestToken(t), newTestToken(t)

	activeLogins = newLoginTracker()
	if status := requestWithToken(router, "/", first); status != http.StatusNoContent {
		t.Fatalf("shortly after the restart: status = %d", status)
	}
	activeLogins.pretendIdle(61 * time.Minute)
	if status := requestWithToken(router, "/", second); status != http.StatusUnauthorized {
		t.Fatalf("unused since the restart: status = %d", status)
	}
}

func TestIdleTimeoutLimits(t *testing.T) {
	for _, timeout := range []int64{0, math.MaxInt64} {
		logins := useTestLogins(t, timeout)
		router := gin.New()
		router.GET("/", CheckToken(), func(c *gin.Context) { c.Status(http.StatusNoContent) })
		token := newTestToken(t)
		logins.pretendIdle(1000 * time.Hour)
		if status := requestWithToken(router, "/", token); status != http.StatusNoContent {
			t.Fatalf("timeout %d: status = %d", timeout, status)
		}
		if timeout == 0 && len(logins.logins) != 0 {
			t.Fatal("logins are tracked although the timeout is off")
		}
	}
}
