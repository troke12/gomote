# GoMote — System Design

Status: **P0–P2 implemented** (agent + Android code; Android not yet compiled on a
device) · Scope: notification / attention pipeline, plus the runtime it depends on · Related: [`DESIGN.md`](../DESIGN.md), [`design/README.md`](../design/README.md)

The phone already opens sessions. This document makes the other direction work:
**Claude tells you when it needs you**, and you can answer without opening the app.

## 1. Scope

In scope:

- detecting "Claude needs attention" (permission prompt, question, turn finished)
- delivering it to Android while the app is backgrounded or closed
- answering from the notification (Allow / Deny / Reply)
- safety: never inject `Enter` into a prompt that is not actually on screen

Out of scope: multi-user agents, web client, file upload, voice.

Assumptions: Claude Code with hooks enabled, agent on the tailnet, Android
`minSdk 26` / `targetSdk 35`. `skip_permissions: true` stays the default, so in
practice most events are `finished`; `permission` appears when it is off or when
Claude asks something the sandbox does not cover.

## 2. Topology

```mermaid
flowchart LR
  subgraph Phone
    UI[Compose UI] --> API[AgentApi]
    SVC[SessionService<br/>foreground] <--> N[NotificationCenter]
    N --> UI
  end

  subgraph Agent["Agent (per machine)"]
    HTTP[/HTTP + WS :8090<br/>tailnet bind/]
    HOOK[/hook :8091<br/>loopback only/]
    HUB[EventHub<br/>ring 256 + seq]
    SM[SessionManager<br/>PTY]
  end

  CLAUDE[claude --resume] -- hooks --> HOOK
  CLAUDE <-- PTY --> SM
  SM -- lifecycle/idle --> HUB
  HOOK -- events --> HUB
  HUB --> HTTP
  API <-- tailnet --> HTTP
  SVC <-- "/ws/events?since" --> HTTP
```

Two listeners, deliberately:

| Listener | Bind | Purpose | Auth |
|---|---|---|---|
| main | tailnet IP (`100.x`) | REST + `/ws/sessions/{id}` + `/ws/events` | bearer or WS ticket |
| hook | `127.0.0.1` only | `POST /internal/hook` from Claude hooks | bearer (read from config) |

The hook port never leaves the machine, even when the main port is bound to
`0.0.0.0` for WSL.

## 3. Components

| Component | Responsibility |
|---|---|
| `SessionManager` | owns PTYs, scrollback, last-output timestamps, process-group kill |
| `EventHub` | normalises sources into `Event`, assigns `seq`, ring buffer for replay |
| hook listener | parses Claude hook JSON, maps `session_id` → PTY, never blocks Claude |
| `/ws/events` | device-level event stream for the Android service |
| `SessionService` | one WS per enabled device, reconnect/backoff, posts notifications |
| `NotificationCenter` | dedupe, channels, actions, deep links, suppression |
| `ApprovalGuard` | validates that the prompt is still on screen before injecting a key |

## 4. Session identity

Three ids, and the mapping between them is the source of most bugs:

| Id | Owner | Notes |
|---|---|---|
| `claude_id` | Claude Code | stable, comes from the JSONL / hook payload, used by `--resume` |
| `pty_id` | agent | new on every spawn, used by `/ws/sessions/{id}` |
| `session_id` (hook) | hook payload | normally equals `claude_id`; treat missing as unbound |

`Event` carries all three when known. An unbound event (hook fires for a session
the agent did not start, e.g. Claude running in a plain terminal) is still
delivered with `pty_id: ""`; actions are then limited to **Open** (no PTY to
write to).

```json
{
  "seq": 41,
  "id": "evt_01J…",
  "kind": "permission",
  "device": "wsl-desktop",
  "claude_id": "9c1e77aa-…",
  "pty_id": "a4f2c1b9",
  "cwd": "/home/ocy/gomote",
  "title": "gomote",
  "body": "Claude needs permission to run Bash",
  "command": "rm -rf node_modules && npm ci",
  "created_at": "2026-12-01T09:41:03Z",
  "expires_at": "2026-12-01T09:41:28Z"
}
```

