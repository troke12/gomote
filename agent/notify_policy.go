package main

import (
	"sync"
	"time"
)

type notifyPolicy struct {
	mu        sync.Mutex
	finished  map[string]time.Time
	tokens    []time.Time
	suppressed int
}

func newNotifyPolicy() *notifyPolicy {
	return &notifyPolicy{finished: map[string]time.Time{}}
}

func (p *notifyPolicy) allowFinished(sessionKey string, now time.Time) (ok bool, folded int) {
	if sessionKey == "" {
		sessionKey = "unknown"
	}
	p.mu.Lock()
	defer p.mu.Unlock()
	if t, ok2 := p.finished[sessionKey]; ok2 && now.Sub(t) < 30*time.Second {
		p.suppressed++
		return false, 0
	}
	cutoff := now.Add(-time.Minute)
	kept := p.tokens[:0]
	for _, t := range p.tokens {
		if t.After(cutoff) {
			kept = append(kept, t)
		}
	}
	p.tokens = kept
	if len(p.tokens) >= 5 {
		p.suppressed++
		return false, 0
	}
	p.finished[sessionKey] = now
	p.tokens = append(p.tokens, now)
	if p.suppressed > 0 {
		folded = p.suppressed
		p.suppressed = 0
	}
	return true, folded
}

func (p *notifyPolicy) foldSuppressed() int {
	p.mu.Lock()
	defer p.mu.Unlock()
	n := p.suppressed
	p.suppressed = 0
	return n
}
