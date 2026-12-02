package main

import (
	"crypto/rand"
	"encoding/hex"
	"sync"
	"time"
)

// Event is one device-level notification-worthy fact: Claude needs a
// permission, asks something, finished, or a PTY exited. Events are
// delivered over /ws/events and replayed by seq after a reconnect.
type Event struct {
	Seq          uint64     `json:"seq"`
	ID           string     `json:"id"`
	Kind         string     `json:"kind"`
	Device       string     `json:"device"`
	ClaudeID     string     `json:"claude_id,omitempty"`
	PtyID        string     `json:"pty_id,omitempty"`
	Cwd          string     `json:"cwd,omitempty"`
	Title        string     `json:"title,omitempty"`
	Body         string     `json:"body,omitempty"`
	Tool         string     `json:"tool,omitempty"`
	Command      string     `json:"command,omitempty"`
	Ref          string     `json:"ref,omitempty"` // resolved → original event id
	FilesChanged int        `json:"files_changed,omitempty"`
	Insertions   int        `json:"insertions,omitempty"`
	Deletions    int        `json:"deletions,omitempty"`
	DiffStat     string     `json:"diff_stat,omitempty"`
	CreatedAt    time.Time  `json:"created_at"`
	ExpiresAt    *time.Time `json:"expires_at,omitempty"`
}

// Event kinds.
const (
	evPermission = "permission"
	evQuestion   = "question"
	evFinished   = "finished"
	evExited     = "exited"
	evError      = "error"
	evResolved   = "resolved"
	evState      = "state"   // non-notifying: live session state changed
	evWaiting    = "waiting" // heuristic fallback when hooks are absent
)

const (
	eventRingSize  = 256
	eventSubBuffer = 128

	// approvalTTL bounds how long an Allow/Deny action is accepted.
	approvalTTL = 25 * time.Second
)

// EventHub assigns sequence numbers, keeps a ring buffer for replay and
// fans out to /ws/events subscribers.
type EventHub struct {
	mu       sync.Mutex
	device   string
	seq      uint64
	ring     []Event
	subs     map[uint64]chan Event
	nextSub  uint64
	resolved map[string]time.Time
}

func newEventHub(device string) *EventHub {
	return &EventHub{
		device:   device,
		ring:     make([]Event, 0, eventRingSize),
		subs:     map[uint64]chan Event{},
		resolved: map[string]time.Time{},
	}
}

// Publish fills defaults, assigns the next seq and fans out.
func (h *EventHub) Publish(e Event) Event {
	h.mu.Lock()
	defer h.mu.Unlock()

	h.seq++
	e.Seq = h.seq
	if e.ID == "" {
		e.ID = newEventID()
	}
	if e.Device == "" {
		e.Device = h.device
	}
	if e.CreatedAt.IsZero() {
		e.CreatedAt = time.Now().UTC()
	}

	h.ring = append(h.ring, e)
	if len(h.ring) > eventRingSize {
		h.ring = append([]Event(nil), h.ring[len(h.ring)-eventRingSize:]...)
	}
	if len(h.resolved) > 1024 {
		h.pruneResolved()
	}

	for _, ch := range h.subs {
		select {
		case ch <- e:
		default: // slow client: drop, seq gap tells it to resync
		}
	}
	return e
}

// Subscribe returns a channel preloaded with every event after `since`,
// followed by live events. Call cancel when the client goes away.
func (h *EventHub) Subscribe(since uint64) (<-chan Event, func()) {
	h.mu.Lock()
	defer h.mu.Unlock()

	ch := make(chan Event, eventRingSize+eventSubBuffer)
	for _, e := range h.ring {
		if e.Seq > since {
			ch <- e
		}
	}
	id := h.nextSub
	h.nextSub++
	h.subs[id] = ch

	return ch, func() {
		h.mu.Lock()
		delete(h.subs, id)
		h.mu.Unlock()
	}
}

// Since returns events newer than seq, oldest first.
func (h *EventHub) Since(seq uint64, limit int) []Event {
	h.mu.Lock()
	defer h.mu.Unlock()
	out := make([]Event, 0, len(h.ring))
	for _, e := range h.ring {
		if e.Seq > seq {
			out = append(out, e)
		}
	}
	if limit > 0 && len(out) > limit {
		out = out[len(out)-limit:]
	}
	return out
}

// Latest is the newest assigned sequence number.
func (h *EventHub) Latest() uint64 {
	h.mu.Lock()
	defer h.mu.Unlock()
	return h.seq
}

// Get looks an event up by id (ring window only).
func (h *EventHub) Get(id string) (Event, bool) {
	h.mu.Lock()
	defer h.mu.Unlock()
	for _, e := range h.ring {
		if e.ID == id {
			return e, true
		}
	}
	return Event{}, false
}

// Resolve marks an event answered. It is single-use: the second call
// returns false, which is what stops a double-tapped notification from
// sending two Enters.
func (h *EventHub) Resolve(id string) bool {
	h.mu.Lock()
	defer h.mu.Unlock()
	if _, used := h.resolved[id]; used {
		return false
	}
	if _, ok := h.findLocked(id); !ok {
		return false
	}
	h.resolved[id] = time.Now()
	return true
}

// Resolved reports whether an event was already answered.
func (h *EventHub) Resolved(id string) bool {
	h.mu.Lock()
	defer h.mu.Unlock()
	_, used := h.resolved[id]
	return used
}

func (h *EventHub) findLocked(id string) (Event, bool) {
	for _, e := range h.ring {
		if e.ID == id {
			return e, true
		}
	}
	return Event{}, false
}

// pruneResolved keeps the resolved set from growing without bound.
func (h *EventHub) pruneResolved() {
	cutoff := time.Now().Add(-time.Hour)
	for id, at := range h.resolved {
		if at.Before(cutoff) {
			delete(h.resolved, id)
		}
	}
}

func newEventID() string {
	b := make([]byte, 8)
	_, _ = rand.Read(b)
	return "evt_" + hex.EncodeToString(b)
}