## 5. Event kinds and sources

| Kind | Source | Urgency | Typical body |
|---|---|---|---|
| `permission` | hook `Notification` (permission request) | high | "Claude needs permission to run Bash" + command |
| `question` | hook `Notification` (waiting for input) | high | the question text |
| `finished` | hook `Stop` | low | "Claude finished — 3 files changed" |
| `waiting` | heuristic (idle + prompt pattern) | low | "Claude is waiting for input" |
| `exited` | PTY exit watcher | low | "Session ended (code 0)" |
| `error` | agent (spawn/resume failure) | high | "claude not found on PATH" |
| `resolved` | action succeeded | none | dismisses the notification |

Precedence: a hook event suppresses the heuristic for the same session for 60 s.
The heuristic only runs for sessions with at least one subscriber (the app is
watching), so it can never nag about a session nobody opened.

A `finished` event with no PTY of ours is dropped: hooks are installed globally,
so Claude running in your own terminal at the desk would otherwise buzz the
phone after every turn. `permission` and `question` events from those sessions
are still delivered (they cannot be answered from the shade, but they open the
app), because a blocked prompt is worth knowing about.

Patterns for the heuristic live in the agent, versioned per Claude release:

```
Do you want to proceed?
❯ 1. Yes
Allow .* to (run|edit|create|delete)
Esc to interrupt
```

With `skip_permissions: true`, `permission` events should be absent. If they
show up, that is a signal the bypass flag was not applied (old binary, custom
`claude_bin` wrapper) — the agent logs it once per session.

## 6. Claude Code hooks

### 6.1 Install

`gomote-agent install-hooks` merges, it never rewrites:

1. read `~/.claude/settings.json` (missing → create `{}`)
2. back up to `settings.json.gomote.bak` once
3. append the two hook entries if the exact command is not already present
4. `--dry-run` prints the resulting JSON; `uninstall-hooks` removes only our entries

Resulting shape (Claude Code hook schema):

```json
{
  "hooks": {
    "Notification": [
      { "matcher": "", "hooks": [
        { "type": "command", "command": "gomote-agent hook notify" } ] }
    ],
    "Stop": [
      { "hooks": [
        { "type": "command", "command": "gomote-agent hook stop" } ] }
    ]
  }
}
```

Installation is **explicit** — no silent edits of the user's config.

### 6.2 Runtime contract

- Hook JSON arrives on stdin: `session_id`, `transcript_path`, `cwd`,
  `hook_event_name`, `message` (Notification only), `stop_hook_active` (Stop only).
- `gomote-agent hook` reads `~/.config/gomote/config.json` for the token and
  hook port, then `POST http://127.0.0.1:8091/internal/hook` with the raw payload.
- Timeout 500 ms; **always exit 0**; write nothing to stdout/stderr that could be
  mistaken for TUI output. A dead agent must never break Claude.
- If the agent is down, the hook drops the event. The app still shows the session
  on next open; nothing is queued on disk (events are ephemeral by design).

## 7. Delivery

New endpoint: `GET /ws/events?since=<seq>` (bearer header, or ticket for WebView
clients — the service uses the bearer).

- On connect the agent sends `{"type":"hello","seq":<latest>}` then replays
  `since+1 … latest` from the ring buffer (256 events, ~1 h at normal volume).
- Events are JSON text frames; `ping` every 30 s (gorilla ping handler).
- Slow consumer: drop oldest, never block the PTY path. The client can detect a
  gap (`seq` jump) and refresh the session list.
- `resolved` events fan out to every connected device so multiple phones dismiss
  the same notification.

REST fallback (service killed, WS blocked): `GET /api/events?since=&limit=` returns
the same objects once. No long-polling.

