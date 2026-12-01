package main

import (
	"testing"
	"time"
)

func TestEventHubSeqReplayAndResolve(t *testing.T) {
	h := newEventHub("wsl-desktop")

	a := h.Publish(Event{Kind: evQuestion, Body: "first"})
	b := h.Publish(Event{Kind: evFinished, Body: "second"})
	if a.Seq != 1 || b.Seq != 2 {
		t.Fatalf("seq: %d %d", a.Seq, b.Seq)
	}
	if a.Device != "wsl-desktop" || a.ID == "" || a.CreatedAt.IsZero() {
		t.Fatalf("defaults not applied: %+v", a)
	}

	ch, cancel := h.Subscribe(0)
	defer cancel()
	if got := <-ch; got.ID != a.ID {
		t.Fatalf("replay order: %q", got.Body)
	}
	if got := <-ch; got.ID != b.ID {
		t.Fatalf("replay order: %q", got.Body)
	}

	live := h.Publish(Event{Kind: evQuestion})
	if got := <-ch; got.ID != live.ID {
		t.Fatal("live event not delivered")
	}

	if !h.Resolve(a.ID) {
		t.Fatal("first resolve must succeed")
	}
	if h.Resolve(a.ID) {
		t.Fatal("second resolve must fail")
	}
	if h.Resolve("evt_missing") {
		t.Fatal("unknown event must not resolve")
	}

	if got := h.Since(1, 0); len(got) != 2 || got[0].ID != b.ID {
		t.Fatalf("since: %+v", got)
	}
	if h.Latest() != 3 {
		t.Fatalf("latest = %d", h.Latest())
	}
}

func TestEventHubRingTrims(t *testing.T) {
	h := newEventHub("dev")
	for i := 0; i < eventRingSize+40; i++ {
		h.Publish(Event{Kind: evFinished})
	}
	all := h.Since(0, 0)
	if len(all) != eventRingSize {
		t.Fatalf("ring size = %d, want %d", len(all), eventRingSize)
	}
	if all[0].Seq <= 40 {
		t.Fatalf("oldest seq = %d, expected trimmed window", all[0].Seq)
	}
}

func TestPostLimit(t *testing.T) {
	l := newPostLimit()
	if !l.allow("s", time.Minute) {
		t.Fatal("first must pass")
	}
	if l.allow("s", time.Minute) {
		t.Fatal("second within window must drop")
	}
	if !l.allow("other", time.Minute) {
		t.Fatal("different key must pass")
	}
	if !l.allow("", 0) {
		t.Fatal("empty key must always pass")
	}
}
