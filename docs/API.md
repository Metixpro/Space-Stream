# Space Stream — REST API Reference (`v2.1.1`)

Complete technical reference for automating video uploads, remote URL ingestion (movies, series episodes, hardsubbed/muxed files), stream link issuance, and quota monitoring without manual admin intervention.

---

## 1. Overview & Architecture

```mermaid
sequenceDiagram
    autonumber
    participant Client as Automation Script / CMS
    participant API as Space Stream Origin REST API (/api/v1)
    participant Quota as SQLite Quota Engine
    participant TG as Private Telegram Channel (MTProto)
    participant Player as VLC / MX Player / Web Player

    Client->>API: POST /api/v1/upload (or /upload-url) + Bearer ssk_...
    API->>Quota: Authenticate Key (Check Ban, Freeze & Daily/Weekly/Monthly Limits)
    Quota-->>API: Authorized + Remaining Space/File/Reb Budget
    API->>TG: Upload Video via MTProto Pool & Cache Document Location
    TG-->>API: Channel Message ID & Verified Metadata
    API-->>Client: 200 OK { "stream_url": "https://.../stream/<id>.mkv", "usage": ... }
    Player->>API: GET /stream/<id>.mkv (HTTP 206 Byte-Range Seek)
```

### Key Capabilities
- **Zero Manual Admin Upload:** Push local files (`multipart/form-data`) or remote HTTP/HTTPS URLs (`JSON`) directly to your private Telegram channel and receive an instant seekable stream URL.
- **Pre-Flight & Streaming Quota Enforcement:** Before downloading remote files or buffering uploads, Space Stream checks remaining byte space (`Content-Length` + live stream byte counter), file count, and request count (`rebs`). Oversized transfers are aborted immediately with `HTTP 429` before exhausting server disk or bandwidth.
- **Dynamic Endpoint & Key Controls in Telegram (`/api`):** Generate `ssk_...` keys, switch the API base domain or route prefix (default `/api/v1`) live without restarting, permanently **Ban** keys, temporarily **Freeze** keys until a specific timestamp, or configure **Daily / Weekly / Monthly** limits in both **Persian (`FA`)** and **English (`EN`)**.

---

## 2. Base URL & Authentication

### Default Base Endpoint
```text
https://<YOUR_PUBLIC_DOMAIN>/api/v1
```
*(Both the base domain and the route prefix `/api/v1` can be changed live inside the Telegram management bot under **`/api` → `Change Endpoint`**.)*

### Authentication Headers
Every endpoint (except `/health`) requires an active API key prefixed with `ssk_`. Pass the key using either header:

```http
Authorization: Bearer ssk_YOUR_API_KEY
```
or:
```http
X-API-Key: ssk_YOUR_API_KEY
```

### Reverse Proxy Routing Requirement
Ensure your reverse proxy forwards your configured API prefix (default `/api/*`) to Space Stream Origin (`127.0.0.1:8098`) with request buffering disabled so large video uploads stream cleanly without proxy timeouts:

**Caddy (`Caddyfile`):**
```caddyfile
handle /api/* {
    reverse_proxy 127.0.0.1:8098 {
        flush_interval -1
        transport http {
            read_timeout 0
            write_timeout 0
        }
    }
}
```

**Nginx (`nginx.conf`):**
```nginx
location ^~ /api/ {
    proxy_pass http://127.0.0.1:8098;
    proxy_http_version 1.1;
    proxy_set_header Host $host;
    proxy_set_header X-Real-IP $remote_addr;
    proxy_request_buffering off;
    proxy_buffering off;
    client_max_body_size 0;
    proxy_read_timeout 3600s;
    proxy_send_timeout 3600s;
}
```

---

## 3. Quotas, Rate Windows & Key States

