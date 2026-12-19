#!/usr/bin/env bash
# SpeedVPN Node installer (multi-engine: sing-box + Xray + SSH + WireGuard + Mieru + MTProxy + TrustTunnel + Sudoku + OpenConnect)
# Called from the panel (install command shown after adding a node), or manually:
#   bash <(curl -fsSL https://raw.githubusercontent.com/behnammasoomi/speedvpn-panel/main/scripts/install-node.sh) --panel http://PANEL_IP:2095 --token NODE_TOKEN
# Flags: --panel URL, --token TOKEN, --version vX.Y.Z, --no-extras, --uninstall
set -euo pipefail

REPO="${SPEEDVPN_REPO:-behnammasoomi/speedvpn-panel}"
PANEL_URL="${PANEL_URL:-}"
NODE_TOKEN="${NODE_TOKEN:-}"
VERSION="${VERSION:-}"
UNINSTALL=0
WITH_EXTRAS=1

# Pinned helper versions (override with environment variables if needed).
MIERU_VERSION="${MIERU_VERSION:-3.41.0}"
MTG_VERSION="${MTG_VERSION:-2.3.0}"
SBE_VERSION="${SBE_VERSION:-1.14.10-extended-2.7.6}"
SBE_TAG="${SBE_TAG:-v1.14.10-extended-2.7.6}"
TRUSTTUNNEL_VERSION="${TRUSTTUNNEL_VERSION:-1.3.1}"
SINGBOX_FALLBACK_VERSION="${SINGBOX_FALLBACK_VERSION:-1.14.10}"

say()  { printf "\033[1;36m%s\033[0m\n" "$*"; }
ok()   { printf "\033[1;32m%s\033[0m\n" "$*"; }
warn() { printf "\033[1;33mWarning: %s\033[0m\n" "$*"; }
die()  { printf "\033[1;31mError: %s\033[0m\n" "$*" >&2; exit 1; }

while [ $# -gt 0 ]; do
  case "$1" in
    --panel) PANEL_URL="${2:-}"; shift 2 ;;
    --panel=*) PANEL_URL="${1#*=}"; shift ;;
    --token) NODE_TOKEN="${2:-}"; shift 2 ;;
    --token=*) NODE_TOKEN="${1#*=}"; shift ;;
    --version) VERSION="${2:-}"; shift 2 ;;
    --version=*) VERSION="${1#*=}"; shift ;;
    --no-extras) WITH_EXTRAS=0; shift ;;
    --uninstall) UNINSTALL=1; shift ;;
    -h|--help)
      echo "SpeedVPN Node installer"
      echo "  --panel URL      panel base URL (e.g. http://1.2.3.4:2095)"
      echo "  --token TOKEN    node token from the panel"
      echo "  --version vX.Y.Z install a specific SpeedVPN release"
      echo "  --no-extras      skip optional engines (Mieru, MTProxy, TrustTunnel, Sudoku, OpenConnect, WireGuard)"
      echo "  --uninstall      stop and remove the node agent, cores and units (config is kept)"
      exit 0 ;;
    *) die "unknown argument: $1" ;;
  esac
done

[ "$(id -u)" -eq 0 ] || die "run this script as root (sudo bash ...)"

if [ "$UNINSTALL" -eq 1 ]; then
  say "Removing SpeedVPN Node..."
  systemctl disable --now speedvpn-node >/dev/null 2>&1 || true
  # Units created dynamically by the node agent: speedvpn-sing-box, speedvpn-xray,
  # speedvpn-wg-*, speedvpn-mtg-*, speedvpn-mieru, speedvpn-trusttunnel-*,
  # speedvpn-sudoku-*, speedvpn-ocserv-*
  for u in $(systemctl list-unit-files --type=service --no-legend 'speedvpn-*' 2>/dev/null | awk '{print $1}' || true); do
    systemctl disable --now "$u" >/dev/null 2>&1 || true
  done
  rm -f /etc/systemd/system/speedvpn-*.service
  systemctl daemon-reload >/dev/null 2>&1 || true
  rm -f /usr/local/bin/speedvpn-node /usr/local/bin/sing-box /usr/local/bin/xray \
        /usr/local/bin/mita /usr/local/bin/mtg /usr/local/bin/sing-box-extended \
        /usr/local/bin/trusttunnel_endpoint /etc/speedvpn/node.env
  ok "Node agent, cores and service units removed."
  echo "  Config kept at /etc/speedvpn (delete it manually if you want)."
  exit 0
