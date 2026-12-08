#!/usr/bin/env bash
# Space Stream Bot — Debian 13 installer (supports both production and isolated staging installs).
# Does NOT touch existing services, data directories, or live Caddy routes.
set -euo pipefail

SERVICE_NAME="space-stream-bot"
SYS_USER="space-stream"
BIN_PATH="/usr/local/bin/space-stream-bot"
CONFIG_DIR="/etc/space-stream-bot"
DATA_DIR="/var/lib/space-stream-bot"
LISTEN_ADDR="127.0.0.1:8098"
SRC_DIR="$(cd "$(dirname "$0")/.." && pwd)"
BINARY_SOURCE=""
SKIP_BUILD=0

usage() {
  cat <<EOF
Usage: sudo bash deploy/install-debian13.sh [options]

Options:
  --service-name NAME   systemd service name (default: space-stream-bot)
  --user NAME           system user/group (default: space-stream)
  --bin PATH            installed binary path (default: /usr/local/bin/space-stream-bot)
  --binary-source PATH  copy an already built binary instead of running 'go build'
  --config-dir DIR      config directory (default: /etc/space-stream-bot)
  --data-dir DIR        data directory (default: /var/lib/space-stream-bot)
  --listen ADDR         default LISTEN_ADDR in sample note (default: 127.0.0.1:8098)
  --skip-build          reuse existing binary at --bin
  -h, --help            show this help

Example (isolated staging instance):
  sudo bash deploy/install-debian13.sh \\
    --service-name space-stream-bot-staging \\
    --config-dir /etc/space-stream-bot-staging \\
    --data-dir /var/lib/space-stream-bot-staging \\
    --listen 127.0.0.1:18098
EOF
}

while [[ $# -gt 0 ]]; do
  case "$1" in
    --service-name) SERVICE_NAME="$2"; shift 2 ;;
    --user) SYS_USER="$2"; shift 2 ;;
    --bin) BIN_PATH="$2"; shift 2 ;;
    --binary-source) BINARY_SOURCE="$2"; shift 2 ;;
    --config-dir) CONFIG_DIR="$2"; shift 2 ;;
    --data-dir) DATA_DIR="$2"; shift 2 ;;
    --listen) LISTEN_ADDR="$2"; shift 2 ;;
    --skip-build) SKIP_BUILD=1; shift ;;
    -h|--help) usage; exit 0 ;;
    *) echo "Unknown option: $1" >&2; usage; exit 2 ;;
  esac
done

if [[ "${EUID}" -ne 0 ]]; then
  echo "Run this installer with sudo/root." >&2
  exit 1
fi

if [[ -f /etc/os-release ]]; then
  # shellcheck disable=SC1091
  . /etc/os-release
  if [[ "${ID:-}" != "debian" ]]; then
    echo "Warning: detected ${PRETTY_NAME:-unknown}; this installer targets Debian 13 (trixie)." >&2
  fi
fi

# 1. Create dedicated system user if missing.
if ! id -u "${SYS_USER}" >/dev/null 2>&1; then
  useradd --system --no-create-home --shell /usr/sbin/nologin "${SYS_USER}"
fi

# 2. Build or install binary.
if [[ -n "${BINARY_SOURCE}" ]]; then
  install -m 0755 "${BINARY_SOURCE}" "${BIN_PATH}"
elif [[ "${SKIP_BUILD}" -eq 0 ]]; then
  if ! command -v go >/dev/null 2>&1; then
    echo "Go compiler not found in PATH. Install Go or pass --binary-source PATH." >&2
    exit 1
  fi
  BUILD_VER="${SPACE_BUILD_VERSION:-2.1.1}"
  BUILD_COMMIT="${SPACE_BUILD_COMMIT:-}"
  if [[ -z "${BUILD_COMMIT}" ]] && command -v git >/dev/null 2>&1 && git -C "${SRC_DIR}" rev-parse --short HEAD >/dev/null 2>&1; then
    BUILD_COMMIT="$(git -C "${SRC_DIR}" rev-parse --short HEAD)"
  fi
  BUILD_COMMIT="${BUILD_COMMIT:-dev}"
  BUILD_DATE="${SPACE_BUILD_DATE:-$(date -u +%Y-%m-%dT%H:%M:%SZ)}"
  LDFLAGS="-s -w -X main.buildVersion=${BUILD_VER} -X main.buildCommit=${BUILD_COMMIT} -X main.buildDate=${BUILD_DATE}"
  TMP_BIN="$(mktemp)"
  trap 'rm -f "${TMP_BIN}"' EXIT
  (cd "${SRC_DIR}" && CGO_ENABLED=0 go build -trimpath -ldflags "${LDFLAGS}" -o "${TMP_BIN}" ./cmd/space-stream-bot)
  install -m 0755 "${TMP_BIN}" "${BIN_PATH}"
  rm -f "${TMP_BIN}"
fi

# 3. Create restricted config & data directories without overwriting existing configs/data.
install -d -m 0750 -o root -g "${SYS_USER}" "${CONFIG_DIR}"
install -d -m 0700 -o "${SYS_USER}" -g "${SYS_USER}" "${DATA_DIR}"
install -m 0644 "${SRC_DIR}/.env.example" "${CONFIG_DIR}/config.env.example"

# 4. Write isolated systemd unit.
UNIT_PATH="/etc/systemd/system/${SERVICE_NAME}.service"
cat > "${UNIT_PATH}" <<EOF
[Unit]
Description=Space Stream Bot (${SERVICE_NAME})
After=network-online.target
Wants=network-online.target

[Service]
Type=simple
User=${SYS_USER}
Group=${SYS_USER}
WorkingDirectory=${DATA_DIR}
EnvironmentFile=${CONFIG_DIR}/config.env
ExecStart=${BIN_PATH} -env ${CONFIG_DIR}/config.env serve
Restart=on-failure
RestartSec=5s
TimeoutStopSec=15s
LimitNOFILE=65535
TasksMax=65535

NoNewPrivileges=yes
PrivateTmp=yes
ProtectSystem=strict
ProtectHome=yes
ReadWritePaths=${DATA_DIR}
RestrictAddressFamilies=AF_INET AF_INET6 AF_UNIX
LockPersonality=yes
MemoryDenyWriteExecute=yes

[Install]
WantedBy=multi-user.target
EOF

chmod 0644 "${UNIT_PATH}"
systemctl daemon-reload

cat <<EOF

Installed ${SERVICE_NAME} on Debian 13.

Next steps (one-time secret setup — never enter secrets in Telegram chat):
  1. Run the local CLI setup:
       sudo ${BIN_PATH} init -env ${CONFIG_DIR}/config.env
       sudo chown ${SYS_USER}:${SYS_USER} ${CONFIG_DIR}/config.env
       sudo chmod 0600 ${CONFIG_DIR}/config.env
     (Recommended LISTEN_ADDR: ${LISTEN_ADDR}, DATA_DIR: ${DATA_DIR})

  2. Verify config and Telegram connectivity:
       sudo -u ${SYS_USER} ${BIN_PATH} -env ${CONFIG_DIR}/config.env check

  3. Enable and start the service:
       sudo systemctl enable --now ${SERVICE_NAME}
       sudo systemctl status ${SERVICE_NAME}

  4. Configure HTTPS reverse proxy in Caddy (see deploy/Caddyfile.example).
EOF
