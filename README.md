# GoMote

Open the **Claude Code sessions that already exist** on your machines
(laptop, desktop, WSL) from an Android phone, over **Tailscale**.
Pick a folder → pick a session → the real TUI opens. Close the app and the
same session is still there to resume later.

See [`DESIGN.md`](./DESIGN.md) for the architecture,
[`docs/system-design.md`](./docs/system-design.md) for the notification
pipeline and [`ROADMAP.md`](./ROADMAP.md) for the task history.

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

# with the agent running: print a QR the phone can scan
./gomote-agent pair

# Android: open android/ in Android Studio, or with Gradle installed
cd android && gradle installDebug
```

Then in the app: tap **Pair** and scan the QR from `gomote-agent pair`
(the code is single-use and expires in 2 minutes), or add the agent manually
in **Settings** with the bearer token. **Scan network** finds mDNS
advertisements but still needs the token.

## Notifications

Claude Code hooks let the agent tell your phone when a session needs you,
even with the app closed. On each machine:

```bash
./gomote-agent install-hooks   # merges into ~/.claude/settings.json, backs up once
./gomote-agent uninstall-hooks # removes only GoMote's entries
./gomote-agent install-hooks --dry-run
```

Restart running Claude sessions afterwards. Hooks talk to the agent on
`127.0.0.1:8091` only and always exit 0, so a dead agent cannot block Claude.

In the app, turn on **Settings → Background notifications**. It runs a
foreground service with one WebSocket per agent and shows a silent
"Watching N sessions" notification (with a Stop action). Claude prompts
arrive in the **Claude questions** channel with **Allow / Deny / Reply**
actions; finished turns go to the quieter **Claude finished** channel.
Allow sends Enter, Deny sends Esc, and both are refused unless the prompt is
still on screen — if it moved, tapping the notification opens the terminal
instead.

Without hooks the app still works; you just get no notifications.

## Pairing

`gomote-agent pair` asks the running agent for a code over loopback, so the
agent must be up. The QR is `gomote://pair?host=…&port=…&code=…`; the app
trades the code at `POST /api/pair` for the bearer token. Codes are 8
characters (~40 bits), single-use, valid for 2 minutes, and limited to 5
attempts per minute per peer. Only `POST /api/pair` is unauthenticated.

If the phone reaches the machine through a different address than the bind
(WSL portproxy, MagicDNS), pass it explicitly:

```bash
./gomote-agent pair --host my-laptop.tailnet.ts.net
./gomote-agent pair --json   # machine-readable, no QR
```

## Configuration

`~/.config/gomote/config.json` (override the path with `GOMOTE_CONFIG_FILE`):

| Key | Default | Notes |
|---|---|---|
| `port` | `8090` | HTTP + WebSocket port |
| `hook_port` | `8091` | Claude hooks, **loopback only** |
| `bearer_token` | — | required, one per agent |
| `device_name` | hostname | shown in the app / mDNS |
| `claude_bin` | `claude` | absolute path helps under systemd |
| `bind` | auto | tailnet `100.64.0.0/10` IP, else `127.0.0.1` |
| `skip_permissions` | `true` | `--dangerously-skip-permissions` + `IS_SANDBOX=1` |

Env overrides: `GOMOTE_TOKEN`, `GOMOTE_BIND`, `GOMOTE_HOOK_PORT`,
`GOMOTE_CONFIG_FILE`, `GOMOTE_CLAUDE_DIR` (default `~/.claude`).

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

## Battery and background notifications

Android OEMs may stop background WebSockets. In Settings, check **Battery optimisation** and request exemption if needed. GoMote also runs a 15-minute WorkManager watchdog and can restart on boot. On aggressive devices (Xiaomi/MIUI, Samsung, Oppo, Huawei), also allow background activity/autostart for GoMote in system settings. With background notifications off, GoMote makes no periodic wake-ups.
