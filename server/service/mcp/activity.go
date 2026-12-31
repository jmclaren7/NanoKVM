package mcpservice

import (
	"context"
	"errors"
	"sync"
	"time"

	protocol "github.com/modelcontextprotocol/go-sdk/mcp"
	log "github.com/sirupsen/logrus"
)

const maxActivities = 100

// The results of an activity.
const (
	resultOK      = "ok"
	resultFailed  = "failed"
	resultRefused = "refused"
)

var errKeyRevoked = errors.New("the MCP API key was revoked")

// Activity is what a client did, as the settings page shows it: which tool it
// used, never what it typed. An activity that repeats at once is one entry, so an
// agent that takes a screenshot every second does not push out everything else.
type Activity struct {
	Time   time.Time // of the last one
	Count  int
	Client string // address
	Key    string // name; empty if the client was refused
	Tool   string // empty if the client was refused
	Result string
}

// activityLog keeps the latest activities in memory, oldest first.
type activityLog struct {
	mu      sync.Mutex
	entries []Activity
}

var activities activityLog

func (l *activityLog) add(entry Activity) {
	l.mu.Lock()
	defer l.mu.Unlock()

	entry.Count = 1
	if n := len(l.entries); n > 0 {
		last := l.entries[n-1]
		if last.Client == entry.Client && last.Key == entry.Key && last.Tool == entry.Tool && last.Result == entry.Result {
			entry.Count += last.Count
			l.entries[n-1] = entry
			return
		}
		if n == maxActivities {
			l.entries = append(l.entries[:0], l.entries[1:]...)
		}
	}
	l.entries = append(l.entries, entry)
}

// latest returns the activities, newest first.
func (l *activityLog) latest() []Activity {
	l.mu.Lock()
	defer l.mu.Unlock()

	result := make([]Activity, 0, len(l.entries))
	for i := len(l.entries) - 1; i >= 0; i-- {
		result = append(result, l.entries[i])
	}
	return result
}

// client is who sent a request. APIKeyMiddleware puts it into the context.
type client struct {
	address string
	key     Key
}

type clientContextKey struct{}

func clientFrom(ctx context.Context) client {
	who, _ := ctx.Value(clientContextKey{}).(client)
	return who
}

// activeCalls are the running tool calls, so that revoking a key can stop them.
// Typing a long text takes up to 30 seconds.
type activeCalls struct {
	mu      sync.Mutex
	next    uint64
	running map[uint64]activeCall
}

type activeCall struct {
	keyID  string
	cancel context.CancelCauseFunc
}

var calls activeCalls

func (a *activeCalls) begin(ctx context.Context, keyID string) (context.Context, func()) {
	ctx, cancel := context.WithCancelCause(ctx)

	a.mu.Lock()
	defer a.mu.Unlock()
	if a.running == nil {
		a.running = make(map[uint64]activeCall)
	}
	a.next++
	id := a.next
	a.running[id] = activeCall{keyID: keyID, cancel: cancel}

	return ctx, func() {
		cancel(nil)
		a.mu.Lock()
		defer a.mu.Unlock()
		delete(a.running, id)
	}
}

func (a *activeCalls) cancel(keyID string) {
	a.mu.Lock()
	defer a.mu.Unlock()
	for _, call := range a.running {
		if call.keyID == keyID {
			call.cancel(errKeyRevoked)
		}
	}
}

// recordTools records every tool call, and ends it when its key is revoked.
func recordTools(next protocol.MethodHandler) protocol.MethodHandler {
	return func(ctx context.Context, method string, request protocol.Request) (protocol.Result, error) {
		call, ok := request.(*protocol.CallToolRequest)
		if !ok {
			return next(ctx, method, request)
		}

		who := clientFrom(ctx)
		ctx, end := calls.begin(ctx, who.key.ID)
		defer end()
		// The key may have been revoked since it was checked, before the call was
		// known here.
		if cfg, err := loadConfig(); err != nil {
			return nil, err
		} else if !cfg.has(who.key.ID) {
			return nil, errKeyRevoked
		}

		started := time.Now()
		response, err := next(ctx, method, request)

		result := resultOK
		if outcome, ok := response.(*protocol.CallToolResult); err != nil || (ok && outcome != nil && outcome.IsError) {
			result = resultFailed
		}
		tool := toolName(call)
		activities.add(Activity{Time: time.Now(), Client: who.address, Key: who.key.Name, Tool: tool, Result: result})
		log.Infof("MCP: %s from %s with the key %q: %s after %d ms", tool, who.address, who.key.Name, result, time.Since(started).Milliseconds())
		return response, err
	}
}

// toolName does not repeat a name that is not one of ours.
func toolName(call *protocol.CallToolRequest) string {
	if call.Params != nil {
		switch name := call.Params.Name; name {
		case typeTextToolName, pressKeysToolName, moveMouseToolName, clickMouseToolName, scrollMouseToolName, screenshotToolName:
			return name
		}
	}
	return "unknown tool"
}
