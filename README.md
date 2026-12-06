# Movra Stream

> **Ultra-low-latency Telegram MTProto streaming gateway & edge caching relay in pure Go (`CGO_ENABLED=0`), complete with an interactive TrueColor TUI installer, zero-downtime GitHub auto-updater, automatic rollback, and full Telegram management console.**

[![Go](https://img.shields.io/badge/Go-1.26+-00ADD8?style=flat-square&logo=go)](https://go.dev/)
[![Platform](https://img.shields.io/badge/Target-Debian%2012%2F13%20%7C%20Ubuntu%2024.04-A81D33?style=flat-square)](https://www.debian.org/)
[![License](https://img.shields.io/badge/License-GPL--3.0-blue.svg?style=flat-square)](LICENSE)

Movra Stream turns any private Telegram channel into a rock-solid, seekable HTTPS streaming origin for **VLC**, **MX Player**, **mpv**, and **ExoPlayer**, with an optional **Iran Edge Caching Relay** architecture that offloads domestic bandwidth and survives cross-border jitter without requiring Telegram credentials on edge nodes.

---

## Core Architecture

```mermaid
flowchart LR
    TG[(Private Telegram Channel)] -->|MTProto Pool / AES-256 Tokens| ORIGIN[Origin Server\nserve]
    ORIGIN -->|L1 RAM + L2 Disk 512 KiB LRU| EDGE1[Edge Caching Relay #1\nrelay]
    ORIGIN -->|L1 RAM + L2 Disk 512 KiB LRU| EDGE2[Edge Caching Relay #2\nrelay]
    EDGE1 -->|HTTP 206 Seekable Stream| PLAYER[VLC / MX Player / Clients]
    EDGE2 -->|Round-Robin / Failover| PLAYER
    ORIGIN -.->|Management Bot EN/FA| ADMIN((Authorized Admin))
```

### What Makes Movra Stream Different

- **Zero-Copy 2-Tier Hybrid Cache (`internal/blockstore`)**: Aligned 512 KiB block engine combining an ultra-fast in-memory LRU (`RAM_CACHE_MB`) and persistent disk LRU (`CACHE_MAX_MB`), backed by singleflight request coalescing and adaptive sliding-window readahead (`READAHEAD_BLOCKS`). Scrubbing or seeking in a multi-gigabyte 4K MKV responds almost instantaneously without downloading the entire file upfront.
- **Dynamic Multi-Bot MTProto Pool (`internal/tgpool`)**: Register a primary management bot plus one or more dedicated stream bots, then add/remove stream tokens dynamically inside Telegram via `/bots` with `AES-256-GCM` encryption in SQLite (`internal/store`) and hot-configurable concurrency.
- **Native Edge Caching Relay (`internal/relay`, `relay` subcommand)**: Deploy lightweight caching relays with a single flag (`--relay`). Relays require **zero Telegram API credentials or bot sessions**, cache hot byte ranges locally in L1 RAM + L2 disk, authenticate to Origin via `RELAY_SHARED_SECRET` when configured, and integrate into Telegram `/relays` fleet distribution (Round-Robin or Primary failover).
- **Interactive TrueColor TUI Control Matrix (`install.sh`, `movra-ctl`)**: Zero-dependency Bash TUI with system telemetry, arrow-key navigation, Braille progress spinners, DNS verification, automated **Caddy** / **Nginx + Certbot** HTTPS setup, and UFW port management.
- **GitHub Self-Updater with Auto-Rollback (`update.sh`, `movra-update`)**: Pulls commits directly from GitHub (supporting private repos via `0600` PAT or SSH), compiles a static binary stamped with version/commit metadata, stores a `.prev` backup, hot-restarts all active `movra-stream*` services, probes `/healthz`, and **automatically rolls back** to `.prev` if any service fails health verification.

---

## One-Line `bash` Installation

Because **`Metixpro/movra-stream`** is a **private repository**, authenticate with a read-only GitHub Personal Access Token (PAT):

### 1. Main Origin Server (Foreign VPS)

```bash
GITHUB_TOKEN="YOUR_GITHUB_PAT" bash -c 'curl -fsSL -H "Authorization: Bearer $GITHUB_TOKEN" https://raw.githubusercontent.com/Metixpro/movra-stream/main/install.sh | sudo -E bash'
```

### 2. Edge Caching Relay Server (Iran / Edge VPS)

```bash
GITHUB_TOKEN="YOUR_GITHUB_PAT" bash -c 'curl -fsSL -H "Authorization: Bearer $GITHUB_TOKEN" https://raw.githubusercontent.com/Metixpro/movra-stream/main/install.sh | sudo -E bash -s -- --relay'
```

> [!NOTE]
> The installer uses ephemeral HTTP header authorization during `git clone`/`git fetch` and never writes your GitHub token into `.git/config`. If you opt in interactively (or pass `--github-token`), it saves the token strictly to `/etc/movra-stream-github.env` (`chmod 0600`, root-only) for seamless automated updates.

### Alternative: SSH Clone Install

```bash
git clone git@github.com:Metixpro/movra-stream.git /opt/movra-stream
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

## CLI Quick Reference (`movra-stream-bot`)

```text
movra-stream-bot [-env FILE] [-v] [-version] <command> [options]

Commands:
  serve    Run the Origin HTTP streaming gateway and Telegram management bot (default)
  relay    Run a high-concurrency Edge Caching Relay server (no Telegram credentials needed)
  init     One-time local CLI setup to write a restricted (0600) config file
  check    Verify config, management bot, and MTProto stream bots, then exit
  version  Print build version, commit, date, and Go runtime details
```

See [`.env.example`](.env.example), [`deploy/Caddyfile.example`](deploy/Caddyfile.example), [`deploy/Caddyfile.iran-relay.example`](deploy/Caddyfile.iran-relay.example), [`deploy/nginx.iran-edge-cache.conf.example`](deploy/nginx.iran-edge-cache.conf.example), and [`docs/TROUBLESHOOTING.md`](docs/TROUBLESHOOTING.md) for manual deployments and reverse-proxy templates.

---

## Security & Systemd Hardening

- Runtime configs (`/etc/movra-stream-bot/config.env`, `/etc/movra-stream-relay/relay.env`) and GitHub PAT env (`/etc/movra-stream-github.env`) are written atomically with `0600` permissions.
- Dynamically added stream bot tokens are encrypted at rest inside SQLite using `AES-256-GCM`.
- All systemd units enforce `NoNewPrivileges=yes`, `PrivateTmp=yes`, `ProtectSystem=strict`, `ProtectHome=yes`, `LockPersonality=yes`, `MemoryDenyWriteExecute=yes`, `LimitNOFILE=65535`, and `TasksMax=65535`.
- Signed/tokenized stream URLs enforce optional capacity limits (`MAX_ACTIVE_STREAMS`), shared relay secrets (`RELAY_SHARED_SECRET`), and strict `ALLOWED_USER_IDS` allowlists.

---

## License & Attribution

Licensed under the **GNU General Public License v3.0 (GPL-3.0)** — see [`LICENSE`](LICENSE).
Derived from [`Aryan-mor/jellyfin-telegram`](https://github.com/Aryan-mor/jellyfin-telegram) and extensively re-engineered for direct Telegram channel streaming, multi-bot pooling, L1/L2 caching, and Edge Relay fleets (see [`NOTICE`](NOTICE)).
