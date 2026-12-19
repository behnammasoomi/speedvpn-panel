package main

import (
	"strings"
)

// ProtocolInfo describes one of the 22 VPN protocols SpeedVPN can serve.
type ProtocolInfo struct {
	ID          string          `json:"id"`
	Name        string          `json:"name"`
	Family      string          `json:"family"`   // "proxy", "vpn", "endpoint", "external"
	Engine      string          `json:"engine"`   // "sing-box", "xray", "ssh", "wireguard", "mieru", "mtg", "trusttunnel", "sing-box-extended", "ocserv", "sing-box-endpoint"
	Networks    []string        `json:"networks"` // allowed values of Inbound.Network
	Security    []string        `json:"security"` // allowed values of Inbound.Security
	UserAuth    string          `json:"user_auth"`
	DefaultPort int             `json:"default_port"`
	Formats     map[string]bool `json:"formats"`
	Note        string          `json:"note,omitempty"`
}

// Subscription formats.
const (
	fmtLinks     = "links"
	fmtBase64    = "base64"
	fmtClash     = "clash"
	fmtSingBox   = "singbox"
	fmtXray      = "xray"
	fmtWireGuard = "wireguard"
	fmtOpenVPN   = "openvpn"
)

var formats = []string{fmtLinks, fmtBase64, fmtClash, fmtSingBox, fmtXray, fmtWireGuard, fmtOpenVPN}

func fmtSet(names ...string) map[string]bool {
	m := make(map[string]bool, len(names))
	for _, n := range names {
		m[n] = true
	}
	return m
}

