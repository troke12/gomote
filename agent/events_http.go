package main

import (
	"io"
	"net/http"
	"strconv"
	"sync"
	"time"
)

// handleEventSocket streams device-level events to the Android service.
// Auth is the same as the session socket: bearer header or single-use
// ticket. `since` replays everything the client missed.
func handleEventSocket(w http.ResponseWriter, r *http.Request) {
	if !wsAuthorized(r) {
		http.Error(w, "unauthorized", http.StatusUnauthorized)
		return
	}
	since, _ := strconv.ParseUint(r.URL.Query().Get("since"), 10, 64)

	conn, err := upgrader.Upgrade(w, r, nil)
	if err != nil {
		return
	}
	defer conn.Close()

	ch, cancel := eventHub.Subscribe(since)
	defer cancel()

	if err := conn.WriteJSON(map[string]any{
		"type": "hello",
		"seq":  eventHub.Latest(),
	}); err != nil {
		return
	}

	// Read loop: detects disconnects and answers pings.
	done := make(chan struct{})
	go func() {
		defer close(done)
		for {
			if _, _, err := conn.ReadMessage(); err != nil {
				return
			}
		}
	}()

	for {
		select {
		case ev := <-ch:
			if err := conn.WriteJSON(ev); err != nil {
				return
			}
		case <-done:
			return
		}
	}
}

// GET /api/events?since=&limit= — REST fallback when the socket is blocked.
func handleEvents(w http.ResponseWriter, r *http.Request) {
	since, _ := strconv.ParseUint(r.URL.Query().Get("since"), 10, 64)
	limit, _ := strconv.Atoi(r.URL.Query().Get("limit"))
	list := eventHub.Since(since, limit)
	if list == nil {
		list = []Event{}
	}
	writeJSON(w, list)
}

// postLimit throttles low-priority notifications per session.
type postLimit struct {
	mu   sync.Mutex
	last map[string]time.Time
}

func newPostLimit() *postLimit { return &postLimit{last: map[string]time.Time{}} }

func (l *postLimit) allow(key string, window time.Duration) bool {
	if key == "" {
		return true
	}
	l.mu.Lock()
	defer l.mu.Unlock()
	now := time.Now()
	if t, ok := l.last[key]; ok && now.Sub(t) < window {
		return false
	}
	l.last[key] = now
	return true
}

// hookBodyLimit caps what a hook may send.
const hookBodyLimit = 256 << 10

// readLimited reads a request body with a hard cap.
func readLimited(r *http.Request) ([]byte, error) {
	return io.ReadAll(io.LimitReader(r.Body, hookBodyLimit))
}
