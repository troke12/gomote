# GoMote — Design Document

**Goal:** One Android app to reach every Claude Code session spread across
multiple machines (laptop, desktop, WSL) connected via **Tailscale** —
without switching machines and without the Claude mobile app. The sessions
are the ones Claude Code already has on disk; the app resumes them.

## 1. Problem

- Claude Code runs in terminals on 2+ machines (a different account per
  machine).
- Today you must SSH or walk over to switch accounts and sessions.
- Work already done is stored in `~/.claude/projects/*/*.jsonl`; the app
  should list that history instead of inventing its own session model.

## 2. Architecture

```
        ┌──────────────┐   WireGuard (tailnet)   ┌──────────────────────────┐
        │ GoMote app   │ ◄───────────────────► │ Agent: laptop / WSL       │
        │ Kotlin/      │  REST + WebSocket     │  ├─ scan ~/.claude        │
        │ Compose +    │  Bearer / ticket      │  └─ PTY → claude --resume │
        │ xterm.js     │                     └──────────────────────────┘
        │              │                       ┌──────────────────────────┐
        │              │ ◄───────────────────► │ Agent: desktop            │
        └──────────────┘                      │  └─ PTY → claude          │
                                              └──────────────────────────┘
```

1. **Agent (Go)** — one binary per machine. It discovers existing Claude
   sessions, starts `claude --resume <id>` in the project folder inside a
   PTY it owns, streams output over WebSocket and injects input.
2. **Android app (Kotlin/Compose)** — device list → project folders →
   sessions → live TUI. Terminal rendering is xterm.js in a WebView.
3. **Security** — per-agent bearer token, single-use WebSocket tickets, and
   a bind address limited to the tailnet by default.

## 3. Design decisions

### 3.1 The agent owns the PTY for resumed sessions

Capturing output from pre-existing terminal windows is unreliable, so the
agent runs the resumed session itself:

- Real-time output streaming (no `tmux capture-pane` polling)
- Direct input injection (no `tmux send-keys` racing)
- Re-attach: tapping a session that is already open returns the live PTY
  instead of starting a second `claude` on the same JSONL file
- WebSocket drops don't kill the process; reconnects replay scrollback
- A session with no viewer stays alive for `DetachGrace` (120s), then is
  closed; resuming reopens it

### 3.2 Claude launch flags

By default (`skip_permissions: true`) every launch is:

```
IS_SANDBOX=1 claude --dangerously-skip-permissions [--resume <id>]
```

This is intentional for a machine that exists to run agent sessions, but it
is opt-out: `"skip_permissions": false` restores interactive prompts.
`IS_SANDBOX=1` is what lets Claude accept the bypass flag when it would
otherwise refuse.

### 3.3 Transport

- `GET /api/info` → `{device_name, hostname, version, server_time}`
- `GET /api/sessions` → live PTYs (spawned through the agent)
- `POST /api/sessions` → spawn a fresh session `{cwd, profile}`
- `POST /api/sessions/resume` → open/re-attach a saved session
  `{claude_id, cwd}`
- `DELETE /api/sessions/{id}` → SIGTERM the process group, then SIGKILL
- `GET /api/projects` → folders with Claude history
- `GET /api/projects/sessions?path=…` → sessions in one folder
- `POST /api/ws-ticket` → 30s single-use ticket for the WebView handshake
- `GET /ws/sessions/{id}` → binary-safe output stream + raw input

Input frames are raw keystrokes (no appended newline). Out-of-band frames:
`GOMOTE_RESIZE cols:rows`, `GOMOTE_IDLE` (Claude went quiet) and
`GOMOTE_RESET` followed by a 256 KB scrollback snapshot on subscribe.

### 3.4 Discovery

Phase 1: **static** (MagicDNS name / tailnet IP entered in Settings).
Phase 4: mDNS `_gomote._tcp` advertised by the agent with
`grandcat/zeroconf`; Android scans with the platform `NsdManager`. Manual
entry always works when multicast is blocked.

### 3.5 Bind address

`bind` empty → first `100.64.0.0/10` interface (tailnet), else `127.0.0.1`.
`0.0.0.0` only when set explicitly, and the agent logs a warning. In WSL
where Tailscale runs on Windows this must be set manually (see README).

## 4. Repository layout

```
gomote/
  DESIGN.md            — this document
  README.md            — quickstart + configuration
  ROADMAP.md           — task breakdown (T1–T12)
  agent/
    main.go            — router, auth, REST endpoints
    sessions.go        — PTY manager: spawn/resume, scrollback, kill group
    claude_sessions.go — ~/.claude/*.jsonl scanner + project grouping
    ws.go              — WebSocket bridge + control frames
    tickets.go         — single-use ticket store
    tailnet.go         — default bind detection
    discovery.go       — mDNS advertisement
  android/app/src/main/
    assets/            — xterm.js, addon-fit.js, xterm.html
    java/dev/ocy/gomote/
      MainActivity.kt        — navigation + notification permission
      data/AgentApi.kt       — REST client (OkHttp)
      data/DeviceRepository.kt — devices + tokens (encrypted)
      ui/DeviceListScreen.kt
      ui/ProjectListScreen.kt
      ui/SessionPickerScreen.kt
      ui/SettingsScreen.kt
      ui/TerminalScreen.kt   — WebView + ticket + JS bridge
      discovery/DiscoveryClient.kt — NsdManager
```

## 5. Security

| Layer | Mechanism |
|---|---|
| Network | Traffic stays inside the tailnet (WireGuard) |
| ACL | Tailscale ACL: only your own devices may reach the agent port |
| Application | Random 32-byte bearer token per agent |
| WebSocket | Bearer header, or a 30s single-use ticket for the WebView |
| Bind | Tailnet IP by default; loopback fallback; `0.0.0.0` opt-in |
| App-side | Devices + tokens in EncryptedSharedPreferences |

## 6. Roadmap

| Phase | Contents |
|---|---|
| **0 (done)** | Design doc + skeleton |
| **1 (done)** | Go agent: PTY, streaming, auth, mDNS, session scanner |
| **2 (done)** | Android app: devices, projects, sessions, TUI (xterm.js) |
| **3 (done)** | Multi-session, scrollback, re-attach, resume from disk |
| **4 (done)** | Auto-discovery, idle notifications, encrypted token storage |
| 5 | Optional: agent-side tmux attach for sessions started outside GoMote |

## 7. Open questions

- MagicDNS or static IP per host? → static first, mDNS for convenience.
- Single user → bearer token is enough, no OAuth needed.
