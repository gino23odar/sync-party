package rooms

import "sync"

// Client represents a single WebSocket connection. Each client has
// its own send channel so that slow connections do not block the hub.
type Client struct {
	ID       string
	Username string
	Role     string
	RoomID   string

	Send chan []byte

	mu        sync.RWMutex
	connected bool
}

// NewClient constructs the client with a buffered send channel.
func NewClient(id, username, role, roomID string) *Client {
	return &Client{
		ID:        id,
		Username:  username,
		Role:      role,
		RoomID:    roomID,
		Send:      make(chan []byte, 32),
		connected: true,
	}
}

// MarkDisconnected flags the client as disconnected.
func (c *Client) MarkDisconnected() {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.connected = false
}

// Connected reports if the client is still active.
func (c *Client) Connected() bool {
	c.mu.RLock()
	defer c.mu.RUnlock()
	return c.connected
}
