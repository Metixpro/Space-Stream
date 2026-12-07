# Movra Stream (`v2.1.0`)

> **Ultra-low-latency Telegram MTProto streaming gateway, automated ingestion REST API, & Iran edge caching relay in pure Go (`CGO_ENABLED=0`), complete with an interactive TrueColor TUI installer, zero-downtime GitHub auto-updater, automatic rollback, and bilingual Telegram management console (`FA` / `EN`).**

[![Version](https://img.shields.io/badge/Release-v2.1.0-10B981?style=flat-square)](docs/API.md)
[![Go](https://img.shields.io/badge/Go-1.26+-00ADD8?style=flat-square&logo=go)](https://go.dev/)
[![Platform](https://img.shields.io/badge/Target-Debian%2012%2F13%20%7C%20Ubuntu%2024.04-A81D33?style=flat-square)](https://www.debian.org/)
[![License](https://img.shields.io/badge/License-GPL--3.0-blue.svg?style=flat-square)](LICENSE)

Movra Stream turns any private Telegram channel into a rock-solid, seekable HTTPS streaming origin for **VLC**, **MX Player**, **mpv**, and **ExoPlayer**—now featuring a full **Automation REST API** (`/api/v1`) and **Telegram API Key Manager** (`/api`) so external scripts, CMS panels, and encoders can upload videos or ingest remote URLs automatically without manual admin intervention.

---

## Core Architecture

```mermaid
flowchart LR
    CMS[Automation Script / CMS] -->|POST /api/v1/upload & /upload-url\nBearer mvk_...| ORIGIN
    TG[(Private Telegram Channel)] <-->|MTProto Pool / AES-256 Tokens| ORIGIN[Origin Server\nserve]
    ORIGIN -->|L1 RAM + L2 Disk 1 MiB LRU| EDGE1[Edge Caching Relay #1\nrelay]
    ORIGIN -->|L1 RAM + L2 Disk 1 MiB LRU| EDGE2[Edge Caching Relay #2\nrelay]
    EDGE1 -->|HTTP 206 Seekable Stream| PLAYER[VLC / MX Player / Clients]
    EDGE2 -->|Round-Robin / Failover| PLAYER
    ORIGIN -.->|Management Bot EN/FA\n/api • /bots • /cache • /relays| ADMIN((Authorized Admin))
```

### What's New in `v2.1.0`

- **Automation REST API (`internal/gateway/api.go`, `internal/tgpool/upload.go`)** — See full **[Read-Docs API Reference (`docs/API.md`)](docs/API.md)**:
  - `POST /api/v1/upload`: Direct `multipart/form-data` video upload straight into your private Telegram channel via MTProto, returning an instant seekable HTTPS stream link.
  - `POST /api/v1/upload-url`: Automated remote URL ingestion (movies, multi-quality series episodes, or hardsubbed Persian releases) with streaming quota enforcement and automatic temp-file cleanup.
  - `POST /api/v1/links`, `GET /api/v1/links`, `DELETE /api/v1/links/{id}`, and `GET /api/v1/usage`: Programmatic link generation, listing, revocation, and real-time quota inspection.
- **Telegram API Keys & Quota Console (`/api`, `internal/bot/apikeys_ui.go`, `internal/store/apikeys.go`)**:
  - **Create & Reveal API Keys**: Generates `mvk_...` credentials stored hashed (`SHA-256`) + encrypted (`AES-256-GCM`) in SQLite.
  - **Live Endpoint Switching**: Change the API base domain or route prefix (`/api/v1`) directly inside Telegram without restarting the service.
  - **Ban & Temporary Freeze**: Permanently **Ban** (`403`) or temporarily **Freeze** (`423`, e.g. `1h`, `6h`, `24h`, `7d`, or custom duration) any API key with one tap.
  - **Multi-Window Quotas (`Daily` / `Weekly` / `Monthly`)**: Set granular limits per key on **Requests (`Rebs`)**, **Uploaded Files** (e.g. `1` file), and **Storage Space** (e.g. `1GB`), plus live usage breakdown in both Persian and English.

### Core Platform Capabilities

- **Zero-Copy 2-Tier Hybrid Cache (`internal/blockstore`)**: Aligned 1 MiB block engine combining an ultra-fast in-memory LRU (`RAM_CACHE_MB`) and persistent disk LRU (`CACHE_MAX_MB`), backed by singleflight request coalescing and adaptive sliding-window readahead (`READAHEAD_BLOCKS`).
- **Dynamic Multi-Bot MTProto Pool (`internal/tgpool`)**: Register a primary management bot plus dedicated stream bots, hot-add/remove tokens inside Telegram via `/bots` with `AES-256-GCM` encryption, and tune per-bot concurrency live.
- **Native Edge Caching Relay (`internal/relay`, `relay` subcommand)**: Lightweight caching relays with `--relay` requiring **zero Telegram credentials**, caching hot byte ranges locally in L1 RAM + L2 disk, authenticating to Origin via `RELAY_SHARED_SECRET`, and integrating into Telegram `/relays` Round-Robin fleet distribution.
- **Interactive TrueColor TUI & Self-Updater (`install.sh`, `update.sh`)**: Zero-dependency Bash TUI (`movra-ctl`) with automated **Caddy** / **Nginx + Certbot** HTTPS setup, UFW rules, and GitHub auto-updater (`movra-update`) with `/healthz` verification and automatic `.prev` rollback.

---

## Quick API Usage Examples

> Full endpoint documentation, error codes, and Python examples are available in **[`docs/API.md`](docs/API.md)**.

```bash
# 1. Upload a local video file directly to your private channel & get a stream URL
curl -X POST "https://stream.example.com/api/v1/upload" \
  -H "Authorization: Bearer mvk_YOUR_API_KEY" \
  -F "file=@Breaking.Bad.S01E01.1080p.mkv" \
  -F "caption=Breaking Bad S01E01 - 1080p" \
  -F "expiry=never"

# 2. Auto-ingest a remote file URL (e.g., movie with Persian subtitles)
curl -X POST "https://stream.example.com/api/v1/upload-url" \
  -H "Authorization: Bearer mvk_YOUR_API_KEY" \
  -H "Content-Type: application/json" \
  -d '{"url": "https://source.example/Movie.PersianSub.mp4", "expiry": "never"}'

# 3. Check remaining daily / weekly / monthly quotas
curl -H "Authorization: Bearer mvk_YOUR_API_KEY" \
  "https://stream.example.com/api/v1/usage"
```

---

## One-Line `bash` Installation

Because **`Metixpro/Space-Stream`** is a **private repository**, authenticate with a read-only GitHub Personal Access Token (PAT):

### 1. Main Origin Server (Foreign VPS)

```bash
GITHUB_TOKEN="YOUR_GITHUB_PAT" bash -c 'curl -fsSL -H "Authorization: Bearer $GITHUB_TOKEN" https://raw.githubusercontent.com/Metixpro/Space-Stream/main/install.sh | sudo -E bash'
```

### 2. Edge Caching Relay Server (Iran / Edge VPS)

```bash
GITHUB_TOKEN="YOUR_GITHUB_PAT" bash -c 'curl -fsSL -H "Authorization: Bearer $GITHUB_TOKEN" https://raw.githubusercontent.com/Metixpro/Space-Stream/main/install.sh | sudo -E bash -s -- --relay'
```

> [!NOTE]
> The installer uses ephemeral HTTP header authorization during `git clone`/`git fetch` and never writes your GitHub token into `.git/config`. If you opt in interactively (or pass `--github-token`), it saves the token strictly to `/etc/movra-stream-github.env` (`chmod 0600`, root-only) for seamless automated updates.

### Alternative: SSH Clone Install

```bash
git clone git@github.com:Metixpro/Space-Stream.git /opt/movra-stream
cd /opt/movra-stream
sudo bash install.sh          # Launch full interactive TUI console
```

### Safe Inspection Before Modifying Anything

```bash
bash install.sh --tui-preview        # Render TrueColor TUI preview without root or changes
bash install.sh --dry-run            # Inspect OS, Go, ports 80/443, proxy & UFW
bash install.sh --dry-run --relay    # Inspect environment for Edge Relay mode
```

---

## Interactive TUI & Auto-Update Engine

Once installed, Movra registers global shortcuts at `/usr/local/bin/movra-ctl` and `/usr/local/bin/movra-update`:

| Command | Purpose |
| :--- | :--- |
| `sudo movra-ctl` | Open the interactive TUI Control Matrix & live Telemetry dashboard |
| `sudo movra-update` | Pull latest commits from GitHub, rebuild binary, restart active services & verify `/healthz` |
| `sudo movra-update --force` | Force full rebuild & restart even when already on the latest commit |
| `sudo movra-ctl --rollback` | Immediately restore `/usr/local/bin/movra-stream-bot.prev` and restart services |
| `sudo movra-ctl --enable-auto-update` | Install & enable daily systemd timer (`movra-stream-autoupdate.timer`) |
| `sudo movra-ctl --disable-auto-update` | Stop and remove the daily auto-update timer |
| `movra-stream-bot version` | Show embedded version, Git commit SHA, build timestamp, and Go architecture |

---

## Telegram Management Panel (`EN` & `FA`)

Send `/start` inside your private chat with the management bot (accessible strictly to numeric IDs listed in `ALLOWED_USER_IDS`):

| Command | Description |
| :--- | :--- |
| `/start` | Open interactive control dashboard with inline navigation buttons |
| `/api` | Create/manage API keys, change API endpoint, view usage, ban/freeze keys & set daily/weekly/monthly limits |
| `/link` | Generate a direct player link from a video file or channel post link |
| `/links` | Browse, inspect, and revoke previously generated stream links |
| `/bots` | Add/remove extra MTProto stream bot tokens live and tune `STREAM_BOT_CONCURRENCY` |
| `/cache` | Inspect real-time L1 RAM & L2 Disk hit ratio, adjust limits, or clear cached blocks |
| `/relays` | Register edge relay URLs, probe live `/healthz?deep=1`, and toggle Round-Robin distribution |
| `/settings` | Adjust `EDGE_CACHE_SECONDS`, `READAHEAD_BLOCKS`, `MAX_ACTIVE_STREAMS`, and channel defaults |
| `/status` | Live telemetry: active streams, byte throughput, cache hit rate, and pool health |
| `/channel` | Bind or switch the backing private Telegram video channel |
| `/lang` | Switch panel UI dynamically between English (`en`) and Persian (`fa`) |
| `/cancel` | Cancel any active multi-step input flow |

---

## Documentation & Deployment Templates

- **[`docs/API.md`](docs/API.md)** — Complete REST API documentation, authentication, endpoints, quotas, and examples
- **[`docs/TROUBLESHOOTING.md`](docs/TROUBLESHOOTING.md)** — Diagnostics, HTTP range verification, proxy tuning, and Telegram connectivity
- **[`.env.example`](.env.example)** — Annotated Origin configuration template
- **[`deploy/Caddyfile.example`](deploy/Caddyfile.example)** & **[`deploy/Caddyfile.iran-relay.example`](deploy/Caddyfile.iran-relay.example)** — Reverse proxy configurations for Origin (`/stream/*`, `/api/*`) and Iran Edge Relays
- **[`deploy/nginx.iran-edge-cache.conf.example`](deploy/nginx.iran-edge-cache.conf.example)** — Nginx edge slice caching template

---

## Security & Systemd Hardening

- Runtime configs (`/etc/movra-stream-bot/config.env`, `/etc/movra-stream-relay/relay.env`) and GitHub PAT env (`/etc/movra-stream-github.env`) are written atomically with `0600` permissions.
- Dynamically added stream bot tokens and API keys (`mvk_...`) are hashed (`SHA-256`) and encrypted at rest inside SQLite using `AES-256-GCM`.
- Remote URL ingestion (`/api/v1/upload-url`) blocks private/loopback SSRF targets by default and enforces remaining byte quotas mid-stream.
- All systemd units enforce `NoNewPrivileges=yes`, `PrivateTmp=yes`, `ProtectSystem=strict`, `ProtectHome=yes`, `LockPersonality=yes`, `MemoryDenyWriteExecute=yes`, `LimitNOFILE=65535`, and `TasksMax=65535`.

---

## License & Attribution

Licensed under the **GNU General Public License v3.0 (GPL-3.0)** — see [`LICENSE`](LICENSE).
Derived from [`Aryan-mor/jellyfin-telegram`](https://github.com/Aryan-mor/jellyfin-telegram) and extensively re-engineered for direct Telegram channel streaming, multi-bot pooling, L1/L2 caching, Edge Relay fleets, and REST API automation (see [`NOTICE`](NOTICE)).
