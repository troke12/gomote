package main

import (
	"crypto/rand"
	"encoding/hex"
	"sync"
	"time"
)

// ticketTTL — how long a WebSocket ticket stays valid.
const ticketTTL = 30 * time.Second

// ticketStore hands out short-lived, single-use tickets so WebView
// clients (which cannot set an Authorization header on WebSocket)
// can still authenticate without putting the bearer token in a URL.
type ticketStore struct {
	mu sync.Mutex
	m  map[string]time.Time
}

func newTicketStore() *ticketStore {
	return &ticketStore{m: map[string]time.Time{}}
}

func (t *ticketStore) issue() (string, time.Duration) {
	b := make([]byte, 16)
	_, _ = rand.Read(b)
	tk := hex.EncodeToString(b)
	t.mu.Lock()
	t.m[tk] = time.Now().Add(ticketTTL)
	t.mu.Unlock()
	return tk, ticketTTL
}

// consume validates and burns a ticket.
func (t *ticketStore) consume(tk string) bool {
	if tk == "" {
		return false
	}
	t.mu.Lock()
	defer t.mu.Unlock()
	exp, ok := t.m[tk]
	delete(t.m, tk)
	return ok && time.Now().Before(exp)
}
