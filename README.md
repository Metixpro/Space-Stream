<div align="center">

<img src="docs/assets/banner.gif" alt="Space Stream — Zero-Copy Telegram MTProto Streaming Gateway" width="100%">

<br><br>

<a href="https://github.com/Metixpro/Space-Stream/releases/tag/v2.1.0">
  <img src="https://img.shields.io/badge/Release-v2.1.0-000000?style=for-the-badge&logo=github&logoColor=white" alt="Release v2.1.0">
</a>
<a href="https://go.dev/">
  <img src="https://img.shields.io/badge/Go-1.26+-000000?style=for-the-badge&logo=go&logoColor=white" alt="Go 1.26+">
</a>
<a href="https://github.com/Metixpro/Space-Stream/releases/tag/v2.1.0">
  <img src="https://img.shields.io/badge/Linux-amd64%20%7C%20arm64-000000?style=for-the-badge&logo=linux&logoColor=white" alt="Linux amd64 | arm64">
</a>
<a href="LICENSE">
  <img src="https://img.shields.io/badge/License-GPL--3.0-000000?style=for-the-badge&logo=gnu&logoColor=white" alt="License GPL-3.0">
</a>
<a href="https://github.com/Metixpro">
  <img src="https://img.shields.io/badge/Author-Metixpro-000000?style=for-the-badge&logo=github&logoColor=white" alt="Metixpro">
</a>
<a href="https://github.com/evixorg">
  <img src="https://img.shields.io/badge/Co--Author-evixorg-000000?style=for-the-badge&logo=github&logoColor=white" alt="evixorg">
</a>

<br><br>

<p>
  <a href="#03--quick-install">Install</a> ·
  <a href="#01--architecture">Architecture</a> ·
  <a href="#02--core-capabilities">Features</a> ·
  <a href="#04--automation-rest-api-apiv1">REST API</a> ·
  <a href="#05--telegram-management-console-en--fa">Bot Panel</a> ·
  <a href="#06--verified-performance--stress-tests">Benchmarks</a> ·
  <a href="#07--security-docs--license">Docs</a>
</p>

</div>

```console
➜  ~ space-stream-bot --about
Space Stream v2.1.0 — zero-copy Telegram MTProto video streaming gateway,
automated ingestion REST API (/api/v1), & native Iran edge caching relay in pure Go (CGO_ENABLED=0).
Turns any private Telegram channel into a seekable HTTP 206 origin for VLC, MX Player, mpv & ExoPlayer,
managed through a bilingual (EN / FA) Telegram console and a TrueColor terminal control matrix (space-ctl).
```

---

## `01` — Architecture

<div align="center">

<img src="docs/assets/architecture.svg" alt="Space Stream System Architecture" width="100%">

</div>

- **Origin (`serve`)** connects to your private Telegram channel via an MTProto bot pool, caches aligned **1 MiB** blocks across shared **L1 RAM** and **L2 Disk LRU**, coalesces concurrent fetches with **singleflight**, and serves seekable `HTTP 206` streams plus `/api/v1/*`.
- **Edge Caching Relay (`relay`)** runs on Iran or regional edge VPS nodes with **zero Telegram credentials**, caching hot `1 MiB` chunks locally, verifying upstream links via `X-Space-Relay-Key`, and scaling horizontally with Round-Robin fleet distribution.

---

## `02` — Core Capabilities

<table>
<tr>
<td width="33%" valign="top">

### ⚡ 2-Tier Lock-Free Cache
Aligned 1 MiB block engine combining shared **L1 RAM** (`RAM_CACHE_MB`) and persistent **L2 Disk LRU** (`CACHE_MAX_MB`) with `ReadAt`, singleflight coalescing, and adaptive sequential readahead (`READAHEAD_BLOCKS`).

</td>
<td width="33%" valign="top">

### 🤖 Dynamic Multi-Bot Pool
Register a primary management bot plus dedicated MTProto stream bots, hot-add or remove tokens live inside Telegram via `/bots` with `AES-256-GCM` encryption, and tune per-bot concurrency (`1–16`) with zero restarts.