fi

[ -n "$PANEL_URL" ] || die "--panel URL is required"
[ -n "$NODE_TOKEN" ] || die "--token is required"
PANEL_URL="${PANEL_URL%/}"

# ---------- architecture ----------
case "$(uname -m)" in
  x86_64|amd64)  GOARCH="amd64"; TT_ARCH="x86_64";  XRAY_ASSET="Xray-linux-64.zip" ;;
  aarch64|arm64) GOARCH="arm64"; TT_ARCH="aarch64"; XRAY_ASSET="Xray-linux-arm64-v8a.zip" ;;
  armv7l|armv7)  GOARCH="armv7"; TT_ARCH="";        XRAY_ASSET="Xray-linux-arm32-v7a.zip" ;;
  *) die "unsupported architecture: $(uname -m)" ;;
esac

if [ -n "$VERSION" ]; then
  BASE_URL="https://github.com/${REPO}/releases/download/${VERSION}"
else
  BASE_URL="https://github.com/${REPO}/releases/latest/download"
fi

command -v systemctl >/dev/null 2>&1 || die "systemd is required (systemctl not found)"

# ---------- dependency helpers ----------
install_pkg() {
  local pkg="$1"
  if command -v apt-get >/dev/null 2>&1; then
    DEBIAN_FRONTEND=noninteractive apt-get update -qq >/dev/null 2>&1 || true
    DEBIAN_FRONTEND=noninteractive apt-get install -y -qq "$pkg" >/dev/null 2>&1
  elif command -v dnf >/dev/null 2>&1; then dnf install -y -q "$pkg" >/dev/null 2>&1;
  elif command -v yum >/dev/null 2>&1; then yum install -y -q "$pkg" >/dev/null 2>&1;
  elif command -v apk >/dev/null 2>&1; then apk add --no-cache "$pkg" >/dev/null 2>&1;
  else return 1; fi
}

for cmd in curl tar unzip; do
  command -v "$cmd" >/dev/null 2>&1 || install_pkg "$cmd" || true
done
command -v curl >/dev/null 2>&1 || die "curl is required"
command -v tar >/dev/null 2>&1 || die "tar is required"
command -v unzip >/dev/null 2>&1 || die "unzip is required"

TMP="$(mktemp -d)"
trap 'rm -rf "$TMP"' EXIT

# ---------- required components ----------
say "Downloading speedvpn-node (${GOARCH})..."
curl -fsSL --retry 3 --retry-delay 2 -o "$TMP/speedvpn-node" \
  "${BASE_URL}/speedvpn-node-linux-${GOARCH}" \
  || die "could not download speedvpn-node (${BASE_URL}/speedvpn-node-linux-${GOARCH})"
install -m 0755 "$TMP/speedvpn-node" /usr/local/bin/speedvpn-node

say "Downloading SpeedVPN sing-box (stats-enabled build, ${GOARCH})..."
if curl -fsSL --retry 3 --retry-delay 2 -o "$TMP/sing-box" \
  "${BASE_URL}/speedvpn-sing-box-linux-${GOARCH}"; then
  install -m 0755 "$TMP/sing-box" /usr/local/bin/sing-box
else
  warn "SpeedVPN sing-box build not found in the release; falling back to upstream sing-box v${SINGBOX_FALLBACK_VERSION}."
  warn "Traffic accounting for sing-box protocols (VLESS/VMess/Trojan/Shadowsocks/Hysteria/TUIC/...) will not work with the upstream build."
  SB_ARCH="$GOARCH"
  [ "$GOARCH" = "armv7" ] && SB_ARCH="armv7"
  curl -fsSL --retry 3 --retry-delay 2 -o "$TMP/sb.tar.gz" \
    "https://github.com/SagerNet/sing-box/releases/download/v${SINGBOX_FALLBACK_VERSION}/sing-box-${SINGBOX_FALLBACK_VERSION}-linux-${SB_ARCH}.tar.gz" \
    || die "could not download sing-box"
  mkdir -p "$TMP/sb"
  tar -xzf "$TMP/sb.tar.gz" -C "$TMP/sb"
  SBBIN="$(find "$TMP/sb" -type f -name sing-box | head -n 1 || true)"
  [ -n "$SBBIN" ] || die "sing-box binary not found inside archive"
  install -m 0755 "$SBBIN" /usr/local/bin/sing-box
