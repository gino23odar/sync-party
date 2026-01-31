# sync-party-template

A cross-browser WebExtension + Go backend template for “watch together” rooms. The extension runs on Chrome and Firefox, while the backend provides HTTP health checks and a WebSocket hub that syncs play/pause/seek actions across clients.

```
Browser popup/options <-> background (WebSocket client)
       |                             |
       v                             v
Content script (video)       Go HTTP + WebSocket hub
       |                             |
       +--------- ACTION/STATE ------+
```

## What’s inside

- **Extension** (`packages/extension`)
  - TypeScript background service worker, content script, popup UI, options page.
  - Uses `webextension-polyfill` with `browser.*` APIs.
  - Built with Vite into `packages/extension/dist/chrome` and `packages/extension/dist/firefox`.
- **Shared protocol** (`packages/shared`)
  - Source-of-truth message types used by the extension.
- **Server** (`server`)
  - Go HTTP + WebSocket backend with in-memory rooms.
  - Structured to allow a Redis-backed room store later.

## Getting started

### 1) Run the backend locally

```bash
cd server
make run
```

Or without Make:

```bash
cd server
go run ./cmd/server
```

The server listens on `http://localhost:8080` by default.

### 2) Build the extension

```bash
pnpm install
pnpm build
```

Output:
- `packages/extension/dist/chrome`
- `packages/extension/dist/firefox`

### 3) Load in Chrome

1. Open `chrome://extensions`.
2. Enable **Developer mode**.
3. Click **Load unpacked** and select `packages/extension/dist/chrome`.

### 4) Load in Firefox

1. Open `about:debugging#/runtime/this-firefox`.
2. Click **Load Temporary Add-on**.
3. Select `packages/extension/dist/firefox/manifest.json`.

## Using the MVP

1. Click the extension icon.
2. Enter:
   - **Server URL**: `http://localhost:8080`
   - **Room ID**: `my-room`
   - **Role**: Host or Follower
3. Click **Connect**.
4. Click **Sync this tab** on the video tab.
5. The host’s play/pause/seek events broadcast to followers.

## Troubleshooting

- **No video detected**: Some sites wrap video elements. The MVP adapter searches for the first playable `<video>` element. Add a site adapter if needed.
- **Autoplay restrictions**: Browsers may block autoplay without user interaction. Click play once to allow playback.
- **Reconnect loops**: The background service worker reconnects with exponential backoff (max 30s). Confirm the server is reachable.

## Scaling notes (future work)

The Go server is structured with clear boundaries:

- `RoomManager` is an interface. The MVP uses `InMemoryRoomManager`.
- A Redis-backed `RoomManager` could:
  - Store room state in Redis hashes.
  - Use Redis pub/sub (or streams) to broadcast ACTION/STATE between instances.
  - Run a dedicated WebSocket gateway for sticky sessions.

For multi-instance deployments, you typically need:
- **Sticky sessions** so a client stays on one WS node, or
- **A shared pub/sub layer** so any instance can broadcast to all clients.

## Scripts

From repo root:

- `pnpm dev` — extension watch + Go server
- `pnpm dev:ext` — extension watch
- `pnpm dev:server` — Go server (`go run ./cmd/server`)
- `pnpm build` — build the extension

## Notes on permissions

The manifests include `<all_urls>` for MVP coverage. In production, restrict `host_permissions` and `content_scripts.matches` to supported sites.
