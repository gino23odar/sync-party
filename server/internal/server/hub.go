package server

import (
	"encoding/json"
	"log"
	"time"

	"sync-party-template/server/internal/rooms"
)

// Hub coordinates all WebSocket clients. Each room has its own
// state, but the hub owns the shared channels for registering and
// unregistering clients. This pattern keeps concurrency manageable:
// the hub runs in a single goroutine and processes events sequentially.
// That means we rarely need explicit locks inside the hub itself.
//
// This is a classic WebSocket hub pattern:
//   - One goroutine (Run) listens on channels.
//   - Each client has its own goroutine that reads from the socket.
//   - Each client has its own goroutine that writes to the socket.
//
// Channels act like typed queues. They block when empty, and they
// provide a safe handoff between goroutines.
type Hub struct {
	roomManager rooms.RoomManager

	register   chan *rooms.Client
	unregister chan *rooms.Client
	broadcast  chan hubMessage
	quit       chan struct{}
}

// Scaling note:
// If you run multiple server instances, each hub only knows about its own
// clients. To broadcast across instances, introduce a shared pub/sub layer
// (Redis, NATS, etc.) and have each hub publish/subscribe to room events.
// Alternatively, use sticky sessions so a room always lands on the same
// instance, or run a dedicated WebSocket gateway that forwards to workers.

type hubMessage struct {
	roomID string
	data   []byte
}

// NewHub constructs the hub with buffered channels.
func NewHub(roomManager rooms.RoomManager) *Hub {
	return &Hub{
		roomManager: roomManager,
		register:    make(chan *rooms.Client, 32),
		unregister:  make(chan *rooms.Client, 32),
		broadcast:   make(chan hubMessage, 64),
		quit:        make(chan struct{}),
	}
}

// Run starts the main loop. This should run in its own goroutine.
func (h *Hub) Run() {
	cleanupTicker := time.NewTicker(1 * time.Minute)
	defer cleanupTicker.Stop()

	for {
		select {
		case client := <-h.register:
			room := h.roomManager.CreateRoom(client.RoomID)
			room.AddClient(client)
			log.Printf("client %s joined room %s", client.ID, client.RoomID)
		case client := <-h.unregister:
			room, ok := h.roomManager.GetRoom(client.RoomID)
			if ok {
				room.RemoveClient(client.ID)
				close(client.Send)
				log.Printf("client %s left room %s", client.ID, client.RoomID)
			}
		case msg := <-h.broadcast:
			room, ok := h.roomManager.GetRoom(msg.roomID)
			if !ok {
				continue
			}
			// Broadcast to all clients in the room.
			for _, client := range room.ClientsSnapshot() {
				select {
				case client.Send <- msg.data:
				default:
					// If the client's send buffer is full, disconnect it to avoid blocking.
					h.unregister <- client
				}
			}
		case <-cleanupTicker.C:
			h.cleanupRooms()
		case <-h.quit:
			return
		}
	}
}

// Stop signals the Run loop to exit.
func (h *Hub) Stop() {
	close(h.quit)
}

// Register queues a client for registration.
func (h *Hub) Register(client *rooms.Client) {
	h.register <- client
}

// Unregister queues a client for removal.
func (h *Hub) Unregister(client *rooms.Client) {
	h.unregister <- client
}

// Broadcast sends a JSON payload to every client in the room.
func (h *Hub) Broadcast(roomID string, message any) {
	data, err := json.Marshal(message)
	if err != nil {
		log.Printf("failed to marshal broadcast: %v", err)
		return
	}
	h.broadcast <- hubMessage{roomID: roomID, data: data}
}

// SendToClient sends a JSON payload to a specific client.
func (h *Hub) SendToClient(client *rooms.Client, message any) {
	data, err := json.Marshal(message)
	if err != nil {
		log.Printf("failed to marshal client message: %v", err)
		return
	}
	select {
	case client.Send <- data:
	default:
		// If the send buffer is full, drop the client.
		h.unregister <- client
	}
}

// cleanupRooms removes empty rooms after 15 minutes of inactivity.
func (h *Hub) cleanupRooms() {
	for _, roomID := range h.roomManager.ListRooms() {
		room, ok := h.roomManager.GetRoom(roomID)
		if !ok {
			continue
		}
		if room.ClientCount() == 0 && time.Since(room.LastActive()) > 15*time.Minute {
			h.roomManager.DeleteRoom(roomID)
			log.Printf("room %s cleaned up after inactivity", roomID)
		}
	}
}
