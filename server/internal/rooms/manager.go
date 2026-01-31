// Package rooms contains the room and client models used by the server.
// Files in the same folder share the same package, which lets them
// access each other's exported identifiers.
package rooms

import (
	"errors"
	"sync"
	"time"

	"sync-party-template/server/internal/protocol"
)

// RoomManager defines the methods that the WebSocket hub needs.
// By keeping this as an interface, we can swap in a Redis-backed
// implementation later without rewriting the WebSocket logic.
//
// In a Redis implementation, CreateRoom could initialize Redis hashes
// and GetRoom might proxy through a cache. The hub would not need to
// change because it only depends on this interface.
type RoomManager interface {
	GetRoom(roomID string) (*Room, bool)
	CreateRoom(roomID string) *Room
	DeleteRoom(roomID string)
	ListRooms() []string
}

// InMemoryRoomManager is the default implementation used for the MVP.
// It uses a mutex to protect the map because multiple goroutines (clients)
// can read and write to it at the same time. In Go, a mutex is a lock
// that prevents data races when shared data is modified concurrently.
type InMemoryRoomManager struct {
	mu    sync.RWMutex
	rooms map[string]*Room
}

// NewInMemoryRoomManager constructs the manager and initializes the map.
func NewInMemoryRoomManager() *InMemoryRoomManager {
	return &InMemoryRoomManager{
		rooms: make(map[string]*Room),
	}
}

// GetRoom finds a room by ID.
func (m *InMemoryRoomManager) GetRoom(roomID string) (*Room, bool) {
	m.mu.RLock()
	defer m.mu.RUnlock()
	room, ok := m.rooms[roomID]
	return room, ok
}

// CreateRoom creates a room if it does not exist.
// Returning the existing room keeps this idempotent.
func (m *InMemoryRoomManager) CreateRoom(roomID string) *Room {
	m.mu.Lock()
	defer m.mu.Unlock()
	if room, ok := m.rooms[roomID]; ok {
		return room
	}
	room := NewRoom(roomID)
	m.rooms[roomID] = room
	return room
}

// DeleteRoom removes the room entirely. Callers should ensure
// the room is empty before deleting it.
func (m *InMemoryRoomManager) DeleteRoom(roomID string) {
	m.mu.Lock()
	defer m.mu.Unlock()
	delete(m.rooms, roomID)
}

// ListRooms returns the room IDs. Useful for debugging.
func (m *InMemoryRoomManager) ListRooms() []string {
	m.mu.RLock()
	defer m.mu.RUnlock()
	rooms := make([]string, 0, len(m.rooms))
	for key := range m.rooms {
		rooms = append(rooms, key)
	}
	return rooms
}

// Room holds the canonical playback state and the connected clients.
// We use a mutex because multiple goroutines can join, leave, or update
// the state concurrently. The hub runs in one goroutine, but HTTP handlers
// and WebSocket read loops can touch room state at the same time.
type Room struct {
	ID string

	mu         sync.RWMutex
	clients    map[string]*Client
	state      protocol.StatePayload
	updatedAt  time.Time
	lastActive time.Time
}

// NewRoom constructs a room with a default state.
func NewRoom(roomID string) *Room {
	now := time.Now()
	return &Room{
		ID:      roomID,
		clients: make(map[string]*Client),
		state: protocol.StatePayload{
			Paused:                true,
			PlaybackRate:          1.0,
			VideoTime:             0,
			UpdatedAtServerTimeMs: now.UnixMilli(),
		},
		updatedAt:  now,
		lastActive: now,
	}
}

// AddClient registers a client to the room.
func (r *Room) AddClient(client *Client) {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.clients[client.ID] = client
	r.lastActive = time.Now()
}

// RemoveClient unregisters a client from the room.
func (r *Room) RemoveClient(clientID string) {
	r.mu.Lock()
	defer r.mu.Unlock()
	delete(r.clients, clientID)
	if len(r.clients) == 0 {
		r.lastActive = time.Now()
	}
}

// ClientCount reports how many clients are in the room.
func (r *Room) ClientCount() int {
	r.mu.RLock()
	defer r.mu.RUnlock()
	return len(r.clients)
}

// ClientsSnapshot returns a slice copy of current clients.
// We return copies of the pointers, but the underlying clients are shared.
func (r *Room) ClientsSnapshot() []*Client {
	r.mu.RLock()
	defer r.mu.RUnlock()
	clients := make([]*Client, 0, len(r.clients))
	for _, client := range r.clients {
		clients = append(clients, client)
	}
	return clients
}

// UpdateState overwrites the canonical state and timestamps it.
func (r *Room) UpdateState(state protocol.StatePayload) {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.state = state
	r.updatedAt = time.Now()
	r.lastActive = time.Now()
}

// StateSnapshot returns a copy of the current state.
func (r *Room) StateSnapshot() protocol.StatePayload {
	r.mu.RLock()
	defer r.mu.RUnlock()
	return r.state
}

// LastActive returns the time when the room last had activity.
func (r *Room) LastActive() time.Time {
	r.mu.RLock()
	defer r.mu.RUnlock()
	return r.lastActive
}

// ErrRoomNotFound is returned when a room is missing.
var ErrRoomNotFound = errors.New("room not found")
