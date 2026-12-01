# GoMote Roadmap

Task breakdown for building GoMote — Android app to manage Claude Code
sessions across machines over Tailscale. Each task below becomes a GitHub
issue; each issue gets a PR.

## Phase 1 — Go agent core (`go-agent`)

| Task | Title |
|---|---|
| T1 | HTTP server + bearer-auth middleware + `/api/info` |
| T2 | PTY session manager: spawn `claude` inside a PTY |
| T3 | WebSocket streaming: output fan-out, input injection |
| T4 | Config file + systemd user service for the agent |

## Phase 2 — Android app (`android`)

| Task | Title |
|---|---|
| T5 | Compose scaffold + navigation (device list → terminal) |
| T6 | Static device registry + session list screen |
| T7 | Live terminal view + input bar (WebSocket client) |

## Phase 3 — Multi-session & persistence (`go-agent`, `android`)

| Task | Title |
|---|---|
| T8 | Multiple concurrent sessions per device |
| T9 | Session persistence across agent restarts |

## Phase 4 — Discovery & notifications (`enhancement`)

| Task | Title |
|---|---|
| T10 | Auto-discovery (mDNS / tailscale MagicDNS) |
| T11 | Push notification when Claude finishes responding |

## Phase 5 — Optional: full terminal emulation (`enhancement`)

| Task | Title |
|---|---|
| T12 | VT100/ANSI renderer (colors, cursor, resize) |

## Order of execution

Strictly T1 → T12. Phases 1–2 are the MVP; 3–4 make it comfortable;
5 is a stretch goal.
