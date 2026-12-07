#!/usr/bin/env bash
# Movra Stream — Interactive TUI Installer, Edge Relay Deployer & GitHub Auto-Updater
# Supports Debian 12/13 & Ubuntu 24.04 (Origin + Iran Edge Relay + GitHub Auto-Updater).
set -euo pipefail

# -----------------------------------------------------------------------------
# Defaults & runtime flags
# -----------------------------------------------------------------------------
APP_VERSION="2.1.0"
DEFAULT_REPO="Metixpro/Space-Stream"
DEFAULT_BRANCH="main"
DEFAULT_REPO_DIR="/opt/movra-stream"
LOCAL_SCRIPT_DIR="/usr/local/lib/movra-stream"
GITHUB_AUTH_ENV="/etc/movra-stream-github.env"
CTL_BIN="/usr/local/bin/movra-ctl"
UPDATE_BIN="/usr/local/bin/movra-update"
AUTOUPDATE_UNIT="movra-stream-autoupdate"

SERVICE_NAME="movra-stream-bot"
SYS_USER="movra-stream"
BIN_PATH="/usr/local/bin/movra-stream-bot"
CONFIG_DIR="/etc/movra-stream-bot"
DATA_DIR="/var/lib/movra-stream-bot"
LISTEN_ADDR="127.0.0.1:8098"
SRC_DIR="$(cd "$(dirname "${BASH_SOURCE[0]:-$0}")" 2>/dev/null && pwd || pwd)"

REPO_SLUG="${MOVRA_REPO:-${DEFAULT_REPO}}"
REPO_BRANCH="${MOVRA_BRANCH:-${DEFAULT_BRANCH}}"
REPO_DIR="${MOVRA_REPO_DIR:-${DEFAULT_REPO_DIR}}"
SOURCE_URL="${MOVRA_SOURCE_URL:-}"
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
BOX_WIDTH=78

