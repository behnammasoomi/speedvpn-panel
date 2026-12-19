#!/usr/bin/env bash
# SpeedVPN Panel installer / updater
# Usage: bash <(curl -fsSL https://raw.githubusercontent.com/behnammasoomi/speedvpn-panel/main/scripts/install.sh)
# Flags: --port PORT (default 2095), --uninstall, --version vX.Y.Z
set -euo pipefail

REPO="${SPEEDVPN_REPO:-behnammasoomi/speedvpn-panel}"
APP="speedvpn-panel"
BIN="/usr/local/bin/speedvpn-panel"
DATA_DIR="/var/opt/speedvpn"
CONF_DIR="/etc/speedvpn"
ENV_FILE="$CONF_DIR/panel.env"
UNIT="/etc/systemd/system/speedvpn-panel.service"
PORT="2095"
PORT_EXPLICIT=0
UNINSTALL=0
VERSION=""

say() { printf "\033[1;36m%s\033[0m\n" "$*"; }
ok()  { printf "\033[1;32m%s\033[0m\n" "$*"; }
die() { printf "\033[1;31mError: %s\033[0m\n" "$*" >&2; exit 1; }

while [ $# -gt 0 ]; do
  case "$1" in
    --port) PORT="${2:-}"; PORT_EXPLICIT=1; shift 2 ;;
    --port=*) PORT="${1#*=}"; PORT_EXPLICIT=1; shift ;;
    --version) VERSION="${2:-}"; shift 2 ;;
    --version=*) VERSION="${1#*=}"; shift ;;
    --uninstall) UNINSTALL=1; shift ;;
    -h|--help)
      echo "SpeedVPN Panel installer"
      echo "  --port PORT       panel listen port (default 2095)"
      echo "  --version vX.Y.Z  install a specific release"
      echo "  --uninstall       stop and remove the panel (data is kept)"
      exit 0 ;;
    *) die "unknown argument: $1" ;;
  esac
done

[ "$(id -u)" -eq 0 ] || die "run this script as root (sudo bash ...)"

if [ "$UNINSTALL" -eq 1 ]; then
  say "Removing SpeedVPN Panel (data directory $DATA_DIR is kept)..."
  systemctl disable --now speedvpn-panel >/dev/null 2>&1 || true
  rm -f "$UNIT" "$BIN"
  systemctl daemon-reload >/dev/null 2>&1 || true
  ok "SpeedVPN Panel removed. Database kept at $DATA_DIR (delete it manually if you want)."
  exit 0
fi

case "$PORT" in ''|*[!0-9]*) die "invalid port: $PORT" ;; esac
[ "$PORT" -ge 1 ] && [ "$PORT" -le 65535 ] || die "port out of range: $PORT"

# ---------- architecture ----------
ARCH="$(uname -m)"
case "$ARCH" in
  x86_64|amd64) GOARCH="amd64" ;;
  aarch64|arm64) GOARCH="arm64" ;;
  armv7l|armv7) GOARCH="armv7" ;;
  *) die "unsupported architecture: $ARCH" ;;
esac

# ---------- dependencies ----------
if ! command -v curl >/dev/null 2>&1; then
  if command -v apt-get >/dev/null 2>&1; then apt-get update -qq && apt-get install -y -qq curl >/dev/null;
  elif command -v dnf >/dev/null 2>&1; then dnf install -y -q curl >/dev/null;
  elif command -v yum >/dev/null 2>&1; then yum install -y -q curl >/dev/null;
  elif command -v apk >/dev/null 2>&1; then apk add --no-cache curl >/dev/null;
  else die "curl is required"; fi
fi
command -v systemctl >/dev/null 2>&1 || die "systemd is required (systemctl not found)"

if [ -n "$VERSION" ]; then
  BASE_URL="https://github.com/${REPO}/releases/download/${VERSION}"
else
  BASE_URL="https://github.com/${REPO}/releases/latest/download"
fi

say "Downloading SpeedVPN Panel (${GOARCH})..."
TMP="$(mktemp -d)"
trap 'rm -rf "$TMP"' EXIT
curl -fsSL --retry 3 --retry-delay 2 -o "$TMP/speedvpn-panel" "${BASE_URL}/${APP}-linux-${GOARCH}" \
  || die "download failed: ${BASE_URL}/${APP}-linux-${GOARCH} (no release published yet?)"

install -m 0755 "$TMP/speedvpn-panel" "$BIN"

# ---------- directories & config ----------
mkdir -p "$CONF_DIR" "$DATA_DIR"
chmod 700 "$DATA_DIR"

FRESH=0
if [ ! -f "$ENV_FILE" ]; then
  FRESH=1
  cat > "$ENV_FILE" <<EOF
# SpeedVPN Panel configuration
PANEL_LISTEN=:${PORT}
PANEL_DATA_DIR=${DATA_DIR}
EOF
  chmod 600 "$ENV_FILE"
else
  # keep existing config, but honour a new --port when it was passed explicitly
  if [ "$PORT_EXPLICIT" -eq 1 ]; then
    sed -i "s|^PANEL_LISTEN=.*|PANEL_LISTEN=:${PORT}|" "$ENV_FILE"
  fi
fi
# shellcheck disable=SC1090
set -a; . "$ENV_FILE"; set +a
LISTEN_PORT="${PANEL_LISTEN##*:}"

# ---------- systemd ----------
cat > "$UNIT" <<'EOF'
[Unit]
Description=SpeedVPN Panel
After=network-online.target
Wants=network-online.target

[Service]
Type=simple
EnvironmentFile=/etc/speedvpn/panel.env
ExecStart=/usr/local/bin/speedvpn-panel
Restart=always
RestartSec=3
LimitNOFILE=1048576

[Install]
WantedBy=multi-user.target
EOF

systemctl daemon-reload
systemctl enable speedvpn-panel >/dev/null 2>&1 || true
if [ "$FRESH" -eq 1 ]; then
  systemctl start speedvpn-panel
else
  systemctl restart speedvpn-panel
fi
sleep 1
if ! systemctl is-active --quiet speedvpn-panel; then
  journalctl -u speedvpn-panel -n 20 --no-pager 2>/dev/null || true
  die "speedvpn-panel failed to start (see logs above)"
fi

# ---------- wait for the setup token ----------
TOKEN=""
for _ in $(seq 1 20); do
  if [ -s "$DATA_DIR/setup_token.txt" ]; then
    TOKEN="$(tr -d ' \r\n' < "$DATA_DIR/setup_token.txt")"
    break
  fi
  sleep 0.5
done

IP="$( (curl -fsS4 --max-time 4 https://api.ipify.org 2>/dev/null || true) )"
[ -n "$IP" ] || IP="$(hostname -I 2>/dev/null | awk '{print $1}')"
[ -n "$IP" ] || IP="SERVER_IP"

echo
ok "============================================================"
ok " SpeedVPN Panel installed and running on port ${LISTEN_PORT}"
ok "============================================================"
if [ -n "$TOKEN" ]; then
  echo
  echo "  Open this link to create the main admin account:"
  printf "\033[1;33m  http://%s:%s/setup?token=%s\033[0m\n" "$IP" "$LISTEN_PORT" "$TOKEN"
  echo
  echo "  (If the server has a firewall, open the panel port: ufw allow ${LISTEN_PORT}/tcp)"
else
  echo "  Panel URL: http://${IP}:${LISTEN_PORT}"
fi
echo
echo "  Service:   systemctl status speedvpn-panel"
echo "  Logs:      journalctl -u speedvpn-panel -n 50 --no-pager"
echo "  Re-run this script any time to update the panel."
echo