fi

say "Downloading Xray-core (${GOARCH})..."
curl -fsSL --retry 3 --retry-delay 2 -o "$TMP/xray.zip" \
  "https://github.com/XTLS/Xray-core/releases/latest/download/${XRAY_ASSET}" \
  || die "could not download Xray-core (${XRAY_ASSET})"
mkdir -p "$TMP/xray"
unzip -q -o "$TMP/xray.zip" -d "$TMP/xray"
[ -f "$TMP/xray/xray" ] || die "xray binary not found inside ${XRAY_ASSET}"
install -m 0755 "$TMP/xray/xray" /usr/local/bin/xray

# Show versions (useful in the install log; failures are non-fatal).
/usr/local/bin/sing-box version 2>/dev/null | head -n 1 || true
/usr/local/bin/xray version 2>/dev/null | head -n 1 || true

# ---------- directories ----------
mkdir -p /etc/speedvpn/sing-box /etc/speedvpn/xray/certs /etc/speedvpn/daemons \
         /etc/wireguard /var/lib/speedvpn-node /usr/local/share/speedvpn
chmod 700 /etc/speedvpn /var/lib/speedvpn-node /etc/wireguard

# ---------- base systemd units (core config files are written by the agent) ----------
cat > /etc/systemd/system/speedvpn-sing-box.service <<'EOF'
[Unit]
Description=SpeedVPN sing-box Core
Documentation=https://github.com/behnammasoomi/speedvpn-panel
After=network-online.target
Wants=network-online.target

[Service]
Type=simple
ExecStart=/usr/local/bin/sing-box run -c /etc/speedvpn/sing-box/config.json
Restart=always
RestartSec=4
LimitNOFILE=1048576

[Install]
WantedBy=multi-user.target
EOF

cat > /etc/systemd/system/speedvpn-xray.service <<'EOF'
[Unit]
Description=SpeedVPN Xray Core
Documentation=https://github.com/behnammasoomi/speedvpn-panel
After=network-online.target
Wants=network-online.target

[Service]
Type=simple
ExecStart=/usr/local/bin/xray run -config /etc/speedvpn/xray/config.json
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
ExecStart=/usr/local/bin/speedvpn-node --singbox-bin /usr/local/bin/sing-box --xray-bin /usr/local/bin/xray
Restart=always
RestartSec=5

[Install]
WantedBy=multi-user.target
EOF

# ---------- optional engines (best effort) ----------
# Extract a binary named $3 from a .tar.gz and install it as /usr/local/bin/$2.
install_tar_bin() {
  local url="$1" out="$2" bin="$3" dir="$TMP/ext-$2"
  mkdir -p "$dir"
  curl -fsSL --retry 2 --retry-delay 1 -o "$dir/pkg.tar.gz" "$url" 2>/dev/null || return 1
  tar -xzf "$dir/pkg.tar.gz" -C "$dir" 2>/dev/null || return 1
  local found
  found="$(find "$dir" -type f -name "$bin" | head -n 1 || true)"
  [ -n "$found" ] || return 1
  install -m 0755 "$found" "/usr/local/bin/$out"
}