// protocolList is the single source of truth for protocol capabilities.
var protocolList = []ProtocolInfo{
	{
		ID: "vless", Name: "VLESS", Family: "proxy", Engine: "sing-box / xray",
		Networks: []string{"tcp", "ws", "grpc", "httpupgrade", "http", "quic", "xhttp"},
		Security: []string{"reality", "tls", "none"}, UserAuth: "uuid", DefaultPort: 443,
		Formats: fmtSet(fmtLinks, fmtClash, fmtSingBox, fmtXray),
		Note:    "XHTTP and VLESS Encryption are served by Xray; other transports by sing-box.",
	},
	{
		ID: "vmess", Name: "VMess", Family: "proxy", Engine: "sing-box / xray",
		Networks: []string{"tcp", "ws", "grpc", "httpupgrade", "http", "quic", "xhttp"},
		Security: []string{"none", "tls"}, UserAuth: "uuid", DefaultPort: 8443,
		Formats: fmtSet(fmtLinks, fmtClash, fmtSingBox, fmtXray),
	},
	{
		ID: "trojan", Name: "Trojan", Family: "proxy", Engine: "sing-box / xray",
		Networks: []string{"tcp", "ws", "grpc", "httpupgrade", "xhttp"},
		Security: []string{"tls", "reality"}, UserAuth: "password", DefaultPort: 8443,
		Formats: fmtSet(fmtLinks, fmtClash, fmtSingBox, fmtXray),
	},
	{
		ID: "shadowsocks", Name: "Shadowsocks", Family: "proxy", Engine: "sing-box / xray",
		Networks: []string{"tcp"}, Security: []string{"none"}, UserAuth: "password", DefaultPort: 8388,
		Formats: fmtSet(fmtLinks, fmtClash, fmtSingBox, fmtXray),
	},
	{
		ID: "hysteria", Name: "Hysteria", Family: "proxy", Engine: "sing-box",
		Networks: []string{"udp"}, Security: []string{"tls"}, UserAuth: "password", DefaultPort: 36712,
		Formats: fmtSet(fmtLinks, fmtClash, fmtSingBox),
	},
	{
		ID: "hysteria2", Name: "Hysteria2", Family: "proxy", Engine: "sing-box",
		Networks: []string{"udp"}, Security: []string{"tls"}, UserAuth: "password", DefaultPort: 36713,
		Formats: fmtSet(fmtLinks, fmtClash, fmtSingBox),
	},
	{
		ID: "tuic", Name: "TUIC", Family: "proxy", Engine: "sing-box",
		Networks: []string{"udp"}, Security: []string{"tls"}, UserAuth: "uuid_password", DefaultPort: 8444,
		Formats: fmtSet(fmtLinks, fmtClash, fmtSingBox),
	},
	{
		ID: "naive", Name: "NaiveProxy", Family: "proxy", Engine: "sing-box",
		Networks: []string{"tcp"}, Security: []string{"tls"}, UserAuth: "username_password", DefaultPort: 8445,
		Formats: fmtSet(fmtLinks, fmtSingBox),
		Note:    "Uses a TLS certificate. Auto-generated certificates are self-signed (180 days) and are pinned by SHA-256 in generated sing-box client configs.",
	},
	{
		ID: "shadowtls", Name: "ShadowTLS", Family: "proxy", Engine: "sing-box",
		Networks: []string{"tcp"}, Security: []string{"none"}, UserAuth: "password", DefaultPort: 8446,
		Formats: fmtSet(fmtClash, fmtSingBox),
		Note:    "ShadowTLS v3 fronting an inner Shadowsocks (chacha20-ietf-poly1305) inbound.",
	},
	{
		ID: "anytls", Name: "AnyTLS", Family: "proxy", Engine: "sing-box",
		Networks: []string{"tcp"}, Security: []string{"tls"}, UserAuth: "password", DefaultPort: 8447,
		Formats: fmtSet(fmtLinks, fmtClash, fmtSingBox),
	},
	{
		ID: "mieru", Name: "Mieru", Family: "proxy", Engine: "mieru (mita)",
		Networks: []string{"tcp", "udp", "both"}, Security: []string{"none"}, UserAuth: "username_password", DefaultPort: 8964,
		Formats: fmtSet(fmtClash),
		Note:    "Served by the external mita daemon. Traffic is not metered per user.",
	},
	{
		ID: "snell", Name: "Snell", Family: "proxy", Engine: "sing-box",
		Networks: []string{"tcp"}, Security: []string{"none"}, UserAuth: "password", DefaultPort: 8448,
		Formats: fmtSet(fmtSingBox),
	},
	{
		ID: "mtproxy", Name: "MTProxy", Family: "proxy", Engine: "mtg",
		Networks: []string{"tcp"}, Security: []string{"none"}, UserAuth: "shared", DefaultPort: 3128,
		Formats: fmtSet(fmtLinks),
		Note:    "Telegram-only proxy served by mtg. All users share one secret and traffic is not metered per user.",
	},
	{
		ID: "ssh", Name: "SSH", Family: "proxy", Engine: "built-in SSH server",
		Networks: []string{"tcp"}, Security: []string{"none"}, UserAuth: "username_password", DefaultPort: 2222,
		Formats: fmtSet(fmtClash, fmtSingBox),
	},
	{
		ID: "trusttunnel", Name: "TrustTunnel", Family: "vpn", Engine: "trusttunnel_endpoint",
		Networks: []string{"tcp", "udp"}, Security: []string{"tls"}, UserAuth: "username_password", DefaultPort: 8449,
		Formats: fmtSet(),
		Note:    "Served by the external trusttunnel_endpoint daemon. Configure clients by hand; traffic is not metered per user.",
	},
	{
		ID: "sudoku", Name: "Sudoku", Family: "proxy", Engine: "sing-box-extended",
		Networks: []string{"tcp"}, Security: []string{"none"}, UserAuth: "shared", DefaultPort: 8450,
		Formats: fmtSet(),
		Note:    "Shared-key protocol served by sing-box-extended. No per-user accounts.",
	},
	{
		ID: "socks", Name: "SOCKS", Family: "proxy", Engine: "sing-box",
		Networks: []string{"tcp"}, Security: []string{"none"}, UserAuth: "username_password", DefaultPort: 1080,
		Formats: fmtSet(fmtLinks, fmtClash, fmtSingBox, fmtXray),
	},
	{
		ID: "http", Name: "HTTP", Family: "proxy", Engine: "sing-box / xray",
		Networks: []string{"tcp"}, Security: []string{"none", "tls"}, UserAuth: "username_password", DefaultPort: 8080,
		Formats: fmtSet(fmtClash, fmtSingBox, fmtXray),
	},
	{
		ID: "wireguard", Name: "WireGuard", Family: "vpn", Engine: "wireguard (wg-quick)",
		Networks: []string{"udp"}, Security: []string{"none"}, UserAuth: "peer", DefaultPort: 51820,
		Formats: fmtSet(fmtWireGuard, fmtClash, fmtSingBox, fmtXray),
	},
	{
		ID: "tailscale", Name: "Tailscale", Family: "endpoint", Engine: "sing-box endpoint",
		Networks: []string{"udp"}, Security: []string{"none"}, UserAuth: "auth_key", DefaultPort: 0,
		Formats: fmtSet(),
		Note:    "Connects the node to a Tailscale tailnet as a sing-box endpoint. Enter an auth key and optional advertise routes.",
	},
	{
		ID: "openvpn", Name: "OpenVPN", Family: "vpn", Engine: "sing-box endpoint",
		Networks: []string{"udp", "tcp"}, Security: []string{"tls"}, UserAuth: "username_password", DefaultPort: 1194,
		Formats: fmtSet(fmtOpenVPN, fmtSingBox),
	},
	{
		ID: "openconnect", Name: "OpenConnect", Family: "vpn", Engine: "ocserv",
		Networks: []string{"tcp", "udp"}, Security: []string{"tls"}, UserAuth: "username_password", DefaultPort: 4443,
		Formats: fmtSet(fmtSingBox),
		Note:    "Served by the external ocserv daemon. Traffic is not metered per user.",
	},
}