Each API key tracks consumption across four buckets stored in SQLite (`api_key_usage`):
- **`daily`**: UTC calendar day (`YYYY-MM-DD`)
- **`weekly`**: ISO-8601 week (`YYYY-Www`)
- **`monthly`**: UTC calendar month (`YYYY-MM`)
- **`total`**: All-time cumulative usage

For each window (`daily`, `weekly`, `monthly`), admins can configure independent caps (setting `0` means **unlimited**):
1. **`requests` (`rebs`)**: Total authenticated API calls made.
2. **`files`**: Total video files uploaded via `/upload` or `/upload-url`.
3. **`bytes` (`Space`)**: Total uploaded video bytes (e.g., `1GB` = `1073741824` bytes).

---

## 4. Endpoints Reference

### 4.1 Health Check
Check whether the API router is reachable and inspect the active route prefix. Authentication is not required.

- **Method & Path:** `GET /api/v1/health`
- **Response (`200 OK`):**
```json
{
  "ok": true,
  "service": "space-stream-api",
  "api_prefix": "/api/v1"
}
```

---

### 4.2 Get Key Status & Usage Quotas
Inspect the authenticated API key's metadata, active status, configured limits, and current daily/weekly/monthly/all-time usage counters. Consumes `1` request (`reb`).

- **Method & Path:** `GET /api/v1/usage` *(alias: `GET /api/v1/me`)*
- **Headers:** `Authorization: Bearer ssk_...`
- **Response (`200 OK`):**
```json
{
  "ok": true,
  "key": {
    "id": "a1b2c3d4e5f60718",
    "name": "SiteAutoUploader",
    "key_prefix": "ssk_9xK2Lm...8pQr",
    "banned": false,
    "limits": {
      "daily_requests": 100,
      "weekly_requests": 500,
      "monthly_requests": 2000,
      "daily_files": 1,
      "weekly_files": 7,
      "monthly_files": 30,
      "daily_bytes": 1073741824,
      "weekly_bytes": 7516192768,
      "monthly_bytes": 32212254720
    },
    "created_at": "2026-12-06T12:00:00Z",
    "created_by": 123456789
  },
  "usage": {
    "daily":   { "period_key": "2026-12-06", "requests": 1, "files": 1, "bytes": 524288000 },
    "weekly":  { "period_key": "2026-W49",   "requests": 1, "files": 1, "bytes": 524288000 },
    "monthly": { "period_key": "2026-12",    "requests": 1, "files": 1, "bytes": 524288000 },
    "total":   { "period_key": "all",        "requests": 1, "files": 1, "bytes": 524288000 }
  },
  "limits": {
    "daily_requests": 100,
    "weekly_requests": 500,
    "monthly_requests": 2000,
    "daily_files": 1,
    "weekly_files": 7,
    "monthly_files": 30,
    "daily_bytes": 1073741824,
    "weekly_bytes": 7516192768,
    "monthly_bytes": 32212254720
  }
}
```

---

### 4.3 Direct Video Upload (`multipart/form-data`)
Upload a video file directly from your local machine, encoder, or backend server into the private Telegram channel via MTProto and immediately receive a seekable stream URL. Consumes `1` request (`reb`), `1` file, and `file_size` bytes.

- **Method & Path:** `POST /api/v1/upload`
- **Content-Type:** `multipart/form-data`
- **Form Fields:**

| Field | Type | Required | Description |
| :--- | :--- | :--- | :--- |
| `file` | File | **Yes** | Video binary file (`.mkv`, `.mp4`, `.mov`, `.webm`, `.ts`, etc.). |
| `filename` | String | No | Custom display/download filename (defaults to uploaded filename). |
| `caption` | String | No | Optional caption posted with the video in the private channel. |
| `expiry` | String | No | Link validity: `never` (default), `1h`, `2h`, or duration (`30m`, `6h`, `7d`). |
| `channel_id` | String | No | Target private channel ID (`-100...` or bare ID). Defaults to the channel configured in the bot. |

