package ws

import (
	"sync"

	log "github.com/sirupsen/logrus"
)

// statusQueue holds the statuses a client has not been sent yet, only the
// newest one for each key. Broadcasts go through it so that a client which
// stopped reading delays its own statuses and nobody else's.
type statusQueue struct {
	mutex   sync.Mutex
	keys    []string
	pending map[string]Message
	sending bool
	closed  bool
}

// add queues a status and reports whether the caller has to start a sender.
func (q *statusQueue) add(key string, message Message) bool {
	q.mutex.Lock()
	defer q.mutex.Unlock()

	if q.closed {
		return false
	}
	if q.pending == nil {
		q.pending = make(map[string]Message)
	}
	if _, queued := q.pending[key]; !queued {
		q.keys = append(q.keys, key)
	}
	q.pending[key] = message

	if q.sending {
		return false
	}
	q.sending = true
	return true
}

// take returns the next status. When there is none the sender has to stop, and
// the next add asks for a new one.
func (q *statusQueue) take() (Message, bool) {
	q.mutex.Lock()
	defer q.mutex.Unlock()

	if q.closed || len(q.keys) == 0 {
		q.sending = false
		return Message{}, false
	}

	key := q.keys[0]
	q.keys = q.keys[1:]
	message := q.pending[key]
	delete(q.pending, key)
	return message, true
}

func (q *statusQueue) close() {
	q.mutex.Lock()
	defer q.mutex.Unlock()
	q.closed = true
}

// enqueueStatus sends a status without waiting for the client. A newer status
// with the same key replaces one that is still waiting.
func (c *Client) enqueueStatus(key string, event string, data string) {
	if c.statuses.add(key, Message{Type: event, Data: data}) {
		go c.sendStatuses()
	}
}

func (c *Client) sendStatuses() {
	for {
		message, ok := c.statuses.take()
		if !ok {
			return
		}
		if err := c.Write(message.Type, message.Data); err != nil {
			log.Errorf("failed to send %s: %s", message.Type, err)
			// The websocket cannot be written to again after a failed write.
			// Closing it lets the client reconnect.
			c.statuses.close()
			_ = c.ws.Close()
			return
		}
	}
}
