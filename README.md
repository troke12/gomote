# GoMote

Open the **Claude Code sessions that already exist** on your machines
(laptop, desktop, WSL) from an Android phone, over **Tailscale**.
Pick a folder → pick a session → the real TUI opens. Close the app and the
same session is still there to resume later.

See [`DESIGN.md`](./DESIGN.md) for the architecture and
[`ROADMAP.md`](./ROADMAP.md) for the task history.

## Structure

```
agent/     — Go agent per machine (Claude session discovery + PTY + WebSocket)
android/   — Android app (Kotlin / Jetpack Compose, xterm.js in a WebView)
deploy/    — systemd user service unit
```

## How it works

1. The agent scans `~/.claude/projects/<encoded-cwd>/*.jsonl`, i.e. the
   history Claude Code already writes, and groups sessions by folder.
2. When you tap a session, the agent starts `claude --resume <id>` inside a
   PTY it owns, in that folder. Already-open sessions are re-attached
   instead of being started twice.
3. The app renders the TUI with xterm.js (vendored in `assets/`) over a
   WebSocket, authenticated at the handshake with a single-use ticket.
4. Claude is launched with `--dangerously-skip-permissions` and
   `IS_SANDBOX=1` by default, so it never blocks on a tool prompt. Turn it
   off with `"skip_permissions": false` in the config.

## Quickstart

```bash
# per machine: build + run the agent
cd agent && go build -o gomote-agent .

mkdir -p ~/.config/gomote
cat > ~/.config/gomote/config.json <<EOF
{
  "port": 8090,
  "bearer_token": "$(openssl rand -hex 32)",
  "device_name": "$(hostname)",
  "claude_bin": "claude",
  "skip_permissions": true
}
EOF
./gomote-agent

# Android
cd android && ./gradlew installDebug
```

Then in the app: **Settings → Add agent** (or **Scan network** for mDNS),
paste the same bearer token, and open the device.

## Configuration

`~/.config/gomote/config.json` (override the path with `GOMOTE_CONFIG_FILE`):

| Key | Default | Notes |
|---|---|---|
| `port` | `8090` | HTTP + WebSocket port |
| `bearer_token` | — | required, one per agent |
| `device_name` | hostname | shown in the app / mDNS |
| `claude_bin` | `claude` | absolute path helps under systemd |
| `bind` | auto | tailnet `100.64.0.0/10` IP, else `127.0.0.1` |
| `skip_permissions` | `true` | `--dangerously-skip-permissions` + `IS_SANDBOX=1` |

Env overrides: `GOMOTE_TOKEN`, `GOMOTE_BIND`, `GOMOTE_CONFIG_FILE`,
`GOMOTE_CLAUDE_DIR` (default `~/.claude`).

### Agent inside WSL

If Tailscale runs on **Windows** (not inside WSL), the agent has no tailnet
IP of its own, so auto-detect falls back to loopback. Either run Tailscale
inside WSL (mirrored networking), or set `"bind": "0.0.0.0"` and forward the
port from Windows:

```powershell
netsh interface portproxy add v4tov4 listenport=8090 listenaddress=0.0.0.0 `
  connectport=8090 connectaddress=(wsl hostname -I).Trim()
```

Binding to `0.0.0.0` puts the token in front of every interface — keep it
long and random, and restrict the port with the Windows firewall / Tailscale
ACL.

## Notes

- The bearer token is **never** committed — generate it and keep it local.
- All traffic stays on the tailnet; Tailscale ACL is the second layer.
- Tokens on the phone live in EncryptedSharedPreferences.
- systemd user service: `deploy/gomote.service`.
