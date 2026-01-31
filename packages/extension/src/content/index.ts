import browser from "webextension-polyfill";
import { ActionPayload, StatePayload } from "@sync-party/shared";

type IncomingMessage =
  | { type: "SET_ACTIVE"; active: boolean; role: "HOST" | "FOLLOWER"; debug: boolean; serverOffsetMs: number }
  | { type: "REQUEST_VIDEO_STATUS" }
  | { type: "REMOTE_ACTION"; payload: ActionPayload }
  | { type: "REMOTE_STATE"; payload: StatePayload }
  | { type: "SERVER_OFFSET"; serverOffsetMs: number };

type OutgoingMessage =
  | { type: "CONTENT_READY" }
  | { type: "CONTENT_ACTION"; payload: ActionPayload }
  | { type: "CONTENT_VIDEO_STATUS"; detected: boolean }
  | { type: "CONTENT_DRIFT_REPORT"; videoTime: number; paused: boolean };

let active = false;
let role: "HOST" | "FOLLOWER" = "HOST";
let debug = false;
let serverOffsetMs = 0;
let currentVideo: HTMLVideoElement | null = null;
let suppressEventsUntil = 0;
let lastState: StatePayload | null = null;
let driftInterval: number | undefined;
let seekTimeout: number | undefined;

function logDebug(message: string, ...rest: unknown[]) {
  if (debug) {
    // eslint-disable-next-line no-console
    console.log(`[sync-party] ${message}`, ...rest);
  }
}

function estimateServerNow() {
  return Date.now() + serverOffsetMs;
}

function findVideoElement(): HTMLVideoElement | null {
  const videos = Array.from(document.querySelectorAll("video"));
  if (videos.length === 0) {
    return null;
  }
  return videos.find((video) => video.readyState > 0) ?? videos[0];
}

function attachVideoListeners(video: HTMLVideoElement) {
  video.addEventListener("play", () => handleLocalAction("PLAY"));
  video.addEventListener("pause", () => handleLocalAction("PAUSE"));
  video.addEventListener("seeked", () => {
    if (seekTimeout) {
      window.clearTimeout(seekTimeout);
    }
    seekTimeout = window.setTimeout(() => handleLocalAction("SEEK"), 200);
  });
}

function handleLocalAction(action: ActionPayload["action"]) {
  if (!active || role !== "HOST") {
    return;
  }
  if (!currentVideo) {
    return;
  }
  if (Date.now() < suppressEventsUntil) {
    return;
  }
  const payload: ActionPayload = {
    action,
    videoTime: currentVideo.currentTime,
    atServerTimeMs: 0
  };
  const message: OutgoingMessage = { type: "CONTENT_ACTION", payload };
  browser.runtime.sendMessage(message).catch(() => undefined);
}

function scheduleAction(payload: ActionPayload) {
  if (!currentVideo) {
    return;
  }
  const applyAtLocalMs = payload.atServerTimeMs - serverOffsetMs;
  const delay = Math.max(0, applyAtLocalMs - Date.now());
  window.setTimeout(() => applyRemoteAction(payload), delay);
}

function applyRemoteAction(payload: ActionPayload) {
  if (!currentVideo) {
    return;
  }
  suppressEventsUntil = Date.now() + 1000;
  currentVideo.currentTime = payload.videoTime;
  if (payload.action === "PLAY") {
    currentVideo.play().catch(() => undefined);
  }
  if (payload.action === "PAUSE") {
    currentVideo.pause();
  }
}

function updateVideoDetected() {
  const detected = findVideoElement();
  if (detected && detected !== currentVideo) {
    currentVideo = detected;
    attachVideoListeners(detected);
  }
  if (!detected) {
    currentVideo = null;
  }
  const message: OutgoingMessage = {
    type: "CONTENT_VIDEO_STATUS",
    detected: Boolean(detected)
  };
  browser.runtime.sendMessage(message).catch(() => undefined);
}

function startDriftLoop() {
  if (driftInterval) {
    window.clearInterval(driftInterval);
  }
  driftInterval = window.setInterval(() => {
    if (!active || !currentVideo || !lastState) {
      return;
    }
    const nowServer = estimateServerNow();
    const expectedTime = lastState.paused
      ? lastState.videoTime
      : lastState.videoTime + (nowServer - lastState.updatedAtServerTimeMs) / 1000;
    const drift = currentVideo.currentTime - expectedTime;
    if (Math.abs(drift) > 1.0) {
      suppressEventsUntil = Date.now() + 1000;
      currentVideo.currentTime = expectedTime;
      return;
    }
    if (Math.abs(drift) > 0.2 && Math.abs(drift) <= 1.0 && !currentVideo.paused) {
      const nudgeRate = drift > 0 ? 0.95 : 1.05;
      currentVideo.playbackRate = nudgeRate;
      window.setTimeout(() => {
        if (currentVideo) {
          currentVideo.playbackRate = 1.0;
        }
      }, 2000);
    }
    const report: OutgoingMessage = {
      type: "CONTENT_DRIFT_REPORT",
      videoTime: currentVideo.currentTime,
      paused: currentVideo.paused
    };
    browser.runtime.sendMessage(report).catch(() => undefined);
  }, 3000);
}

function observeVideo() {
  updateVideoDetected();
  const observer = new MutationObserver(() => {
    if (!currentVideo || currentVideo.readyState === 0) {
      updateVideoDetected();
    }
  });
  observer.observe(document.documentElement, { childList: true, subtree: true });
}

browser.runtime.onMessage.addListener((message: IncomingMessage) => {
  if (message.type === "SET_ACTIVE") {
    active = message.active;
    role = message.role;
    debug = message.debug;
    serverOffsetMs = message.serverOffsetMs;
    if (active) {
      updateVideoDetected();
      startDriftLoop();
    }
    return;
  }

  if (message.type === "REQUEST_VIDEO_STATUS") {
    updateVideoDetected();
    return;
  }

  if (message.type === "REMOTE_ACTION") {
    scheduleAction(message.payload);
    return;
  }

  if (message.type === "REMOTE_STATE") {
    lastState = message.payload;
    if (currentVideo) {
      suppressEventsUntil = Date.now() + 1000;
      currentVideo.currentTime = message.payload.videoTime;
      currentVideo.playbackRate = message.payload.playbackRate;
      if (message.payload.paused) {
        currentVideo.pause();
      } else {
        currentVideo.play().catch(() => undefined);
      }
    }
    return;
  }

  if (message.type === "SERVER_OFFSET") {
    serverOffsetMs = message.serverOffsetMs;
  }
});

const ready: OutgoingMessage = { type: "CONTENT_READY" };
browser.runtime.sendMessage(ready).catch(() => undefined);
observeVideo();