- **Example (`curl`):**
```bash
curl -X POST "https://stream.example.com/api/v1/upload" \
  -H "Authorization: Bearer ssk_YOUR_API_KEY" \
  -F "file=@/media/Breaking.Bad.S01E01.1080p.mkv" \
  -F "caption=Breaking Bad S01E01 - 1080p" \
  -F "expiry=never"
```

- **Response (`200 OK`):**
```json
{
  "ok": true,
  "link_id": "x9Kp2LmN4qRsT6vW8yZ0aBcDeFgHiJkL",
  "stream_url": "https://stream.example.com/stream/x9Kp2LmN4qRsT6vW8yZ0aBcDeFgHiJkL.mkv",
  "channel_id": "-1001234567890",
  "message_id": 148,
  "file_name": "Breaking.Bad.S01E01.1080p.mkv",
  "file_size": 891289600,
  "mime": "video/x-matroska",
  "expiry_type": "never",
  "expires_at": null,
  "created_at": "2026-12-06T14:10:00Z",
  "usage": {
    "daily": { "period_key": "2026-12-06", "requests": 1, "files": 1, "bytes": 891289600 }
  }
}
```

---

### 4.4 Remote URL Auto-Ingest (`application/json`)
Provide a direct HTTP/HTTPS URL to a video file (raw release or hardsubbed/muxed Persian-subtitle version). Space Stream downloads the file while enforcing byte quotas on the fly, pushes it to Telegram via MTProto, cleans up temporary disk storage immediately, and returns the stream URL.

- **Method & Path:** `POST /api/v1/upload-url`
- **Content-Type:** `application/json`
- **JSON Body Parameters:**

| Field | Type | Required | Description |
| :--- | :--- | :--- | :--- |
| `url` | String | **Yes** | Direct `http://` or `https://` URL to the video file. |
| `filename` | String | No | Custom filename (inferred from URL path if omitted). |
| `caption` | String | No | Optional channel message caption. |
| `expiry` | String | No | Link validity: `never` (default), `1h`, `2h`, or custom (`45m`, `12h`, `30d`). |
| `channel_id` | String | No | Optional target private channel ID override. |

- **Example (`curl`):**
```bash
curl -X POST "https://stream.example.com/api/v1/upload-url" \
  -H "Authorization: Bearer ssk_YOUR_API_KEY" \
  -H "Content-Type: application/json" \
  -d '{
    "url": "https://cdn.source.example/movies/Inception.2010.1080p.PersianSub.mp4",
    "filename": "Inception.2010.1080p.PersianSub.mp4",
    "caption": "Inception (2010) - 1080p Persian Hardsub",
    "expiry": "never"
  }'
```

- **Response (`200 OK`):**
```json
{
  "ok": true,
  "link_id": "mN4qRsT6vW8yZ0aBcDeFgHiJkLx9Kp2L",
  "stream_url": "https://stream.example.com/stream/mN4qRsT6vW8yZ0aBcDeFgHiJkLx9Kp2L.mp4",
  "channel_id": "-1001234567890",
  "message_id": 149,
  "file_name": "Inception.2010.1080p.PersianSub.mp4",
  "file_size": 1048576000,
  "mime": "video/mp4",
  "expiry_type": "never",
  "expires_at": null,
  "created_at": "2026-12-06T14:15:30Z",
  "usage": {
    "daily": { "period_key": "2026-12-06", "requests": 2, "files": 2, "bytes": 1939865600 }
  }
}
```

---

### 4.5 Create Stream Link from Existing Channel Message
Generate a stream link for a video already posted in your private Telegram channel without re-uploading. Consumes `1` request (`reb`) and `0` file/space quota.

- **Method & Path:** `POST /api/v1/links` *(alias: `POST /api/v1/link`)*
- **Content-Type:** `application/json`
- **JSON Body Parameters:**

