package main

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/gorilla/websocket"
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

func TestEventSocketAuthAndReplay(t *testing.T) {
	oldHub, oldToken := eventHub, authToken
	eventHub, authToken = newEventHub("dev"), "test-token"
	defer func() { eventHub, authToken = oldHub, oldToken }()

	first := eventHub.Publish(Event{Kind: evFinished, Body: "ready"})

	srv := httptest.NewServer(http.HandlerFunc(handleEventSocket))
	defer srv.Close()

	resp, err := http.Get(srv.URL)
	if err != nil {
		t.Fatal(err)
	}
	resp.Body.Close()
	if resp.StatusCode != http.StatusUnauthorized {
		t.Fatalf("unauthenticated status = %d", resp.StatusCode)
	}

	header := http.Header{"Authorization": []string{"Bearer test-token"}}
	conn, _, err := websocket.DefaultDialer.Dial(
		"ws"+strings.TrimPrefix(srv.URL, "http")+"?since=0", header,
	)
	if err != nil {
		t.Fatalf("dial: %v", err)
	}
	defer conn.Close()

	var hello struct {
		Type string `json:"type"`
		Seq  uint64 `json:"seq"`
	}
	if err := conn.ReadJSON(&hello); err != nil {
		t.Fatalf("hello: %v", err)
	}
	if hello.Type != "hello" || hello.Seq != first.Seq {
		t.Fatalf("hello = %+v", hello)
	}

	var replay Event
	if err := conn.ReadJSON(&replay); err != nil {
		t.Fatalf("replay: %v", err)
	}
	if replay.ID != first.ID || replay.Body != "ready" {
		t.Fatalf("replay = %+v", replay)
	}

	live := eventHub.Publish(Event{Kind: evQuestion, Body: "need input"})
	var pushed Event
	if err := conn.ReadJSON(&pushed); err != nil {
		t.Fatalf("live: %v", err)
	}
	if pushed.ID != live.ID {
		t.Fatalf("live = %+v", pushed)
	}
}

func TestHookHTTPPublishesEvent(t *testing.T) {
	oldHub, oldManager := eventHub, manager
	eventHub, manager = newEventHub("dev"), nil
	defer func() { eventHub, manager = oldHub, oldManager }()

	srv := httptest.NewServer(http.HandlerFunc(handleHook))
	defer srv.Close()

	body := `{"session_id":"c1","cwd":"/home/ocy/gomote","message":"Claude needs your permission to use Bash"}`
	resp, err := http.Post(srv.URL+"?kind=notify", "application/json", strings.NewReader(body))
	if err != nil {
		t.Fatal(err)
	}
	resp.Body.Close()
	if resp.StatusCode != http.StatusNoContent {
		t.Fatalf("status = %d", resp.StatusCode)
	}

	list := eventHub.Since(0, 0)
	if len(list) != 1 {
		t.Fatalf("events = %d", len(list))
	}
	if list[0].Kind != evPermission || list[0].Title != "gomote" {
		t.Fatalf("event = %+v", list[0])
	}

	// A malformed payload must still answer 204 and publish nothing.
	resp, err = http.Post(srv.URL+"?kind=notify", "application/json", strings.NewReader("not json"))
	if err != nil {
		t.Fatal(err)
	}
	resp.Body.Close()
	if resp.StatusCode != http.StatusNoContent {
		t.Fatalf("bad payload status = %d", resp.StatusCode)
	}
	if n := len(eventHub.Since(0, 0)); n != 1 {
		t.Fatalf("malformed payload published %d events", n)
	}
}
