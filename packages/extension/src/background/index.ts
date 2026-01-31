import browser from "webextension-polyfill";
import {
  ActionMessage,
  ClientMessage,
  ConnectionConfig,
  DEFAULT_SERVER_URL,
  JoinMessage,
  PingMessage,
  ServerMessage,
  StatePayload
} from "@sync-party/shared";

type PopupMessage =
  | { type: "POPUP_REQUEST_STATUS" }
  | { type: "POPUP_SAVE_CONFIG"; config: ConnectionConfig; debug: boolean }
  | { type: "POPUP_CONNECT" }
  | { type: "POPUP_DISCONNECT" }
  | { type: "POPUP_SYNC_TAB" };

type ContentMessage =
  | { type: "CONTENT_READY" }
  | { type: "CONTENT_ACTION"; payload: ActionMessage["payload"] }
  | { type: "CONTENT_VIDEO_STATUS"; detected: boolean }
  | { type: "CONTENT_DRIFT_REPORT"; videoTime: number; paused: boolean };

type BackgroundToContentMessage =
  | { type: "SET_ACTIVE"; active: boolean; role: "HOST" | "FOLLOWER"; debug: boolean; serverOffsetMs: number }
  | { type: "REQUEST_VIDEO_STATUS" }
  | { type: "REMOTE_ACTION"; payload: ActionMessage["payload"] }
  | { type: "REMOTE_STATE"; payload: StatePayload }
  | { type: "SERVER_OFFSET"; serverOffsetMs: number };

type StatusSnapshot = {
  connected: boolean;
  roomId: string;
  serverUrl: string;
  username?: string;
  role: "HOST" | "FOLLOWER";
  activeTabId?: number;
  videoDetected: boolean;
  debug: boolean;
};

const STORAGE_KEY = "sync-party-config";

let config: ConnectionConfig = {
  serverUrl: DEFAULT_SERVER_URL,
  roomId: "",
  role: "HOST",
  username: ""
};
let debug = false;
let socket: WebSocket | null = null;
let desiredConnection = false;
let reconnectAttempt = 0;
let pingInterval: number | undefined;
let serverOffsetMs = 0;
let lastState: StatePayload | null = null;
let activeTabId: number | undefined;
let videoDetected = false;

async function loadConfig() {
  const stored = await browser.storage.local.get(STORAGE_KEY);
  if (stored[STORAGE_KEY]) {
    const saved = stored[STORAGE_KEY] as { config: ConnectionConfig; debug: boolean };
    config = saved.config;
    debug = saved.debug;
  }
}

async function saveConfig(nextConfig: ConnectionConfig, nextDebug: boolean) {
  config = nextConfig;
  debug = nextDebug;
  await browser.storage.local.set({
    [STORAGE_KEY]: { config, debug }
  });
}

function logDebug(message: string, ...rest: unknown[]) {
  if (debug) {
    // eslint-disable-next-line no-console
    console.log(`[sync-party] ${message}`, ...rest);
  }
}

function buildWsUrl(serverUrl: string) {
  const url = new URL(serverUrl);
  url.protocol = url.protocol === "https:" ? "wss:" : "ws:";
  url.pathname = "/ws";
  return url.toString();
}

function statusSnapshot(): StatusSnapshot {
  return {
    connected: socket?.readyState === WebSocket.OPEN,
    roomId: config.roomId,
    serverUrl: config.serverUrl,
    username: config.username,
    role: config.role,
    activeTabId,
    videoDetected,
    debug
  };
}

async function sendToActiveTab(message: BackgroundToContentMessage) {
  if (activeTabId === undefined) {
    return;
  }
  await browser.tabs.sendMessage(activeTabId, message).catch(() => undefined);
}

function broadcastPopupStatus() {
  browser.runtime.sendMessage({ type: "POPUP_STATUS", status: statusSnapshot() }).catch(() => undefined);
}

function sendMessage(message: ClientMessage) {
  if (!socket || socket.readyState !== WebSocket.OPEN) {
    return;
  }
  socket.send(JSON.stringify(message));
}

function startPingLoop() {
	stopPingLoop();
	pingInterval = globalThis.setInterval(() => {
		const ping: PingMessage = {
			type: "PING",
			clientTimeMs: Date.now()
		};
    sendMessage(ping);
  }, 10000);
}

function stopPingLoop() {
	if (pingInterval) {
		globalThis.clearInterval(pingInterval);
		pingInterval = undefined;
	}
}

function scheduleReconnect() {
  if (!desiredConnection) {
    return;
  }
	reconnectAttempt += 1;
	const delay = Math.min(1000 * 2 ** reconnectAttempt, 30000);
	logDebug(`Reconnecting in ${delay}ms`);
	globalThis.setTimeout(() => {
		connect();
	}, delay);
}

