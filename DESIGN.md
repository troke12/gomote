# GoMote — Design Doc

**Goal:** Satu app Android untuk mengelola semua session Claude Code yang tersebar di
beberapa machine (laptop + desktop) yang saling terhubung via **Tailscale** — tanpa
pindah-pindah fisik, tanpa Claude mobile app.

## 1. Masalah

- Claude Code jalan di terminal di 2+ mesin (account berbeda per mesin).
- Sekarang harus SSH / pindah fisik buat switch account & session.
- Butuh live access (bukan cuma list), plus security layer.

## 2. Arsitektur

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

1. **Agent (Go)** — satu binary per machine, me-*spawn* & me-*own* PTY tempat
   `claude` jalan. Streaming output via WebSocket, terima input.
2. **Android app (Kotlin/Compose)** — discover agent, list session, live
   terminal view.
3. **Security** — bearer token per agent + Tailscale ACL. Traffic tidak pernah
   keluar tailnet.

## 3. Keputusan desain

### 3.1 Agent yang own PTY (bukan capture terminal existing)

Session lama di plain terminal window sulit di-capture dengan reliable.
Agent me-launch `claude` dalam PTY yang dia own:

- Output streaming real-time (bukan polling `tmux capture-pane`)
- Input injection langsung (bukan `tmux send-keys` yang race-prone)
- WebSocket putus → proses tetap jalan, reconnect → replay scrollback

Konsekuensi: session yang sudah jalan perlu di-restart lewat agent sekali.

### 3.2 Transport: WebSocket + bearer token

- `GET /api/info` → `{device_name, hostname, version, tailscale_ip}`
- `GET /api/sessions` → list session + status
- `POST /api/sessions` → spawn session baru `{cwd, profile}`
- `DELETE /api/sessions/{id}` → kill session
- `GET /ws/sessions/{id}` → WebSocket: output stream + input (bearer di
  handshake)

### 3.3 Discovery

Fase 1: **statis** (MagicDNS name / tailscale IP disimpan di app).
Fase 4: broadcast/mDNS auto-discover.

## 4. Struktur repo

```
gomote/
  DESIGN.md            — dokumen ini
  README.md            — quickstart
  agent/               — Go agent (satu binary per machine)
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

| Layer | Mekanisme |
|---|---|
| Jaringan | Traffic tetap dalam tailnet (WireGuard) |
| ACL | Tailscale ACL: hanya device milik lo yang boleh akses port agent |
| Aplikasi | Bearer token acak 32 byte per agent |
| App-side | Token di EncryptedSharedPreferences |
| Opsional | mTLS, IPnPin |

## 6. Roadmap

| Fase | Isi |
|---|---|
| **0 (sekarang)** | Design doc + skeleton |
| 1 | Agent Go penuh: spawn PTY, streaming, auth |
| 2 | Android app: list device/session, terminal view |
| 3 | Multi-session per device, persistence agent restart |
| 4 | Auto-discovery (mDNS), push notif "Claude selesai jawab" |
| 5 | (Opsional) full VT100 emulation |

## 7. Open questions

- MagicDNS atau IP statis per host? → statis dulu, gampang.
- Solo user → bearer token cukup, tidak perlu OAuth.
