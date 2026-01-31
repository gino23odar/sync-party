package protocol

// Package protocol contains the JSON message definitions shared by the
// WebSocket server. The TypeScript extension has a mirror of these types
// so that both sides speak the same wire format.
//
// Go organizes code into packages, and each file belongs to exactly one
// package. Everything in this folder compiles into the "protocol" package.

// MessageType strings are used in every message to let the receiver switch
// on the correct payload shape.
type MessageType string

const (
	MessageJoin       MessageType = "JOIN"
	MessageJoinAck    MessageType = "JOIN_ACK"
	MessageError      MessageType = "ERROR"
	MessagePing       MessageType = "PING"
	MessagePong       MessageType = "PONG"
	MessageAction     MessageType = "ACTION"
	MessageStateReq   MessageType = "STATE_REQ"
	MessageState      MessageType = "STATE"
	MessageClientList MessageType = "CLIENT_LIST"
)

// ActionType enumerates the three actions we care about in the MVP.
type ActionType string

const (
	ActionPlay  ActionType = "PLAY"
	ActionPause ActionType = "PAUSE"
	ActionSeek  ActionType = "SEEK"
)

// BaseMessage fields show up in almost every message.
// JSON tags control how Go field names are serialized.
type BaseMessage struct {
	Type     MessageType `json:"type"`
	RoomID   string      `json:"roomId,omitempty"`
	ClientID string      `json:"clientId,omitempty"`
}

// JoinMessage is sent by the extension immediately after connecting.
// We keep the fields explicit (instead of embedding BaseMessage) to avoid
// duplicate JSON keys for roomId/clientId.
type JoinMessage struct {
	Type     MessageType `json:"type"`
	RoomID   string      `json:"roomId"`
	ClientID string      `json:"clientId"`
	Username string      `json:"username,omitempty"`
	Role     string      `json:"role"`
}

// JoinAckMessage responds to JOIN with the canonical state snapshot.
type JoinAckMessage struct {
	BaseMessage
	Payload StatePayload `json:"payload"`
}

// ErrorMessage lets the server send a human-friendly error string.
type ErrorMessage struct {
	BaseMessage
	Error string `json:"error"`
}

// PingMessage + PongMessage provide basic clock sync.
type PingMessage struct {
	BaseMessage
	ClientTimeMs int64 `json:"clientTimeMs"`
}

type PongMessage struct {
	BaseMessage
	ClientTimeMs int64 `json:"clientTimeMs"`
	ServerTimeMs int64 `json:"serverTimeMs"`
}

// ActionPayload is embedded inside ACTION messages.
// atServerTimeMs is filled in by the server so every client schedules
// playback changes at the same instant.
type ActionPayload struct {
	Action         ActionType `json:"action"`
	VideoTime      float64    `json:"videoTime"`
	AtServerTimeMs int64      `json:"atServerTimeMs"`
}

// ActionMessage announces a discrete play/pause/seek action.
type ActionMessage struct {
	BaseMessage
	Payload ActionPayload `json:"payload"`
}

// StatePayload is the canonical room state stored by the backend.
type StatePayload struct {
	Paused                bool    `json:"paused"`
	PlaybackRate          float64 `json:"playbackRate"`
	VideoTime             float64 `json:"videoTime"`
	UpdatedAtServerTimeMs int64   `json:"updatedAtServerTimeMs"`
}

// StateMessage sends a snapshot. It can be sent on join or on demand.
type StateMessage struct {
	BaseMessage
	Payload StatePayload `json:"payload"`
}

// StateRequestMessage asks the server to return the latest state.
type StateRequestMessage struct {
	BaseMessage
}

// ClientListMessage is optional, but illustrates how to add more message types.
type ClientListMessage struct {
	BaseMessage
	Clients []ClientInfo `json:"clients"`
}

// ClientInfo is a small struct used inside ClientListMessage.
type ClientInfo struct {
	ClientID string `json:"clientId"`
	Username string `json:"username,omitempty"`
	Role     string `json:"role"`
}
