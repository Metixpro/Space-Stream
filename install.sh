#!/usr/bin/env bash
# Space Stream — Interactive TUI Installer, Edge Relay Deployer & GitHub Auto-Updater
# Supports Debian 12/13 & Ubuntu 24.04 (Origin + Iran Edge Relay + GitHub Auto-Updater).
set -euo pipefail

ORIG_ARGS=("$@")
SPACE_SELF_TMP="${SPACE_SELF_TMP:-}"

if [[ -n "${LC_ALL:-}" && "${LC_ALL}" != *[Uu][Tt][Ff]* ]]; then
  if command -v locale >/dev/null 2>&1 && locale -a 2>/dev/null | grep -qiE '^C\.(utf8|UTF-8)$'; then
    export LC_ALL="C.UTF-8"
  fi
elif [[ -z "${LC_CTYPE:-}" ]]; then
  export LC_CTYPE="C.UTF-8"
fi

# -----------------------------------------------------------------------------
# Defaults & runtime flags
# -----------------------------------------------------------------------------
APP_VERSION="2.1.0"
DEFAULT_REPO="Metixpro/Space-Stream"
DEFAULT_BRANCH="main"
DEFAULT_REPO_DIR="/opt/space-stream"
LOCAL_SCRIPT_DIR="/usr/local/lib/space-stream"
GITHUB_AUTH_ENV="/etc/space-stream-github.env"
CTL_BIN="/usr/local/bin/space-ctl"
UPDATE_BIN="/usr/local/bin/space-update"
AUTOUPDATE_UNIT="space-stream-autoupdate"

SERVICE_NAME="space-stream-bot"
SYS_USER="space-stream"
BIN_PATH="/usr/local/bin/space-stream-bot"
CONFIG_DIR="/etc/space-stream-bot"
DATA_DIR="/var/lib/space-stream-bot"
LISTEN_ADDR="127.0.0.1:8098"
SRC_DIR="$(cd "$(dirname "${BASH_SOURCE[0]:-$0}")" 2>/dev/null && pwd || pwd)"

REPO_SLUG="${SPACE_REPO:-${DEFAULT_REPO}}"
REPO_BRANCH="${SPACE_BRANCH:-${DEFAULT_BRANCH}}"
REPO_DIR="${SPACE_REPO_DIR:-${DEFAULT_REPO_DIR}}"
SOURCE_URL="${SPACE_SOURCE_URL:-}"
GITHUB_TOKEN="${GITHUB_TOKEN:-${GH_TOKEN:-}}"

BINARY_SOURCE=""
SKIP_BUILD=0
DRY_RUN=0
TUI_PREVIEW=0
TUI_FORCE_COLOR=0
UNINSTALL=0
RELAY_MODE=0
UPDATE_MODE=0
FORCE_UPDATE=0
ROLLBACK_MODE=0
ENABLE_AUTO_UPDATE=0
DISABLE_AUTO_UPDATE=0
NON_INTERACTIVE=0
PURGE=0
REMOVE_BIN=0
ORIGIN_URL_ARG=""
PUBLIC_URL_ARG=""

SET_SERVICE=0
SET_CONFIG_DIR=0
SET_DATA_DIR=0
SET_LISTEN=0
SET_DIRECT_INSTALL=0

REQUIRED_GO_MINOR=26
DEFAULT_GO_VERSION="1.26.2"
TERM_COLS=80
BOX_WIDTH=78

usage() {
  cat <<EOF
Space Stream v${APP_VERSION} — Interactive TUI Installer & GitHub Auto-Updater

Usage:
  sudo bash install.sh [options]                 Launch interactive TUI console
  sudo bash install.sh --relay [options]         Install Iran Edge Caching Relay
  sudo bash install.sh --update [options]        Pull latest GitHub code, rebuild & hot-restart
  sudo bash install.sh --rollback [options]      Restore previous binary (.prev) and restart
  sudo bash install.sh --enable-auto-update      Install daily GitHub auto-update systemd timer
  sudo bash install.sh --disable-auto-update     Remove daily auto-update systemd timer
  bash install.sh --tui-preview                  Preview TrueColor TUI without making changes
  bash install.sh --dry-run [--relay] [options]  Inspect OS, Go, ports, proxy, and UFW safely
  sudo bash install.sh --uninstall [--relay]     Stop/remove systemd service and proxy rules

Options:
  --relay                 Install as an Iran Edge Caching Relay (no Telegram creds needed)
  --origin-url URL        Origin base URL for --relay (e.g. https://origin.example.com)
  --public-url URL        Pre-fill public URL (https://domain[/prefix] or http://IP:port)
  --update                Self-update binary from GitHub, restart services, auto-rollback on failure
  --force                 With --update: force rebuild and restart even if commit matches
  --rollback              Restore ${BIN_PATH}.prev and restart active services
  --enable-auto-update    Enable daily systemd timer calling ${UPDATE_BIN}
  --disable-auto-update   Disable and remove daily auto-update timer
  --repo OWNER/REPO       GitHub repository slug (default: ${DEFAULT_REPO})
  --branch NAME           Git branch to track (default: ${DEFAULT_BRANCH})
  --repo-dir DIR          Local git mirror directory (default: ${DEFAULT_REPO_DIR})
  --source-url URL        Custom git remote URL or local repo path (overrides --repo)
  --github-token TOKEN    Optional GitHub PAT for private forks/mirrors (stored 0600 if saved)
  --non-interactive, -y   Run without TTY prompts using flags/defaults
  --dry-run               Inspect environment without modifying anything
  --tui-preview           Render the interactive TUI dashboard preview safely
  --uninstall             Stop/disable service and remove installed unit/proxy config
  --purge                 With --uninstall: also remove config dir and data/cache dir
  --remove-bin            With --uninstall: also remove binary at --bin
  --service-name NAME     systemd unit name (default: space-stream-bot or space-stream-relay)
  --user NAME             Linux system user (default: space-stream)
  --bin PATH              Binary install path (default: /usr/local/bin/space-stream-bot)
  --binary-source PATH    Install prebuilt binary instead of compiling from source
  --skip-build            Reuse existing binary at --bin
  --config-dir DIR        Config directory
  --data-dir DIR          Persistent data/cache directory
  --listen ADDR           Local HTTP bind address
  -h, --help              Show this help message
EOF
}

while [[ $# -gt 0 ]]; do
  case "$1" in
    --relay) RELAY_MODE=1; SET_DIRECT_INSTALL=1; shift ;;
    --origin-url) ORIGIN_URL_ARG="$2"; SET_DIRECT_INSTALL=1; shift 2 ;;
    --public-url) PUBLIC_URL_ARG="$2"; SET_DIRECT_INSTALL=1; shift 2 ;;
    --update) UPDATE_MODE=1; shift ;;
    --force) FORCE_UPDATE=1; shift ;;
    --rollback) ROLLBACK_MODE=1; shift ;;
    --enable-auto-update) ENABLE_AUTO_UPDATE=1; shift ;;
    --disable-auto-update) DISABLE_AUTO_UPDATE=1; shift ;;
    --repo) REPO_SLUG="$2"; shift 2 ;;
    --branch) REPO_BRANCH="$2"; shift 2 ;;
    --repo-dir) REPO_DIR="$2"; shift 2 ;;
    --source-url) SOURCE_URL="$2"; shift 2 ;;
    --github-token) GITHUB_TOKEN="$2"; shift 2 ;;
    --non-interactive|-y) NON_INTERACTIVE=1; shift ;;
    --dry-run) DRY_RUN=1; shift ;;
    --tui-preview) TUI_PREVIEW=1; TUI_FORCE_COLOR=1; shift ;;
    --uninstall) UNINSTALL=1; shift ;;
    --purge) PURGE=1; shift ;;
    --remove-bin) REMOVE_BIN=1; shift ;;
    --service-name) SERVICE_NAME="$2"; SET_SERVICE=1; SET_DIRECT_INSTALL=1; shift 2 ;;
    --user) SYS_USER="$2"; shift 2 ;;
    --bin) BIN_PATH="$2"; shift 2 ;;
    --binary-source) BINARY_SOURCE="$2"; SET_DIRECT_INSTALL=1; shift 2 ;;
    --skip-build) SKIP_BUILD=1; SET_DIRECT_INSTALL=1; shift ;;
    --config-dir) CONFIG_DIR="$2"; SET_CONFIG_DIR=1; shift 2 ;;
    --data-dir) DATA_DIR="$2"; SET_DATA_DIR=1; shift 2 ;;
    --listen) LISTEN_ADDR="$2"; SET_LISTEN=1; shift 2 ;;
    -h|--help) usage; exit 0 ;;
    *) printf "Unknown option: %s\n" "$1" >&2; usage; exit 2 ;;
  esac
done

apply_relay_defaults() {
  if [[ "${RELAY_MODE}" -eq 1 ]]; then
    if [[ "${SET_SERVICE}" -eq 0 ]]; then SERVICE_NAME="space-stream-relay"; fi
    if [[ "${SET_CONFIG_DIR}" -eq 0 ]]; then CONFIG_DIR="/etc/space-stream-relay"; fi
    if [[ "${SET_DATA_DIR}" -eq 0 ]]; then DATA_DIR="/var/lib/space-stream-relay"; fi
    if [[ "${SET_LISTEN}" -eq 0 ]]; then LISTEN_ADDR="127.0.0.1:8099"; fi
  fi
  return 0
}

apply_relay_defaults

# -----------------------------------------------------------------------------
# TrueColor / ANSI Theme Engine & TUI Primitives
# -----------------------------------------------------------------------------
C_CYAN='' C_VIOLET='' C_EMERALD='' C_AMBER='' C_ROSE=''
C_INK='' C_MUTED='' C_BORDER='' C_SEL_BG='' C_BOLD='' C_DIM='' C_RESET=''

tui_init_colors() {
  if [[ -n "${NO_COLOR:-}" ]]; then
    return 0
  fi
  if [[ ! -t 1 && "${TUI_FORCE_COLOR}" -eq 0 ]]; then
    return 0
  fi
  if [[ "${TERM:-}" == "dumb" && "${TUI_FORCE_COLOR}" -eq 0 ]]; then
    return 0
  fi

  local use_truecolor=0
  case "${COLORTERM:-}" in
    truecolor|24bit) use_truecolor=1 ;;
  esac
  case "${TERM:-}" in
    *-256color|alacritty|kitty|wezterm*|xterm-kitty) use_truecolor=1 ;;
  esac
  if [[ "${TUI_FORCE_COLOR}" -eq 1 ]]; then
    use_truecolor=1
  fi

  if [[ "${use_truecolor}" -eq 1 ]]; then
    C_CYAN=$'\033[38;2;56;189;248m'
    C_VIOLET=$'\033[38;2;167;139;250m'
    C_EMERALD=$'\033[38;2;52;211;153m'
    C_AMBER=$'\033[38;2;251;191;36m'
    C_ROSE=$'\033[38;2;251;113;133m'
    C_INK=$'\033[38;2;248;250;252m'
    C_MUTED=$'\033[38;2;148;163;184m'
    C_BORDER=$'\033[38;2;71;85;105m'
    C_SEL_BG=$'\033[48;2;30;41;59m'
  else
    C_CYAN=$'\033[1;36m'
    C_VIOLET=$'\033[1;35m'
    C_EMERALD=$'\033[1;32m'
    C_AMBER=$'\033[1;33m'
    C_ROSE=$'\033[1;31m'
    C_INK=$'\033[1;37m'
    C_MUTED=$'\033[0;37m'
    C_BORDER=$'\033[0;90m'
    C_SEL_BG=$'\033[7m'
  fi
  C_BOLD=$'\033[1m'
  C_DIM=$'\033[2m'
  C_RESET=$'\033[0m'
  return 0
}

tui_init_colors

TUI_TTY_MODIFIED=0
TUI_SAVED_STTY=""

tui_restore_tty() {
  if [[ "${TUI_TTY_MODIFIED}" -eq 1 && -w /dev/tty ]]; then
    printf '\033[?7h\033[?25h' >/dev/tty 2>/dev/null || true
    if [[ -n "${TUI_SAVED_STTY:-}" ]]; then
      stty "${TUI_SAVED_STTY}" </dev/tty 2>/dev/null || stty echo </dev/tty 2>/dev/null || true
    else
      stty echo </dev/tty 2>/dev/null || true
    fi
    TUI_SAVED_STTY=""
    TUI_TTY_MODIFIED=0
  fi
  return 0
}

tui_cleanup() {
  tui_restore_tty
  if [[ -n "${SPACE_SELF_TMP:-}" && "${EUID}" -eq 0 && -f "${SPACE_SELF_TMP}" ]]; then
    rm -f "${SPACE_SELF_TMP}" 2>/dev/null || true
  fi
  return 0
}
trap tui_cleanup EXIT INT TERM

info() { printf "%s  [*]%s %s%s%s\n" "${C_CYAN}" "${C_RESET}" "${C_INK}" "$*" "${C_RESET}"; }
ok()   { printf "%s  [✓]%s %s%s%s\n" "${C_EMERALD}" "${C_RESET}" "${C_INK}" "$*" "${C_RESET}"; }
warn() { printf "%s  [!]%s %s%s%s\n" "${C_AMBER}" "${C_RESET}" "${C_AMBER}" "$*" "${C_RESET}" >&2; }
err()  { printf "%s  [✗]%s %s%s%s\n" "${C_ROSE}" "${C_RESET}" "${C_ROSE}" "$*" "${C_RESET}" >&2; }

tui_refresh_size() {
  local cols=""
  if [[ -r /dev/tty ]]; then
    cols="$(stty size </dev/tty 2>/dev/null | awk '{print $2}' || true)"
  fi
  if [[ -z "${cols}" || ! "${cols}" =~ ^[0-9]+$ || "${cols}" -le 0 ]]; then
    if [[ -n "${COLUMNS:-}" && "${COLUMNS}" =~ ^[0-9]+$ && "${COLUMNS}" -gt 0 ]]; then
      cols="${COLUMNS}"
    elif command -v tput >/dev/null 2>&1; then
      cols="$(tput cols 2>/dev/null || true)"
    fi
  fi
  if [[ ! "${cols}" =~ ^[0-9]+$ ]]; then
    cols=80
  fi
  if (( cols < 42 )); then cols=42; fi
  if (( cols > 160 )); then cols=160; fi
  TERM_COLS="${cols}"
  BOX_WIDTH=$(( TERM_COLS - 2 ))
  if (( BOX_WIDTH > 78 )); then BOX_WIDTH=78; fi
  if (( BOX_WIDTH < 40 )); then BOX_WIDTH=40; fi
  return 0
}

tui_repeat() {
  local ch="$1" count="$2" out="" i
  for ((i = 0; i < count; i++)); do
    out+="${ch}"
  done
  printf "%s" "${out}"
}

