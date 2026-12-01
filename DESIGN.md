# GoMote — Design Document

**Goal:** A single Android app to manage every Claude Code session spread
across multiple machines (laptop + desktop) connected via **Tailscale** —
without physically switching machines, and without the Claude mobile app.

## 1. Problem

- Claude Code runs in a terminal on 2+ machines (a different account per
  machine).
- Today you must SSH or walk over to switch accounts and sessions.
- We need live access (not just a list), plus a security layer.

## 2. Architecture

```
        ┌──────────────┐   WireGuard (tailnet)   ┌─────────────────────────┐
        │ GoMote app   │ ◄───────────────────► │ Agent: laptop           │
        │ Kotlin/      │   WebSocket + Bearer  │  └─ PTY → claude (acct A) │
        │ Compose      │                     └─────────────────────────┘
        │              │                       ┌────────────────────────┐
        │              │ ◄───────────────────► │ Agent: desktop         │
        └──────────────┘                      │  └─ PTY → claude (acct B)│
                                              └────────────────────────┘
```

1. **Agent (Go)** — one binary per machine. It *spawns* and *owns* the PTY
   that runs `claude`. Streams output over WebSocket, accepts input.
2. **Android app (Kotlin/Compose)** — discovers agents, lists sessions,
   renders a live terminal view.
3. **Security** — per-agent bearer token + Tailscale ACL. Traffic never
   leaves the tailnet.

## 3. Design decisions

### 3.1 The agent owns the PTY (not capturing existing terminals)

Capturing output from pre-existing plain terminal windows is unreliable.
Instead the agent launches `claude` inside a PTY it owns:

- Real-time output streaming (not `tmux capture-pane` polling)
- Direct input injection (not race-prone `tmux send-keys`)
- WebSocket drops don't kill the process; reconnect replays scrollback

Consequence: already-running sessions must be restarted once through
the agent.

### 3.2 Transport: WebSocket + bearer token

- `GET /api/info` → `{device_name, hostname, version, server_time}`
- `GET /api/sessions` → session list with status
- `POST /api/sessions` → spawn a new session `{cwd, profile}`
- `DELETE /api/sessions/{id}` → kill a session
- `GET /ws/sessions/{id}` → WebSocket: output stream + input (bearer at
  handshake)

### 3.3 Discovery

Phase 1: **static** (MagicDNS name / Tailscale IP stored in the app).
Phase 4: broadcast/mDNS auto-discovery.

## 4. Repository layout

```
gomote/
  DESIGN.md            — this document
  README.md            — quickstart
  ROADMAP.md           — task breakdown (T1–T12)
  agent/               — Go agent (one binary per machine)
    go.mod
    main.go            — HTTP router, auth middleware, endpoints
    sessions.go        — PTY session manager
  android/             — Android app (Kotlin/Compose)
    settings.gradle.kts
    build.gradle.kts
    app/build.gradle.kts
    app/src/main/AndroidManifest.xml
    app/src/main/java/dev/ocy/gomote/
      MainActivity.kt
      model/Models.kt
      data/AgentApi.kt     — HTTP client (OkHttp)
      data/WsClient.kt     — WebSocket client
      ui/DeviceListScreen.kt
      ui/TerminalScreen.kt
```

## 5. Security

| Layer | Mechanism |
|---|---|
| Network | Traffic stays inside the tailnet (WireGuard) |
| ACL | Tailscale ACL: only your own devices may reach the agent port |
| Application | Random 32-byte bearer token per agent |
| App-side | Token stored in EncryptedSharedPreferences |
| Optional | mTLS, IPnPin |

## 6. Roadmap

| Phase | Contents |
|---|---|
| **0 (done)** | Design doc + skeleton |
| 1 (in progress) | Full Go agent: PTY spawn, streaming, auth |
| 2 | Android app: device/session list, terminal view |
| 3 | Multi-session per device, persistence across restarts |
| 4 | Auto-discovery (mDNS), push notification on "Claude finished" |
| 5 | (Optional) full VT100 emulation |

## 7. Open questions

- MagicDNS or static IP per host? → static first, simpler.
- Single user → bearer token is enough, no OAuth needed.
