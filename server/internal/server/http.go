package server

import (
	"crypto/rand"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log"
	"net/http"
	"strings"
	"time"

	"sync-party-template/server/internal/protocol"
	"sync-party-template/server/internal/rooms"
)

// Server bundles all dependencies for HTTP + WebSocket handling.
// Keeping these on a struct makes it easier to test or replace pieces
// later (for example, swapping in a Redis-backed room manager).
type Server struct {
	roomManager rooms.RoomManager
	hub         *Hub
	upgrader    websocketUpgrader
}

type websocketUpgrader interface {
	Upgrade(w http.ResponseWriter, r *http.Request, responseHeader http.Header) (websocketConn, error)
}

type websocketConn interface {
	ReadMessage() (messageType int, p []byte, err error)
	WriteMessage(messageType int, data []byte) error
	Close() error
}

// NewServer wires together the room manager and hub.
func NewServer(roomManager rooms.RoomManager, hub *Hub, upgrader websocketUpgrader) *Server {
	return &Server{
		roomManager: roomManager,
		hub:         hub,
		upgrader:    upgrader,
	}
}

// RegisterRoutes attaches HTTP handlers to a ServeMux.
func (s *Server) RegisterRoutes(mux *http.ServeMux) {
	mux.HandleFunc("/health", s.handleHealth)
	mux.HandleFunc("/rooms", s.handleRooms)
	mux.HandleFunc("/rooms/", s.handleRoomState)
	mux.HandleFunc("/ws", s.handleWebsocket)
}

func (s *Server) handleHealth(w http.ResponseWriter, _ *http.Request) {
	w.Header().Set("Content-Type", "text/plain")
	_, _ = w.Write([]byte("ok"))
}

type createRoomRequest struct {
	RoomID string `json:"roomId"`
}

type createRoomResponse struct {
	RoomID string `json:"roomId"`
}

func (s *Server) handleRooms(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		w.WriteHeader(http.StatusMethodNotAllowed)
		return
	}
	body, _ := io.ReadAll(r.Body)
	defer r.Body.Close()

	var req createRoomRequest
	if len(body) > 0 {
		_ = json.Unmarshal(body, &req)
	}
	roomID := strings.TrimSpace(req.RoomID)
	if roomID == "" {
		roomID = generateRoomID()
	}
	s.roomManager.CreateRoom(roomID)

	response := createRoomResponse{RoomID: roomID}
	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(response)
}

func (s *Server) handleRoomState(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		w.WriteHeader(http.StatusMethodNotAllowed)
		return
	}
	// Expected path: /rooms/{roomId}/state
	parts := strings.Split(strings.Trim(r.URL.Path, "/"), "/")
	if len(parts) != 3 || parts[0] != "rooms" || parts[2] != "state" {
		w.WriteHeader(http.StatusNotFound)
		return
	}
	roomID := parts[1]
	room, ok := s.roomManager.GetRoom(roomID)
	if !ok {
		w.WriteHeader(http.StatusNotFound)
		return
	}
	state := room.StateSnapshot()
	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(state)
}

