package mcpservice

import (
	"context"
	"net/http"
	"strconv"
	"strings"
	"sync"
	"time"

	"NanoKVM-Server/service/controlmode"

	"github.com/gin-gonic/gin"
	log "github.com/sirupsen/logrus"
)

const (
	refusalWindow     = time.Minute
	maxRefusals       = 10
	maxRefusalSources = 256
)

// refusals slows down clients that keep sending wrong keys, and keeps them from
// filling the log. A correct key always works: a key cannot be guessed (256 random
// bits), so locking an address out would only hit other clients behind it, such as
// a second program on the same computer.
type refusals struct {
	mu      sync.Mutex
	sources map[string]*refusalCount
}

type refusalCount struct {
	since time.Time
	count int
}

var refused refusals

// add counts a refused request. It returns how many there were from this address in
// the current window and, if that is too many, when the window ends.
func (r *refusals) add(address string, now time.Time) (int, time.Duration) {
	r.mu.Lock()
	defer r.mu.Unlock()

	source := r.sources[address]
	if source == nil || now.Sub(source.since) >= refusalWindow {
		if source == nil && len(r.sources) >= maxRefusalSources {
			for other, entry := range r.sources {
				if now.Sub(entry.since) >= refusalWindow {
					delete(r.sources, other)
				}
			}
			if len(r.sources) >= maxRefusalSources {
				return maxRefusals + 2, refusalWindow
			}
		}
		if r.sources == nil {
			r.sources = make(map[string]*refusalCount)
		}
		source = &refusalCount{since: now}
		r.sources[address] = source
	}
	source.count++
	if source.count <= maxRefusals {
		return source.count, 0
	}
	return source.count, refusalWindow - now.Sub(source.since)
}

func APIKeyMiddleware(control *controlmode.Manager) gin.HandlerFunc {
	if control == nil {
		control = controlmode.GetManager()
	}
	return func(c *gin.Context) {
		if err := control.Require(controlmode.ModeMCP); err != nil {
			c.JSON(http.StatusForbidden, gin.H{"error": "MCP service is disabled"})
			c.Abort()
			return
		}

		cfg, err := loadConfig()
		if err != nil {
			log.Errorf("failed to load MCP config for authentication: %v", err)
			c.JSON(http.StatusInternalServerError, gin.H{"error": "MCP auth unavailable"})
			c.Abort()
			return
		}
		token, _ := extractBearer(c.GetHeader("Authorization"))
		key, ok := cfg.find(token)
		if !ok {
			refuse(c, "invalid MCP API key")
			return
		}
		if key.expired(time.Now()) {
			refuse(c, errKeyExpired.Error())
			return
		}

		who := client{address: c.RemoteIP(), key: key}
		c.Request = c.Request.WithContext(context.WithValue(c.Request.Context(), clientContextKey{}, who))
		c.Next()
	}
}

func refuse(c *gin.Context, reason string) {
	address := c.RemoteIP()
	now := time.Now()
	activities.add(Activity{Time: now, Client: address, Result: resultRefused})

	count, wait := refused.add(address, now)
	switch count {
	case 1:
		log.Warnf("MCP: refused a request from %s: %s", address, reason)
	case maxRefusals + 1:
		log.Warnf("MCP: refused %d requests from %s within a minute, no longer logging them for now", count, address)
	}

	status := http.StatusUnauthorized
	if wait > 0 {
		status = http.StatusTooManyRequests
		c.Header("Retry-After", strconv.Itoa(int(wait/time.Second)+1))
	}
	c.JSON(status, gin.H{"error": reason})
	c.Abort()
}

func extractBearer(header string) (string, bool) {
	const prefix = "Bearer "
	if !strings.HasPrefix(header, prefix) {
		return "", false
	}

	token := strings.TrimSpace(strings.TrimPrefix(header, prefix))
	return token, token != ""
}
