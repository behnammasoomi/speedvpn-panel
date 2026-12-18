#!/usr/bin/env bash
# SpeedVPN Node installer
# Called from the panel (one-line command shown after adding a node), or manually:
#   bash <(curl -fsSL https://raw.githubusercontent.com/behnammasoomi/speedvpn-panel/main/scripts/install-node.sh) --panel http://PANEL_IP:2095 --token NODE_TOKEN
set -euo pipefail

REPO="${SPEEDVPN_REPO:-behnammasoomi/speedvpn-panel}"
PANEL_URL="${PANEL_URL:-}"
NODE_TOKEN="${NODE_TOKEN:-}"
XRAY_UNIT="xray"
UNINSTALL=0

say() { printf "\033[1;36m%s\033[0m\n" "$*"; }
ok()  { printf "\033[1;32m%s\033[0m\n" "$*"; }
die() { printf "\033[1;31mError: %s\033[0m\n" "$*" >&2; exit 1; }

while [ $# -gt 0 ]; do
  case "$1" in
    --panel) PANEL_URL="${2:-}"; shift 2 ;;
    --panel=*) PANEL_URL="${1#*=}"; shift ;;
    --token) NODE_TOKEN="${2:-}"; shift 2 ;;
    --token=*) NODE_TOKEN="${1#*=}"; shift ;;
    --uninstall) UNINSTALL=1; shift ;;
    -h|--help)
      echo "SpeedVPN Node installer"
      echo "  --panel URL   panel base URL (e.g. http://1.2.3.4:2095)"
      echo "  --token TOKEN node token from the panel"
      echo "  --uninstall   remove the node agent and xray"
      exit 0 ;;
    *) die "unknown argument: $1" ;;
  esac
done

[ "$(id -u)" -eq 0 ] || die "run this script as root (sudo bash ...)"

if [ "$UNINSTALL" -eq 1 ]; then
  say "Removing SpeedVPN Node..."
  systemctl disable --now speedvpn-node >/dev/null 2>&1 || true
  systemctl disable --now xray >/dev/null 2>&1 || true
  rm -f /etc/systemd/system/speedvpn-node.service /etc/systemd/system/xray.service
  rm -f /usr/local/bin/speedvpn-node /usr/local/bin/xray /etc/speedvpn/node.env
  systemctl daemon-reload >/dev/null 2>&1 || true
  ok "Node agent and xray removed. Config kept at /usr/local/etc/xray/config.json"
  exit 0
fi

[ -n "$PANEL_URL" ] || die "--panel URL is required"
[ -n "$NODE_TOKEN" ] || die "--token is required"
PANEL_URL="${PANEL_URL%/}"

case "$(uname -m)" in
  x86_64|amd64) GOARCH="amd64"; XRAY_ASSET="Xray-linux-64.zip" ;;
  aarch64|arm64) GOARCH="arm64"; XRAY_ASSET="Xray-linux-arm64-v8a.zip" ;;
  armv7l|armv7) GOARCH="armv7"; XRAY_ASSET="Xray-linux-arm32-v7a.zip" ;;
  *) die "unsupported architecture: $(uname -m)" ;;
esac

command -v systemctl >/dev/null 2>&1 || die "systemd is required (systemctl not found)"

# ---------- dependencies ----------
install_pkg() {
  local pkg="$1"
  if command -v apt-get >/dev/null 2>&1; then apt-get update -qq && apt-get install -y -qq "$pkg" >/dev/null;
  elif command -v dnf >/dev/null 2>&1; then dnf install -y -q "$pkg" >/dev/null;
  elif command -v yum >/dev/null 2>&1; then yum install -y -q "$pkg" >/dev/null;
  elif command -v apk >/dev/null 2>&1; then apk add --no-cache "$pkg" >/dev/null;
  else die "cannot install dependency: $pkg"; fi
}
command -v curl >/dev/null 2>&1 || install_pkg curl
command -v unzip >/dev/null 2>&1 || install_pkg unzip

TMP="$(mktemp -d)"
trap 'rm -rf "$TMP"' EXIT

say "Downloading speedvpn-node (${GOARCH})..."
curl -fsSL --retry 3 --retry-delay 2 -o "$TMP/speedvpn-node" \
  "https://github.com/${REPO}/releases/latest/download/speedvpn-node-linux-${GOARCH}" \
  || die "could not download speedvpn-node (no release published yet?)"
install -m 0755 "$TMP/speedvpn-node" /usr/local/bin/speedvpn-node

say "Downloading Xray-core (${GOARCH})..."
curl -fsSL --retry 3 --retry-delay 2 -o "$TMP/xray.zip" \
  "https://github.com/XTLS/Xray-core/releases/latest/download/${XRAY_ASSET}" \
  || die "could not download Xray-core (${XRAY_ASSET})"
mkdir -p "$TMP/xray"
unzip -q -o "$TMP/xray.zip" -d "$TMP/xray"
install -m 0755 "$TMP/xray/xray" /usr/local/bin/xray
[ -f "$TMP/xray/geoip.dat" ] && install -m 0644 "$TMP/xray/geoip.dat" /usr/local/share/xray/geoip.dat 2>/dev/null || true
[ -f "$TMP/xray/geosite.dat" ] && install -m 0644 "$TMP/xray/geosite.dat" /usr/local/share/xray/geosite.dat 2>/dev/null || true

mkdir -p /usr/local/etc/xray /var/lib/speedvpn-node /etc/speedvpn "$(dirname /usr/local/share/xray/geoip.dat)"
chmod 700 /var/lib/speedvpn-node /usr/local/etc/xray

# ---------- xray service ----------
cat > /etc/systemd/system/xray.service <<'EOF'
[Unit]
Description=Xray Service (SpeedVPN node)
Documentation=https://github.com/XTLS/Xray-core
After=network-online.target
Wants=network-online.target

[Service]
Type=simple
ExecStart=/usr/local/bin/xray run -config /usr/local/etc/xray/config.json
Restart=always
RestartSec=4
LimitNOFILE=1048576

[Install]
WantedBy=multi-user.target
EOF

# ---------- node agent ----------
cat > /etc/speedvpn/node.env <<EOF
PANEL_URL='${PANEL_URL}'
NODE_TOKEN='${NODE_TOKEN}'
EOF
chmod 600 /etc/speedvpn/node.env

cat > /etc/systemd/system/speedvpn-node.service <<'EOF'
[Unit]
Description=SpeedVPN Node Agent
After=network-online.target
Wants=network-online.target

[Service]
Type=simple
EnvironmentFile=/etc/speedvpn/node.env
ExecStart=/usr/local/bin/speedvpn-node
Restart=always
RestartSec=5

[Install]
WantedBy=multi-user.target
EOF

systemctl daemon-reload
systemctl enable xray >/dev/null 2>&1 || true
systemctl enable speedvpn-node >/dev/null 2>&1 || true
systemctl restart speedvpn-node

ok "============================================================"
ok " SpeedVPN Node installed"
ok "============================================================"
echo "  Panel:     $PANEL_URL"
echo "  Service:   systemctl status speedvpn-node"
echo "  Logs:      journalctl -u speedvpn-node -n 40 --no-pager"
echo "  Xray logs: journalctl -u xray -n 40 --no-pager"
echo
echo "  Make sure the node's REALITY port (shown in the panel, default 443/tcp) is open in the firewall."
echo "  After a few seconds the node should show as Online in the panel."
echo
