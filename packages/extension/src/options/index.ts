import browser from "webextension-polyfill";
import "./style.css";
import { ConnectionConfig, DEFAULT_SERVER_URL } from "@sync-party/shared";

const STORAGE_KEY = "sync-party-config";

const debugToggle = document.getElementById("debug") as HTMLInputElement;
const statusLabel = document.getElementById("status") as HTMLParagraphElement;
const saveButton = document.getElementById("save") as HTMLButtonElement;

async function load() {
  const stored = await browser.storage.local.get(STORAGE_KEY);
  if (stored[STORAGE_KEY]) {
    const saved = stored[STORAGE_KEY] as { config: ConnectionConfig; debug: boolean };
    debugToggle.checked = saved.debug;
  } else {
    debugToggle.checked = false;
  }
}

async function save() {
  const stored = await browser.storage.local.get(STORAGE_KEY);
  const existing = (stored[STORAGE_KEY] as { config: ConnectionConfig; debug: boolean }) ?? {
    config: {
      serverUrl: DEFAULT_SERVER_URL,
      roomId: "",
      role: "HOST",
      username: ""
    },
    debug: false
  };
  existing.debug = debugToggle.checked;
  await browser.storage.local.set({
    [STORAGE_KEY]: existing
  });
  statusLabel.textContent = "Saved!";
  window.setTimeout(() => {
    statusLabel.textContent = "";
  }, 1500);
}

saveButton.addEventListener("click", () => {
  save().catch(() => undefined);
});

load().catch(() => undefined);