</td>
<td width="33%" valign="top">

### 🔌 Automation REST API
Direct multipart uploads (`POST /api/v1/upload`), remote URL auto-ingest (`POST /api/v1/upload-url`), programmatic stream link lifecycle, and real-time quota enforcement (`ssk_...` keys) for CMS panels and encoders.

</td>
</tr>
<tr>
<td width="33%" valign="top">

### 🛰 Native Edge Caching Relay
Deploy `--relay` nodes with zero Telegram secrets, `/healthz?deep=1` upstream checks, optional `RELAY_SHARED_SECRET` header authentication, and `/relays` fleet health checks + Round-Robin link rotation.

</td>
<td width="33%" valign="top">

### 🎛 Bilingual Telegram Panel
Manage everything inside private chat (`EN` / `FA`): create links (`1h`, `2h`, custom, permanent), resize RAM/Disk cache live, Ban or temporarily Freeze API keys, set Daily/Weekly/Monthly quotas, and inspect live Mbps.

</td>
<td width="33%" valign="top">

### 🖥 TrueColor TUI & Auto-Updater
Zero-dependency Bash control matrix (`space-ctl`) with automated **Caddy** / **Nginx + Certbot** HTTPS setup, `UFW` rules, `space-update` GitHub rebuilds with `/healthz` checks, `.prev` rollback, and daily systemd timer.

</td>
</tr>
</table>

---

## `03` — Quick Install

Run the interactive TrueColor TUI installer on **Debian 12/13** or **Ubuntu 24.04** (`amd64` / `arm64`):

### 1. Main Origin Server (Foreign VPS)

```bash
curl -fsSL https://raw.githubusercontent.com/Metixpro/Space-Stream/main/install.sh | sudo bash
```

### 2. Edge Caching Relay Server (Iran / Edge VPS)

```bash
curl -fsSL https://raw.githubusercontent.com/Metixpro/Space-Stream/main/install.sh | sudo bash -s -- --relay
```

<details>
<summary>Alternative install methods: Git clone, dry-run preview &amp; pre-built release binaries</summary>

**Git Clone Install:**
```bash
git clone https://github.com/Metixpro/Space-Stream.git /opt/space-stream
cd /opt/space-stream
sudo bash install.sh
```

**Safe Dry-Run & TUI Preview (no root, no changes):**
```bash
bash install.sh --tui-preview        # Render TrueColor TUI dashboard preview
bash install.sh --dry-run            # Inspect OS, Go, ports 80/443, proxy & UFW
bash install.sh --dry-run --relay    # Inspect environment for Edge Relay mode
```

**Pre-built Static Binary (`v2.1.0` — `amd64` / `arm64`):**
```bash
curl -fLO https://github.com/Metixpro/Space-Stream/releases/download/v2.1.0/space-stream-bot_2.1.0_linux_amd64.tar.gz
curl -fLO https://github.com/Metixpro/Space-Stream/releases/download/v2.1.0/SHA256SUMS.txt
sha256sum --ignore-missing -c SHA256SUMS.txt
tar -xzf space-stream-bot_2.1.0_linux_amd64.tar.gz
```

> [!NOTE]
> No GitHub token is needed for the public repository. If deploying from a private fork or mirror, you can optionally pass `--github-token` / `GITHUB_TOKEN` (saved strictly in `/etc/space-stream-github.env` with `chmod 0600`, never written into `.git/config`).

</details>

### Interactive TUI Control Matrix (`space-ctl` & `space-update`)

<div align="center">

<img src="docs/assets/tui-preview.gif" alt="Space Stream TrueColor TUI Control Matrix" width="92%">

</div>