## 8. Actions from the notification

| Action | Endpoint | Payload |
|---|---|---|
| Allow | `POST /api/sessions/{pty_id}/approve` | `{"event_id":"evt_…","decision":"allow"}` |
| Deny | same | `{"decision":"deny"}` |
| Reply | `POST /api/sessions/{pty_id}/input` | `{"text":"…","submit":true}` |
| Open | deep link `gomote://session/{device}/{pty_id}` | — |

Allow writes `\r` (Enter selects the default option), Deny writes `\x1b` (Esc).
Reply writes the text followed by `\r`.

### 8.1 Round trip

```mermaid
sequenceDiagram
    autonumber
    participant C as claude
    participant H as gomote-agent hook
    participant A as Agent
    participant S as SessionService
    participant U as User

    C->>H: Notification hook (stdin JSON)
    H->>A: POST /internal/hook (127.0.0.1, 500 ms, exit 0)
    A->>A: map session_id → PTY, build Event (seq)
    A-->>S: WS /ws/events {kind:"permission", command}
    S->>U: notification (Allow / Deny / Reply)
    U->>S: Allow
    S->>A: POST /api/sessions/{id}/approve
    A->>A: ApprovalGuard: prompt still on screen?
    alt prompt valid
        A->>C: write "\r"
        A-->>S: event {kind:"resolved"}
        S->>U: dismiss notification
    else stale
        A-->>S: 409 stale_or_unknown_prompt
        S->>U: open terminal + "answer in the terminal"
    end
```

### 8.2 ApprovalGuard

Writing Enter blindly is dangerous: the prompt may have moved on, the session may
be sitting at a shell prompt, or another device already answered. The agent
accepts an approval only if **all** hold:

1. the event exists, is `permission`, and is younger than 25 s;
2. the session's last 8 KB of scrollback still matches a prompt pattern;
3. no output arrived after the event timestamp that invalidates the pattern;
4. the event has not been resolved already (single use).

Otherwise → `409 {"reason":"stale_or_unknown_prompt"}`. The app opens the
terminal and shows "Please answer in the terminal". This is intentionally
conservative: a wrong Enter is worse than an extra tap.

`deny` goes through the same guard (Esc on a shell prompt is harmless, but the
prompt check keeps it consistent). A successful action emits `resolved`.

## 9. Android foreground service

Why: Android freezes background WebSockets. Without a foreground service,
notifications only arrive while the app is open — useless.

```
SessionService (started, START_STICKY, exported=false)
  foregroundServiceType="remoteMessaging"
  notification: silent, ongoing, "Watching N sessions" + [Stop] [Open]
  one WebSocket per enabled device (cap 3), since = lastSeq per device
```

Lifecycle:

- started when the user enables **Background notifications** in Settings
  (per device toggle, global switch for the service);
- reconnect with exponential backoff `1s, 2s, 4s, 8s, 16s, 30s, 60s` (±20 %
  jitter), reset on a successful `hello`;
- `ConnectivityManager.NetworkCallback` triggers an immediate reconnect;
- stop from the ongoing notification or the Settings switch; never start on boot
  by default;
- if the process is killed, `START_STICKY` restarts it and `since` replays the gap.

Permissions: `FOREGROUND_SERVICE`, `FOREGROUND_SERVICE_REMOTE_MESSAGING` (34+),
`POST_NOTIFICATIONS`, `ACCESS_NETWORK_STATE`. Battery-optimisation exemption is
offered as an explanation + Settings intent, never requested silently.

## 10. Notification specification

| | Questions | Finished |
|---|---|---|
| channel id | `gomote_questions` | `gomote_finished` |
| importance | `HIGH` | `LOW` |
| sound / vibration | default / short | none / none |
| category | `REMINDER` | `PROGRESS` |
| visibility | `PRIVATE` (command hidden on lock screen) | `PRIVATE` |