install_extras() {
  say "Installing optional engines (this does not stop the node if an engine is unavailable)..."

  # Mieru (mita server)
  if install_tar_bin \
      "https://github.com/enfein/mieru/releases/download/v${MIERU_VERSION}/mieru_${MIERU_VERSION}_linux_${GOARCH}.tar.gz" \
      mita mita; then
    ok "  mita installed (Mieru)"
  else
    warn "  mita (Mieru) could not be installed; Mieru inbounds will report an error on this node."
  fi

  # MTProxy (mtg)
  if install_tar_bin \
      "https://github.com/9seconds/mtg/releases/download/v${MTG_VERSION}/mtg-${MTG_VERSION}-linux-${GOARCH}.tar.gz" \
      mtg mtg; then
    ok "  mtg installed (MTProxy)"
  else
    warn "  mtg (MTProxy) could not be installed; MTProxy inbounds will report an error on this node."
  fi

  # Sudoku inbound (sing-box-extended by shtorm-7)
  if install_tar_bin \
      "https://github.com/shtorm-7/sing-box-extended/releases/download/${SBE_TAG}/sing-box-${SBE_VERSION}-linux-${GOARCH}.tar.gz" \
      sing-box-extended sing-box-extended || \
     install_tar_bin \
      "https://github.com/shtorm-7/sing-box-extended/releases/download/${SBE_TAG}/sing-box-${SBE_VERSION}-linux-${GOARCH}.tar.gz" \
      sing-box-extended sing-box; then
    ok "  sing-box-extended installed (Sudoku)"
  else
    warn "  sing-box-extended (Sudoku) could not be installed; Sudoku inbounds will report an error on this node."
  fi

  # TrustTunnel endpoint (not published for armv7)
  if [ -n "$TT_ARCH" ]; then
    if install_tar_bin \
        "https://github.com/TrustTunnel/TrustTunnel/releases/download/v${TRUSTTUNNEL_VERSION}/trusttunnel-v${TRUSTTUNNEL_VERSION}-linux-${TT_ARCH}.tar.gz" \
        trusttunnel_endpoint trusttunnel_endpoint; then
      ok "  trusttunnel_endpoint installed (TrustTunnel)"
    else
      warn "  trusttunnel_endpoint could not be installed; TrustTunnel inbounds will report an error on this node."
    fi
  else
    warn "  TrustTunnel has no armv7 build; TrustTunnel inbounds are unavailable on this architecture."
  fi

  # OpenConnect server (ocserv) from distro packages
  if command -v ocserv >/dev/null 2>&1 || [ -x /usr/sbin/ocserv ]; then
    ok "  ocserv already installed (OpenConnect)"
  elif install_pkg ocserv && [ -x /usr/sbin/ocserv ]; then
    # The distro package ships its own default service which would bind :443; the panel manages ocserv itself.
    systemctl disable --now ocserv >/dev/null 2>&1 || true
    ok "  ocserv installed (OpenConnect)"
  else
    warn "  ocserv (OpenConnect) could not be installed from packages; OpenConnect inbounds will report an error on this node."
  fi

  # WireGuard tools (kernel WireGuard is built into Linux >= 5.6)
  if command -v wg-quick >/dev/null 2>&1 && command -v wg >/dev/null 2>&1; then
    ok "  wireguard-tools already installed (WireGuard)"
  elif install_pkg wireguard-tools && command -v wg-quick >/dev/null 2>&1; then
    ok "  wireguard-tools installed (WireGuard)"
  else
    warn "  wireguard-tools could not be installed; WireGuard inbounds need the wg-quick and wg binaries."
  fi

  # iptables is used by the generated WireGuard up/down scripts for NAT/forwarding
  command -v iptables >/dev/null 2>&1 || install_pkg iptables >/dev/null 2>&1 || true
}

if [ "$WITH_EXTRAS" -eq 1 ]; then
  # Never abort the whole installation because an optional engine failed.
  install_extras || warn "some optional engines could not be installed"
fi

# ---------- start ----------
systemctl daemon-reload
systemctl enable speedvpn-sing-box speedvpn-xray speedvpn-node >/dev/null 2>&1 || true
systemctl restart speedvpn-node

sleep 1
if ! systemctl is-active --quiet speedvpn-node; then
  journalctl -u speedvpn-node -n 25 --no-pager 2>/dev/null || true
  die "speedvpn-node failed to start (see logs above)"
fi

ok "============================================================"
ok " SpeedVPN Node installed"
ok "============================================================"
echo "  Panel:     $PANEL_URL"
echo "  Agent:     systemctl status speedvpn-node"
echo "  Logs:      journalctl -u speedvpn-node -n 40 --no-pager"
echo "  Cores:     systemctl status speedvpn-sing-box speedvpn-xray"
echo "  Engines:"
for b in mita mtg sing-box-extended trusttunnel_endpoint wg-quick; do
  if command -v "$b" >/dev/null 2>&1; then echo "    [ok]      $b"; else echo "    [missing] $b"; fi
done
if [ -x /usr/sbin/ocserv ] || command -v ocserv >/dev/null 2>&1; then echo "    [ok]      ocserv"; else echo "    [missing] ocserv"; fi
echo
echo "  The node pushes its config from the panel every few seconds. After it appears"
echo "  Online in the panel, open the inbound ports you created (and SSH tunnel ports) in"
echo "  the server firewall, e.g.: ufw allow 443/tcp"
echo