| Command | Purpose |
| :--- | :--- |
| `sudo space-ctl` | Open the interactive TUI Control Matrix & live Telemetry dashboard |
| `sudo space-update` | Pull latest commits from GitHub, rebuild static binary, restart services & verify `/healthz` |
| `sudo space-update --force` | Force full rebuild & restart even when already on the latest commit |
| `sudo space-ctl --rollback` | Immediately restore `/usr/local/bin/space-stream-bot.prev` and restart services |
| `sudo space-ctl --enable-auto-update` | Install & enable daily systemd timer (`space-stream-autoupdate.timer`) |
| `sudo space-ctl --disable-auto-update` | Stop and remove the daily auto-update timer |
| `space-stream-bot version` | Show embedded version, Git commit SHA, build timestamp, and Go architecture |

---

## `04` — Automation REST API (`/api/v1`)

Generate API keys (`ssk_...`) inside Telegram via `/api`, set optional Daily/Weekly/Monthly limits on **Requests (`Rebs`)**, **Uploaded Files**, and **Storage Space**, or switch the API domain/prefix live without restarting.

> Full schema, error codes, quota rules, and Python client examples are documented in **[`docs/API.md`](docs/API.md)**.

```bash
# 1. Direct multipart upload straight to your private Telegram channel -> instant stream link
curl -X POST "https://stream.example.com/api/v1/upload" \
  -H "Authorization: Bearer ssk_YOUR_API_KEY" \
  -F "file=@Movie.1080p.mkv" \
  -F "caption=Movie 1080p" \
  -F "expiry=never"

# 2. Remote URL auto-ingest (enforces byte quotas mid-stream & cleans temp files automatically)
curl -X POST "https://stream.example.com/api/v1/upload-url" \
  -H "Authorization: Bearer ssk_YOUR_API_KEY" \
  -H "Content-Type: application/json" \
  -d '{"url": "https://source.example/Movie.PersianSub.mp4", "expiry": "never"}'

# 3. Inspect remaining Daily / Weekly / Monthly quotas
curl -H "Authorization: Bearer ssk_YOUR_API_KEY" \
  "https://stream.example.com/api/v1/usage"
```

---

## `05` — Telegram Management Console (`EN` / `FA`)

Send `/start` in a private chat with the management bot (access restricted strictly to numeric Telegram IDs in `ALLOWED_USER_IDS`):

| Command | Description |
| :--- | :--- |
| `/start` | Open interactive control dashboard with live stats & inline navigation buttons |
| `/api` | Create/reveal `ssk_...` keys, switch API endpoint, Ban/Freeze keys, and set multi-window quotas |
| `/link` | Generate a direct HTTPS player link (`1h`, `2h`, custom duration, or permanent) |
| `/links` | Browse active stream links and revoke individually or all at once |
| `/bots` | Hot-add/remove MTProto stream bots, test private channel access, and set per-bot concurrency |
| `/cache` | Resize L1 RAM and L2 Disk LRU caps, tune read-ahead blocks, check hit ratio, or clear cache |
| `/relays` | Register edge relay nodes, probe live `/healthz?deep=1` latency, and toggle Round-Robin mode |
| `/settings` | Configure channel, stream domain, `EDGE_CACHE_SECONDS`, `MAX_ACTIVE_STREAMS`, admins, and UI language |
| `/status` | Live telemetry: active viewers, peak concurrency, Mbps throughput, Go RAM, disk & pool health |
| `/channel` | Bind or verify the private Telegram storage channel |
| `/lang` | Switch panel UI dynamically between English (`en`) and Persian (`fa`) |
| `/help` | Show command summary and usage guide |
| `/cancel` | Cancel any active multi-step input flow |

---

## `06` — Verified Performance & Stress Tests

Measured directly with Go's race detector (`go test -race -count=1 ./...`) and live HTTPS/HTTP range streaming benchmarks against a `2.19 GiB` MKV file:

<div align="center">

<img src="docs/assets/benchmarks.svg" alt="Space Stream Verified Throughput & Stress Telemetry" width="100%">

</div>

