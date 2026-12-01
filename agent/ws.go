package main

import (
	"net/http"

	"github.com/gorilla/websocket"
)

var upgrader = websocket.Upgrader{
	CheckOrigin: func(r *http.Request) bool { return true },
}

// handleWebSocket upgrades to a WebSocket and bridges both directions:
// session PTY output → client, client messages → session PTY input.
//
// One WebSocket per session; multiple clients are supported by the
// manager's fan-out (each Subscribe gets its own channel).
func handleWebSocket(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	ch, err := manager.Subscribe(id)
	if err != nil {
		http.Error(w, err.Error(), http.StatusNotFound)
		return
	}
	conn, err := upgrader.Upgrade(w, r, nil)
	if err != nil {
		return
	}
	defer conn.Close()

	// output pump: PTY output → WebSocket client
	go func() {
		for msg := range ch {
			if conn.WriteMessage(websocket.TextMessage, msg) != nil {
				return
			}
		}
	}()

	// input pump: WebSocket client → PTY (with Enter appended)
	for {
		_, data, err := conn.ReadMessage()
		if err != nil {
			return
		}
		if err := manager.Write(id, append(data, '\n')); err != nil {
			return
		}
	}
}
