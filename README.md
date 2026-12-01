# GoMote

Android app untuk manage session **Claude Code** dari semua mesin lo lewat
**Tailscale** — tanpa pindah fisik, tanpa Claude mobile app.

Lihat [`DESIGN.md`](./DESIGN.md) untuk arsitektur lengkap.

## Struktur

```
agent/     — Go agent per-machine (PTY manager + WebSocket server)
android/   — Android app (Kotlin / Jetpack Compose)
```

## Quickstart (setelah fase 1)

```bash
# di tiap mesin
cd agent && go build -o gomote-agent .
GOMOTE_TOKEN=$(openssl rand -hex 32) ./gomote-agent

# di Android
cd android && ./gradlew installDebug
```

## Catatan

- Bearer token **tidak** di-commit — generate & simpan lokal.
- Semua traffic lewat tailnet; ACL Tailscale sebagai lapis kedua.
