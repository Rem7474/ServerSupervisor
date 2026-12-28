#!/bin/bash
# ============================================
# ServerSupervisor Agent - Installation Script
# ============================================
# Installs the agent, or updates an installed one.
#
# First installation (one-liner from GitHub):
#   curl -sSL https://raw.githubusercontent.com/Rem7474/ServerSupervisor/main/agent/install.sh | sudo bash -s -- --server-url http://your-server:8080 --api-key your-key
#
# Update (keeps /etc/serversupervisor/agent.yaml):
#   curl -sSL https://raw.githubusercontent.com/Rem7474/ServerSupervisor/main/agent/install.sh | sudo bash
#
# On an existing configuration, only the settings given as options change; a
# copy of the previous file is kept next to it.

set -euo pipefail

GITHUB_REPO="Rem7474/ServerSupervisor"
INSTALL_DIR="/usr/local/bin"
CONFIG_DIR="/etc/serversupervisor"
CONFIG_FILE="$CONFIG_DIR/agent.yaml"
AGENT_BINARY="serversupervisor-agent"
SERVICE_FILE="/etc/systemd/system/serversupervisor-agent.service"

SERVER_URL=""
API_KEY=""
REPORT_INTERVAL=""
COLLECT_DOCKER=""
COLLECT_APT=""

usage() {
  echo "Usage: install.sh --server-url <url> --api-key <key> [options]"
  echo "       install.sh            (update an installed agent)"
  echo ""
  echo "Options:"
  echo "  --server-url   Server URL (required for a first installation)"
  echo "  --api-key      API key from server registration (required for a first installation)"
  echo "  --interval     Report interval in seconds, 5 to 86400 (default: 30)"
  echo "  --no-docker    Disable Docker monitoring"
  echo "  --no-apt       Disable APT monitoring"
}

fail() {
  echo "Error: $*" >&2
  exit 1
}

while [[ $# -gt 0 ]]; do
  case $1 in
    --server-url|--api-key|--interval)
      [[ $# -ge 2 && -n "$2" ]] || fail "$1 needs a value"
      case $1 in
        --server-url) SERVER_URL="$2" ;;
        --api-key)    API_KEY="$2" ;;
        --interval)   REPORT_INTERVAL="$2" ;;
      esac
      shift 2 ;;
    --no-docker)  COLLECT_DOCKER=false; shift ;;
    --no-apt)     COLLECT_APT=false;    shift ;;
    *) echo "Unknown option: $1"; usage; exit 1 ;;
  esac
done

if [ ! -f "$CONFIG_FILE" ] && { [ -z "$SERVER_URL" ] || [ -z "$API_KEY" ]; }; then
  usage
  exit 1
fi

if [ -n "$REPORT_INTERVAL" ]; then
  if ! [[ "$REPORT_INTERVAL" =~ ^[1-9][0-9]{0,4}$ ]] || ((REPORT_INTERVAL < 5 || REPORT_INTERVAL > 86400)); then
    fail "--interval must be a number of seconds from 5 to 86400"
  fi
fi

[ "$(id -u)" -eq 0 ] || fail "this script must be run as root (use sudo)"

echo "=== ServerSupervisor Agent Installer ==="

# Detect OS and architecture
ARCH=$(uname -m)
case $ARCH in
  x86_64)  ARCH="amd64" ;;
  aarch64|arm64) ARCH="arm64" ;;
  armv7l|armv7)  ARCH="armv7" ;;
  armv6l|armv6)  ARCH="armv6" ;;
  *) fail "unsupported architecture: $ARCH" ;;
esac

OS=$(uname -s | tr '[:upper:]' '[:lower:]')
[ "$OS" = "linux" ] || fail "unsupported OS: $OS (only linux is supported)"

echo "Detected: $OS/$ARCH"

for tool in gunzip sha256sum mktemp; do
  command -v "$tool" >/dev/null || fail "$tool is required"
done

# Everything written from here on is private until its mode is set.
umask 077
WORK_DIR=$(mktemp -d)
STAGED_BINARY=""
STAGED_CONFIG=""
cleanup() {
  rm -rf "$WORK_DIR"
  [ -z "$STAGED_BINARY" ] || rm -f "$STAGED_BINARY"
  [ -z "$STAGED_CONFIG" ] || rm -f "$STAGED_CONFIG"
}
trap cleanup EXIT

download() {
  if command -v curl >/dev/null; then
    curl -fsSL "$1" -o "$2"
  elif command -v wget >/dev/null; then
    wget -qO "$2" "$1"
  else
    fail "curl or wget is required"
  fi
}

# CI release assets are named agent-linux-<amd64|arm64|armv7|armv6>.gz, each
# with its .sha256 file.
BINARY_NAME="agent-${OS}-${ARCH}.gz"
DOWNLOAD_URL="https://github.com/${GITHUB_REPO}/releases/latest/download/${BINARY_NAME}"

echo "Downloading agent binary..."
download "$DOWNLOAD_URL" "$WORK_DIR/$BINARY_NAME" || fail "download failed, nothing was changed"
download "$DOWNLOAD_URL.sha256" "$WORK_DIR/$BINARY_NAME.sha256" || fail "checksum download failed, nothing was changed"

EXPECTED=$(awk 'NR == 1 { print $1 }' "$WORK_DIR/$BINARY_NAME.sha256")
ACTUAL=$(sha256sum "$WORK_DIR/$BINARY_NAME" | awk '{ print $1 }')
[ -n "$EXPECTED" ] && [ "$EXPECTED" = "$ACTUAL" ] \
  || fail "checksum mismatch for $BINARY_NAME, nothing was changed"