| Benchmark | Conditions | Measured Result |
| :--- | :--- | :--- |
| **1,000 Concurrent Clients (Relay + Origin)** | `go test -race` stress test across real HTTP Relay & Origin servers | `1,000.00 MiB` transferred at **`963.2 Mbps`** in `8.709s` · **`1`** origin meta call · **`4/4`** block fetches · `16.02 MiB` Go heap · **`0` errors** |
| **100 Concurrent Live Range Clients (Relay)** | Live `space-stream-bot relay` serving a `2.19 GiB` MKV on loopback | **`100/100 HTTP 206 OK`** in `0.052s` at **`2,000.1 Mbps`** · `0` errors |
| **50 Concurrent Live Range Clients (Origin)** | Live Origin HTTPS proxy serving a `2.19 GiB` MKV with byte-range seeks | **`50/50 HTTP 206 OK`** in `0.096s` at **`545.6 Mbps`** · `0` errors |
| **Race Detector Suite** | `go test -race -count=1 ./...` across all 9 Go packages | **9/9 packages passed** · `0` data races |

---

## `07` — Security, Docs & License

### Hardening Highlights
- **Restricted Credentials:** Config files (`/etc/space-stream-bot/config.env`, `/etc/space-stream-relay/relay.env`) and optional `/etc/space-stream-github.env` are written atomically with `0600` permissions; bot token chat messages are auto-deleted immediately upon submission.
- **At-Rest Encryption & Hashing:** Dynamically added stream bot tokens and revealable `ssk_...` API keys are hashed (`SHA-256`) and encrypted inside SQLite using `AES-256-GCM`.
- **SSRF & Process Isolation:** `/api/v1/upload-url` blocks private/loopback IP targets by default; systemd units enforce `NoNewPrivileges=yes`, `PrivateTmp=yes`, `ProtectSystem=strict`, `ProtectHome=yes`, `LockPersonality=yes`, `MemoryDenyWriteExecute=yes`, `LimitNOFILE=65535`, and `TasksMax=65535`.

### Documentation & Templates
- **[`docs/API.md`](docs/API.md)** — Complete REST API documentation, authentication, endpoints, quotas & Python examples
- **[`docs/TROUBLESHOOTING.md`](docs/TROUBLESHOOTING.md)** — Range playback diagnostics, proxy tuning & Telegram pool checks
- **[`.env.example`](.env.example)** — Annotated Origin environment template
- **[`deploy/Caddyfile.example`](deploy/Caddyfile.example)** & **[`deploy/Caddyfile.iran-relay.example`](deploy/Caddyfile.iran-relay.example)** — Unbuffered Caddy reverse proxy templates
- **[`deploy/nginx.iran-edge-cache.conf.example`](deploy/nginx.iran-edge-cache.conf.example)** — Nginx `slice 1m` + `proxy_cache_lock` edge caching template

### Authors
- **[@Metixpro](https://github.com/Metixpro)** — Co-author &amp; maintainer
- **[@evixorg](https://github.com/evixorg)** — Co-author &amp; collaborator

### License & Attribution
Licensed under **GNU General Public License v3.0 (GPL-3.0)** — see [`LICENSE`](LICENSE).
Derived from [`Aryan-mor/jellyfin-telegram`](https://github.com/Aryan-mor/jellyfin-telegram) and extensively re-engineered for direct Telegram channel streaming, lock-free L1/L2 caching, multi-bot pooling, Edge Relay fleets, and REST API automation (see [`NOTICE`](NOTICE)).

<div align="center">

<br>

<a href="https://github.com/Metixpro">
  <img src="https://img.shields.io/badge/Author-Metixpro-000000?style=for-the-badge&logo=github&logoColor=white" alt="Metixpro">
</a>
<a href="https://github.com/evixorg">
  <img src="https://img.shields.io/badge/Co--Author-evixorg-000000?style=for-the-badge&logo=github&logoColor=white" alt="evixorg">
</a>

<br><br>

<sub><i>Space Stream · built in Go by Metixpro &amp; evixorg</i></sub>

</div>