// handleWebsocket upgrades the connection and starts read/write loops.
// The read loop runs in this goroutine, while the write loop (writePump)
// runs in its own goroutine. This avoids blocking reads when a client
// has a slow network connection.
func (s *Server) handleWebsocket(w http.ResponseWriter, r *http.Request) {
	conn, err := s.upgrader.Upgrade(w, r, nil)
	if err != nil {
		log.Printf("websocket upgrade failed: %v", err)
		return
	}
	defer conn.Close()

	var client *rooms.Client
	clientConnected := make(chan struct{})
	done := make(chan struct{})

	// Start write loop as soon as we have a client.
	go func() {
		select {
		case <-clientConnected:
			if client != nil {
				writePump(conn, client, done)
			}
		case <-done:
			return
		}
	}()

	for {
		msgType, data, err := conn.ReadMessage()
		if err != nil {
			if client != nil {
				s.hub.Unregister(client)
				client.MarkDisconnected()
			}
			return
		}
		if msgType != 1 { // 1 = text message
			continue
		}
		base, err := decodeBaseMessage(data)
		if err != nil {
			log.Printf("invalid message: %v", err)
			continue
		}
		switch base.Type {
		case protocol.MessageJoin:
			join, err := decodeMessage[protocol.JoinMessage](data)
			if err != nil {
				log.Printf("invalid join: %v", err)
				continue
			}
			client = rooms.NewClient(join.ClientID, join.Username, join.Role, join.RoomID)
			s.hub.Register(client)
			close(clientConnected)

			room := s.roomManager.CreateRoom(join.RoomID)
			state := room.StateSnapshot()
			ack := protocol.JoinAckMessage{
				BaseMessage: protocol.BaseMessage{Type: protocol.MessageJoinAck, RoomID: join.RoomID},
				Payload:     state,
			}
			s.hub.SendToClient(client, ack)
		case protocol.MessagePing:
			ping, err := decodeMessage[protocol.PingMessage](data)
			if err != nil {
				continue
			}
			pong := protocol.PongMessage{
				BaseMessage:  protocol.BaseMessage{Type: protocol.MessagePong, RoomID: base.RoomID},
				ClientTimeMs: ping.ClientTimeMs,
				ServerTimeMs: time.Now().UnixMilli(),
			}
			if client != nil {
				s.hub.SendToClient(client, pong)
			}
		case protocol.MessageStateReq:
			if client == nil {
				continue
			}
			room, ok := s.roomManager.GetRoom(client.RoomID)
			if !ok {
				continue
			}
			state := room.StateSnapshot()
			stateMsg := protocol.StateMessage{
				BaseMessage: protocol.BaseMessage{Type: protocol.MessageState, RoomID: client.RoomID},
				Payload:     state,
			}
			s.hub.SendToClient(client, stateMsg)
		case protocol.MessageAction:
			if client == nil {
				continue
			}
			actionMsg, err := decodeMessage[protocol.ActionMessage](data)
			if err != nil {
				continue
			}
			room, ok := s.roomManager.GetRoom(client.RoomID)
			if !ok {
				continue
			}
			// We schedule the action slightly in the future to give all clients
			// time to receive the message and apply it in sync.
			serverApplyTime := time.Now().Add(700 * time.Millisecond).UnixMilli()
			payload := actionMsg.Payload
			payload.AtServerTimeMs = serverApplyTime

			state := room.StateSnapshot()
			switch payload.Action {
			case protocol.ActionPlay:
				state.Paused = false
			case protocol.ActionPause:
				state.Paused = true
			case protocol.ActionSeek:
				// Keep paused flag as-is.
			}
			state.VideoTime = payload.VideoTime
			state.UpdatedAtServerTimeMs = serverApplyTime
			room.UpdateState(state)

			outgoing := protocol.ActionMessage{
				BaseMessage: protocol.BaseMessage{Type: protocol.MessageAction, RoomID: client.RoomID},
				Payload:     payload,
			}
			s.hub.Broadcast(client.RoomID, outgoing)
		default:
			log.Printf("unhandled message type: %s", base.Type)
		}
	}
}

// writePump listens to the client's send channel and writes bytes to the socket.
// Each client gets its own goroutine so slow networks don't block the hub.
func writePump(conn websocketConn, client *rooms.Client, done chan struct{}) {
	defer close(done)
	for message := range client.Send {
		if err := conn.WriteMessage(1, message); err != nil {
			return
		}
	}
}

func decodeBaseMessage(data []byte) (protocol.BaseMessage, error) {
	var base protocol.BaseMessage
	if err := json.Unmarshal(data, &base); err != nil {
		return base, err
	}
	if base.Type == "" {
		return base, errors.New("missing type")
	}
	return base, nil
}

func decodeMessage[T any](data []byte) (T, error) {
	var msg T
	return msg, json.Unmarshal(data, &msg)
}

func generateRoomID() string {
	buf := make([]byte, 4)
	_, err := rand.Read(buf)
	if err != nil {
		return fmt.Sprintf("room-%d", time.Now().Unix())
	}
	return fmt.Sprintf("room-%x", buf)
}