| Field | Type | Required | Description |
| :--- | :--- | :--- | :--- |
| `message` | String | **Yes** | Private link (`https://t.me/c/1234567890/42`), `<channel_id> <msg_id>`, or plain message ID (`42`). |
| `expiry` | String | No | `never` (default), `1h`, `2h`, or custom duration (`15m`, `3h`, `2d`). |

- **Example (`curl`):**
```bash
curl -X POST "https://stream.example.com/api/v1/links" \
  -H "Authorization: Bearer ssk_YOUR_API_KEY" \
  -H "Content-Type: application/json" \
  -d '{"message": "https://t.me/c/1234567890/42", "expiry": "2h"}'
```

---

### 4.6 List Active Stream Links
Retrieve paginated active (non-revoked, non-expired) stream links. Consumes `1` request (`reb`).

- **Method & Path:** `GET /api/v1/links?limit=20&offset=0`
- **Query Parameters:**
  - `limit` (optional, default `20`, max `100`)
  - `offset` (optional, default `0`)

---

### 4.7 Revoke a Stream Link
Immediately invalidate a stream link so any subsequent player requests receive `HTTP 410 Gone`. Consumes `1` request (`reb`).

- **Method & Path:** `DELETE /api/v1/links/{link_id}`
- **Example (`curl`):**
```bash
curl -X DELETE "https://stream.example.com/api/v1/links/x9Kp2LmN4qRsT6vW8yZ0aBcDeFgHiJkL" \
  -H "Authorization: Bearer ssk_YOUR_API_KEY"
```
- **Response (`200 OK`):**
```json
{
  "ok": true,
  "revoked": true,
  "link_id": "x9Kp2LmN4qRsT6vW8yZ0aBcDeFgHiJkL",
  "usage": { ... }
}
```

---

## 5. Error Responses & HTTP Status Codes

All errors return structured JSON:
```json
{
  "ok": false,
  "error": "quota_exceeded",
  "message": "daily bytes quota exceeded (1073741824/1073741824)",
  "window": "daily",
  "metric": "bytes",
  "used": 1073741824,
  "limit": 1073741824
}
```

| HTTP Status | `error` Code | Meaning |
| :--- | :--- | :--- |
| `400 Bad Request` | `bad_request`, `invalid_url`, `not_a_video`, `invalid_expiry` | Malformed payload, unsupported URL, or non-video message. |
| `401 Unauthorized` | `unauthorized`, `invalid_api_key` | Missing or unrecognized `ssk_...` API key. |
| `403 Forbidden` | `api_key_banned` | The API key has been permanently banned by an admin. |
| `404 Not Found` | `not_found` | Unknown API route or target link ID does not exist. |
| `423 Locked` | `api_key_frozen` | The API key is temporarily frozen (`frozen_until` included in JSON). |
| `429 Too Many Requests` | `quota_exceeded` | Daily, weekly, or monthly limit exceeded (`requests`, `files`, or `bytes`). |
| `502 Bad Gateway` | `download_failed`, `telegram_upload_failed` | Remote file URL unreachable or Telegram MTProto upload error. |

---

## 6. Integration Examples

### Python (Batch Episode Uploader)
```python
import requests

API_BASE = "https://stream.example.com/api/v1"
API_KEY = "ssk_YOUR_API_KEY"
HEADERS = {"Authorization": f"Bearer {API_KEY}"}

episodes = [
    ("Breaking Bad S01E01 - 1080p", "/videos/bb_s01e01_1080p.mkv"),
    ("Breaking Bad S01E01 - 720p",  "/videos/bb_s01e01_720p.mkv"),
]

for title, path in episodes:
    with open(path, "rb") as f:
        r = requests.post(
            f"{API_BASE}/upload",
            headers=HEADERS,
            files={"file": f},
            data={"caption": title, "expiry": "never"},
            timeout=3600,
        )
    res = r.json()
    if res.get("ok"):
        print(f"{title} -> {res['stream_url']}")
    else:
        print(f"Failed ({r.status_code}): {res}")
```
