# GoMote

Android app to manage **Claude Code** sessions across all your machines
over **Tailscale** — no walking between devices, no Claude mobile app.

See [`DESIGN.md`](./DESIGN.md) for the full architecture and
[`ROADMAP.md`](./ROADMAP.md) for the task breakdown.

## Structure

```
agent/     — Go agent per machine (PTY manager + WebSocket server)
android/   — Android app (Kotlin / Jetpack Compose)
deploy/    — systemd user service unit
```

## Quickstart

```bash
# per machine: build + run the agent
cd agent && go build -o gomote-agent .
GOMOTE_TOKEN=$(openssl rand -hex 32) ./gomote-agent

# Android
cd android && ./gradlew installDebug
```

## Notes

- The bearer token is **never** committed — generate it and keep it local.
- All traffic stays on the tailnet; Tailscale ACL is the second layer.
- Config file: `~/.config/gomote/config.json` (see `agent/config.go`).
- systemd user service: `deploy/gomote.service`.