var protocolIndex = func() map[string]*ProtocolInfo {
	m := make(map[string]*ProtocolInfo, len(protocolList))
	for i := range protocolList {
		m[protocolList[i].ID] = &protocolList[i]
	}
	return m
}()

func protocolInfo(id string) *ProtocolInfo { return protocolIndex[id] }

func validProtocol(id string) bool { _, ok := protocolIndex[id]; return ok }

// inboundEngine decides which data-plane component serves an inbound.
func inboundEngine(ib *Inbound) string {
	switch ib.Protocol {
	case "ssh":
		return "ssh"
	case "wireguard":
		return "wireguard"
	case "mieru":
		return "mieru"
	case "mtproxy":
		return "mtg"
	case "trusttunnel":
		return "trusttunnel"
	case "sudoku":
		return "sudoku"
	case "openconnect":
		return "ocserv"
	case "openvpn", "tailscale":
		return "singbox-endpoint"
	}
	if ib.Network == "xhttp" || (ib.Encryption != "" && ib.Protocol == "vless") {
		return "xray"
	}
	return "singbox"
}

func inboundUsesTLS(ib *Inbound) bool {
	info := protocolInfo(ib.Protocol)
	if info != nil && info.ID == "shadowtls" {
		return false // ShadowTLS uses its own handshake, not TLS certs
	}
	return ib.Security == "tls" || (info != nil && info.Family == "vpn" && info.ID != "wireguard")
}

func inboundNeedsTLS(ib *Inbound) bool {
	switch ib.Protocol {
	case "trojan", "hysteria", "hysteria2", "tuic", "naive", "anytls", "trusttunnel", "openvpn", "openconnect":
		return true
	case "vless", "vmess", "http":
		return ib.Security == "tls" || ib.Security == "reality"
	}
	return false
}

func validNetwork(protocol, network string) bool {
	info := protocolInfo(protocol)
	if info == nil {
		return false
	}
	if network == "" {
		return true
	}
	for _, n := range info.Networks {
		if n == network {
			return true
		}
	}
	return false
}

func validSecurity(protocol, security string) bool {
	info := protocolInfo(protocol)
	if info == nil {
		return false
	}
	if security == "" {
		return true
	}
	for _, n := range info.Security {
		if n == security {
			return true
		}
	}
	return false
}

// inboundNeedsCert reports whether the inbound's TLS layer uses a certificate.
func inboundNeedsCert(ib *Inbound) bool {
	if ib.Security == "reality" {
		return false
	}
	if ib.Protocol == "shadowtls" {
		return false
	}
	return inboundNeedsTLS(ib)
}

// userDisplayName is the stable user identifier used as sing-box user "name"
// so traffic stats can be attributed back to the user.
func userStatName(u *User) string { return u.UUID }

func sshUsername(u *User) string { return "u" + itoa(u.ID) }

func itoa(n int64) string {
	if n == 0 {
		return "0"
	}
	neg := n < 0
	if neg {
		n = -n
	}
	var b [24]byte
	i := len(b)
	for n > 0 {
		i--
		b[i] = byte('0' + n%10)
		n /= 10
	}
	if neg {
		i--
		b[i] = '-'
	}
	return string(b[i:])
}

func normLower(s string) string { return strings.ToLower(strings.TrimSpace(s)) }
