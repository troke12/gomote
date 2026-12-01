package main

import (
	"net/http"
	"strconv"
	"strings"

	"github.com/gorilla/websocket"
)

var upgrader = websocket.Upgrader{
	CheckOrigin: func(r *http.Request) bool { return true },
}

// handleWebSocket upgrades to a WebSocket and bridges both directions:
// session PTY output → client, client keystrokes → session PTY input.
//
// Auth: either a bearer header (REST clients) or a single-use ticket
// from POST /api/ws-ticket (WebView clients, which cannot set headers).
func handleWebSocket(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	if !wsAuthorized(r) {
		http.Error(w, "unauthorized", http.StatusUnauthorized)
		return
	}
	ch, err := manager.Subscribe(id)
	if err != nil {
		http.Error(w, err.Error(), http.StatusNotFound)
		return
	}
	conn, err := upgrader.Upgrade(w, r, nil)
	if err != nil {
		return
	}
	done := make(chan struct{})
	defer close(done)
	defer conn.Close()
	defer manager.Unsubscribe(id, ch)

	// output pump: PTY output → WebSocket client
	go func() {
		for {
			select {
			case msg := <-ch:
				if conn.WriteMessage(websocket.TextMessage, msg) != nil {
					return
				}
			case <-done:
				return
			}
		}
	}()

	// input pump: WebSocket client → PTY
	for {
		_, data, err := conn.ReadMessage()
		if err != nil {
			return
		}
		if handleControlFrame(id, string(data)) {
			continue
		}
		if err := manager.Write(id, data); err != nil {
			return
		}
	}
}

// wsAuthorized accepts a valid bearer header or a fresh ticket.
func wsAuthorized(r *http.Request) bool {
	if bearerOK(r) {
		return true
	}
	return tickets.consume(r.URL.Query().Get("ticket"))
}

// handleControlFrame executes GOMOTE_* control messages and reports
// whether the frame was consumed.
func handleControlFrame(id, msg string) bool {
	if !strings.HasPrefix(msg, "GOMOTE_") {
		return false
	}
	if strings.HasPrefix(msg, "GOMOTE_RESIZE ") {
		parts := strings.SplitN(strings.TrimPrefix(msg, "GOMOTE_RESIZE "), ":", 2)
		if len(parts) == 2 {
			cols, errC := strconv.ParseUint(parts[0], 10, 16)
			rows, errR := strconv.ParseUint(parts[1], 10, 16)
			if errC == nil && errR == nil && cols > 0 && rows > 0 {
				_ = manager.Resize(id, uint16(cols), uint16(rows))
			}
		}
	}
	return true
}