function connect() {
  if (!config.serverUrl || !config.roomId) {
    logDebug("Missing server URL or room ID, skipping connect.");
    return;
  }
  desiredConnection = true;
  if (socket && socket.readyState === WebSocket.OPEN) {
    return;
  }

  const wsUrl = buildWsUrl(config.serverUrl);
  socket = new WebSocket(wsUrl);

  socket.addEventListener("open", () => {
    reconnectAttempt = 0;
    const join: JoinMessage = {
      type: "JOIN",
      roomId: config.roomId,
      clientId: crypto.randomUUID(),
      username: config.username,
      role: config.role
    };
    sendMessage(join);
    const stateReq: ClientMessage = { type: "STATE_REQ", roomId: config.roomId };
    sendMessage(stateReq);
    startPingLoop();
    broadcastPopupStatus();
    logDebug("WebSocket connected.");
  });

  socket.addEventListener("message", async (event) => {
    const message = JSON.parse(event.data) as ServerMessage;
    if (message.type === "PONG") {
      serverOffsetMs = message.serverTimeMs - message.clientTimeMs;
      await sendToActiveTab({ type: "SERVER_OFFSET", serverOffsetMs });
      return;
    }
    if (message.type === "JOIN_ACK" || message.type === "STATE") {
      lastState = message.payload;
      await sendToActiveTab({ type: "REMOTE_STATE", payload: message.payload });
      broadcastPopupStatus();
      return;
    }
    if (message.type === "ACTION") {
      lastState = {
        paused: message.payload.action !== "PLAY",
        playbackRate: lastState?.playbackRate ?? 1,
        videoTime: message.payload.videoTime,
        updatedAtServerTimeMs: message.payload.atServerTimeMs
      };
      await sendToActiveTab({ type: "REMOTE_ACTION", payload: message.payload });
      return;
    }
    if (message.type === "ERROR") {
      logDebug(`Server error: ${message.error}`);
    }
  });

  socket.addEventListener("close", () => {
    stopPingLoop();
    broadcastPopupStatus();
    if (desiredConnection) {
      scheduleReconnect();
    }
  });

  socket.addEventListener("error", () => {
    stopPingLoop();
    broadcastPopupStatus();
  });
}

function disconnect() {
  desiredConnection = false;
  stopPingLoop();
  if (socket) {
    socket.close();
    socket = null;
  }
  broadcastPopupStatus();
}

browser.runtime.onMessage.addListener(async (message: PopupMessage | ContentMessage) => {
  if (message.type === "POPUP_REQUEST_STATUS") {
    return statusSnapshot();
  }

  if (message.type === "POPUP_SAVE_CONFIG") {
    await saveConfig(message.config, message.debug);
    await sendToActiveTab({
      type: "SET_ACTIVE",
      active: Boolean(activeTabId),
      role: config.role,
      debug,
      serverOffsetMs
    });
    broadcastPopupStatus();
    return statusSnapshot();
  }

  if (message.type === "POPUP_CONNECT") {
    connect();
    return statusSnapshot();
  }

  if (message.type === "POPUP_DISCONNECT") {
    disconnect();
    return statusSnapshot();
  }

  if (message.type === "POPUP_SYNC_TAB") {
    const [tab] = await browser.tabs.query({ active: true, currentWindow: true });
    if (tab?.id !== undefined) {
      if (activeTabId && activeTabId !== tab.id) {
        await browser.tabs.sendMessage(activeTabId, {
          type: "SET_ACTIVE",
          active: false,
          role: config.role,
          debug,
          serverOffsetMs
        });
      }
      activeTabId = tab.id;
      await sendToActiveTab({
        type: "SET_ACTIVE",
        active: true,
        role: config.role,
        debug,
        serverOffsetMs
      });
      await sendToActiveTab({ type: "REQUEST_VIDEO_STATUS" });
    }
    broadcastPopupStatus();
    return statusSnapshot();
  }

  if (message.type === "CONTENT_READY") {
    await sendToActiveTab({
      type: "SET_ACTIVE",
      active: Boolean(activeTabId),
      role: config.role,
      debug,
      serverOffsetMs
    });
    return;
  }

  if (message.type === "CONTENT_VIDEO_STATUS") {
    videoDetected = message.detected;
    broadcastPopupStatus();
    return;
  }

  if (message.type === "CONTENT_ACTION") {
    if (!desiredConnection || config.role !== "HOST") {
      return;
    }
    const outgoing: ActionMessage = {
      type: "ACTION",
      roomId: config.roomId,
      payload: message.payload
    };
    sendMessage(outgoing);
    return;
  }

  if (message.type === "CONTENT_DRIFT_REPORT") {
    logDebug("Drift report", message.videoTime, message.paused);
  }
});

loadConfig().then(() => {
  if (config.roomId && config.serverUrl) {
    logDebug("Config loaded.");
  }
});

browser.runtime.onInstalled.addListener(() => {
	loadConfig().then(() => broadcastPopupStatus());
});

browser.storage.onChanged.addListener((changes, area) => {
	if (area !== "local") {
		return;
	}
	if (changes[STORAGE_KEY]?.newValue) {
		const saved = changes[STORAGE_KEY].newValue as { config: ConnectionConfig; debug: boolean };
		config = saved.config;
		debug = saved.debug;
		sendToActiveTab({
			type: "SET_ACTIVE",
			active: Boolean(activeTabId),
			role: config.role,
			debug,
			serverOffsetMs
		}).catch(() => undefined);
		broadcastPopupStatus();
	}
});
