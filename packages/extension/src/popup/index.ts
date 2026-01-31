import browser from "webextension-polyfill";
import { ConnectionConfig, DEFAULT_SERVER_URL } from "@sync-party/shared";
import "./style.css";

type StatusSnapshot = {
  connected: boolean;
  roomId: string;
  serverUrl: string;
  username?: string;
  role: "HOST" | "FOLLOWER";
  videoDetected: boolean;
  debug: boolean;
};

const serverUrlInput = document.getElementById("serverUrl") as HTMLInputElement;
const roomIdInput = document.getElementById("roomId") as HTMLInputElement;
const usernameInput = document.getElementById("username") as HTMLInputElement;
const roleSelect = document.getElementById("role") as HTMLSelectElement;
const connectButton = document.getElementById("connect") as HTMLButtonElement;
const disconnectButton = document.getElementById("disconnect") as HTMLButtonElement;
const syncButton = document.getElementById("syncTab") as HTMLButtonElement;
const statusLabel = document.getElementById("status") as HTMLSpanElement;
const statusRoom = document.getElementById("statusRoom") as HTMLSpanElement;
const statusRole = document.getElementById("statusRole") as HTMLSpanElement;
const statusVideo = document.getElementById("statusVideo") as HTMLSpanElement;

let currentDebug = false;

function applyStatus(status: StatusSnapshot) {
  statusLabel.textContent = status.connected ? "Connected" : "Disconnected";
  statusRoom.textContent = status.roomId || "-";
  statusRole.textContent = status.role;
  statusVideo.textContent = status.videoDetected ? "Yes" : "No";
  serverUrlInput.value = status.serverUrl || DEFAULT_SERVER_URL;
  roomIdInput.value = status.roomId || "";
  usernameInput.value = status.username || "";
  roleSelect.value = status.role || "HOST";
  currentDebug = status.debug;
}

async function requestStatus() {
  const status = (await browser.runtime.sendMessage({
    type: "POPUP_REQUEST_STATUS"
  })) as StatusSnapshot;
  applyStatus(status);
}

async function saveConfig() {
  const config: ConnectionConfig = {
    serverUrl: serverUrlInput.value || DEFAULT_SERVER_URL,
    roomId: roomIdInput.value,
    username: usernameInput.value,
    role: roleSelect.value as ConnectionConfig["role"]
  };
  const response = (await browser.runtime.sendMessage({
    type: "POPUP_SAVE_CONFIG",
    config,
    debug: currentDebug
  })) as StatusSnapshot;
  applyStatus(response);
}

connectButton.addEventListener("click", async () => {
  await saveConfig();
  const status = (await browser.runtime.sendMessage({ type: "POPUP_CONNECT" })) as StatusSnapshot;
  applyStatus(status);
});

disconnectButton.addEventListener("click", async () => {
  const status = (await browser.runtime.sendMessage({
    type: "POPUP_DISCONNECT"
  })) as StatusSnapshot;
  applyStatus(status);
});

syncButton.addEventListener("click", async () => {
  const status = (await browser.runtime.sendMessage({
    type: "POPUP_SYNC_TAB"
  })) as StatusSnapshot;
  applyStatus(status);
});

browser.runtime.onMessage.addListener((message) => {
  if (message.type === "POPUP_STATUS") {
    applyStatus(message.status as StatusSnapshot);
  }
});

requestStatus().catch(() => undefined);
