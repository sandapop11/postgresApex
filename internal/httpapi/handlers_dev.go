package httpapi

import (
	"fmt"
	"net/http"
	"strings"
	"sync"
	"time"
)

// DevEvents fans dev-mode events out to Server-Sent Events clients of
// GET /api/dev/events: `apx dev` publishes "reload" after re-importing the
// app and "error" (the import message) when an import fails.
type DevEvents struct {
	mu   sync.Mutex
	subs map[chan devEvent]struct{}
}

type devEvent struct{ name, data string }

func NewDevEvents() *DevEvents {
	return &DevEvents{subs: map[chan devEvent]struct{}{}}
}

// Publish sends an event to every connected client. It never blocks: a
// client that is too far behind misses the event.
func (d *DevEvents) Publish(name, data string) {
	d.mu.Lock()
	defer d.mu.Unlock()
	for ch := range d.subs {
		select {
		case ch <- devEvent{name, data}:
		default:
		}
	}
}

func (d *DevEvents) subscribe() (<-chan devEvent, func()) {
	ch := make(chan devEvent, 16)
	d.mu.Lock()
	d.subs[ch] = struct{}{}
	d.mu.Unlock()
	return ch, func() {
		d.mu.Lock()
		delete(d.subs, ch)
		d.mu.Unlock()
	}
}

// devKeepAlive is how often an idle stream gets a comment line, so proxies
// and browsers keep it open.
const devKeepAlive = 25 * time.Second

// handleDevEvents streams DevEvents as text/event-stream. Registered only
// in dev mode with a hub; it needs no session (it carries no data, only
// "reload" and import error messages of the developer's own files).
func (s *server) handleDevEvents(w http.ResponseWriter, r *http.Request) {
	rc := http.NewResponseController(w)
	// The server's read/write timeouts would cut a long-lived stream.
	_ = rc.SetReadDeadline(time.Time{})
	_ = rc.SetWriteDeadline(time.Time{})

	events, unsubscribe := s.DevEvents.subscribe()
	defer unsubscribe()

	h := w.Header()
	h.Set("Content-Type", "text/event-stream")
	h.Set("Cache-Control", "no-store")
	h.Set("X-Accel-Buffering", "no")
	w.WriteHeader(http.StatusOK)
	if _, err := fmt.Fprint(w, ": connected\n\n"); err != nil || rc.Flush() != nil {
		return
	}

	tick := time.NewTicker(devKeepAlive)
	defer tick.Stop()
	for {
		var msg string
		select {
		case <-r.Context().Done():
			return
		case <-tick.C:
			msg = ": ping\n\n"
		case ev := <-events:
			var b strings.Builder
			b.WriteString("event: " + ev.name + "\n")
			for _, line := range strings.Split(strings.ReplaceAll(ev.data, "\r\n", "\n"), "\n") {
				b.WriteString("data: " + line + "\n")
			}
			b.WriteString("\n")
			msg = b.String()
		}
		if _, err := fmt.Fprint(w, msg); err != nil || rc.Flush() != nil {
			return
		}
	}
}