tui_trunc() {
  local text="$1" max_len="$2"
  if (( max_len <= 0 )); then
    return 0
  fi
  if (( ${#text} <= max_len )); then
    printf "%s" "${text}"
  elif (( max_len > 3 )); then
    printf "%s..." "${text:0:$((max_len - 3))}"
  else
    printf "%s" "${text:0:${max_len}}"
  fi
}

tui_card_open() {
  tui_refresh_size
  local title="$1"
  local max_t=$((BOX_WIDTH - 6))
  if (( max_t < 6 )); then max_t=6; fi
  title="$(tui_trunc "${title}" "${max_t}")"
  local clean_title=" ${title} "
  local right_len=$((BOX_WIDTH - 2 - ${#clean_title}))
  if (( right_len < 1 )); then right_len=1; fi
  printf "%s╭──%s%s%s%s╮%s\n" \
    "${C_BORDER}" "${C_CYAN}${C_BOLD}" "${clean_title}" "${C_RESET}${C_BORDER}" \
    "$(tui_repeat '─' "${right_len}")" "${C_RESET}"
}

tui_card_sep() {
  printf "%s├%s┤%s\n" "${C_BORDER}" "$(tui_repeat '─' "${BOX_WIDTH}")" "${C_RESET}"
}

tui_card_close() {
  printf "%s╰%s╯%s\n" "${C_BORDER}" "$(tui_repeat '─' "${BOX_WIDTH}")" "${C_RESET}"
}

tui_card_line() {
  local text="$1" color="${2:-${C_INK}}"
  local clipped pad
  clipped="$(tui_trunc "${text}" $((BOX_WIDTH - 2)))"
  pad=$((BOX_WIDTH - 1 - ${#clipped}))
  if (( pad < 0 )); then pad=0; fi
  printf "%s│%s %s%s%s%*s%s│%s\n" \
    "${C_BORDER}" "${C_RESET}" "${color}" "${clipped}" "${C_RESET}" "${pad}" "" "${C_BORDER}" "${C_RESET}"
}

tui_card_kv() {
  local label="$1" value="$2" val_color="${3:-${C_INK}}"
  local lwidth=19
  if (( BOX_WIDTH < 52 )); then
    lwidth=13
  elif (( BOX_WIDTH < 64 )); then
    lwidth=17
  fi
  local clipped_label clipped_val pad_l pad_v
  clipped_label="$(tui_trunc "${label}" "${lwidth}")"
  pad_l=$((lwidth - ${#clipped_label}))
  clipped_val="$(tui_trunc "${value}" $((BOX_WIDTH - 4 - lwidth)))"
  pad_v=$((BOX_WIDTH - 3 - lwidth - ${#clipped_val}))
  if (( pad_v < 0 )); then pad_v=0; fi
  printf "%s│%s  %s%s%*s%s %s%s%s%*s%s│%s\n" \
    "${C_BORDER}" "${C_RESET}" \
    "${C_MUTED}" "${clipped_label}" "${pad_l}" "" "${C_RESET}" \
    "${val_color}" "${clipped_val}" "${C_RESET}" \
    "${pad_v}" "" "${C_BORDER}" "${C_RESET}"
}

tui_banner() {
  tui_refresh_size
  local line
  local -a art=(
    "███████╗██████╗  █████╗  ██████╗███████╗"
    "██╔════╝██╔══██╗██╔══██╗██╔════╝██╔════╝"
    "███████╗██████╔╝███████║██║     █████╗  "
    "╚════██║██╔═══╝ ██╔══██║██║     ██╔══╝  "
    "███████║██║     ██║  ██║╚██████╗███████╗"
    "╚══════╝╚═╝     ╚═╝  ╚═╝ ╚═════╝╚══════╝"
  )
  local -a grad=("${C_CYAN}" "${C_CYAN}" "${C_VIOLET}" "${C_VIOLET}" "${C_EMERALD}" "${C_EMERALD}")
  printf "\n"
  tui_card_open "SPACE STREAM // CONTROL MATRIX"
  if (( BOX_WIDTH >= 50 )); then
    for i in "${!art[@]}"; do
      line="${art[$i]}"
      local pad=$((BOX_WIDTH - 2 - ${#line}))
      printf "%s│%s  %s%s%s%*s%s│%s\n" \
        "${C_BORDER}" "${C_RESET}" "${grad[$i]}${C_BOLD}" "${line}" "${C_RESET}" "${pad}" "" "${C_BORDER}" "${C_RESET}"
    done
    tui_card_line "Zero-Copy Telegram MTProto Streaming Engine • Origin & Iran Edge Relay" "${C_MUTED}"
    tui_card_line "Release v${APP_VERSION} • GitHub Auto-Updater + Rollback • ${REPO_SLUG}" "${C_CYAN}"
  else
    tui_card_line "◆ SPACE STREAM  v${APP_VERSION}" "${C_CYAN}${C_BOLD}"
    tui_card_line "MTProto Gateway • Edge Relay" "${C_MUTED}"
  fi
  tui_card_close
}

tui_step_progress() {
  tui_refresh_size
  local current="$1" total="$2" label="$3"
  local bar_len=20
  if (( TERM_COLS < 78 )); then bar_len=16; fi
  local filled=$((current * bar_len / total))
  local empty=$((bar_len - filled))
  local pct=$((current * 100 / total))
  local fill_str empty_str clipped_lbl
  fill_str="$(tui_repeat '█' "${filled}")"
  empty_str="$(tui_repeat '░' "${empty}")"
  if (( TERM_COLS >= 78 )); then
    clipped_lbl="$(tui_trunc "${label}" $((TERM_COLS - 44)))"
    printf "\n  %s[%s%s%s%s%s]%s %s%3d%%%s  %sStep %d/%d:%s %s%s%s\n" \
      "${C_BORDER}" "${C_EMERALD}" "${fill_str}" "${C_BORDER}" "${empty_str}" "${C_BORDER}" "${C_RESET}" \
      "${C_CYAN}${C_BOLD}" "${pct}" "${C_RESET}" \
      "${C_VIOLET}" "${current}" "${total}" "${C_RESET}" \
      "${C_INK}${C_BOLD}" "${clipped_lbl}" "${C_RESET}"
  else
    clipped_lbl="$(tui_trunc "${label}" $((TERM_COLS - 5)))"
    printf "\n  %s[%s%s%s%s%s]%s %s%3d%%%s  %sStep %d/%d%s\n  %s▸%s %s%s%s\n" \
      "${C_BORDER}" "${C_EMERALD}" "${fill_str}" "${C_BORDER}" "${empty_str}" "${C_BORDER}" "${C_RESET}" \
      "${C_CYAN}${C_BOLD}" "${pct}" "${C_RESET}" \
      "${C_VIOLET}" "${current}" "${total}" "${C_RESET}" \
      "${C_CYAN}" "${C_RESET}" "${C_INK}${C_BOLD}" "${clipped_lbl}" "${C_RESET}"
  fi
}

# Run a command with an animated Braille spinner when attached to an interactive TTY.
# Logs full output safely and shows tail on failure without scrambling terminal.
run_with_spinner() {
  tui_refresh_size
  local title="$1"
  shift
  local log_file clipped_title
  log_file="$(mktemp)"
  clipped_title="$(tui_trunc "${title}" $((TERM_COLS - 14)))"

  if [[ "${NON_INTERACTIVE}" -eq 1 || ! -t 1 || ! -w /dev/tty ]]; then
    info "${title}..."
    if "$@" >"${log_file}" 2>&1; then
      rm -f "${log_file}"
      ok "${title}"
      return 0
    else
      local rc=$?
      err "${title} failed (exit ${rc}). Log tail:"
      tail -n 25 "${log_file}" >&2 || true
      rm -f "${log_file}"
      return "${rc}"
    fi
  fi

  local frames=('⠋' '⠙' '⠹' '⠸' '⠼' '⠴' '⠦' '⠧' '⠇' '⠏')
  local start_ts elapsed idx=0 pid rc=0
  start_ts="$(date +%s)"
  "$@" >"${log_file}" 2>&1 &
  pid=$!
  TUI_SAVED_STTY=""
  TUI_TTY_MODIFIED=1
  printf '\033[?25l' >/dev/tty 2>/dev/null || true

  while kill -0 "${pid}" 2>/dev/null; do
    elapsed=$(($(date +%s) - start_ts))
    printf "\r\033[2K  %s%s%s %s%s%s %s[%02ds]%s" \
      "${C_CYAN}${C_BOLD}" "${frames[$idx]}" "${C_RESET}" \
      "${C_INK}" "${clipped_title}" "${C_RESET}" \
      "${C_MUTED}" "${elapsed}" "${C_RESET}" >/dev/tty
    idx=$(((idx + 1) % ${#frames[@]}))
    sleep 0.1
  done

  if wait "${pid}"; then
    rc=0
  else
    rc=$?
  fi
  tui_restore_tty
  elapsed=$(($(date +%s) - start_ts))

  if [[ "${rc}" -eq 0 ]]; then
    printf "\r\033[2K  %s[✓]%s %s%s%s %s(%ds)%s\n" \
      "${C_EMERALD}" "${C_RESET}" "${C_INK}" "${clipped_title}" "${C_RESET}" "${C_MUTED}" "${elapsed}" "${C_RESET}" >/dev/tty
    rm -f "${log_file}"
    return 0
  else
    printf "\r\033[2K  %s[✗]%s %s%s failed%s %s(exit %d, %ds)%s\n" \
      "${C_ROSE}" "${C_RESET}" "${C_ROSE}" "${clipped_title}" "${C_RESET}" "${C_MUTED}" "${rc}" "${elapsed}" "${C_RESET}" >/dev/tty
    tail -n 30 "${log_file}" >&2 || true
    rm -f "${log_file}"
    return "${rc}"
  fi
}

# Build a single-buffer boxed menu frame (strictly <= TERM_COLS wide; zero wrap glitch).
_build_menu_frame() {
  local header="$1" active="$2" redraw="$3" confirmed="$4" compact="$5" rendered_lines="$6"
  shift 6
  local -a items=("$@")
  local count=${#items[@]}
  local inner_w=$((BOX_WIDTH - 2))
  local frame="" idx l d cl cd icon row_fg desc_color spaces pad_s

  if (( redraw == 1 )); then
    frame+=$'\033['"${rendered_lines}"$'A\r'
  fi
  frame+=$'\033[?7l'

  local max_hdr=$((BOX_WIDTH - 7))
  if (( max_hdr < 6 )); then max_hdr=6; fi
  local hdr_clipped clean_hdr hdr_right
  hdr_clipped="$(tui_trunc "${header}" "${max_hdr}")"
  clean_hdr=" ◆ ${hdr_clipped} "
  hdr_right=$((BOX_WIDTH - 2 - ${#clean_hdr}))
  if (( hdr_right < 1 )); then hdr_right=1; fi
  frame+=$'\r\033[2K'"${C_BORDER}╭──${C_VIOLET} ◆ ${C_INK}${C_BOLD}${hdr_clipped} ${C_RESET}${C_BORDER}$(tui_repeat '─' "${hdr_right}")╮${C_RESET}"$'\n'

  for idx in "${!items[@]}"; do
    l="${items[$idx]%%|*}"
    d="${items[$idx]#*|}"
    if [[ "${d}" == "${items[$idx]}" ]]; then d=""; fi

    if (( idx == active )); then
      if (( confirmed == 1 )); then
        icon="✓"
        row_fg="${C_EMERALD}${C_BOLD}"
        desc_color="${C_EMERALD}"
      else
        icon="▸"
        row_fg="${C_SEL_BG}${C_CYAN}${C_BOLD}"
        desc_color="${C_INK}"
      fi
    else
      icon=" "
      row_fg="${C_MUTED}"
      desc_color="${C_MUTED}"
    fi

    local prefix="${icon} $((idx + 1)). "
    if (( compact == 0 )); then
      local label_w=31
      local desc_w=$((inner_w - ${#prefix} - label_w - 2))
      local lpad dpad
      cl="$(tui_trunc "${l}" "${label_w}")"
      lpad=$((label_w - ${#cl}))
      cd="$(tui_trunc "${d}" "${desc_w}")"
      dpad=$((desc_w - ${#cd}))
      if (( idx == active && confirmed == 0 )); then
        frame+=$'\r\033[2K'"${C_BORDER}│${C_RESET} ${C_SEL_BG}${C_CYAN}${C_BOLD}${prefix}${C_INK}${C_BOLD}${cl}$(printf '%*s' "${lpad}" '')  ${C_MUTED}${cd}$(printf '%*s' "${dpad}" '')${C_RESET} ${C_BORDER}│${C_RESET}"$'\n'
      elif (( idx == active && confirmed == 1 )); then
        frame+=$'\r\033[2K'"${C_BORDER}│${C_RESET} ${C_EMERALD}${C_BOLD}${prefix}${cl}$(printf '%*s' "${lpad}" '')  ${desc_color}${cd}$(printf '%*s' "${dpad}" '')${C_RESET} ${C_BORDER}│${C_RESET}"$'\n'
      else
        frame+=$'\r\033[2K'"${C_BORDER}│${C_RESET} ${C_MUTED}${prefix}${C_INK}${cl}$(printf '%*s' "${lpad}" '')  ${C_MUTED}${cd}$(printf '%*s' "${dpad}" '')${C_RESET} ${C_BORDER}│${C_RESET}"$'\n'
      fi
    else
      local max_l=$((inner_w - ${#prefix}))
      local lpad
      cl="$(tui_trunc "${l}" "${max_l}")"
      lpad=$((max_l - ${#cl}))
      if (( idx == active && confirmed == 0 )); then
        frame+=$'\r\033[2K'"${C_BORDER}│${C_RESET} ${C_SEL_BG}${C_CYAN}${C_BOLD}${prefix}${C_INK}${C_BOLD}${cl}$(printf '%*s' "${lpad}" '')${C_RESET} ${C_BORDER}│${C_RESET}"$'\n'
      elif (( idx == active && confirmed == 1 )); then
        frame+=$'\r\033[2K'"${C_BORDER}│${C_RESET} ${C_EMERALD}${C_BOLD}${prefix}${cl}$(printf '%*s' "${lpad}" '')${C_RESET} ${C_BORDER}│${C_RESET}"$'\n'
      else
        frame+=$'\r\033[2K'"${C_BORDER}│${C_RESET} ${C_MUTED}${prefix}${C_INK}${cl}$(printf '%*s' "${lpad}" '')${C_RESET} ${C_BORDER}│${C_RESET}"$'\n'
      fi
    fi
  done

  if (( compact == 1 )); then
    frame+=$'\r\033[2K'"${C_BORDER}├$(tui_repeat '─' "${BOX_WIDTH}")┤${C_RESET}"$'\n'
    local sel_d="${items[$active]#*|}"
    if [[ "${sel_d}" == "${items[$active]}" || -z "${sel_d}" ]]; then
      sel_d="Use ↑/↓ Tab or 1-${count}, Enter to confirm"
    fi
    local cs spad
    cs="$(tui_trunc "${sel_d}" $((inner_w - 2)))"
    spad=$((inner_w - 2 - ${#cs}))
    if (( spad < 0 )); then spad=0; fi
    frame+=$'\r\033[2K'"${C_BORDER}│${C_RESET} ${C_CYAN}ℹ${C_RESET} ${C_MUTED}${cs}$(printf '%*s' "${spad}" '')${C_RESET} ${C_BORDER}│${C_RESET}"$'\n'
  fi

  local ftr_raw ftr ftr_right
  if (( confirmed == 1 )); then
    ftr_raw=" Selected #$((active + 1)) "
  else
    ftr_raw=" ↑/↓ Tab • 1-${count} • Enter "
  fi
  ftr="$(tui_trunc "${ftr_raw}" $((BOX_WIDTH - 4)))"
  ftr_right=$((BOX_WIDTH - 2 - ${#ftr}))
  if (( ftr_right < 1 )); then ftr_right=1; fi
  frame+=$'\r\033[2K'"${C_BORDER}╰──${C_MUTED}${ftr}${C_BORDER}$(tui_repeat '─' "${ftr_right}")╯${C_RESET}"$'\n'
  frame+=$'\033[?7h'

  printf "%s" "${frame}" >/dev/tty
}

# Interactive arrow-key selector reading from /dev/tty even when piped through curl|bash.
# Usage: tui_select "Prompt Header" RESULT_VAR "Option 1|Desc 1" "Option 2|Desc 2" ...
tui_select() {
  tui_refresh_size
  local header="$1"
  local result_var="$2"
  shift 2
  local -a items=("$@")
  local count=${#items[@]}
  local selected=0 i label desc

  if [[ "${NON_INTERACTIVE}" -eq 1 ]]; then
    printf -v "${result_var}" "1"
    return 0
  fi

  if [[ ! -r /dev/tty || ! -w /dev/tty || ! -t 1 ]]; then
    printf "\n  %s%s%s\n" "${C_CYAN}${C_BOLD}" "${header}" "${C_RESET}"
    for i in "${!items[@]}"; do
      label="${items[$i]%%|*}"
      desc="${items[$i]#*|}"
      if [[ "${desc}" == "${items[$i]}" ]]; then desc=""; fi
      printf "    %s%d)%s %s%s%s %s%s%s\n" "${C_CYAN}" "$((i + 1))" "${C_RESET}" "${C_INK}" "${label}" "${C_RESET}" "${C_MUTED}" "${desc}" "${C_RESET}"
    done
    local raw_choice=""
    prompt_input "Select option (1-${count})" "1" raw_choice
    if [[ ! "${raw_choice}" =~ ^[0-9]+$ ]] || (( raw_choice < 1 || raw_choice > count )); then
      raw_choice=1
    fi
    printf -v "${result_var}" "%s" "${raw_choice}"
    return 0
  fi

  local compact=0
  if (( BOX_WIDTH < 74 )); then compact=1; fi
  local rendered_lines=$((count + 2))
  if (( compact == 1 )); then rendered_lines=$((count + 4)); fi

  printf "\n" >/dev/tty
  if (( ${#header} > BOX_WIDTH - 7 )); then
    printf "  %s◆%s %s%s%s\n" "${C_VIOLET}" "${C_RESET}" "${C_INK}${C_BOLD}" "${header}" "${C_RESET}" | fold -s -w "$((TERM_COLS - 2))" >/dev/tty
  fi

  TUI_SAVED_STTY="$(stty -g </dev/tty 2>/dev/null || true)"
  TUI_TTY_MODIFIED=1
  stty -echo </dev/tty 2>/dev/null || true
  printf '\033[?25l' >/dev/tty 2>/dev/null || true

  _build_menu_frame "${header}" "${selected}" 0 0 "${compact}" "${rendered_lines}" "${items[@]}"

  local key="" k1="" ch="" seq="" n=0 last_lbl=""
  while true; do
    IFS= read -rsn1 key </dev/tty || break
    if [[ "${key}" == $'\t' ]]; then
      selected=$(((selected + 1) % count))
    elif [[ "${key}" == "k" || "${key}" == "K" ]]; then
      selected=$(((selected - 1 + count) % count))
    elif [[ "${key}" == "j" || "${key}" == "J" ]]; then
      selected=$(((selected + 1) % count))
    elif [[ "${key}" =~ ^[1-9]$ ]] && (( key >= 1 && key <= count )); then
      selected=$((key - 1))
      _build_menu_frame "${header}" "${selected}" 1 1 "${compact}" "${rendered_lines}" "${items[@]}"
      break
    elif [[ -z "${key}" || "${key}" == $'\r' || "${key}" == $'\n' ]]; then
      _build_menu_frame "${header}" "${selected}" 1 1 "${compact}" "${rendered_lines}" "${items[@]}"
      break
    elif [[ "${key}" == "q" || "${key}" == "Q" ]]; then
      last_lbl="${items[$((count - 1))]%%|*}"
      if [[ "${last_lbl}" == "Exit" || "${last_lbl}" == "Cancel" ]]; then
        selected=$((count - 1))
        _build_menu_frame "${header}" "${selected}" 1 1 "${compact}" "${rendered_lines}" "${items[@]}"
        break
      fi
      continue
    elif [[ "${key}" == $'\x1b' ]]; then
      IFS= read -rsn1 -t 0.20 k1 </dev/tty || k1=""
      if [[ "${k1}" == "[" ]]; then
        seq=""
        n=0
        while (( n < 16 )); do
          n=$((n + 1))
          IFS= read -rsn1 -t 0.05 ch </dev/tty || ch=""
          [[ -n "${ch}" ]] || break
          seq+="${ch}"
          if [[ "${ch}" =~ [@-~] ]]; then
            break
          fi
        done
        if [[ "${seq}" == "A" || "${seq}" =~ ^[0-9]+\;[0-9]+A$ ]]; then
          selected=$(((selected - 1 + count) % count))
        elif [[ "${seq}" == "B" || "${seq}" =~ ^[0-9]+\;[0-9]+B$ ]]; then
          selected=$(((selected + 1) % count))
        elif [[ "${seq}" == "Z" ]]; then
          selected=$(((selected - 1 + count) % count))
        elif [[ "${seq}" == "H" || "${seq}" == "1~" ]]; then
          selected=0
        elif [[ "${seq}" == "F" || "${seq}" == "4~" ]]; then
          selected=$((count - 1))
        else
          # Focus events (I/O on tab switch), Left/Right, mouse/unknown CSI: ignore cleanly
          continue
        fi
      elif [[ "${k1}" == "O" ]]; then
        IFS= read -rsn1 -t 0.10 ch </dev/tty || ch=""
        case "${ch}" in
          A) selected=$(((selected - 1 + count) % count)) ;;
          B) selected=$(((selected + 1) % count)) ;;
          H) selected=0 ;;
          F) selected=$((count - 1)) ;;
          *) continue ;;
        esac
      else
        continue
      fi
    else
      continue
    fi
    _build_menu_frame "${header}" "${selected}" 1 0 "${compact}" "${rendered_lines}" "${items[@]}"
  done

  tui_restore_tty
  printf -v "${result_var}" "%d" "$((selected + 1))"
  return 0
}

prompt_input() {
  local prompt="$1" default="${2:-}" var_name="$3"
  local val=""
  if [[ "${NON_INTERACTIVE}" -eq 1 ]]; then
    printf -v "${var_name}" "%s" "${default}"
    return 0
  fi
  if [[ -n "${default}" ]]; then
    printf "  %s?%s %s%s%s [%s%s%s]: " "${C_CYAN}" "${C_RESET}" "${C_INK}" "${prompt}" "${C_RESET}" "${C_EMERALD}" "${default}" "${C_RESET}"
  else
    printf "  %s?%s %s%s%s: " "${C_CYAN}" "${C_RESET}" "${C_INK}" "${prompt}" "${C_RESET}"
  fi
  if [[ -r /dev/tty ]]; then
    IFS= read -r val </dev/tty
  else
    IFS= read -r val
  fi
  val="${val%$'\r'}"
  val="${val#"${val%%[![:space:]]*}"}"
  val="${val%"${val##*[![:space:]]}"}"
  if [[ -z "${val}" ]]; then
    val="${default}"
  fi
  printf -v "${var_name}" "%s" "${val}"
}

prompt_secret() {
  local prompt="$1" var_name="$2"
  local val=""
  if [[ "${NON_INTERACTIVE}" -eq 1 ]]; then
    printf -v "${var_name}" ""
    return 0
  fi
  printf "  %s◆%s %s%s%s %s(hidden)%s: " "${C_VIOLET}" "${C_RESET}" "${C_INK}" "${prompt}" "${C_RESET}" "${C_MUTED}" "${C_RESET}"
  if [[ -r /dev/tty ]]; then
    IFS= read -rsp "" val </dev/tty
  else
    IFS= read -rsp "" val
  fi
  printf "\n"
  val="${val%$'\r'}"
  val="${val#"${val%%[![:space:]]*}"}"
  val="${val%"${val##*[![:space:]]}"}"
  printf -v "${var_name}" "%s" "${val}"
}

# -----------------------------------------------------------------------------
# Host & Service Telemetry
# -----------------------------------------------------------------------------
detect_arch() {
  case "$(uname -m)" in
    x86_64|amd64) echo "amd64" ;;
    aarch64|arm64) echo "arm64" ;;
    *) err "Unsupported architecture: $(uname -m) (only amd64 and arm64 supported)"; exit 1 ;;
  esac
}

detect_os() {
  OS_ID="unknown"
  OS_VERSION="unknown"
  OS_PRETTY="unknown"
  if [[ -f /etc/os-release ]]; then
    # shellcheck disable=SC1091
    . /etc/os-release
    OS_ID="${ID:-unknown}"
    OS_VERSION="${VERSION_ID:-unknown}"
    OS_PRETTY="${PRETTY_NAME:-${OS_ID} ${OS_VERSION}}"
  fi
  case "${OS_ID}:${OS_VERSION}" in
    debian:12|debian:13|ubuntu:24.04) ;;
    debian:*|ubuntu:*)
      warn "Detected ${OS_PRETTY}; tested targets are Debian 12/13 and Ubuntu 24.04."
      ;;
    *)
      warn "Detected ${OS_PRETTY}; this installer is built for Debian 12/13 and Ubuntu 24.04."
      ;;
  esac
}

find_go_bin() {
  if command -v go >/dev/null 2>&1; then
    command -v go
  elif [[ -x /usr/local/go/bin/go ]]; then
    echo "/usr/local/go/bin/go"
  else
    echo ""
  fi
}

go_meets_requirement() {
  local gbin="$1"
  [[ -n "${gbin}" ]] || return 1
  local raw ver major minor
  raw="$("${gbin}" version 2>/dev/null || true)"
  ver="$(printf '%s' "${raw}" | sed -n 's/.*go\([0-9]\+\.[0-9]\+\).*/\1/p')"
  [[ -n "${ver}" ]] || return 1
  major="${ver%%.*}"
  minor="${ver#*.}"
  if (( major > 1 )) || (( major == 1 && minor >= REQUIRED_GO_MINOR )); then
    return 0
  fi
  return 1
}

detect_proxy_mode() {
  local listeners=""
  if command -v ss >/dev/null 2>&1; then
    listeners="$(ss -tln 2>/dev/null | grep -E ':(80|443)\s' || true)"
  fi
  PROXY_STATUS="fresh"
  if systemctl is-active --quiet nginx 2>/dev/null || (command -v nginx >/dev/null 2>&1 && [[ -n "${listeners}" ]] && pgrep -x nginx >/dev/null 2>&1); then
    PROXY_STATUS="nginx"
  elif systemctl is-active --quiet caddy 2>/dev/null || command -v caddy >/dev/null 2>&1; then
    PROXY_STATUS="caddy"
  elif [[ -n "${listeners}" ]]; then
    PROXY_STATUS="occupied_unknown"
  fi
}

ufw_is_active() {
  command -v ufw >/dev/null 2>&1 || return 1
  ufw status 2>/dev/null | grep -qi "Status: active"
}

get_installed_version_line() {
  if [[ -x "${BIN_PATH}" ]]; then
    "${BIN_PATH}" version 2>/dev/null | head -n1 || echo "installed (pre-version binary)"
  else
    echo "not installed"
  fi
}

get_installed_commit() {
  if [[ -x "${BIN_PATH}" ]]; then
    "${BIN_PATH}" version 2>/dev/null | sed -n 's/.*commit=\([^ )]*\).*/\1/p' | head -n1 || true
  fi
}

discover_space_units() {
  if ! command -v systemctl >/dev/null 2>&1; then
    return 0
  fi
  systemctl list-units --type=service --state=active --no-legend --no-pager 'space-stream*' 2>/dev/null \
    | awk '{print $1}' \
    | sed 's/\.service$//' \
    | grep -vx "${AUTOUPDATE_UNIT}" || true
}

unit_status_label() {
  local unit="$1"
  if ! command -v systemctl >/dev/null 2>&1; then
    echo "unknown"
    return 0
  fi
  if systemctl is-active --quiet "${unit}" 2>/dev/null; then
    echo "● active"
  elif [[ -f "/etc/systemd/system/${unit}.service" ]]; then
    echo "○ inactive"
  else
    echo "· not configured"
  fi
}

ensure_root_privileges() {
  if [[ "${EUID}" -eq 0 ]]; then
    export PATH="/usr/local/sbin:/usr/local/bin:/usr/sbin:/usr/bin:/sbin:/bin:/usr/local/go/bin:${PATH:-}"
    export GOCACHE="${GOCACHE:-/root/.cache/go-build}"
    export GOPATH="${GOPATH:-/root/go}"
    export GOMODCACHE="${GOMODCACHE:-/root/go/pkg/mod}"
    return 0
  fi

  if ! command -v sudo >/dev/null 2>&1; then
    err "Root privileges are required and 'sudo' is not installed on this host."
    exit 1
  fi

  if ! sudo -n true 2>/dev/null; then
    if [[ "${NON_INTERACTIVE}" -eq 1 && ! -r /dev/tty ]]; then
      err "Passwordless sudo or interactive TTY is required with --non-interactive."
      exit 1
    fi
    info "Elevating via sudo for user '$(id -un)'..."
    if [[ -r /dev/tty ]]; then
      if ! sudo -v </dev/tty; then
        err "sudo authentication failed or user is not in sudoers."
        exit 1
      fi
    else
      if ! sudo -v; then
        err "sudo authentication failed or user is not in sudoers."
        exit 1
      fi
    fi
  fi

  tui_refresh_size
  local -a env_pairs=(
    "TERM=${TERM:-xterm-256color}"
    "COLORTERM=${COLORTERM:-}"
    "NO_COLOR=${NO_COLOR:-}"
    "COLUMNS=${TERM_COLS}"
    "LINES=${LINES:-40}"
    "SPACE_REPO=${REPO_SLUG}"
    "SPACE_BRANCH=${REPO_BRANCH}"
    "SPACE_REPO_DIR=${REPO_DIR}"
    "SPACE_SOURCE_URL=${SOURCE_URL}"
  )

  # Preserve GitHub PAT without putting it on argv if sudoers allows --preserve-env
  local -a sudo_extra=()
  if [[ -n "${GITHUB_TOKEN:-}" ]]; then
    if sudo -n --preserve-env=GITHUB_TOKEN,GH_TOKEN true 2>/dev/null; then
      sudo_extra+=("--preserve-env=GITHUB_TOKEN,GH_TOKEN")
    fi
  fi

  local src_path="${BASH_SOURCE[0]:-}"
  if [[ -n "${src_path}" && -f "${src_path}" && "${src_path}" != /dev/fd/* && "${src_path}" != /proc/self/fd/* ]]; then
    local script_abs
    script_abs="$(cd "$(dirname "${src_path}")" && pwd)/$(basename "${src_path}")"
    if [[ -r /dev/tty ]]; then
      exec sudo "${sudo_extra[@]}" env "${env_pairs[@]}" "SPACE_SELF_TMP=${SPACE_SELF_TMP}" bash "${script_abs}" "${ORIG_ARGS[@]}" </dev/tty
    else
      exec sudo "${sudo_extra[@]}" env "${env_pairs[@]}" "SPACE_SELF_TMP=${SPACE_SELF_TMP}" bash "${script_abs}" "${ORIG_ARGS[@]}"
    fi
  fi

  # Piped execution (e.g. curl -fsSL .../install.sh | bash without sudo):
  local tmp_self raw_url=""
  tmp_self="$(mktemp /tmp/space-stream-install.XXXXXX.sh)"
  chmod 0700 "${tmp_self}"

  if [[ -n "${SOURCE_URL}" && -f "${SOURCE_URL}/install.sh" ]]; then
    cp -f "${SOURCE_URL}/install.sh" "${tmp_self}"
  else
    raw_url="https://raw.githubusercontent.com/${REPO_SLUG}/${REPO_BRANCH}/install.sh"
    local -a curl_hdr=()
    if [[ -n "${GITHUB_TOKEN:-}" ]]; then
      curl_hdr=(-H "Authorization: token ${GITHUB_TOKEN}")
    fi
    if ! curl -fsSL "${curl_hdr[@]}" "${raw_url}" -o "${tmp_self}"; then
      rm -f "${tmp_self}"
      err "Could not re-fetch ${raw_url} for sudo elevation."
      err "Run instead: curl -fsSL ${raw_url} | sudo bash"
      exit 1
    fi
  fi

  if [[ ! -s "${tmp_self}" ]] || ! head -n1 "${tmp_self}" | grep -q '^#!'; then
    rm -f "${tmp_self}"
    err "Fetched installer script looks invalid; aborting elevation."
    exit 1
  fi

  if [[ -r /dev/tty ]]; then
    exec sudo "${sudo_extra[@]}" env "${env_pairs[@]}" "SPACE_SELF_TMP=${tmp_self}" bash "${tmp_self}" "${ORIG_ARGS[@]}" </dev/tty
  else
    exec sudo "${sudo_extra[@]}" env "${env_pairs[@]}" "SPACE_SELF_TMP=${tmp_self}" bash "${tmp_self}" "${ORIG_ARGS[@]}"
  fi
}

render_telemetry_card() {
  local arch gbin go_state="missing" pub_ip="local" priv_label
  arch="$(detect_arch)"
  OS_ID="unknown"; OS_VERSION="unknown"; OS_PRETTY="unknown"
  if [[ -f /etc/os-release ]]; then
    # shellcheck disable=SC1091
    . /etc/os-release
    OS_PRETTY="${PRETTY_NAME:-${ID:-linux} ${VERSION_ID:-}}"
  fi
  detect_proxy_mode
  gbin="$(find_go_bin)"
  if [[ -n "${gbin}" ]]; then
    local gver
    gver="$("${gbin}" version 2>/dev/null | awk '{print $3}' || echo "go")"
    if go_meets_requirement "${gbin}"; then
      go_state="${gver} (ready)"
    else
      go_state="${gver} (upgrade needed)"
    fi
  fi
  if command -v hostname >/dev/null 2>&1; then
    pub_ip="$(hostname -I 2>/dev/null | awk '{print $1}' || echo "local")"
  fi
  if [[ "${EUID}" -eq 0 && -n "${SUDO_USER:-}" ]]; then
    priv_label="root (sudo: ${SUDO_USER})"
  elif [[ "${EUID}" -eq 0 ]]; then
    priv_label="root"
  else
    priv_label="$(id -un) (sudo auto)"
  fi

  local bin_state origin_st relay_st autoup_st active_units=""
  bin_state="$(get_installed_version_line)"
  origin_st="$(unit_status_label "space-stream-bot")"
  relay_st="$(unit_status_label "space-stream-relay")"
  if command -v systemctl >/dev/null 2>&1 && systemctl is-enabled --quiet "${AUTOUPDATE_UNIT}.timer" 2>/dev/null; then
    autoup_st="● enabled (daily)"
  else
    autoup_st="○ disabled"
  fi
  active_units="$(discover_space_units | tr '\n' ',' | sed 's/,$//; s/,/, /g' || true)"

  local origin_color="${C_MUTED}" relay_color="${C_MUTED}" auto_color="${C_MUTED}"
  if [[ "${origin_st}" == ●* ]]; then origin_color="${C_EMERALD}"; elif [[ "${origin_st}" == ○* ]]; then origin_color="${C_AMBER}"; fi
  if [[ "${relay_st}" == ●* ]]; then relay_color="${C_EMERALD}"; elif [[ "${relay_st}" == ○* ]]; then relay_color="${C_AMBER}"; fi
  if [[ "${autoup_st}" == ●* ]]; then auto_color="${C_EMERALD}"; fi

  printf "\n"
  tui_card_open "SYSTEM TELEMETRY"
  tui_card_kv "Host / Arch" "${OS_PRETTY} (${arch}) • ${pub_ip}" "${C_INK}"
  tui_card_kv "Session" "${priv_label}" "${C_INK}"
  tui_card_kv "Installed Binary" "${bin_state}" "${C_CYAN}"
  tui_card_kv "Go / Proxy" "${go_state} / ${PROXY_STATUS}" "${C_INK}"
  tui_card_kv "Origin Unit" "${origin_st}" "${origin_color}"
  tui_card_kv "Relay Unit" "${relay_st}" "${relay_color}"
  if [[ -n "${active_units}" ]]; then
    tui_card_kv "Active Units" "${active_units}" "${C_EMERALD}"
  fi
  tui_card_kv "Auto-Update Timer" "${autoup_st}" "${auto_color}"
  tui_card_close
}

render_tui_preview() {
  tui_banner
  render_telemetry_card
  tui_refresh_size

  local -a preview_items=(
    "Install / Configure Origin Server|Telegram MTProto + Manager Bot + Pool + SSL"
    "Install / Configure Edge Relay|Iran L1/L2 Caching Relay (no Telegram)"
    "Update from GitHub (+ Rollback)|Pull ${REPO_SLUG}, rebuild & healthcheck"
    "Toggle Daily Auto-Update Timer|Enable or disable systemd daily auto-update"
    "System Health & Telemetry Check|Check units, /healthz endpoints & open ports"
    "Uninstall Service|Remove systemd unit, proxy & optionally data"
    "Exit|Close Space Control Matrix"
  )
  local compact=0
  if (( BOX_WIDTH < 74 )); then compact=1; fi
  local rendered_lines=$((${#preview_items[@]} + 2))
  if (( compact == 1 )); then rendered_lines=$((${#preview_items[@]} + 4)); fi

  # Render boxed menu non-interactively to stdout for preview parity
  local inner_w=$((BOX_WIDTH - 2))
  local max_hdr=$((BOX_WIDTH - 7))
  local hdr_clipped
  hdr_clipped="$(tui_trunc "Select Action" "${max_hdr}")"
  local hdr_right=$((BOX_WIDTH - 2 - 4 - ${#hdr_clipped}))
  if (( hdr_right < 1 )); then hdr_right=1; fi
  printf "\n%s╭──%s ◆ %s%s %s%s╮%s\n" \
    "${C_BORDER}" "${C_VIOLET}" "${C_INK}${C_BOLD}" "${hdr_clipped}" "${C_RESET}${C_BORDER}" \
    "$(tui_repeat '─' "${hdr_right}")" "${C_RESET}"

  local idx l d cl cd
  for idx in "${!preview_items[@]}"; do
    l="${preview_items[$idx]%%|*}"
    d="${preview_items[$idx]#*|}"
    local prefix="  $((idx + 1)). "
    if (( idx == 0 )); then prefix="▸ $((idx + 1)). "; fi
    if (( compact == 0 )); then
      local label_w=31
      local desc_w=$((inner_w - ${#prefix} - label_w - 2))
      cl="$(tui_trunc "${l}" "${label_w}")"
      cd="$(tui_trunc "${d}" "${desc_w}")"
      local lpad=$((label_w - ${#cl}))
      local dpad=$((desc_w - ${#cd}))
      if (( idx == 0 )); then
        printf "%s│%s %s%s%s%s%*s  %s%s%*s%s %s│%s\n" \
          "${C_BORDER}" "${C_RESET}" "${C_SEL_BG}${C_CYAN}${C_BOLD}" "${prefix}" "${C_INK}${C_BOLD}" "${cl}" "${lpad}" "" "${C_MUTED}" "${cd}" "${dpad}" "" "${C_RESET}" "${C_BORDER}" "${C_RESET}"
      else
        printf "%s│%s %s%s%s%s%*s  %s%s%*s%s %s│%s\n" \
          "${C_BORDER}" "${C_RESET}" "${C_MUTED}" "${prefix}" "${C_INK}" "${cl}" "${lpad}" "" "${C_MUTED}" "${cd}" "${dpad}" "" "${C_RESET}" "${C_BORDER}" "${C_RESET}"
      fi
    else
      local max_l=$((inner_w - ${#prefix}))
      cl="$(tui_trunc "${l}" "${max_l}")"
      local lpad=$((max_l - ${#cl}))
      if (( idx == 0 )); then
        printf "%s│%s %s%s%s%s%*s%s %s│%s\n" \
          "${C_BORDER}" "${C_RESET}" "${C_SEL_BG}${C_CYAN}${C_BOLD}" "${prefix}" "${C_INK}${C_BOLD}" "${cl}" "${lpad}" "" "${C_RESET}" "${C_BORDER}" "${C_RESET}"
      else
        printf "%s│%s %s%s%s%s%*s%s %s│%s\n" \
          "${C_BORDER}" "${C_RESET}" "${C_MUTED}" "${prefix}" "${C_INK}" "${cl}" "${lpad}" "" "${C_RESET}" "${C_BORDER}" "${C_RESET}"
      fi
    fi
  done

  if (( compact == 1 )); then
    tui_card_sep
    local first_d="${preview_items[0]#*|}"
    local cs spad
    cs="$(tui_trunc "${first_d}" $((inner_w - 2)))"
    spad=$((inner_w - 2 - ${#cs}))
    printf "%s│%s %sℹ%s %s%s%*s%s %s│%s\n" \
      "${C_BORDER}" "${C_RESET}" "${C_CYAN}" "${C_RESET}" "${C_MUTED}" "${cs}" "${spad}" "" "${C_RESET}" "${C_BORDER}" "${C_RESET}"
  fi
  local ftr=" ↑/↓ Tab • 1-${#preview_items[@]} • Enter "
  local ftr_right=$((BOX_WIDTH - 2 - ${#ftr}))
  printf "%s╰──%s%s%s%s╯%s\n" \
    "${C_BORDER}" "${C_MUTED}" "${ftr}" "${C_BORDER}" "$(tui_repeat '─' "${ftr_right}")" "${C_RESET}"

  tui_step_progress 4 5 "Building static Go binary & verifying /healthz"
  local probe_msg
  probe_msg="$(tui_trunc "Health probe http://127.0.0.1:8098/healthz -> 204 (12ms)" $((TERM_COLS - 7)))"
  printf "  %s[✓]%s %s%s%s\n\n" "${C_EMERALD}" "${C_RESET}" "${C_INK}" "${probe_msg}" "${C_RESET}"
}

# -----------------------------------------------------------------------------
# GitHub Sync, Optional Auth, Rollback & Auto-Update Engine
# -----------------------------------------------------------------------------
b64_single_line() {
  printf '%s' "$1" | base64 | tr -d '\n\r'
}

load_github_token() {
  if [[ -n "${GITHUB_TOKEN}" ]]; then
    return 0
  fi
  if [[ -r "${GITHUB_AUTH_ENV}" ]]; then
    local tok=""
    tok="$(sed -n -E "s/^GITHUB_TOKEN=[\"']?([^\"'#]*)[\"']?.*$/\1/p" "${GITHUB_AUTH_ENV}" | tail -n1 | tr -d '[:space:]' || true)"
    if [[ -n "${tok}" ]]; then
      GITHUB_TOKEN="${tok}"
    fi
  fi
  return 0
}

save_github_token_if_requested() {
  local tok="$1"
  [[ -n "${tok}" ]] || return 0
  local tmpf
  tmpf="$(mktemp)"
  chmod 0600 "${tmpf}"
  {
    echo "# Space Stream GitHub PAT for private repo updates (0600; root-only)"
    echo "GITHUB_TOKEN=${tok}"
  } > "${tmpf}"
  chown root:root "${tmpf}"
  chmod 0600 "${tmpf}"
  mv -f "${tmpf}" "${GITHUB_AUTH_ENV}"
  ok "Saved GitHub token to ${GITHUB_AUTH_ENV} (mode 0600)"
}

git_safe() {
  GIT_TERMINAL_PROMPT=0 git -c "safe.directory=*" "$@"
}

git_with_auth() {
  local url="$1"
  shift
  if [[ -n "${GITHUB_TOKEN}" && "${url}" == https://* ]]; then
    local auth_b64
    auth_b64="$(b64_single_line "x-access-token:${GITHUB_TOKEN}")"
    GIT_TERMINAL_PROMPT=0 git -c "safe.directory=*" -c "http.extraHeader=Authorization: Basic ${auth_b64}" "$@"
  else
    git_safe "$@"
  fi
}

resolve_effective_source_url() {
  if [[ -n "${SOURCE_URL}" ]]; then
    printf "%s" "${SOURCE_URL}"
    return 0
  fi
  if [[ "${REPO_SLUG}" == git@* || "${REPO_SLUG}" == https://* || "${REPO_SLUG}" == http://* || "${REPO_SLUG}" == file://* || -d "${REPO_SLUG}" ]]; then
    printf "%s" "${REPO_SLUG}"
  else
    printf "https://github.com/%s.git" "${REPO_SLUG}"
  fi
}

sync_repo_source() {
  local target_dir="$1"
  local url
  url="$(resolve_effective_source_url)"
  load_github_token

  if [[ -d "${target_dir}/.git" ]]; then
    local dirty
    dirty="$(git_safe -C "${target_dir}" status --porcelain 2>/dev/null || true)"
    if [[ -n "${dirty}" ]]; then
      err "Local checkout ${target_dir} has uncommitted changes; refusing to overwrite."
      exit 1
    fi
    if ! git_with_auth "${url}" -C "${target_dir}" fetch --prune "${url}" "${REPO_BRANCH}" >/dev/null 2>&1; then
      if [[ -z "${GITHUB_TOKEN}" && "${NON_INTERACTIVE}" -eq 0 && "${url}" == https://* ]]; then
        warn "Git fetch failed without credentials (required if using a private fork)."
        prompt_secret "Enter GitHub Personal Access Token (PAT, repo read)" GITHUB_TOKEN
        if [[ -n "${GITHUB_TOKEN}" ]]; then
          git_with_auth "${url}" -C "${target_dir}" fetch --prune "${url}" "${REPO_BRANCH}"
          local save_ans=""
          prompt_input "Save token to ${GITHUB_AUTH_ENV} (0600) for future auto-updates? (Y/n)" "Y" save_ans
          if [[ "${save_ans,,}" != "n" && "${save_ans,,}" != "no" ]]; then
            save_github_token_if_requested "${GITHUB_TOKEN}"
          fi
        else
          err "Authentication failed fetching ${url}"
          exit 1
        fi
      else
        err "Git fetch failed for ${url} (${REPO_BRANCH}). Check --github-token / ${GITHUB_AUTH_ENV} or SSH keys."
        exit 1
      fi
    fi
    git_safe -C "${target_dir}" checkout -B "${REPO_BRANCH}" FETCH_HEAD >/dev/null 2>&1
    return 0
  fi

  if [[ -e "${target_dir}" ]]; then
    local nonempty=""
    nonempty="$(ls -A "${target_dir}" 2>/dev/null || true)"
    if [[ -n "${nonempty}" ]]; then
      err "Target repo dir ${target_dir} already exists and is not a git repo."
      exit 1
    fi
  fi

  mkdir -p "$(dirname "${target_dir}")"
  if ! git_with_auth "${url}" clone --depth 1 --branch "${REPO_BRANCH}" "${url}" "${target_dir}" >/dev/null 2>&1; then
    if [[ -z "${GITHUB_TOKEN}" && "${NON_INTERACTIVE}" -eq 0 && "${url}" == https://* ]]; then
      warn "Repository clone failed without credentials (required if using a private fork)."
      prompt_secret "Enter GitHub Personal Access Token (PAT, repo read)" GITHUB_TOKEN
      if [[ -n "${GITHUB_TOKEN}" ]]; then
        git_with_auth "${url}" clone --depth 1 --branch "${REPO_BRANCH}" "${url}" "${target_dir}"
        local save_ans=""
        prompt_input "Save token to ${GITHUB_AUTH_ENV} (0600) for future auto-updates? (Y/n)" "Y" save_ans
        if [[ "${save_ans,,}" != "n" && "${save_ans,,}" != "no" ]]; then
          save_github_token_if_requested "${GITHUB_TOKEN}"
        fi
      else
        err "Clone failed for ${url}."
        exit 1
      fi
    else
      err "Failed to clone ${url} (${REPO_BRANCH}). Provide --github-token / GITHUB_TOKEN for private repos."
      exit 1
    fi
  fi
  if [[ -n "${GITHUB_TOKEN}" && ! -f "${GITHUB_AUTH_ENV}" && "${EUID}" -eq 0 ]]; then
    save_github_token_if_requested "${GITHUB_TOKEN}"
  fi
  return 0
}

install_cli_wrappers() {
  local src_root="$1"
  install -d -m 0755 "${LOCAL_SCRIPT_DIR}"
  if [[ -f "${src_root}/install.sh" ]]; then
    install -m 0755 "${src_root}/install.sh" "${LOCAL_SCRIPT_DIR}/install.sh"
  fi
  if [[ -f "${src_root}/update.sh" ]]; then
    install -m 0755 "${src_root}/update.sh" "${LOCAL_SCRIPT_DIR}/update.sh"
  fi

  if [[ ! -f "${LOCAL_SCRIPT_DIR}/install.sh" && -n "${BASH_SOURCE[0]:-}" && -f "${BASH_SOURCE[0]}" ]]; then
    install -m 0755 "${BASH_SOURCE[0]}" "${LOCAL_SCRIPT_DIR}/install.sh" 2>/dev/null || true
  fi

  cat > "${CTL_BIN}" <<EOF
#!/usr/bin/env bash
set -euo pipefail
TARGET="${LOCAL_SCRIPT_DIR}/install.sh"
if [[ -f "${DEFAULT_REPO_DIR}/install.sh" ]]; then
  TARGET="${DEFAULT_REPO_DIR}/install.sh"
fi
if [[ "\${EUID}" -ne 0 ]]; then
  for a in "\$@"; do
    case "\$a" in
      --help|-h|--dry-run|--tui-preview) exec bash "\${TARGET}" "\$@" ;;
    esac
  done
  exec sudo bash "\${TARGET}" "\$@"
fi
exec bash "\${TARGET}" "\$@"
EOF
  chmod 0755 "${CTL_BIN}"

  cat > "${UPDATE_BIN}" <<EOF
#!/usr/bin/env bash
set -euo pipefail
TARGET="${LOCAL_SCRIPT_DIR}/install.sh"
if [[ -f "${DEFAULT_REPO_DIR}/install.sh" ]]; then
  TARGET="${DEFAULT_REPO_DIR}/install.sh"
fi
if [[ "\${EUID}" -ne 0 ]]; then
  exec sudo bash "\${TARGET}" --update "\$@"
fi
exec bash "\${TARGET}" --update "\$@"
EOF
  chmod 0755 "${UPDATE_BIN}"
  ok "Installed CLI shortcuts: ${CTL_BIN} and ${UPDATE_BIN}"
}

read_env_key() {
  local file="$1" key="$2"
  [[ -r "${file}" ]] || return 0
  sed -n -E "s/^${key}=[\"']?([^\"'#]*)[\"']?.*$/\1/p" "${file}" | tail -n1 | tr -d '[:space:]' || true
}

get_unit_health_url() {
  local unit="$1"
  local env_raw="" env_file="" laddr="" prefix="" pub_url=""
  env_raw="$(systemctl show -p EnvironmentFiles --value "${unit}.service" 2>/dev/null || true)"
  env_file="${env_raw%% (*}"
  env_file="${env_file#-}"
  if [[ -r "${env_file}" ]]; then
    laddr="$(read_env_key "${env_file}" "RELAY_LISTEN_ADDR")"
    if [[ -z "${laddr}" ]]; then
      laddr="$(read_env_key "${env_file}" "LISTEN_ADDR")"
    fi
    prefix="$(read_env_key "${env_file}" "RELAY_BASE_PATH")"
    if [[ -z "${prefix}" ]]; then
      pub_url="$(read_env_key "${env_file}" "PUBLIC_BASE_URL")"
      if [[ -n "${pub_url}" ]]; then
        local no_scheme="${pub_url#*://}"
        if [[ "${no_scheme}" == */* ]]; then
          prefix="/${no_scheme#*/}"
          prefix="${prefix%/}"
        fi
      fi
    fi
  fi
  if [[ -z "${laddr}" ]]; then
    if [[ "${unit}" == *relay* ]]; then
      laddr="127.0.0.1:8099"
    else
      laddr="127.0.0.1:8098"
    fi
  fi
  if [[ -n "${prefix}" && "${prefix}" != /* ]]; then
    prefix="/${prefix}"
  fi
  prefix="${prefix%/}"
  printf "http://%s%s/healthz" "${laddr/0.0.0.0:/127.0.0.1:}" "${prefix}"
}

check_local_health() {
  local url="$1" code="000" i
  for i in $(seq 1 30); do
    code="$(curl -s -o /dev/null -w "%{http_code}" --max-time 2 "${url}" 2>/dev/null || echo "000")"
    if [[ "${code}" == "204" ]]; then
      return 0
    fi
    sleep 0.3
  done
  return 1
}

build_binary_from_src() {
  local src_root="$1" out_bin="$2"
  local gbin bver bcommit bdate ldflags
  gbin="$(find_go_bin)"
  if ! go_meets_requirement "${gbin}"; then
    ensure_go "$(detect_arch)"
    gbin="${GO_BIN}"
  fi

  bver="${SPACE_BUILD_VERSION:-}"
  if [[ -z "${bver}" ]] && command -v git >/dev/null 2>&1; then
    bver="$(git_safe -C "${src_root}" describe --tags --exact-match 2>/dev/null | sed 's/^v//' || true)"
  fi
  bver="${bver:-${APP_VERSION}}"

  bcommit="${SPACE_BUILD_COMMIT:-}"
  if [[ -z "${bcommit}" ]] && command -v git >/dev/null 2>&1 && git_safe -C "${src_root}" rev-parse --short HEAD >/dev/null 2>&1; then
    bcommit="$(git_safe -C "${src_root}" rev-parse --short HEAD)"
  fi
  bcommit="${bcommit:-dev}"
  bdate="${SPACE_BUILD_DATE:-$(date -u +%Y-%m-%dT%H:%M:%SZ)}"
  ldflags="-s -w -X main.buildVersion=${bver} -X main.buildCommit=${bcommit} -X main.buildDate=${bdate}"

  (cd "${src_root}" && CGO_ENABLED=0 "${gbin}" build -trimpath -ldflags "${ldflags}" -o "${out_bin}" ./cmd/space-stream-bot)
}

atomic_swap_binary() {
  local new_bin="$1" dst_bin="$2"
  local dst_dir tmp_target
  dst_dir="$(dirname "${dst_bin}")"
  mkdir -p "${dst_dir}"
  if [[ -f "${dst_bin}" ]]; then
    install -m 0755 "${dst_bin}" "${dst_bin}.prev"
  fi
  tmp_target="${dst_bin}.new.$$"
  install -m 0755 "${new_bin}" "${tmp_target}"
  mv -f "${tmp_target}" "${dst_bin}"
}

rollback_binary() {
  local dst_bin="$1"
  if [[ ! -f "${dst_bin}.prev" ]]; then
    err "Rollback binary ${dst_bin}.prev not found!"
    return 1
  fi
  local tmp_rb="${dst_bin}.rb.$$"
  install -m 0755 "${dst_bin}.prev" "${tmp_rb}"
  mv -f "${tmp_rb}" "${dst_bin}"
  ok "Restored previous binary from ${dst_bin}.prev -> ${dst_bin}"
  return 0
}

restart_and_verify_units() {
  local -a units=("$@")
  local u hurl
  for u in "${units[@]}"; do
    [[ -n "${u}" ]] || continue
    hurl="$(get_unit_health_url "${u}")"
    info "Restarting ${u} and verifying ${hurl}..."
    systemctl restart "${u}.service"
    if check_local_health "${hurl}" && systemctl is-active --quiet "${u}.service"; then
      ok "${u} healthy (${hurl} -> 204)"
    else
      err "Health verification failed for ${u} (${hurl})!"
      journalctl -u "${u}.service" -n 25 --no-pager >&2 || true
      return 1
    fi
  done
  return 0
}

run_rollback() {
  if [[ "${EUID}" -ne 0 ]]; then
    err "Rollback requires sudo/root."
    exit 1
  fi
  tui_banner
  tui_step_progress 1 2 "Restoring previous binary (${BIN_PATH}.prev)"
  rollback_binary "${BIN_PATH}"

  local -a units=()
  if [[ "${SET_SERVICE}" -eq 1 ]]; then
    units=("${SERVICE_NAME%.service}")
  else
    mapfile -t units < <(discover_space_units)
  fi
  tui_step_progress 2 2 "Restarting active Space Stream services"
  if [[ ${#units[@]} -gt 0 ]]; then
    restart_and_verify_units "${units[@]}"
  else
    warn "No active space-stream* services found to restart."
  fi
  ok "Rollback finished: $(get_installed_version_line)"
}

run_update() {
  if [[ "${EUID}" -ne 0 ]]; then
    err "Update requires sudo/root."
    exit 1
  fi
  tui_banner
  tui_step_progress 1 5 "Checking prerequisites and syncing repository"
  ensure_apt_packages

  if ! sync_repo_source "${REPO_DIR}"; then
    err "Repository sync failed."
    exit 1
  fi
  if [[ ! -f "${REPO_DIR}/go.mod" ]]; then
    err "Synced repository at ${REPO_DIR} does not contain go.mod."
    exit 1
  fi

  local remote_sha installed_sha
  remote_sha="$(git_safe -C "${REPO_DIR}" rev-parse --short HEAD 2>/dev/null || echo "")"
  installed_sha="$(get_installed_commit)"

  if [[ "${FORCE_UPDATE}" -eq 0 && -x "${BIN_PATH}" && -n "${remote_sha}" && "${remote_sha}" == "${installed_sha}" ]]; then
    printf "\n"
    tui_card_open "UPDATE STATUS"
    tui_card_kv "Status" "Already up to date!" "${C_EMERALD}"
    tui_card_kv "Version" "$(get_installed_version_line)" "${C_CYAN}"
    tui_card_kv "Repository" "${REPO_DIR} (${REPO_BRANCH} @ ${remote_sha})" "${C_INK}"
    tui_card_close
    install_cli_wrappers "${REPO_DIR}"
    return 0
  fi

  tui_step_progress 2 5 "Ensuring Go toolchain (>= 1.${REQUIRED_GO_MINOR})"
  ensure_go "$(detect_arch)"

  tui_step_progress 3 5 "Compiling static binary from ${REPO_DIR} (${remote_sha})"
  local tmp_bin
  tmp_bin="$(mktemp)"
  trap 'rm -f "${tmp_bin:-}"' RETURN
  if ! run_with_spinner "Building space-stream-bot (${remote_sha})" build_binary_from_src "${REPO_DIR}" "${tmp_bin}"; then
    exit 1
  fi
  if ! "${tmp_bin}" version >/dev/null 2>&1; then
    err "Built binary failed self-check ('version' command)."
    exit 1
  fi

  tui_step_progress 4 5 "Installing binary with rollback backup & CLI shortcuts"
  atomic_swap_binary "${tmp_bin}" "${BIN_PATH}"
  rm -f "${tmp_bin}"
  install_cli_wrappers "${REPO_DIR}"
  ok "Installed: $(get_installed_version_line)"

  tui_step_progress 5 5 "Restarting active services and verifying /healthz"
  local -a units=()
  if [[ "${SET_SERVICE}" -eq 1 ]]; then
    local target_u="${SERVICE_NAME%.service}"
    if [[ -f "/etc/systemd/system/${target_u}.service" ]]; then
      units=("${target_u}")
    fi
  else
    mapfile -t units < <(discover_space_units)
  fi

  if [[ ${#units[@]} -gt 0 ]]; then
    if ! restart_and_verify_units "${units[@]}"; then
      warn "Update health verification failed — initiating automatic rollback!"
      if [[ -f "${BIN_PATH}.prev" ]]; then
        rollback_binary "${BIN_PATH}"
        restart_and_verify_units "${units[@]}" || true
        err "Rolled back to previous working binary. Inspect logs before retrying update."
      fi
      exit 1
    fi
  else
    info "No active Space Stream systemd services to restart."
  fi

  printf "\n"
  tui_card_open "UPDATE COMPLETE"
  tui_card_kv "New Version" "$(get_installed_version_line)" "${C_EMERALD}"
  tui_card_kv "Previous Commit" "${installed_sha:-none}" "${C_MUTED}"
  tui_card_kv "Rollback File" "${BIN_PATH}.prev" "${C_INK}"
  tui_card_close
  trap - RETURN
}

setup_auto_update_timer() {
  if [[ "${EUID}" -ne 0 ]]; then
    err "Enabling auto-update requires sudo/root."
    exit 1
  fi
  install_cli_wrappers "${SRC_DIR}"
  local extra_args="--non-interactive --repo ${REPO_SLUG} --branch ${REPO_BRANCH} --repo-dir ${REPO_DIR}"
  if [[ -n "${SOURCE_URL}" ]]; then
    extra_args="${extra_args} --source-url ${SOURCE_URL}"
  fi
  cat > "/etc/systemd/system/${AUTOUPDATE_UNIT}.service" <<EOF
[Unit]
Description=Space Stream Automatic GitHub Updater
After=network-online.target
Wants=network-online.target

[Service]
Type=oneshot
EnvironmentFile=-${GITHUB_AUTH_ENV}
ExecStart=${UPDATE_BIN} ${extra_args}
EOF
  cat > "/etc/systemd/system/${AUTOUPDATE_UNIT}.timer" <<EOF
[Unit]
Description=Daily Auto-Update Timer for Space Stream

[Timer]
OnCalendar=daily
RandomizedDelaySec=15m
Persistent=true

[Install]
WantedBy=timers.target
EOF
  chmod 0644 "/etc/systemd/system/${AUTOUPDATE_UNIT}.service" "/etc/systemd/system/${AUTOUPDATE_UNIT}.timer"
  systemctl daemon-reload
  systemctl enable --now "${AUTOUPDATE_UNIT}.timer" >/dev/null
  ok "Enabled daily auto-update timer (${AUTOUPDATE_UNIT}.timer)"
  systemctl list-timers --no-pager "${AUTOUPDATE_UNIT}.timer" || true
}

disable_auto_update_timer() {
  if [[ "${EUID}" -ne 0 ]]; then
    err "Disabling auto-update requires sudo/root."
    exit 1
  fi
  systemctl disable --now "${AUTOUPDATE_UNIT}.timer" 2>/dev/null || true
  rm -f "/etc/systemd/system/${AUTOUPDATE_UNIT}.service" "/etc/systemd/system/${AUTOUPDATE_UNIT}.timer"
  systemctl daemon-reload
  ok "Disabled and removed ${AUTOUPDATE_UNIT}.timer"
}

# -----------------------------------------------------------------------------
# Dry-Run & Health Dashboard
# -----------------------------------------------------------------------------
run_dry_run() {
  local arch gbin go_state="missing"
  arch="$(detect_arch)"
  detect_os
  detect_proxy_mode
  gbin="$(find_go_bin)"
  if [[ -n "${gbin}" ]]; then
    go_state="$("${gbin}" version 2>/dev/null || echo "${gbin}")"
    if go_meets_requirement "${gbin}"; then
      go_state="${go_state} (OK >= 1.${REQUIRED_GO_MINOR})"
    else
      go_state="${go_state} (needs upgrade to >= 1.${REQUIRED_GO_MINOR})"
    fi
  fi

  local ufw_state="not installed / no root"
  if command -v ufw >/dev/null 2>&1; then
    if [[ "${EUID}" -eq 0 ]]; then
      if ufw_is_active; then
        ufw_state="active (will allow 80/443 or chosen port without altering SSH)"
      else
        ufw_state="inactive (will leave disabled)"
      fi
    else
      ufw_state="installed (run with sudo to check active rules)"
    fi
  fi

  local ports_summary="none detected"
  if command -v ss >/dev/null 2>&1; then
    local p
    p="$(ss -tln 2>/dev/null | grep -E ':(80|443)\s' || true)"
    if [[ -n "${p}" ]]; then
      ports_summary="$(printf '%s' "${p}" | tr '\n' ';' | sed 's/;*$//')"
    fi
  fi

  local role_label="Origin (Telegram MTProto + Management Bot)"
  local env_name="config.env"
  local cmd_name="serve"
  if [[ "${RELAY_MODE}" -eq 1 ]]; then
    role_label="Iran Edge Relay (caches & streams from Origin, no Telegram needed)"
    env_name="relay.env"
    cmd_name="relay"
  fi

  cat <<EOF
============================================================
Space Stream — Dry Run Inspection (no changes made)
============================================================
Install Mode       : ${role_label}
OS / Arch          : ${OS_PRETTY} / ${arch}
Source Dir         : ${SRC_DIR}
GitHub Target      : ${REPO_SLUG} (${REPO_BRANCH}) -> ${REPO_DIR}
Go Toolchain       : ${go_state}
Ports 80/443       : ${ports_summary}
Web Proxy Detected : ${PROXY_STATUS}
UFW Firewall       : ${ufw_state}
Target Service     : ${SERVICE_NAME} (user: ${SYS_USER})
Target Binary      : ${BIN_PATH}
Target Config Dir  : ${CONFIG_DIR} (0600 ${env_name})
Target Data Dir    : ${DATA_DIR}
Default Listen     : ${LISTEN_ADDR}

Planned steps when run with sudo:
  1. Ensure git, curl, ca-certificates, gnupg, sqlite3 are installed via apt-get.
  2. Ensure Go >= 1.${REQUIRED_GO_MINOR} (or use --binary-source / --skip-build) and build ${BIN_PATH}.
  3. Create system user '${SYS_USER}' and directories ${CONFIG_DIR}, ${DATA_DIR}.
  4. Configure HTTPS proxy (Caddy/Nginx + Certbot) or direct IP listener.
  5. If UFW is active, allow required HTTP/HTTPS ports safely.
  6. Write restricted 0600 ${CONFIG_DIR}/${env_name}.
  7. Install hardened /etc/systemd/system/${SERVICE_NAME}.service (${cmd_name}) and verify /healthz.
============================================================
EOF
}

run_health_dashboard() {
  render_telemetry_card
  printf "\n"
  tui_card_open "ACTIVE UNIT HEALTH PROBES"
  local -a units=()
  mapfile -t units < <(discover_space_units)
  if [[ ${#units[@]} -eq 0 ]]; then
    tui_card_line "No active space-stream* systemd units running." "${C_AMBER}"
  else
    local u hurl code
    for u in "${units[@]}"; do
      hurl="$(get_unit_health_url "${u}")"
      code="$(curl -s -o /dev/null -w "%{http_code}" --max-time 2 "${hurl}" 2>/dev/null || echo "000")"
      if [[ "${code}" == "204" ]]; then
        tui_card_kv "${u}" "HTTP 204 OK (${hurl})" "${C_EMERALD}"
      else
        tui_card_kv "${u}" "HTTP ${code} (${hurl})" "${C_ROSE}"
      fi
    done
  fi
  tui_card_close
}

# -----------------------------------------------------------------------------
# Uninstall
# -----------------------------------------------------------------------------
run_uninstall() {
  if [[ "${EUID}" -ne 0 ]]; then
    err "Uninstall requires sudo/root."
    exit 1
  fi
  info "Uninstalling ${SERVICE_NAME}..."
  systemctl stop "${SERVICE_NAME}" 2>/dev/null || true
  systemctl disable "${SERVICE_NAME}" 2>/dev/null || true
  rm -f "/etc/systemd/system/${SERVICE_NAME}.service"
  rm -rf "/etc/systemd/system/${SERVICE_NAME}.service.d"
  systemctl daemon-reload

  if [[ -f /etc/caddy/Caddyfile || -f "/etc/caddy/conf.d/${SERVICE_NAME}.caddy" || -f "/etc/caddy/snippets/${SERVICE_NAME}.caddy" ]]; then
    caddy_tool strip "${SERVICE_NAME}" /etc/caddy/Caddyfile 2>/dev/null || true
    if command -v caddy >/dev/null 2>&1 && systemctl is-active --quiet caddy 2>/dev/null; then
      if caddy validate --config /etc/caddy/Caddyfile >/dev/null 2>&1; then
        systemctl reload caddy || true
      fi
    fi
    ok "Removed Caddy rules/snippets for ${SERVICE_NAME}"
  fi

  local removed_nginx=0 f
  for f in "/etc/nginx/sites-enabled/${SERVICE_NAME}-"*.conf "/etc/nginx/sites-available/${SERVICE_NAME}-"*.conf "/etc/nginx/snippets/${SERVICE_NAME}.conf"; do
    [[ -e "$f" ]] || continue
    rm -f "$f"
    removed_nginx=1
  done
  if [[ "${removed_nginx}" -eq 1 ]] && command -v nginx >/dev/null 2>&1; then
    if nginx -t >/dev/null 2>&1; then
      systemctl reload nginx || true
    fi
    ok "Removed Nginx site config(s) for ${SERVICE_NAME}"
  fi

  local ans=""
  if [[ "${NON_INTERACTIVE}" -eq 1 ]]; then
    if [[ "${REMOVE_BIN}" -eq 1 ]]; then
      rm -f "${BIN_PATH}" "${BIN_PATH}.prev"
      ok "Removed ${BIN_PATH}"
    fi
    if [[ "${PURGE}" -eq 1 ]]; then
      rm -rf "${CONFIG_DIR}" "${DATA_DIR}"
      ok "Removed ${CONFIG_DIR} and ${DATA_DIR}"
    else
      info "Preserved ${CONFIG_DIR} and ${DATA_DIR}."
    fi
  else
    prompt_input "Remove binary ${BIN_PATH}? (y/N)" "N" ans
    if [[ "${ans,,}" == "y" || "${ans,,}" == "yes" ]]; then
      rm -f "${BIN_PATH}" "${BIN_PATH}.prev"
      ok "Removed ${BIN_PATH}"
    fi

    prompt_input "Delete config ${CONFIG_DIR} and data/links ${DATA_DIR}? (y/N)" "N" ans
    if [[ "${ans,,}" == "y" || "${ans,,}" == "yes" ]]; then
      rm -rf "${CONFIG_DIR}" "${DATA_DIR}"
      ok "Removed ${CONFIG_DIR} and ${DATA_DIR}"
    else
      info "Preserved ${CONFIG_DIR} and ${DATA_DIR}."
    fi
  fi
  ok "Uninstall finished."
}

# -----------------------------------------------------------------------------
# Package, Go & Reverse Proxy Provisioning
# -----------------------------------------------------------------------------
ensure_apt_packages() {
  local need=() cmd_pkg c p
  for cmd_pkg in "git:git" "curl:curl" "sqlite3:sqlite3" "gpg:gnupg" "python3:python3"; do
    c="${cmd_pkg%%:*}"
    p="${cmd_pkg#*:}"
    if ! command -v "${c}" >/dev/null 2>&1; then
      need+=("${p}")
    fi
  done
  if [[ ! -d /etc/ssl/certs ]]; then
    need+=("ca-certificates")
  fi
  if [[ ${#need[@]} -gt 0 ]]; then
    run_with_spinner "Installing packages (${need[*]})" \
      bash -c "DEBIAN_FRONTEND=noninteractive apt-get -o DPkg::Lock::Timeout=60 update -qq && DEBIAN_FRONTEND=noninteractive apt-get -o DPkg::Lock::Timeout=60 install -y -qq ${need[*]}"
  fi
  return 0
}

install_go_tarball() {
  local arch="$1" latest_ver="$2" tmp_tgz tarball
  tarball="go${latest_ver}.linux-${arch}.tar.gz"
  tmp_tgz="$(mktemp)"
  curl -fsSL "https://go.dev/dl/${tarball}" -o "${tmp_tgz}"
  rm -rf /usr/local/go
  tar -C /usr/local -xzf "${tmp_tgz}"
  rm -f "${tmp_tgz}"
  ln -sf /usr/local/go/bin/go /usr/local/bin/go
  ln -sf /usr/local/go/bin/gofmt /usr/local/bin/gofmt
}

ensure_go() {
  local arch="$1"
  local gbin
  gbin="$(find_go_bin)"
  if go_meets_requirement "${gbin}"; then
    GO_BIN="${gbin}"
    ok "Using Go: $("${GO_BIN}" version)"
    return 0
  fi

  local latest_ver=""
  latest_ver="$(curl -fsSL --max-time 8 "https://go.dev/VERSION?m=text" 2>/dev/null | head -n1 | sed 's/^go//' || true)"
  if [[ -z "${latest_ver}" ]]; then
    latest_ver="${DEFAULT_GO_VERSION}"
  fi
  run_with_spinner "Installing Go ${latest_ver} (${arch})" install_go_tarball "${arch}" "${latest_ver}"
  GO_BIN="/usr/local/go/bin/go"
  ok "Installed Go: $("${GO_BIN}" version)"
}

install_caddy_official() {
  if command -v caddy >/dev/null 2>&1; then
    return 0
  fi
  if apt-cache show caddy >/dev/null 2>&1; then
    run_with_spinner "Installing Caddy" \
      bash -c "DEBIAN_FRONTEND=noninteractive apt-get update -qq && DEBIAN_FRONTEND=noninteractive apt-get install -y -qq caddy"
  else
    _install_caddy_repo() {
      DEBIAN_FRONTEND=noninteractive apt-get update -qq
      DEBIAN_FRONTEND=noninteractive apt-get install -y -qq debian-keyring debian-archive-keyring apt-transport-https curl gnupg
      curl -1sLf 'https://dl.cloudsmith.io/public/caddy/stable/gpg.key' | gpg --dearmor -o /usr/share/keyrings/caddy-stable-archive-keyring.gpg
      curl -1sLf 'https://dl.cloudsmith.io/public/caddy/stable/debian.deb.txt' > /etc/apt/sources.list.d/caddy-stable.list
      DEBIAN_FRONTEND=noninteractive apt-get update -qq
      DEBIAN_FRONTEND=noninteractive apt-get install -y -qq caddy
    }
    run_with_spinner "Installing official Caddy package" _install_caddy_repo
  fi
  ok "Caddy installed: $(caddy version 2>/dev/null || echo ok)"
}

caddy_tool() {
  python3 - "$@" <<'PY'
import glob
import os
import re
import sys

def read_text(p):
    with open(p, "r", encoding="utf-8", errors="replace") as f:
        return f.read()

def write_text(p, s):
    with open(p, "w", encoding="utf-8") as f:
        f.write(s)

def strip_comment(line):
    in_dq = False
    in_bt = False
    esc = False
    out = []
    for ch in line:
        if esc:
            out.append(ch)
            esc = False
            continue
        if ch == "\\" and in_dq:
            out.append(ch)
            esc = True
            continue
        if ch == '"' and not in_bt:
            in_dq = not in_dq
        elif ch == '`' and not in_dq:
            in_bt = not in_bt
        elif ch == '#' and not in_dq and not in_bt:
            break
        out.append(ch)
    return "".join(out)

def count_braces_delta(line):
    in_dq = False
    in_bt = False
    esc = False
    delta = 0
    for ch in strip_comment(line):
        if esc:
            esc = False
            continue
        if ch == "\\" and in_dq:
            esc = True
            continue
        if ch == '"' and not in_bt:
            in_dq = not in_dq
        elif ch == '`' and not in_dq:
            in_bt = not in_bt
        elif not in_dq and not in_bt:
            if ch == "{":
                delta += 1
            elif ch == "}":
                delta -= 1
    return delta

def normalize_host(tok):
    t = tok.strip().rstrip(",").strip()
    if not t or t.startswith("(") or t.startswith("{"):
        return ""
    for sch in ("https://", "http://"):
        if t.lower().startswith(sch):
            t = t[len(sch):]
    if "/" in t:
        t = t.split("/", 1)[0]
    if ":" in t and not t.startswith("["):
        t = t.split(":", 1)[0]
    return t.lower()

def parse_top_site_blocks(text):
    lines = text.splitlines(keepends=True)
    blocks = []
    depth = 0
    for idx, raw in enumerate(lines):
        clean = strip_comment(raw).strip()
        prev_depth = depth
        delta = count_braces_delta(raw)
        depth += delta
        if prev_depth == 0 and clean and "{" in strip_comment(raw):
            before_brace = strip_comment(raw).split("{", 1)[0].strip()
            if before_brace and not before_brace.startswith("("):
                raw_tokens = re.split(r"[\s,]+", before_brace)
                hosts = [h for h in (normalize_host(t) for t in raw_tokens) if h]
                if hosts:
                    blocks.append((idx, hosts, delta == 0))
    return lines, blocks

def collect_caddy_files(root_file, seen=None):
    if seen is None:
        seen = []
    root_abs = os.path.abspath(root_file)
    if root_abs in seen or not os.path.isfile(root_abs):
        return seen
    seen.append(root_abs)
    depth = 0
    for raw in read_text(root_abs).splitlines():
        clean = strip_comment(raw).strip()
        prev_depth = depth
        depth += count_braces_delta(raw)
        if prev_depth == 0 and clean.startswith("import "):
            pat = clean[7:].strip().strip('"').strip("'")
            if not pat:
                continue
            if not os.path.isabs(pat):
                pat = os.path.join(os.path.dirname(root_abs), pat)
            for m in sorted(glob.glob(pat)):
                if os.path.isfile(m):
                    collect_caddy_files(m, seen)
    return seen

def strip_service_markers(text, service_name):
    begin_tag = f"# BEGIN space-stream:{service_name}"
    end_tag = f"# END space-stream:{service_name}"
    out = []
    skipping = False
    changed = False
    for line in text.splitlines(keepends=True):
        s = line.strip()
        if s == begin_tag:
            skipping = True
            changed = True
            continue
        if skipping:
            if s == end_tag:
                skipping = False
            continue
        out.append(line)
    if not changed:
        return text, False
    cleaned = "".join(out)
    cleaned = re.sub(r"\n{3,}", "\n\n", cleaned)
    return cleaned, True

cmd = sys.argv[1]

if cmd == "strip":
    service_name = sys.argv[2]
    caddyfile = sys.argv[3]
    caddy_dir = os.path.dirname(os.path.abspath(caddyfile))
    for sub in (f"conf.d/{service_name}.caddy", f"snippets/{service_name}.caddy"):
        p = os.path.join(caddy_dir, sub)
        if os.path.exists(p):
            os.remove(p)
    targets = collect_caddy_files(caddyfile) if os.path.isfile(caddyfile) else []
    for dsub in ("conf.d/*.caddy", "sites-enabled/*"):
        for m in glob.glob(os.path.join(caddy_dir, dsub)):
            am = os.path.abspath(m)
            if os.path.isfile(am) and am not in targets:
                targets.append(am)
    for t in targets:
        new_txt, changed = strip_service_markers(read_text(t), service_name)
        if changed:
            write_text(t, new_txt)

elif cmd == "find":
    domain = normalize_host(sys.argv[2])
    caddyfile = sys.argv[3]
    if os.path.isfile(caddyfile):
        for fpath in collect_caddy_files(caddyfile):
            _, blocks = parse_top_site_blocks(read_text(fpath))
            for _, hosts, _ in blocks:
                if domain in hosts:
                    print(fpath)
                    sys.exit(0)

elif cmd == "ensure_import":
    caddyfile = sys.argv[2]
    glob_line = sys.argv[3]
    txt = read_text(caddyfile) if os.path.isfile(caddyfile) else ""
    if glob_line not in txt:
        if txt and not txt.endswith("\n"):
            txt += "\n"
        txt += f"\nimport {glob_line}\n" if txt else f"import {glob_line}\n"
        write_text(caddyfile, txt)

elif cmd == "inject":
    target_file = sys.argv[2]
    domain = normalize_host(sys.argv[3])
    snippet_path = sys.argv[4]
    service_name = sys.argv[5]

    orig_txt, _ = strip_service_markers(read_text(target_file), service_name)
    lines, blocks = parse_top_site_blocks(orig_txt)
    match_idx = None
    is_single_line = False
    for b_idx, hosts, single_line in blocks:
        if domain in hosts:
            match_idx = b_idx
            is_single_line = single_line
            break
    if match_idx is None:
        sys.stderr.write(f"Could not find site block for {domain} in {target_file}\n")
        sys.exit(2)

    line_str = lines[match_idx]
    indent = "\t"
    for probe in lines[match_idx + 1: match_idx + 12]:
        m = re.match(r"^([ \t]+)\S", probe)
        if m:
            indent = m.group(1)
            break

    marker_block = (
        f"{indent}# BEGIN space-stream:{service_name}\n"
        f"{indent}import {snippet_path}\n"
        f"{indent}# END space-stream:{service_name}\n"
    )

    if is_single_line:
        l_clean = line_str.rstrip("\r\n")
        brace_pos = l_clean.find("{")
        rbrace_pos = l_clean.rfind("}")
        head_part = l_clean[:brace_pos + 1]
        inner_part = l_clean[brace_pos + 1:rbrace_pos].strip()
        tail_part = l_clean[rbrace_pos:]
        expanded = head_part + "\n" + marker_block
        if inner_part:
            expanded += f"{indent}{inner_part}\n"
        expanded += tail_part + "\n"
        lines[match_idx] = expanded
    else:
        lines.insert(match_idx + 1, marker_block)

    result = "".join(lines)
    balance = sum(count_braces_delta(ln) for ln in result.splitlines())
    if balance != 0:
        sys.stderr.write(f"Refusing to write unbalanced Caddyfile (brace balance {balance})\n")
        sys.exit(3)
    write_text(target_file, result)
PY
}

write_caddy_route_body() {
  local path_prefix="$1" listen_addr="$2" include_fallback="${3:-0}"
  local p="${path_prefix%/}"
  cat <<EOF
	handle ${p}/stream/* {
		reverse_proxy ${listen_addr} {
			flush_interval -1
			transport http {
				read_timeout 0
				write_timeout 0
			}
		}
	}

	handle ${p}/api/* {
		reverse_proxy ${listen_addr} {
			flush_interval -1
			transport http {
				read_timeout 0
				write_timeout 0
			}
		}
	}

	handle ${p}/healthz {
		reverse_proxy ${listen_addr}
	}
EOF
  if [[ "${include_fallback}" -eq 1 && -z "${p}" ]]; then
    cat <<'EOF'

	handle {
		respond 404
	}
EOF
  fi
}

configure_caddy_site() {
  local domain="$1" path_prefix="$2" listen_addr="$3"
  install_caddy_official
  mkdir -p /etc/caddy /etc/caddy/conf.d /etc/caddy/snippets

  local caddy_bak_dir
  caddy_bak_dir="$(mktemp -d)"
  if [[ -d /etc/caddy ]]; then
    cp -a /etc/caddy/. "${caddy_bak_dir}/" 2>/dev/null || true
  fi

  _caddy_rollback() {
    rm -f "/etc/caddy/conf.d/${SERVICE_NAME}.caddy" "/etc/caddy/snippets/${SERVICE_NAME}.caddy"
    if [[ -d "${caddy_bak_dir}" ]]; then
      cp -a "${caddy_bak_dir}/." /etc/caddy/ 2>/dev/null || true
      rm -rf "${caddy_bak_dir}"
    fi
  }

  # Clean any stale/broken config for this service from previous runs first
  caddy_tool strip "${SERVICE_NAME}" /etc/caddy/Caddyfile

  local existing_file=""
  existing_file="$(caddy_tool find "${domain}" /etc/caddy/Caddyfile || true)"

  if [[ -n "${existing_file}" ]]; then
    if [[ -z "${path_prefix}" ]]; then
      warn "Domain '${domain}' already exists in ${existing_file}."
      if [[ "${NON_INTERACTIVE}" -eq 0 && -r /dev/tty && -w /dev/tty && -t 1 ]]; then
        local caddy_conflict_choice=""
        tui_select "Domain '${domain}' is already configured in Caddy" caddy_conflict_choice \
          "Mount under a URL path prefix (Recommended)|Adds /space/* routes inside existing ${domain} block" \
          "Use a different subdomain|Configure a dedicated host (e.g. stream.${domain})" \
          "Skip automatic Caddy edit|Write snippet only so you can import manually"
        case "${caddy_conflict_choice}" in
          1)
            while true; do
              prompt_input "Enter URL path prefix (e.g. /space)" "/space" path_prefix
              path_prefix="/${path_prefix#/}"
              path_prefix="${path_prefix%/}"
              if [[ -n "${path_prefix}" && "${path_prefix}" != "/" ]]; then
                break
              fi
              warn "Path prefix cannot be empty when sharing ${domain}."
            done
            PATH_PREFIX="${path_prefix}"
            PUBLIC_BASE_URL="https://${domain}${PATH_PREFIX}"
            ;;
          2)
            while true; do
              prompt_input "Enter dedicated subdomain (e.g. stream.${domain})" "stream.${domain}" CONFIGURED_DOMAIN
              CONFIGURED_DOMAIN="${CONFIGURED_DOMAIN#https://}"
              CONFIGURED_DOMAIN="${CONFIGURED_DOMAIN#http://}"
              CONFIGURED_DOMAIN="${CONFIGURED_DOMAIN%%/*}"
              if [[ "${CONFIGURED_DOMAIN}" =~ ^[A-Za-z0-9]([A-Za-z0-9.-]*[A-Za-z0-9])?$ && "${CONFIGURED_DOMAIN}" == *.* ]]; then
                break
              fi
              warn "Invalid domain name."
            done
            PUBLIC_BASE_URL="https://${CONFIGURED_DOMAIN}${PATH_PREFIX}"
            check_dns_warning "${CONFIGURED_DOMAIN}"
            _caddy_rollback
            configure_caddy_site "${CONFIGURED_DOMAIN}" "${PATH_PREFIX}" "${listen_addr}"
            return $?
            ;;
          *)
            local snippet_manual="/etc/caddy/snippets/${SERVICE_NAME}.caddy"
            write_caddy_route_body "${path_prefix}" "${listen_addr}" 0 > "${snippet_manual}"
            ok "Wrote snippet ${snippet_manual} (add 'import ${snippet_manual}' inside ${domain} in ${existing_file})."
            rm -rf "${caddy_bak_dir}"
            return 0
            ;;
        esac
      else
        local snippet_manual="/etc/caddy/snippets/${SERVICE_NAME}.caddy"
        write_caddy_route_body "${path_prefix}" "${listen_addr}" 0 > "${snippet_manual}"
        warn "Existing site block in ${existing_file} untouched. Import ${snippet_manual} inside ${domain}."
        rm -rf "${caddy_bak_dir}"
        return 0
      fi
    fi

    local snippet_file="/etc/caddy/snippets/${SERVICE_NAME}.caddy"
    write_caddy_route_body "${path_prefix}" "${listen_addr}" 0 > "${snippet_file}"
    if ! caddy_tool inject "${existing_file}" "${domain}" "${snippet_file}" "${SERVICE_NAME}"; then
      err "Failed to inject Space Stream routes into ${existing_file}."
      _caddy_rollback
      return 1
    fi
    info "Injected ${path_prefix}/* route snippet into existing ${domain} site block (${existing_file})."
  else
    caddy_tool ensure_import /etc/caddy/Caddyfile "/etc/caddy/conf.d/*.caddy"
    local conf_file="/etc/caddy/conf.d/${SERVICE_NAME}.caddy"
    {
      echo "${domain} {"
      write_caddy_route_body "${path_prefix}" "${listen_addr}" 1
      echo "}"
    } > "${conf_file}"
  fi

  local val_out=""
  if ! val_out="$(caddy validate --config /etc/caddy/Caddyfile 2>&1)"; then
    err "Caddy validation failed — rolled back cleanly to preserve existing Caddy config:"
    printf "%s\n" "${val_out}" >&2
    _caddy_rollback
    return 1
  fi

  rm -rf "${caddy_bak_dir}"
  systemctl enable caddy >/dev/null 2>&1 || true
  if systemctl is-active --quiet caddy; then
    systemctl reload caddy
  else
    systemctl start caddy
  fi
  ok "Caddy configured and reloaded for ${domain}${path_prefix}"
  return 0
}

configure_nginx_site() {
  local domain="$1" path_prefix="$2" listen_addr="$3" email="$4"
  local vhost="/etc/nginx/sites-available/${SERVICE_NAME}-${domain}.conf"
  local enabled="/etc/nginx/sites-enabled/${SERVICE_NAME}-${domain}.conf"

  local stream_loc="/stream/" api_loc="/api/" health_loc="/healthz"
  if [[ -n "${path_prefix}" ]]; then
    stream_loc="${path_prefix}/stream/"
    api_loc="${path_prefix}/api/"
    health_loc="${path_prefix}/healthz"
  fi

  if [[ -f "/etc/nginx/sites-available/${domain}" || -f "/etc/nginx/sites-available/${domain}.conf" ]] || grep -Eqs "server_name[^;]*\b${domain//./\\.}\b" /etc/nginx/sites-enabled/* /etc/nginx/conf.d/*.conf 2>/dev/null; then
    warn "An existing Nginx config already matches ${domain}."
    warn "Creating isolated snippet /etc/nginx/snippets/${SERVICE_NAME}.conf instead of altering existing vhost."
    mkdir -p /etc/nginx/snippets
    cat > "/etc/nginx/snippets/${SERVICE_NAME}.conf" <<EOF
location ^~ ${stream_loc} {
    proxy_pass http://${listen_addr};
    proxy_http_version 1.1;
    proxy_set_header Host \$host;
    proxy_set_header X-Real-IP \$remote_addr;
    proxy_set_header X-Forwarded-For \$proxy_add_x_forwarded_for;
    proxy_set_header X-Forwarded-Proto \$scheme;
    proxy_buffering off;
    proxy_request_buffering off;
    proxy_read_timeout 3600s;
    proxy_send_timeout 3600s;
}

location ^~ ${api_loc} {
    proxy_pass http://${listen_addr};
    proxy_http_version 1.1;
    client_max_body_size 0;
    proxy_set_header Host \$host;
    proxy_set_header X-Real-IP \$remote_addr;
    proxy_set_header X-Forwarded-For \$proxy_add_x_forwarded_for;
    proxy_set_header X-Forwarded-Proto \$scheme;
    proxy_buffering off;
    proxy_request_buffering off;
    proxy_read_timeout 3600s;
    proxy_send_timeout 3600s;
}

location = ${health_loc} {
    proxy_pass http://${listen_addr};
}
EOF
    ok "Include '/etc/nginx/snippets/${SERVICE_NAME}.conf' inside your ${domain} server block and run 'nginx -t && systemctl reload nginx'."
    return 0
  fi

  cat > "${vhost}" <<EOF
server {
    listen 80;
    listen [::]:80;
    server_name ${domain};

    location ^~ ${stream_loc} {
        proxy_pass http://${listen_addr};
        proxy_http_version 1.1;
        proxy_set_header Host \$host;
        proxy_set_header X-Real-IP \$remote_addr;
        proxy_set_header X-Forwarded-For \$proxy_add_x_forwarded_for;
        proxy_set_header X-Forwarded-Proto \$scheme;
        proxy_buffering off;
        proxy_request_buffering off;
        proxy_read_timeout 3600s;
        proxy_send_timeout 3600s;
    }

    location ^~ ${api_loc} {
        proxy_pass http://${listen_addr};
        proxy_http_version 1.1;
        client_max_body_size 0;
        proxy_set_header Host \$host;
        proxy_set_header X-Real-IP \$remote_addr;
        proxy_set_header X-Forwarded-For \$proxy_add_x_forwarded_for;
        proxy_set_header X-Forwarded-Proto \$scheme;
        proxy_buffering off;
        proxy_request_buffering off;
        proxy_read_timeout 3600s;
        proxy_send_timeout 3600s;
    }

    location = ${health_loc} {
        proxy_pass http://${listen_addr};
    }

    location / {
        return 404;
    }
}
EOF
  ln -sf "${vhost}" "${enabled}"
  if ! nginx -t; then
    err "Nginx config validation failed — removing ${vhost} safely."
    rm -f "${enabled}" "${vhost}"
    return 1
  fi
  systemctl reload nginx

  if ! command -v certbot >/dev/null 2>&1 || ! dpkg -s python3-certbot-nginx >/dev/null 2>&1; then
    run_with_spinner "Installing certbot for Nginx SSL" \
      bash -c "DEBIAN_FRONTEND=noninteractive apt-get -o DPkg::Lock::Timeout=60 update -qq && DEBIAN_FRONTEND=noninteractive apt-get -o DPkg::Lock::Timeout=60 install -y -qq certbot python3-certbot-nginx"
  fi

  info "Requesting Let's Encrypt certificate for ${domain}..."
  local email_args=("--register-unsafely-without-email")
  if [[ -n "${email}" ]]; then
    email_args=("--email" "${email}")
  fi
  if certbot --nginx -d "${domain}" --non-interactive --agree-tos --redirect "${email_args[@]}"; then
    nginx -t && systemctl reload nginx
    ok "SSL certificate issued and Nginx reloaded for https://${domain}"
  else
    warn "Certbot could not issue SSL yet. Ensure DNS A record points to this server and ports 80/443 are open, then run:"
    warn "  sudo certbot --nginx -d ${domain}"
  fi
  return 0
}

check_dns_warning() {
  local domain="$1"
  local server_ip="" dns_ips=""
  server_ip="$(curl -fsS --max-time 5 https://api.ipify.org 2>/dev/null || curl -fsS --max-time 5 https://ifconfig.me 2>/dev/null || true)"
  dns_ips="$(getent ahostsv4 "${domain}" 2>/dev/null | awk '{print $1}' | sort -u | tr '\n' ' ' || true)"
  if [[ -z "${dns_ips}" ]]; then
    warn "DNS lookup for '${domain}' returned no IPv4 A record yet."
  elif [[ -n "${server_ip}" && "${dns_ips}" != *"${server_ip}"* ]]; then
    warn "DNS A record for '${domain}' (${dns_ips% }) does not match this server IP (${server_ip})."
    warn "SSL issuance may fail unless this domain points to this server (or is proxied)."
  else
    ok "DNS A record for ${domain} matches this server (${server_ip:-ok})."
  fi
}

# -----------------------------------------------------------------------------
# Main Install Flow (Origin & Iran Edge Relay)
# -----------------------------------------------------------------------------
run_install_flow() {
  if [[ "${EUID}" -ne 0 ]]; then
    err "Please run as root: sudo bash $0"
    exit 1
  fi

  ARCH="$(detect_arch)"
  detect_os
  detect_proxy_mode

  local total_steps=5
  tui_step_progress 1 "${total_steps}" "Preparing OS packages and system user"
  ensure_apt_packages

  local effective_src="${SRC_DIR}"
  if [[ -z "${BINARY_SOURCE}" && "${SKIP_BUILD}" -eq 0 && ! -f "${effective_src}/go.mod" ]]; then
    info "Running via piped bootstrap; syncing source into ${REPO_DIR}..."
    sync_repo_source "${REPO_DIR}"
    effective_src="${REPO_DIR}"
  fi

  if ! id -u "${SYS_USER}" >/dev/null 2>&1; then
    useradd --system --no-create-home --shell /usr/sbin/nologin "${SYS_USER}"
    ok "Created system user '${SYS_USER}'"
  fi

  tui_step_progress 2 "${total_steps}" "Building / installing binary (${BIN_PATH})"
  if [[ -n "${BINARY_SOURCE}" ]]; then
    atomic_swap_binary "${BINARY_SOURCE}" "${BIN_PATH}"
    ok "Installed prebuilt binary to ${BIN_PATH}"
  elif [[ "${SKIP_BUILD}" -eq 0 ]]; then
    if [[ ! -f "${effective_src}/go.mod" ]]; then
      err "Source tree (go.mod) not found in ${effective_src}."
      exit 1
    fi
    ensure_go "${ARCH}"
    TMP_BIN="$(mktemp)"
    trap 'rm -f "${TMP_BIN:-}"' RETURN
    if ! run_with_spinner "Compiling space-stream-bot (CGO_ENABLED=0)" build_binary_from_src "${effective_src}" "${TMP_BIN}"; then
      exit 1
    fi
    atomic_swap_binary "${TMP_BIN}" "${BIN_PATH}"
    rm -f "${TMP_BIN}"
    ok "Installed: $(get_installed_version_line)"
  elif [[ ! -x "${BIN_PATH}" ]]; then
    err "--skip-build passed, but ${BIN_PATH} does not exist."
    exit 1
  fi

  install_cli_wrappers "${effective_src}"

  install -d -m 0750 -o root -g "${SYS_USER}" "${CONFIG_DIR}"
  install -d -m 0700 -o "${SYS_USER}" -g "${SYS_USER}" "${DATA_DIR}"
  if [[ -f "${effective_src}/.env.example" ]]; then
    install -m 0644 "${effective_src}/.env.example" "${CONFIG_DIR}/config.env.example"
  fi

  tui_step_progress 3 "${total_steps}" "Configuring reverse proxy & HTTPS listener"
  PUBLIC_BASE_URL=""
  CONFIGURED_DOMAIN=""
  EFFECTIVE_LISTEN="${LISTEN_ADDR}"
  PATH_PREFIX=""
  PROXY_CHOICE=""

  if [[ -n "${PUBLIC_URL_ARG}" ]]; then
    PUBLIC_URL_ARG="${PUBLIC_URL_ARG%/}"
    if [[ "${PUBLIC_URL_ARG}" == https://* ]]; then
      PROXY_CHOICE="1"
      url_no_scheme="${PUBLIC_URL_ARG#https://}"
      CONFIGURED_DOMAIN="${url_no_scheme%%/*}"
      if [[ "${url_no_scheme}" == */* ]]; then
        PATH_PREFIX="/${url_no_scheme#*/}"
      fi
    else
      PROXY_CHOICE="2"
      PUBLIC_BASE_URL="${PUBLIC_URL_ARG}"
    fi
  else
    tui_select "How should video players (VLC / MX Player) connect?" PROXY_CHOICE \
      "Domain with Automatic HTTPS/SSL|Configures Caddy or Nginx + TLS automatically (Recommended)" \
      "Direct IP / Local Bind|Expose HTTP listener on IP:port without altering 80/443"
  fi

  while [[ "${PROXY_CHOICE}" == "1" ]]; do
    if [[ -z "${CONFIGURED_DOMAIN}" ]]; then
      while true; do
        prompt_input "Enter your domain (e.g. stream.example.com)" "" CONFIGURED_DOMAIN
        CONFIGURED_DOMAIN="${CONFIGURED_DOMAIN#https://}"
        CONFIGURED_DOMAIN="${CONFIGURED_DOMAIN#http://}"
        CONFIGURED_DOMAIN="${CONFIGURED_DOMAIN%%/*}"
        if [[ "${CONFIGURED_DOMAIN}" =~ ^[A-Za-z0-9]([A-Za-z0-9.-]*[A-Za-z0-9])?$ && "${CONFIGURED_DOMAIN}" == *.* ]]; then
          break
        fi
        if [[ "${NON_INTERACTIVE}" -eq 1 ]]; then
          err "Valid domain is required in non-interactive SSL mode."
          exit 1
        fi
        warn "Invalid domain name. Enter only the hostname, e.g. stream.example.com"
      done

      prompt_input "Optional URL path prefix (leave empty for root subdomain, or e.g. /space)" "" PATH_PREFIX
    fi
    if [[ -n "${PATH_PREFIX}" ]]; then
      PATH_PREFIX="/${PATH_PREFIX#/}"
      PATH_PREFIX="${PATH_PREFIX%/}"
    fi
    PUBLIC_BASE_URL="https://${CONFIGURED_DOMAIN}${PATH_PREFIX}"

    check_dns_warning "${CONFIGURED_DOMAIN}"

    local proxy_rc=0
    case "${PROXY_STATUS}" in
      nginx)
        SSL_EMAIL=""
        prompt_input "Email for Let's Encrypt notices (optional)" "" SSL_EMAIL
        configure_nginx_site "${CONFIGURED_DOMAIN}" "${PATH_PREFIX}" "${EFFECTIVE_LISTEN}" "${SSL_EMAIL}" || proxy_rc=$?
        ;;
      caddy|fresh)
        configure_caddy_site "${CONFIGURED_DOMAIN}" "${PATH_PREFIX}" "${EFFECTIVE_LISTEN}" || proxy_rc=$?
        ;;
      occupied_unknown)
        warn "Ports 80/443 are already used by another process. Skipping automatic proxy setup."
        warn "Forward ${PATH_PREFIX}/stream/ and ${PATH_PREFIX}/healthz -> http://${EFFECTIVE_LISTEN}"
        ;;
    esac

    if [[ "${proxy_rc}" -ne 0 ]]; then
      if [[ "${NON_INTERACTIVE}" -eq 1 ]]; then
        exit "${proxy_rc}"
      fi
      local proxy_fail_choice=""
      tui_select "Reverse proxy setup failed — how would you like to proceed?" proxy_fail_choice \
        "Retry with a different domain or path|Re-enter domain / URL prefix and retry SSL setup" \
        "Switch to Direct IP / Local Bind|Finish setup on HTTP listener without changing Caddy/Nginx" \
        "Abort installation|Stop installer cleanly here"
      case "${proxy_fail_choice}" in
        1)
          CONFIGURED_DOMAIN=""
          PATH_PREFIX=""
          continue
          ;;
        2)
          PROXY_CHOICE="2"
          CONFIGURED_DOMAIN=""
          PATH_PREFIX=""
          PUBLIC_BASE_URL=""
          break
          ;;
        *)
          exit 1
          ;;
      esac
    fi

    if ufw_is_active; then
      info "UFW is active; allowing 80/tcp and 443/tcp..."
      ufw allow 80/tcp >/dev/null
      ufw allow 443/tcp >/dev/null
      ok "UFW rules updated (80/tcp, 443/tcp)"
    fi
    break
  done

  if [[ "${PROXY_CHOICE}" != "1" ]]; then
    local local_port="${EFFECTIVE_LISTEN##*:}"
    if [[ -z "${PUBLIC_BASE_URL}" ]]; then
      local local_ip
      local_ip="$(curl -fsS --max-time 4 https://api.ipify.org 2>/dev/null || echo "YOUR_SERVER_IP")"
      prompt_input "Public base URL that players/relays will call" "http://${local_ip}:${local_port}" PUBLIC_BASE_URL
    fi
    PUBLIC_BASE_URL="${PUBLIC_BASE_URL%/}"
    if [[ "${PUBLIC_BASE_URL}" == http://* && "${SET_LISTEN}" -eq 0 ]]; then
      prompt_input "Bind address (0.0.0.0:${local_port} for external, 127.0.0.1:${local_port} for local proxy)" "0.0.0.0:${local_port}" EFFECTIVE_LISTEN
    fi
    if ufw_is_active && [[ "${EFFECTIVE_LISTEN}" == 0.0.0.0:* ]]; then
      ufw allow "${local_port}/tcp" >/dev/null
      ok "UFW rule added (${local_port}/tcp)"
    fi
  fi

  tui_step_progress 4 "${total_steps}" "Writing 0600 configuration & hardened systemd service"
  UNIT_PATH="/etc/systemd/system/${SERVICE_NAME}.service"

  if [[ "${RELAY_MODE}" -eq 1 ]]; then
    CONFIG_FILE="${CONFIG_DIR}/relay.env"
    RECONFIGURE="y"
    if [[ -f "${CONFIG_FILE}" ]]; then
      prompt_input "Existing relay config found at ${CONFIG_FILE}. Keep existing settings? (Y/n)" "Y" keep_cfg
      if [[ "${keep_cfg,,}" != "n" && "${keep_cfg,,}" != "no" ]]; then
        RECONFIGURE="n"
        ok "Keeping existing ${CONFIG_FILE}"
      fi
    fi

    if [[ "${RECONFIGURE}" == "y" ]]; then
      RELAY_ORIGIN="${ORIGIN_URL_ARG%/}"
      while true; do
        if [[ -n "${RELAY_ORIGIN}" && "${RELAY_ORIGIN}" =~ ^https?://.+ ]]; then
          break
        fi
        if [[ "${NON_INTERACTIVE}" -eq 1 ]]; then
          err "--origin-url is required with --relay --non-interactive"
          exit 1
        fi
        prompt_input "Origin server base URL (e.g. https://origin.example.com)" "" RELAY_ORIGIN
        RELAY_ORIGIN="${RELAY_ORIGIN%/}"
        if [[ "${RELAY_ORIGIN}" =~ ^https?://.+ ]]; then
          break
        fi
        RELAY_ORIGIN=""
        warn "Origin URL must start with http:// or https://"
      done

      RELAY_CACHE_MB=""
      prompt_input "Relay disk cache limit in MiB (RELAY_CACHE_MAX_MB)" "10240" RELAY_CACHE_MB
      if [[ ! "${RELAY_CACHE_MB}" =~ ^[0-9]+$ ]]; then RELAY_CACHE_MB="10240"; fi

      RELAY_RAM_MB=""
      prompt_input "Relay RAM hot cache limit in MiB (RELAY_RAM_CACHE_MB)" "256" RELAY_RAM_MB
      if [[ ! "${RELAY_RAM_MB}" =~ ^[0-9]+$ ]]; then RELAY_RAM_MB="256"; fi

      RELAY_SEC=""
      if [[ "${NON_INTERACTIVE}" -eq 0 ]]; then
        prompt_secret "Optional Origin RELAY_SHARED_SECRET (leave empty if none)" RELAY_SEC
      fi

      TMP_ENV="$(mktemp "${CONFIG_DIR}/.relay.env.XXXXXX")"
      chmod 0600 "${TMP_ENV}"
      {
        echo "# Space Edge Relay configuration (0600; never commit to Git)"
        echo "RELAY_ORIGIN_URL=${RELAY_ORIGIN}"
        echo "RELAY_LISTEN_ADDR=${EFFECTIVE_LISTEN}"
        if [[ -n "${PATH_PREFIX}" ]]; then
          echo "RELAY_BASE_PATH=${PATH_PREFIX}"
        fi
        echo "RELAY_DATA_DIR=${DATA_DIR}"
        echo "RELAY_CACHE_MAX_MB=${RELAY_CACHE_MB}"
        echo "RELAY_RAM_CACHE_MB=${RELAY_RAM_MB}"
        echo "RELAY_READAHEAD_BLOCKS=4"
        echo "RELAY_META_TTL_SECONDS=5"
        echo "RELAY_MAX_ACTIVE_STREAMS=0"
        if [[ -n "${RELAY_SEC}" ]]; then
          echo "RELAY_SHARED_SECRET=${RELAY_SEC}"
        fi
      } > "${TMP_ENV}"
      chown "${SYS_USER}:${SYS_USER}" "${TMP_ENV}"
      chmod 0600 "${TMP_ENV}"
      mv -f "${TMP_ENV}" "${CONFIG_FILE}"
      unset RELAY_SEC
      ok "Saved restricted relay config to ${CONFIG_FILE} (0600)"
    fi

    cat > "${UNIT_PATH}" <<EOF
[Unit]
Description=Space Edge Relay (${SERVICE_NAME})
After=network-online.target
Wants=network-online.target

[Service]
Type=simple
User=${SYS_USER}
Group=${SYS_USER}
WorkingDirectory=${DATA_DIR}
EnvironmentFile=${CONFIG_FILE}
ExecStart=${BIN_PATH} -env ${CONFIG_FILE} relay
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
    ok "Installed systemd relay service ${UNIT_PATH}"

    info "Checking Origin reachability..."
    if ! (cd "${DATA_DIR}" && sudo -u "${SYS_USER}" "${BIN_PATH}" -env "${CONFIG_FILE}" relay -check); then
      warn "Relay origin check failed. Verify RELAY_ORIGIN_URL is reachable."
    fi
  else
    CONFIG_FILE="${CONFIG_DIR}/config.env"
    RECONFIGURE="y"
    if [[ -f "${CONFIG_FILE}" ]]; then
      prompt_input "Existing config found at ${CONFIG_FILE}. Keep existing Telegram credentials? (Y/n)" "Y" keep_cfg
      if [[ "${keep_cfg,,}" != "n" && "${keep_cfg,,}" != "no" ]]; then
        RECONFIGURE="n"
        ok "Keeping existing ${CONFIG_FILE}"
      fi
    fi

    if [[ "${RECONFIGURE}" == "y" ]]; then
      echo
      info "Enter Telegram credentials (stored only in ${CONFIG_FILE} with mode 0600)."

      API_ID=""
      while true; do
        prompt_input "TELEGRAM_API_ID (from https://my.telegram.org)" "" API_ID
        if [[ "${API_ID}" =~ ^[0-9]+$ ]] && (( API_ID > 0 )); then
          break
        fi
        if [[ "${NON_INTERACTIVE}" -eq 1 ]]; then
          err "TELEGRAM_API_ID is required in Origin mode."
          exit 1
        fi
        warn "TELEGRAM_API_ID must be a positive integer."
      done

      API_HASH=""
      while [[ -z "${API_HASH}" ]]; do
        if [[ "${NON_INTERACTIVE}" -eq 1 ]]; then
          err "TELEGRAM_API_HASH is required in Origin mode."
          exit 1
        fi
        prompt_secret "TELEGRAM_API_HASH" API_HASH
      done

      MGR_TOKEN=""
      while true; do
        if [[ "${NON_INTERACTIVE}" -eq 1 ]]; then
          err "MANAGER_BOT_TOKEN is required in Origin mode."
          exit 1
        fi
        prompt_secret "MANAGER_BOT_TOKEN (from @BotFather)" MGR_TOKEN
        if [[ "${MGR_TOKEN}" =~ ^[0-9]+:.+ ]]; then
          break
        fi
        warn "Invalid bot token format (expected <digits>:<secret>)."
      done

      USE_SEPARATE_STREAM=""
      prompt_input "Use separate stream bot token(s)? (y/N — N reuses manager bot as stream bot)" "N" USE_SEPARATE_STREAM
      STREAM_TOKENS="${MGR_TOKEN}"
      if [[ "${USE_SEPARATE_STREAM,,}" == "y" || "${USE_SEPARATE_STREAM,,}" == "yes" ]]; then
        while true; do
          prompt_secret "STREAM_BOT_TOKENS (comma-separated)" STREAM_TOKENS
          if [[ -n "${STREAM_TOKENS}" ]]; then
            break
          fi
        done
      fi

      ALLOWED_IDS=""
      while true; do
        prompt_input "ALLOWED_USER_IDS (comma-separated numeric Telegram user IDs)" "" ALLOWED_IDS
        if [[ "${ALLOWED_IDS}" =~ ^[0-9,[:space:]]+$ ]] && [[ "${ALLOWED_IDS}" =~ [0-9] ]]; then
          break
        fi
        if [[ "${NON_INTERACTIVE}" -eq 1 ]]; then
          err "ALLOWED_USER_IDS is required in Origin mode."
          exit 1
        fi
        warn "Enter numeric Telegram user IDs only (e.g. 123456789)."
      done

      DEF_LANG=""
      prompt_input "Default bot language (fa or en)" "fa" DEF_LANG
      if [[ "${DEF_LANG,,}" == "en" ]]; then DEF_LANG="en"; else DEF_LANG="fa"; fi

      CACHE_MB=""
      prompt_input "Disk cache limit in MiB (CACHE_MAX_MB)" "2048" CACHE_MB
      if [[ ! "${CACHE_MB}" =~ ^[0-9]+$ ]]; then CACHE_MB="2048"; fi

      INIT_CHAN=""
      prompt_input "Optional private channel ID or t.me/c/... link (leave empty to set via /channel)" "" INIT_CHAN

      TMP_ENV="$(mktemp "${CONFIG_DIR}/.config.env.XXXXXX")"
      chmod 0600 "${TMP_ENV}"
      {
        echo "# Space Stream Bot configuration (0600; never commit to Git)"
        echo "TELEGRAM_API_ID=${API_ID}"
        echo "TELEGRAM_API_HASH=${API_HASH}"
        echo "MANAGER_BOT_TOKEN=${MGR_TOKEN}"
        echo "STREAM_BOT_TOKENS=${STREAM_TOKENS}"
        echo "ALLOWED_USER_IDS=${ALLOWED_IDS// /}"
        echo "PUBLIC_BASE_URL=${PUBLIC_BASE_URL}"
        echo "LISTEN_ADDR=${EFFECTIVE_LISTEN}"
        echo "DATA_DIR=${DATA_DIR}"
        echo "CACHE_MAX_MB=${CACHE_MB}"
        echo "RAM_CACHE_MB=128"
        echo "STREAM_BOT_CONCURRENCY=2"
        echo "READAHEAD_BLOCKS=4"
        echo "EDGE_CACHE_SECONDS=0"
        echo "MAX_ACTIVE_STREAMS=0"
        echo "DEFAULT_LANGUAGE=${DEF_LANG}"
        if [[ -n "${INIT_CHAN}" ]]; then
          echo "TELEGRAM_CHANNEL_ID=${INIT_CHAN}"
        fi
      } > "${TMP_ENV}"
      chown "${SYS_USER}:${SYS_USER}" "${TMP_ENV}"
      chmod 0600 "${TMP_ENV}"
      mv -f "${TMP_ENV}" "${CONFIG_FILE}"

      unset API_HASH MGR_TOKEN STREAM_TOKENS
      ok "Saved restricted config to ${CONFIG_FILE} (0600)"
    fi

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
EnvironmentFile=${CONFIG_FILE}
ExecStart=${BIN_PATH} -env ${CONFIG_FILE} serve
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
    ok "Installed systemd service ${UNIT_PATH}"

    info "Checking Telegram Bot API & MTProto connectivity..."
    if ! (cd "${DATA_DIR}" && sudo -u "${SYS_USER}" "${BIN_PATH}" -env "${CONFIG_FILE}" check); then
      warn "Connectivity check returned an error. Inspect ${CONFIG_FILE}."
    fi
  fi

  tui_step_progress 5 "${total_steps}" "Enabling service and verifying /healthz"
  systemctl enable "${SERVICE_NAME}" >/dev/null
  systemctl restart "${SERVICE_NAME}"

  LOCAL_HEALTH_URL="http://${EFFECTIVE_LISTEN/0.0.0.0:/127.0.0.1:}${PATH_PREFIX}/healthz"
  HEALTH_OK=0
  if check_local_health "${LOCAL_HEALTH_URL}"; then
    HEALTH_OK=1
  fi

  if [[ "${RELAY_MODE}" -eq 1 ]]; then
    local deep_code
    deep_code="$(curl -s -o /dev/null -w "%{http_code}" --max-time 5 "${LOCAL_HEALTH_URL}?deep=1" 2>/dev/null || echo "000")"
    if [[ "${deep_code}" == "204" ]]; then
      ok "Relay deep Origin probe verified: ${LOCAL_HEALTH_URL}?deep=1 -> 204"
    else
      warn "Relay deep Origin check (${LOCAL_HEALTH_URL}?deep=1) returned HTTP ${deep_code}."
    fi
  fi

  if [[ -n "${CONFIGURED_DOMAIN}" ]]; then
    local ext_code
    ext_code="$(curl -s -o /dev/null -w "%{http_code}" --max-time 5 "${PUBLIC_BASE_URL}/healthz" 2>/dev/null || echo "000")"
    if [[ "${ext_code}" == "204" ]]; then
      ok "External HTTPS verified: ${PUBLIC_BASE_URL}/healthz -> 204"
    else
      warn "External HTTPS check (${PUBLIC_BASE_URL}/healthz) returned HTTP ${ext_code}."
    fi
  fi

  printf "\n"
  tui_card_open "DEPLOYMENT COMPLETE"
  if [[ "${HEALTH_OK}" -eq 1 ]]; then
    tui_card_kv "Status" "● Online & Healthy (HTTP 204)" "${C_EMERALD}"
  else
    tui_card_kv "Status" "! Started (local /healthz pending)" "${C_AMBER}"
  fi
  tui_card_kv "Service" "${SERVICE_NAME}" "${C_CYAN}"
  tui_card_kv "Public Base URL" "${PUBLIC_BASE_URL}" "${C_INK}"
  tui_card_kv "Config File" "${CONFIG_FILE} (0600)" "${C_INK}"
  tui_card_kv "Data Dir" "${DATA_DIR}" "${C_INK}"
  tui_card_kv "CLI Shortcuts" "sudo space-ctl  |  sudo space-update" "${C_VIOLET}"
  tui_card_sep
  if [[ "${RELAY_MODE}" -eq 1 ]]; then
    tui_card_line "Next: Open Telegram bot -> /relays -> Add Relay -> ${PUBLIC_BASE_URL}" "${C_INK}"
  else
    tui_card_line "Next: Add stream bot(s) as Admin to your private channel, send /start" "${C_INK}"
  fi
  tui_card_close
  trap - RETURN
}

# -----------------------------------------------------------------------------
# Interactive TUI Console
# -----------------------------------------------------------------------------
tui_pause_return() {
  if [[ "${NON_INTERACTIVE}" -eq 0 && -r /dev/tty && -t 1 ]]; then
    local _dummy=""
    printf "\n  %sPress Enter to return to Control Matrix...%s" "${C_MUTED}" "${C_RESET}" >/dev/tty
    IFS= read -r _dummy </dev/tty || true
  fi
}

run_tui_menu() {
  while true; do
    tui_banner
    render_telemetry_card
    local menu_choice=""
    tui_select "Select Action" menu_choice \
      "Install / Configure Origin Server|Telegram MTProto + Manager Bot + Pool + SSL" \
      "Install / Configure Edge Relay|Iran L1/L2 Caching Relay (no Telegram)" \
      "Update from GitHub (+ Rollback)|Pull ${REPO_SLUG}, rebuild & healthcheck" \
      "Toggle Daily Auto-Update Timer|Enable or disable systemd daily auto-update" \
      "System Health & Telemetry Check|Check units, /healthz endpoints & open ports" \
      "Uninstall Service|Remove systemd unit, proxy & optionally data" \
      "Exit|Close Space Control Matrix"

    case "${menu_choice}" in
      1)
        RELAY_MODE=0
        run_install_flow
        break
        ;;
      2)
        RELAY_MODE=1
        apply_relay_defaults
        run_install_flow
        break
        ;;
      3)
        run_update
        tui_pause_return
        ;;
      4)
        if systemctl is-enabled --quiet "${AUTOUPDATE_UNIT}.timer" 2>/dev/null; then
          disable_auto_update_timer
        else
          setup_auto_update_timer
        fi
        tui_pause_return
        ;;
      5)
        run_health_dashboard
        tui_pause_return
        ;;
      6)
        local role_u=""
        tui_select "Which service do you want to uninstall?" role_u \
          "Origin Service (space-stream-bot)|Remove main Telegram origin unit & proxy" \
          "Edge Relay Service (space-stream-relay)|Remove Iran edge caching relay unit & proxy" \
          "Cancel|Return without uninstalling"
        case "${role_u}" in
          1) RELAY_MODE=0; run_uninstall; tui_pause_return ;;
          2) RELAY_MODE=1; apply_relay_defaults; run_uninstall; tui_pause_return ;;
          *) info "Cancelled." ;;
        esac
        ;;
      *)
        info "Exiting Space Control Matrix."
        break
        ;;
    esac
  done
}

# -----------------------------------------------------------------------------
# Dispatcher
# -----------------------------------------------------------------------------
if [[ "${TUI_PREVIEW}" -eq 1 ]]; then
  render_tui_preview
  exit 0
fi

if [[ "${DRY_RUN}" -eq 1 ]]; then
  run_dry_run
  exit 0
fi

ensure_root_privileges

if [[ "${UNINSTALL}" -eq 1 ]]; then
  run_uninstall
  exit 0
fi

if [[ "${ROLLBACK_MODE}" -eq 1 ]]; then
  run_rollback
  exit 0
fi

if [[ "${ENABLE_AUTO_UPDATE}" -eq 1 ]]; then
  setup_auto_update_timer
  exit 0
fi

if [[ "${DISABLE_AUTO_UPDATE}" -eq 1 ]]; then
  disable_auto_update_timer
  exit 0
fi

if [[ "${UPDATE_MODE}" -eq 1 ]]; then
  run_update
  exit 0
fi

if [[ "${NON_INTERACTIVE}" -eq 0 && "${SET_DIRECT_INSTALL}" -eq 0 ]]; then
  run_tui_menu
else
  tui_banner
  render_telemetry_card
  run_install_flow
fi
