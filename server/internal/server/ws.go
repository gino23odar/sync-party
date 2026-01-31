package server

import (
	"net/http"

	"github.com/gorilla/websocket"
)

// gorillaUpgrader adapts the Gorilla WebSocket upgrader to our interface.
// Wrapping it keeps the main server code easy to mock in tests.
type GorillaUpgrader struct {
	upgrader websocket.Upgrader
}

// NewGorillaUpgrader builds an upgrader with permissive CORS for local dev.
// In production, you should restrict CheckOrigin to your extension's origins.
func NewGorillaUpgrader() GorillaUpgrader {
	return GorillaUpgrader{
		upgrader: websocket.Upgrader{
			ReadBufferSize:  1024,
			WriteBufferSize: 1024,
			CheckOrigin: func(_ *http.Request) bool {
				return true
			},
		},
	}
}

// Upgrade satisfies the websocketUpgrader interface.
func (g GorillaUpgrader) Upgrade(w http.ResponseWriter, r *http.Request, responseHeader http.Header) (websocketConn, error) {
	return g.upgrader.Upgrade(w, r, responseHeader)
}
