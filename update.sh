#!/usr/bin/env bash
# Movra Stream — Quick GitHub Self-Updater Wrapper (with automatic healthcheck & rollback)
set -euo pipefail

SCRIPT_DIR="$(cd "$(dirname "${BASH_SOURCE[0]:-$0}")" 2>/dev/null && pwd || pwd)"
if [[ -f "${SCRIPT_DIR}/install.sh" ]]; then
  exec bash "${SCRIPT_DIR}/install.sh" --update "$@"
elif [[ -f "/opt/movra-stream/install.sh" ]]; then
  exec bash "/opt/movra-stream/install.sh" --update "$@"
elif [[ -f "/usr/local/lib/movra-stream/install.sh" ]]; then
  exec bash "/usr/local/lib/movra-stream/install.sh" --update "$@"
else
  echo "Movra install.sh not found locally." >&2
  exit 1
fi