usage() {
  cat <<EOF
Movra Stream v${APP_VERSION} — Interactive TUI Installer & GitHub Auto-Updater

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
  --service-name NAME     systemd unit name (default: movra-stream-bot or movra-stream-relay)
  --user NAME             Linux system user (default: movra-stream)
  --bin PATH              Binary install path (default: /usr/local/bin/movra-stream-bot)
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
    if [[ "${SET_SERVICE}" -eq 0 ]]; then SERVICE_NAME="movra-stream-relay"; fi
    if [[ "${SET_CONFIG_DIR}" -eq 0 ]]; then CONFIG_DIR="/etc/movra-stream-relay"; fi
    if [[ "${SET_DATA_DIR}" -eq 0 ]]; then DATA_DIR="/var/lib/movra-stream-relay"; fi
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
tui_cleanup() {
  if [[ "${TUI_TTY_MODIFIED}" -eq 1 && -w /dev/tty ]]; then
    printf '\033[?25h' >/dev/tty 2>/dev/null || true
    stty echo </dev/tty 2>/dev/null || true
    TUI_TTY_MODIFIED=0
  fi
  return 0
}
trap tui_cleanup EXIT INT TERM

info() { printf "%s  [*]%s %s%s%s\n" "${C_CYAN}" "${C_RESET}" "${C_INK}" "$*" "${C_RESET}"; }
ok()   { printf "%s  [✓]%s %s%s%s\n" "${C_EMERALD}" "${C_RESET}" "${C_INK}" "$*" "${C_RESET}"; }
warn() { printf "%s  [!]%s %s%s%s\n" "${C_AMBER}" "${C_RESET}" "${C_AMBER}" "$*" "${C_RESET}" >&2; }
err()  { printf "%s  [✗]%s %s%s%s\n" "${C_ROSE}" "${C_RESET}" "${C_ROSE}" "$*" "${C_RESET}" >&2; }

tui_repeat() {
  local ch="$1" count="$2" out="" i
  for ((i = 0; i < count; i++)); do
    out+="${ch}"
  done
  printf "%s" "${out}"
}

tui_trunc() {
  local text="$1" max_len="$2"
  if (( ${#text} <= max_len )); then
    printf "%s" "${text}"
  elif (( max_len > 3 )); then
    printf "%s..." "${text:0:$((max_len - 3))}"
  else
    printf "%s" "${text:0:${max_len}}"
  fi
}

tui_card_open() {
  local title="$1"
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
  local line
  local -a art=(
    "███╗   ███╗ ██████╗ ██╗   ██╗██████╗  █████╗ "
    "████╗ ████║██╔═══██╗██║   ██║██╔══██╗██╔══██╗"
    "██╔████╔██║██║   ██║██║   ██║██████╔╝███████║"
    "██║╚██╔╝██║██║   ██║╚██╗ ██╔╝██╔══██╗██╔══██║"
    "██║ ╚═╝ ██║╚██████╔╝ ╚████╔╝ ██║  ██║██║  ██║"
    "╚═╝     ╚═╝ ╚═════╝   ╚═══╝  ╚═╝  ╚═╝╚═╝  ╚═╝"
  )
  local -a grad=("${C_CYAN}" "${C_CYAN}" "${C_VIOLET}" "${C_VIOLET}" "${C_EMERALD}" "${C_EMERALD}")
  printf "\n"
  tui_card_open "MOVRA STREAM // CONTROL MATRIX"
  for i in "${!art[@]}"; do
    line="${art[$i]}"
    local pad=$((BOX_WIDTH - 2 - ${#line}))
    printf "%s│%s  %s%s%s%*s%s│%s\n" \
      "${C_BORDER}" "${C_RESET}" "${grad[$i]}${C_BOLD}" "${line}" "${C_RESET}" "${pad}" "" "${C_BORDER}" "${C_RESET}"
  done
  tui_card_line "Zero-Copy Telegram MTProto Streaming Engine • Origin & Iran Edge Relay" "${C_MUTED}"
  tui_card_line "Release v${APP_VERSION} • GitHub Auto-Updater + Rollback • ${REPO_SLUG}" "${C_CYAN}"
  tui_card_close
}

tui_step_progress() {
  local current="$1" total="$2" label="$3"
  local bar_len=24
  local filled=$((current * bar_len / total))
  local empty=$((bar_len - filled))
  local pct=$((current * 100 / total))
  local fill_str empty_str
  fill_str="$(tui_repeat '█' "${filled}")"
  empty_str="$(tui_repeat '░' "${empty}")"
  printf "\n  %s[%s%s%s%s%s]%s %s%3d%%%s  %sStep %d/%d:%s %s%s%s\n" \
    "${C_BORDER}" "${C_EMERALD}" "${fill_str}" "${C_BORDER}" "${empty_str}" "${C_BORDER}" "${C_RESET}" \
    "${C_CYAN}${C_BOLD}" "${pct}" "${C_RESET}" \
    "${C_VIOLET}" "${current}" "${total}" "${C_RESET}" \
    "${C_INK}${C_BOLD}" "${label}" "${C_RESET}"
}

# Run a command with an animated Braille spinner when attached to an interactive TTY.
# Logs full output safely and shows tail on failure without scrambling terminal.
run_with_spinner() {
  local title="$1"
  shift
  local log_file
  log_file="$(mktemp)"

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
  TUI_TTY_MODIFIED=1
  printf '\033[?25l' >/dev/tty 2>/dev/null || true

  while kill -0 "${pid}" 2>/dev/null; do
    elapsed=$(($(date +%s) - start_ts))
    printf "\r  %s%s%s %s%s%s %s[%02ds]%s   " \
      "${C_CYAN}${C_BOLD}" "${frames[$idx]}" "${C_RESET}" \
      "${C_INK}" "${title}" "${C_RESET}" \
      "${C_MUTED}" "${elapsed}" "${C_RESET}" >/dev/tty
    idx=$(((idx + 1) % ${#frames[@]}))
    sleep 0.1
  done

  if wait "${pid}"; then
    rc=0
  else
    rc=$?
  fi
  printf '\033[?25h' >/dev/tty 2>/dev/null || true
  TUI_TTY_MODIFIED=0
  elapsed=$(($(date +%s) - start_ts))

  if [[ "${rc}" -eq 0 ]]; then
    printf "\r\033[2K  %s[✓]%s %s%s%s %s(%ds)%s\n" \
      "${C_EMERALD}" "${C_RESET}" "${C_INK}" "${title}" "${C_RESET}" "${C_MUTED}" "${elapsed}" "${C_RESET}" >/dev/tty
    rm -f "${log_file}"
    return 0
  else
    printf "\r\033[2K  %s[✗]%s %s%s failed%s %s(exit %d, %ds)%s\n" \
      "${C_ROSE}" "${C_RESET}" "${C_ROSE}" "${title}" "${C_RESET}" "${C_MUTED}" "${rc}" "${elapsed}" "${C_RESET}" >/dev/tty
    tail -n 30 "${log_file}" >&2 || true
    rm -f "${log_file}"
    return "${rc}"
  fi
}

# Interactive arrow-key selector reading from /dev/tty even when piped through curl|bash.
# Usage: tui_select "Prompt Header" RESULT_VAR "Option 1|Desc 1" "Option 2|Desc 2" ...
tui_select() {
  local header="$1"
  local result_var="$2"
  shift 2
  local -a items=("$@")
  local count=${#items[@]}
  local selected=0 i label desc clipped_l clipped_d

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

  _render_menu_rows() {
    local active="$1"
    local idx l d cl cd
    for idx in "${!items[@]}"; do
      l="${items[$idx]%%|*}"
      d="${items[$idx]#*|}"
      if [[ "${d}" == "${items[$idx]}" ]]; then d=""; fi
      cl="$(tui_trunc "${l}" 36)"
      cd="$(tui_trunc "${d}" 44)"
      printf "\033[2K" >/dev/tty
      if (( idx == active )); then
        printf "  %s▸ %d. %-36s %s%s%s\n" \
          "${C_SEL_BG}${C_CYAN}${C_BOLD}" "$((idx + 1))" "${cl}" "${C_INK}" "${cd}" "${C_RESET}" >/dev/tty
      else
        printf "    %s%d.%s %s%-36s %s%s%s\n" \
          "${C_MUTED}" "$((idx + 1))" "${C_RESET}" "${C_INK}" "${cl}" "${C_MUTED}" "${cd}" "${C_RESET}" >/dev/tty
      fi
    done
  }

  printf "\n  %s◆ %s%s  %s(↑/↓ or 1-%d, Enter to confirm)%s\n" \
    "${C_VIOLET}" "${C_INK}${C_BOLD}${header}" "${C_RESET}" "${C_MUTED}" "${count}" "${C_RESET}" >/dev/tty

  TUI_TTY_MODIFIED=1
  printf '\033[?25l' >/dev/tty 2>/dev/null || true
  _render_menu_rows "${selected}"

  local key="" k1="" k2=""
  while true; do
    IFS= read -rsn1 key </dev/tty || break
    if [[ "${key}" == $'\x1b' ]]; then
      IFS= read -rsn1 -t 0.05 k1 </dev/tty || k1=""
      if [[ "${k1}" == "[" || "${k1}" == "O" ]]; then
        IFS= read -rsn1 -t 0.05 k2 </dev/tty || k2=""
        case "${k2}" in
          A) selected=$(((selected - 1 + count) % count)) ;;
          B) selected=$(((selected + 1) % count)) ;;
        esac
      elif [[ -z "${k1}" ]]; then
        selected=$((count - 1))
        break
      fi
    elif [[ "${key}" == "k" || "${key}" == "K" ]]; then
      selected=$(((selected - 1 + count) % count))
    elif [[ "${key}" == "j" || "${key}" == "J" ]]; then
      selected=$(((selected + 1) % count))
    elif [[ "${key}" =~ ^[1-9]$ ]] && (( key >= 1 && key <= count )); then
      selected=$((key - 1))
      printf "\033[%dA" "${count}" >/dev/tty
      _render_menu_rows "${selected}"
      break
    elif [[ "${key}" == "" || "${key}" == $'\r' ]]; then
      break
    elif [[ "${key}" == "q" || "${key}" == "Q" ]]; then
      selected=$((count - 1))
      break
    fi
    printf "\033[%dA" "${count}" >/dev/tty
    _render_menu_rows "${selected}"
  done

  printf '\033[?25h' >/dev/tty 2>/dev/null || true
  TUI_TTY_MODIFIED=0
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

discover_movra_units() {
  if ! command -v systemctl >/dev/null 2>&1; then
    return 0
  fi
  systemctl list-units --type=service --state=active --no-legend --no-pager 'movra-stream*' 2>/dev/null \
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

render_telemetry_card() {
  local arch gbin go_state="missing" pub_ip="local"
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

  local bin_state origin_st relay_st autoup_st active_units=""
  bin_state="$(get_installed_version_line)"
  origin_st="$(unit_status_label "movra-stream-bot")"
  relay_st="$(unit_status_label "movra-stream-relay")"
  if command -v systemctl >/dev/null 2>&1 && systemctl is-enabled --quiet "${AUTOUPDATE_UNIT}.timer" 2>/dev/null; then
    autoup_st="● enabled (daily)"
  else
    autoup_st="○ disabled"
  fi
  active_units="$(discover_movra_units | tr '\n' ',' | sed 's/,$//; s/,/, /g' || true)"

  local origin_color="${C_MUTED}" relay_color="${C_MUTED}" auto_color="${C_MUTED}"
  if [[ "${origin_st}" == ●* ]]; then origin_color="${C_EMERALD}"; elif [[ "${origin_st}" == ○* ]]; then origin_color="${C_AMBER}"; fi
  if [[ "${relay_st}" == ●* ]]; then relay_color="${C_EMERALD}"; elif [[ "${relay_st}" == ○* ]]; then relay_color="${C_AMBER}"; fi
  if [[ "${autoup_st}" == ●* ]]; then auto_color="${C_EMERALD}"; fi

  printf "\n"
  tui_card_open "SYSTEM TELEMETRY"
  tui_card_kv "Host / Arch" "${OS_PRETTY} (${arch}) • ${pub_ip}" "${C_INK}"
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

  printf "\n  %s◆ Interactive Control Menu%s  %s(↑/↓ or 1-7, Enter to confirm)%s\n" \
    "${C_VIOLET}" "${C_RESET}" "${C_MUTED}" "${C_RESET}"
  printf "  %s▸ 1. %-36s %s%s%s\n" "${C_SEL_BG}${C_CYAN}${C_BOLD}" "Install / Configure Origin Server" "${C_INK}" "Telegram MTProto + Manager Bot + SSL" "${C_RESET}"
  printf "    %s2.%s %s%-36s %s%s%s\n" "${C_MUTED}" "${C_RESET}" "${C_INK}" "Install / Configure Edge Relay" "${C_MUTED}" "Iran L1/L2 Caching Relay (no Telegram)" "${C_RESET}"
  printf "    %s3.%s %s%-36s %s%s%s\n" "${C_MUTED}" "${C_RESET}" "${C_INK}" "Update from GitHub (+ Rollback)" "${C_MUTED}" "Pull ${REPO_SLUG}, rebuild & check" "${C_RESET}"
  printf "    %s4.%s %s%-36s %s%s%s\n" "${C_MUTED}" "${C_RESET}" "${C_INK}" "Toggle Daily Auto-Update Timer" "${C_MUTED}" "systemd daily sync via movra-update" "${C_RESET}"
  printf "    %s5.%s %s%-36s %s%s%s\n" "${C_MUTED}" "${C_RESET}" "${C_INK}" "System Health & Telemetry Check" "${C_MUTED}" "Check units, /healthz & open ports" "${C_RESET}"
  printf "    %s6.%s %s%-36s %s%s%s\n" "${C_MUTED}" "${C_RESET}" "${C_INK}" "Uninstall Service" "${C_MUTED}" "Clean remove systemd unit & proxy" "${C_RESET}"
  printf "    %s7.%s %s%-36s %s%s%s\n" "${C_MUTED}" "${C_RESET}" "${C_INK}" "Exit" "${C_MUTED}" "Leave Movra Control Matrix" "${C_RESET}"

  tui_step_progress 4 5 "Building static Go binary & verifying /healthz"
  printf "  %s[✓]%s %sHealth probe http://127.0.0.1:8098/healthz -> 204 (12ms)%s\n\n" "${C_EMERALD}" "${C_RESET}" "${C_INK}" "${C_RESET}"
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
    echo "# Movra Stream GitHub PAT for private repo updates (0600; root-only)"
    echo "GITHUB_TOKEN=${tok}"
  } > "${tmpf}"
  chown root:root "${tmpf}"
  chmod 0600 "${tmpf}"
  mv -f "${tmpf}" "${GITHUB_AUTH_ENV}"
  ok "Saved GitHub token to ${GITHUB_AUTH_ENV} (mode 0600)"
}

git_with_auth() {
  local url="$1"
  shift
  if [[ -n "${GITHUB_TOKEN}" && "${url}" == https://* ]]; then
    local auth_b64
    auth_b64="$(b64_single_line "x-access-token:${GITHUB_TOKEN}")"
    GIT_TERMINAL_PROMPT=0 git -c "http.extraHeader=Authorization: Basic ${auth_b64}" "$@"
  else
    GIT_TERMINAL_PROMPT=0 git "$@"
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
    dirty="$(git -C "${target_dir}" status --porcelain 2>/dev/null || true)"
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
    git -C "${target_dir}" checkout -B "${REPO_BRANCH}" FETCH_HEAD >/dev/null 2>&1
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

  cat > "${CTL_BIN}" <<EOF
#!/usr/bin/env bash
set -euo pipefail
if [[ -f "${DEFAULT_REPO_DIR}/install.sh" ]]; then
  exec bash "${DEFAULT_REPO_DIR}/install.sh" "\$@"
fi
exec bash "${LOCAL_SCRIPT_DIR}/install.sh" "\$@"
EOF
  chmod 0755 "${CTL_BIN}"

  cat > "${UPDATE_BIN}" <<EOF
#!/usr/bin/env bash
set -euo pipefail
if [[ -f "${DEFAULT_REPO_DIR}/install.sh" ]]; then
  exec bash "${DEFAULT_REPO_DIR}/install.sh" --update "\$@"
fi
exec bash "${LOCAL_SCRIPT_DIR}/install.sh" --update "\$@"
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

  bver="${MOVRA_BUILD_VERSION:-}"
  if [[ -z "${bver}" ]] && command -v git >/dev/null 2>&1; then
    bver="$(git -C "${src_root}" describe --tags --exact-match 2>/dev/null | sed 's/^v//' || true)"
  fi
  bver="${bver:-${APP_VERSION}}"

  bcommit="${MOVRA_BUILD_COMMIT:-}"
  if [[ -z "${bcommit}" ]] && command -v git >/dev/null 2>&1 && git -C "${src_root}" rev-parse --short HEAD >/dev/null 2>&1; then
    bcommit="$(git -C "${src_root}" rev-parse --short HEAD)"
  fi
  bcommit="${bcommit:-dev}"
  bdate="${MOVRA_BUILD_DATE:-$(date -u +%Y-%m-%dT%H:%M:%SZ)}"
  ldflags="-s -w -X main.buildVersion=${bver} -X main.buildCommit=${bcommit} -X main.buildDate=${bdate}"

  (cd "${src_root}" && CGO_ENABLED=0 "${gbin}" build -trimpath -ldflags "${ldflags}" -o "${out_bin}" ./cmd/movra-stream-bot)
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
    mapfile -t units < <(discover_movra_units)
  fi
  tui_step_progress 2 2 "Restarting active Movra services"
  if [[ ${#units[@]} -gt 0 ]]; then
    restart_and_verify_units "${units[@]}"
  else
    warn "No active movra-stream* services found to restart."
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
  remote_sha="$(git -C "${REPO_DIR}" rev-parse --short HEAD 2>/dev/null || echo "")"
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
  if ! run_with_spinner "Building movra-stream-bot (${remote_sha})" build_binary_from_src "${REPO_DIR}" "${tmp_bin}"; then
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
    mapfile -t units < <(discover_movra_units)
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
    info "No active Movra systemd services to restart."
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
Description=Movra Stream Automatic GitHub Updater
After=network-online.target
Wants=network-online.target

[Service]
Type=oneshot
EnvironmentFile=-${GITHUB_AUTH_ENV}
ExecStart=${UPDATE_BIN} ${extra_args}
EOF
  cat > "/etc/systemd/system/${AUTOUPDATE_UNIT}.timer" <<EOF
[Unit]
Description=Daily Auto-Update Timer for Movra Stream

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
Movra Stream — Dry Run Inspection (no changes made)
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
  mapfile -t units < <(discover_movra_units)
  if [[ ${#units[@]} -eq 0 ]]; then
    tui_card_line "No active movra-stream* systemd units running." "${C_AMBER}"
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

  if [[ -f "/etc/caddy/conf.d/${SERVICE_NAME}.caddy" ]]; then
    rm -f "/etc/caddy/conf.d/${SERVICE_NAME}.caddy"
    if command -v caddy >/dev/null 2>&1 && systemctl is-active --quiet caddy 2>/dev/null; then
      if caddy validate --config /etc/caddy/Caddyfile >/dev/null 2>&1; then
        systemctl reload caddy || true
      fi
    fi
    ok "Removed Caddy snippet /etc/caddy/conf.d/${SERVICE_NAME}.caddy"
  fi

  local removed_nginx=0 f
  for f in "/etc/nginx/sites-enabled/${SERVICE_NAME}-"*.conf; do
    [[ -e "$f" ]] || continue
    rm -f "$f"
    removed_nginx=1
  done
  for f in "/etc/nginx/sites-available/${SERVICE_NAME}-"*.conf; do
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
  for cmd_pkg in "git:git" "curl:curl" "sqlite3:sqlite3" "gpg:gnupg"; do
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
      bash -c "DEBIAN_FRONTEND=noninteractive apt-get update -qq && DEBIAN_FRONTEND=noninteractive apt-get install -y -qq ${need[*]}"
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

configure_caddy_site() {
  local domain="$1" path_prefix="$2" listen_addr="$3"
  install_caddy_official
  mkdir -p /etc/caddy/conf.d

  if [[ -f /etc/caddy/Caddyfile ]]; then
    cp /etc/caddy/Caddyfile "/etc/caddy/Caddyfile.bak.$(date +%Y%m%d%H%M%S)"
    if ! grep -qE '/etc/caddy/conf\.d/\*\.caddy' /etc/caddy/Caddyfile; then
      printf '\nimport /etc/caddy/conf.d/*.caddy\n' >> /etc/caddy/Caddyfile
    fi
  else
    cat > /etc/caddy/Caddyfile <<'EOF'
import /etc/caddy/conf.d/*.caddy
EOF
  fi

  local conf_file="/etc/caddy/conf.d/${SERVICE_NAME}.caddy"
  if [[ -n "${path_prefix}" ]]; then
    cat > "${conf_file}" <<EOF
${domain} {
	handle ${path_prefix}/stream/* {
		reverse_proxy ${listen_addr} {
			flush_interval -1
			transport http {
				read_timeout 0
				write_timeout 0
			}
		}
	}

	handle ${path_prefix}/api/* {
		reverse_proxy ${listen_addr} {
			flush_interval -1
			transport http {
				read_timeout 0
				write_timeout 0
			}
		}
	}

	handle ${path_prefix}/healthz {
		reverse_proxy ${listen_addr}
	}
}
EOF
  else
    cat > "${conf_file}" <<EOF
${domain} {
	handle /stream/* {
		reverse_proxy ${listen_addr} {
			flush_interval -1
			transport http {
				read_timeout 0
				write_timeout 0
			}
		}
	}

	handle /api/* {
		reverse_proxy ${listen_addr} {
			flush_interval -1
			transport http {
				read_timeout 0
				write_timeout 0
			}
		}
	}

	handle /healthz {
		reverse_proxy ${listen_addr}
	}

	handle {
		respond 404
	}
}
EOF
  fi

  caddy validate --config /etc/caddy/Caddyfile
  systemctl enable caddy >/dev/null 2>&1 || true
  if systemctl is-active --quiet caddy; then
    systemctl reload caddy
  else
    systemctl start caddy
  fi
  ok "Caddy configured and reloaded for ${domain}${path_prefix}"
}

configure_nginx_site() {
  local domain="$1" path_prefix="$2" listen_addr="$3" email="$4"
  local vhost="/etc/nginx/sites-available/${SERVICE_NAME}-${domain}.conf"
  local enabled="/etc/nginx/sites-enabled/${SERVICE_NAME}-${domain}.conf"

  if [[ -f "/etc/nginx/sites-available/${domain}" || -f "/etc/nginx/sites-available/${domain}.conf" ]]; then
    warn "An existing Nginx config already matches ${domain}."
    warn "Creating isolated snippet /etc/nginx/snippets/${SERVICE_NAME}.conf instead of altering existing vhost."
    mkdir -p /etc/nginx/snippets
    local loc_prefix="${path_prefix:-/stream}"
    cat > "/etc/nginx/snippets/${SERVICE_NAME}.conf" <<EOF
location ^~ ${loc_prefix}/ {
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
EOF
    warn "Include '/etc/nginx/snippets/${SERVICE_NAME}.conf' inside your ${domain} server block and run 'nginx -t && systemctl reload nginx'."
    return 0
  fi

  local stream_loc="/stream/" health_loc="/healthz"
  if [[ -n "${path_prefix}" ]]; then
    stream_loc="${path_prefix}/stream/"
    health_loc="${path_prefix}/healthz"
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

    location = ${health_loc} {
        proxy_pass http://${listen_addr};
    }

    location / {
        return 404;
    }
}
EOF
  ln -sf "${vhost}" "${enabled}"
  nginx -t
  systemctl reload nginx

  if ! command -v certbot >/dev/null 2>&1 || ! dpkg -s python3-certbot-nginx >/dev/null 2>&1; then
    run_with_spinner "Installing certbot for Nginx SSL" \
      bash -c "DEBIAN_FRONTEND=noninteractive apt-get update -qq && DEBIAN_FRONTEND=noninteractive apt-get install -y -qq certbot python3-certbot-nginx"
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
    if ! run_with_spinner "Compiling movra-stream-bot (CGO_ENABLED=0)" build_binary_from_src "${effective_src}" "${TMP_BIN}"; then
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

  if [[ "${PROXY_CHOICE}" == "1" ]]; then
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

      prompt_input "Optional URL path prefix (leave empty for root subdomain, or e.g. /movra)" "" PATH_PREFIX
    fi
    if [[ -n "${PATH_PREFIX}" ]]; then
      PATH_PREFIX="/${PATH_PREFIX#/}"
      PATH_PREFIX="${PATH_PREFIX%/}"
    fi
    PUBLIC_BASE_URL="https://${CONFIGURED_DOMAIN}${PATH_PREFIX}"

    check_dns_warning "${CONFIGURED_DOMAIN}"

    case "${PROXY_STATUS}" in
      nginx)
        SSL_EMAIL=""
        prompt_input "Email for Let's Encrypt notices (optional)" "" SSL_EMAIL
        configure_nginx_site "${CONFIGURED_DOMAIN}" "${PATH_PREFIX}" "${EFFECTIVE_LISTEN}" "${SSL_EMAIL}"
        ;;
      caddy|fresh)
        configure_caddy_site "${CONFIGURED_DOMAIN}" "${PATH_PREFIX}" "${EFFECTIVE_LISTEN}"
        ;;
      occupied_unknown)
        warn "Ports 80/443 are already used by another process. Skipping automatic proxy setup."
        warn "Forward ${PATH_PREFIX}/stream/ and ${PATH_PREFIX}/healthz -> http://${EFFECTIVE_LISTEN}"
        ;;
    esac

    if ufw_is_active; then
      info "UFW is active; allowing 80/tcp and 443/tcp..."
      ufw allow 80/tcp >/dev/null
      ufw allow 443/tcp >/dev/null
      ok "UFW rules updated (80/tcp, 443/tcp)"
    fi
  else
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
        echo "# Movra Edge Relay configuration (0600; never commit to Git)"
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
Description=Movra Edge Relay (${SERVICE_NAME})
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
    if ! sudo -u "${SYS_USER}" "${BIN_PATH}" -env "${CONFIG_FILE}" relay -check; then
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
        echo "# Movra Stream Bot configuration (0600; never commit to Git)"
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
Description=Movra Stream Bot (${SERVICE_NAME})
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
    if ! sudo -u "${SYS_USER}" "${BIN_PATH}" -env "${CONFIG_FILE}" check; then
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
  tui_card_kv "CLI Shortcuts" "sudo movra-ctl  |  sudo movra-update" "${C_VIOLET}"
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
run_tui_menu() {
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
    "Exit|Close Movra Control Matrix"

  case "${menu_choice}" in
    1)
      RELAY_MODE=0
      run_install_flow
      ;;
    2)
      RELAY_MODE=1
      apply_relay_defaults
      run_install_flow
      ;;
    3)
      run_update
      ;;
    4)
      if systemctl is-enabled --quiet "${AUTOUPDATE_UNIT}.timer" 2>/dev/null; then
        disable_auto_update_timer
      else
        setup_auto_update_timer
      fi
      ;;
    5)
      run_health_dashboard
      ;;
    6)
      local role_u=""
      tui_select "Which service do you want to uninstall?" role_u \
        "Origin Service (movra-stream-bot)|Remove main Telegram origin unit & proxy" \
        "Edge Relay Service (movra-stream-relay)|Remove Iran edge caching relay unit & proxy" \
        "Cancel|Return without uninstalling"
      case "${role_u}" in
        1) RELAY_MODE=0; run_uninstall ;;
        2) RELAY_MODE=1; apply_relay_defaults; run_uninstall ;;
        *) info "Cancelled." ;;
      esac
      ;;
    *)
      info "Exiting Movra Control Matrix."
      ;;
  esac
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

if [[ "${EUID}" -ne 0 ]]; then
  err "Please run as root: sudo bash $0"
  err "Tip: inspect safely without root using --dry-run or --tui-preview"
  exit 1
fi

if [[ "${NON_INTERACTIVE}" -eq 0 && "${SET_DIRECT_INSTALL}" -eq 0 ]]; then
  run_tui_menu
else
  tui_banner
  render_telemetry_card
  run_install_flow
fi