echo "Checksum verified"

# Staged beside its destination so the final rename replaces a running binary.
STAGED_BINARY=$(mktemp "$INSTALL_DIR/.$AGENT_BINARY.XXXXXX")
gunzip -c "$WORK_DIR/$BINARY_NAME" > "$STAGED_BINARY"
chmod 755 "$STAGED_BINARY"
"$STAGED_BINARY" --version >/dev/null || fail "the downloaded binary does not run here, nothing was changed"

# set_key <key> <yaml value> <file>: replaces the top-level key, or appends it.
set_key() {
  local out="$WORK_DIR/set_key"
  KEY="$1" VALUE="$2" awk '
    index($0, ENVIRON["KEY"]) == 1 && substr($0, length(ENVIRON["KEY"]) + 1) ~ /^[ \t]*:/ {
      if (!done) print ENVIRON["KEY"] ": " ENVIRON["VALUE"]
      done = 1
      next
    }
    { print }
    END { if (!done) print ENVIRON["KEY"] ": " ENVIRON["VALUE"] }
  ' "$3" > "$out"
  cat "$out" > "$3"
}

yaml_string() {
  local s=${1//\\/\\\\}
  printf '"%s"' "${s//\"/\\\"}"
}

# The new configuration is prepared aside, then put in place.
NEW_CONFIG="$WORK_DIR/agent.yaml"
if [ -f "$CONFIG_FILE" ]; then
  cat "$CONFIG_FILE" > "$NEW_CONFIG"
  [ -z "$SERVER_URL" ] || set_key server_url "$(yaml_string "$SERVER_URL")" "$NEW_CONFIG"
  [ -z "$API_KEY" ] || set_key api_key "$(yaml_string "$API_KEY")" "$NEW_CONFIG"
else
  "$STAGED_BINARY" --init --config "$NEW_CONFIG" --server-url "$SERVER_URL" --api-key "$API_KEY" >/dev/null 2>&1 \
    || fail "could not generate the configuration, nothing was changed"
fi
[ -z "$REPORT_INTERVAL" ] || set_key report_interval "$REPORT_INTERVAL" "$NEW_CONFIG"
[ -z "$COLLECT_DOCKER" ] || set_key collect_docker "$COLLECT_DOCKER" "$NEW_CONFIG"
[ -z "$COLLECT_APT" ] || set_key collect_apt "$COLLECT_APT" "$NEW_CONFIG"

mv -f "$STAGED_BINARY" "$INSTALL_DIR/$AGENT_BINARY"
STAGED_BINARY=""
echo "Binary installed: $INSTALL_DIR/$AGENT_BINARY"

if [ ! -d "$CONFIG_DIR" ]; then
  mkdir -p "$CONFIG_DIR"
  chmod 755 "$CONFIG_DIR"
fi

if [ ! -f "$CONFIG_FILE" ]; then
  STAGED_CONFIG=$(mktemp "$CONFIG_DIR/.agent.yaml.XXXXXX")
  cat "$NEW_CONFIG" > "$STAGED_CONFIG"
  mv "$STAGED_CONFIG" "$CONFIG_FILE"
  STAGED_CONFIG=""
  echo "Config written: $CONFIG_FILE"
elif cmp -s "$CONFIG_FILE" "$NEW_CONFIG"; then
  echo "Config kept: $CONFIG_FILE"
else
  TARGET=$(readlink -f "$CONFIG_FILE")
  BACKUP=$(mktemp "$TARGET.bak-$(date +%Y%m%d%H%M%S)-XXXX")
  cp -p "$TARGET" "$BACKUP"
  chmod 600 "$BACKUP"
  # cp -p first so the new file keeps the owner of the previous one.
  STAGED_CONFIG=$(mktemp "$TARGET.XXXXXX")
  cp -p "$TARGET" "$STAGED_CONFIG"
  cat "$NEW_CONFIG" > "$STAGED_CONFIG"
  chmod 600 "$STAGED_CONFIG"
  mv -f "$STAGED_CONFIG" "$TARGET"
  STAGED_CONFIG=""
  echo "Config updated: $CONFIG_FILE (previous file: $BACKUP)"
fi

# An existing unit may have been adapted to the machine: it is kept.
if [ ! -f "$SERVICE_FILE" ]; then
  cat > "$SERVICE_FILE" <<EOF
[Unit]
Description=ServerSupervisor Agent
After=network-online.target docker.service
Wants=network-online.target

[Service]
Type=simple
ExecStart=$INSTALL_DIR/$AGENT_BINARY --config $CONFIG_FILE
Restart=always
RestartSec=10
StandardOutput=journal
StandardError=journal

[Install]
WantedBy=multi-user.target
EOF
  chmod 644 "$SERVICE_FILE"
  echo "Systemd service created"
fi

# restart also starts a stopped service.
systemctl daemon-reload
systemctl enable serversupervisor-agent
systemctl restart serversupervisor-agent
sleep 3
if ! systemctl is-active --quiet serversupervisor-agent; then
  fail "the service is not running, see: journalctl -u serversupervisor-agent -n 50"
fi

echo ""
echo "=== Installation complete ==="
echo ""
echo "Check status:  sudo systemctl status serversupervisor-agent"
echo "View logs:     sudo journalctl -u serversupervisor-agent -f"
