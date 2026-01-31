export type MessageType =
  | "JOIN"
  | "JOIN_ACK"
  | "ERROR"
  | "PING"
  | "PONG"
  | "ACTION"
  | "STATE_REQ"
  | "STATE"
  | "CLIENT_LIST";

export type ActionType = "PLAY" | "PAUSE" | "SEEK";

export interface BaseMessage {
  type: MessageType;
  roomId?: string;
  clientId?: string;
}

export interface JoinPayload {
  roomId: string;
  clientId: string;
  username?: string;
  role: "HOST" | "FOLLOWER";
}

export interface JoinMessage extends BaseMessage, JoinPayload {
  type: "JOIN";
}

export interface JoinAckMessage extends BaseMessage {
  type: "JOIN_ACK";
  payload: StatePayload;
}

export interface ErrorMessage extends BaseMessage {
  type: "ERROR";
  error: string;
}

export interface PingMessage extends BaseMessage {
  type: "PING";
  clientTimeMs: number;
}

export interface PongMessage extends BaseMessage {
  type: "PONG";
  clientTimeMs: number;
  serverTimeMs: number;
}

export interface ActionPayload {
  action: ActionType;
  videoTime: number;
  atServerTimeMs: number;
}

export interface ActionMessage extends BaseMessage {
  type: "ACTION";
  payload: ActionPayload;
}

export interface StatePayload {
  paused: boolean;
  playbackRate: number;
  videoTime: number;
  updatedAtServerTimeMs: number;
}

export interface StateMessage extends BaseMessage {
  type: "STATE";
  payload: StatePayload;
}

export interface StateRequestMessage extends BaseMessage {
  type: "STATE_REQ";
}

export interface ClientListMessage extends BaseMessage {
  type: "CLIENT_LIST";
  clients: Array<{ clientId: string; username?: string; role: "HOST" | "FOLLOWER" }>;
}

export type ServerMessage =
  | JoinAckMessage
  | ErrorMessage
  | PongMessage
  | ActionMessage
  | StateMessage
  | ClientListMessage;

export type ClientMessage = JoinMessage | PingMessage | ActionMessage | StateRequestMessage;

export interface ConnectionConfig {
  serverUrl: string;
  roomId: string;
  username?: string;
  role: "HOST" | "FOLLOWER";
}

export const DEFAULT_SERVER_URL = "http://localhost:8080";