Content: title = `<device> · <folder>`, body = hook message, `BigTextStyle` with
the command in monospace-ish text. Actions: permission → **Allow**, **Deny**,
**Reply**; question → **Reply**; finished → **Open** only. `Reply` is a
`RemoteInput` direct-reply action; the typed text is sent to `/input`.

Rules:

- **dedupe key** = `device|claude_id|kind`; a newer event replaces the previous
  notification (same id) instead of stacking;
- **suppression**: if the app is foreground on that exact session, show an in-app
  banner and skip the system notification;
- **rate limit**: `finished` at most once per session per 30 s; `permission`
  never dropped; global cap 5 notifications/min/device (excess folded into a
  summary);
- **grouping**: one group per device with a summary notification;
- **stale**: notifications older than 10 min without action are removed when the
  session exits, and actions on them fail closed (409 → open terminal);
- tapping the body opens the TUI at that session (deep link, back stack:
  devices → projects → sessions → terminal).

## 11. Privacy & security

- Content stays on the tailnet; no FCM, no third-party push.
- Lock screen shows `GoMote — a session needs you` unless the user opts into
  showing the command (`VISIBILITY_PRIVATE` + public version).
- Hook listener: loopback + bearer; config file `0600`; constant-time compare.
- Notification actions require the app's token; a stolen phone without unlock
  cannot act (notification actions are behind the lock screen by default).
- Logs redact commands (`Bash ***`) at info level; debug logs opt-in.

## 12. Failure modes

| Failure | Behaviour |
|---|---|
| hooks not installed | no hook events; heuristic `waiting` if the session is being watched; Settings shows "hooks: not installed" with the install command |
| agent down | hook exits 0, event lost; app shows device offline |
| wrong token | 401; Settings row "token rejected" |
| tailnet down | service backs off; notifications resume on reconnect with replay |
| duplicate hook fires | dedupe key replaces, one notification |
| session exited | `exited` event, actions removed |
| approval too late | 409, app opens terminal |
| notification permission denied | in-app banners only, Settings deep-links to system settings |
| service killed by OEM | sticky restart; document battery whitelist per OEM |

## 13. Testing

- **Unit (agent)**: hook payload → event mapping, dedupe, ring replay, guard
  patterns (fixtures from real prompts), single-use approval, rate limits.
- **Integration (agent)**: fake `claude` shell script that prints a prompt and
  waits; run hook binary against it; assert notification event and that Allow
  produces `\r` only while the prompt is on screen.
- **Android**: service reconnect/backoff with a local fake WS; notification
  builder unit tests (channel, actions, ids); manual matrix on API 26/31/34/35,
  including locked screen and Do Not Disturb.
- **E2E manual**: WSL agent + phone on tailnet, close app, trigger permission,
  answer from the shade, verify TUI continues.

## 14. Rollout

| Phase | Contents | Exit criteria |
|---|---|---|
| P0 | EventHub + `/ws/events` + `install-hooks` + events in logs | hook event visible in `gomote-agent -v` |
| P1 | `SessionService` + channels + finished/question notifications | notification arrives with the app swiped away |
| P2 | Allow / Deny / Reply + ApprovalGuard + `resolved` fan-out | answer from the shade, TUI continues |
| P3 | heuristic `waiting`, grouping, suppression, lock-screen privacy | no notification for the session on screen |
| P4 | optional: quiet hours, per-folder mute, boot start | — |

## 15. Open decisions

1. Auto-install hooks as part of `gomote-agent setup`, or keep it a separate
   explicit command? (proposal: separate, with a one-line hint in Settings)
2. Is **Deny** from the shade worth the extra failure mode? (proposal: yes, but
   guarded like Allow)
3. Lock screen default: hide the command? (proposal: hide)
4. Max enabled devices in the service: 3 enough?
5. Quiet hours / per-folder mute in P4 or drop entirely?
