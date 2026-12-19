package main

import (
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"encoding/pem"
	"fmt"
	"net/url"
	"sort"
	"strconv"
	"strings"
)

func nodeHost(address string) string {
	address = strings.TrimSpace(address)
	if strings.Contains(address, ":") && !strings.HasPrefix(address, "[") {
		return "[" + address + "]"
	}
	return address
}

func validHost(host string) bool {
	if host == "" || len(host) > 253 {
		return false
	}
	for _, r := range host {
		if r == ' ' || r == '\n' || r == '\r' || r == '\t' || r == '/' || r == '@' || r == '#' || r == '?' {
			return false
		}
	}
	return true
}

// ---------- subscription entries ----------

type subEntry struct {
	ib   *Inbound
	node *Node
	name string
	cert *Certificate
}

func (e subEntry) sni() string {
	if e.ib.SNI != "" {
		return e.ib.SNI
	}
	if e.ib.HandshakeServer != "" && e.ib.Protocol == "vless" {
		return e.ib.HandshakeServer
	}
	if e.ib.Security == "reality" || e.ib.Protocol == "trojan" || e.ib.Protocol == "anytls" {
		return "www.yahoo.com"
	}
	return "www.example.com"
}

func (e subEntry) insecure() bool {
	if e.ib.Security == "reality" {
		return false
	}
	return e.cert == nil || e.cert.SelfSigned
}

func (e subEntry) ssMethod() string {
	if e.ib.SSMethod != "" {
		return e.ib.SSMethod
	}
	return "chacha20-ietf-poly1305"
}

func (e subEntry) ssPassword(u *User) string {
	if isSS2022(e.ssMethod()) {
		return ss2022ServerKey(e.ib) + ":" + ssUserKey(e.ssMethod(), u)
	}
	return u.Password
}

func (e subEntry) network() string {
	if e.ib.Network == "" {
		return "tcp"
	}
	return e.ib.Network
}

func (e subEntry) obfsHysteria2() (string, string) {
	if e.ib.Protocol == "hysteria2" && e.ib.ObfsType != "" && e.ib.ObfsPassword != "" {
		return e.ib.ObfsType, e.ib.ObfsPassword
	}
	return "", ""
}

// buildEntries lists every active inbound the user can be given access to.
func buildEntries(st *State, u *User) []subEntry {
	title := strings.TrimSpace(st.Settings.SubTitle)
	if title == "" {
		title = "SpeedVPN"
	}
	nodes := map[int64]*Node{}
	for _, n := range st.Nodes {
		nodes[n.ID] = n
	}
	certs := map[int64]*Certificate{}
	for _, c := range st.Certificates {
		certs[c.ID] = c
	}
	raw := make([]subEntry, 0, len(st.Inbounds))
	for _, n := range st.Nodes {
		if !n.Enabled {
			continue
		}
		for _, ib := range st.Inbounds {
			if ib.NodeID == n.ID && ib.Enabled {
				raw = append(raw, subEntry{ib: ib, node: n, cert: certs[ib.CertID]})
			}
		}
	}
	seen := map[string]int{}
	out := make([]subEntry, 0, len(raw))
	for _, e := range raw {
		name := fmt.Sprintf("%s - %s - %s", title, e.node.Name, e.ib.Name)
		seen[name]++
		if c := seen[name]; c > 1 {
			name = fmt.Sprintf("%s (%d)", name, c)
		}
		e.name = name
		out = append(out, e)
	}
	return out
}

// ---------- share links ----------

func qesc(s string) string { return url.PathEscape(s) }

func linkVLESSScheme(e subEntry, u *User) string {
	ib := e.ib
	v := url.Values{}
	if ib.Encryption != "" {
		v.Set("encryption", ib.Encryption)
	} else {
		v.Set("encryption", "none")
	}
	netw := e.network()
	v.Set("type", netw)
	sec := ib.Security
	if sec == "" {
		sec = "none"
	}
	v.Set("security", sec)
	if ib.Flow != "" && netw == "tcp" {
		v.Set("flow", ib.Flow)
	}
	switch sec {
	case "reality":
		v.Set("pbk", ib.RealityPublicKey)
		v.Set("sid", ib.RealityShortID)
		v.Set("fp", "chrome")
		v.Set("sni", e.sni())
		v.Set("spx", "/")
	case "tls":
		v.Set("sni", e.sni())
		v.Set("fp", "chrome")
		if e.insecure() {
			v.Set("allowInsecure", "1")
		}
	}
	switch netw {
	case "ws", "httpupgrade", "http", "xhttp":
		v.Set("path", pathOr(ib.Path, "/"))
		if ib.Host != "" {
			v.Set("host", ib.Host)
		}
		if netw == "httpupgrade" {
			v.Set("type", "httpupgrade")
		}
	}
	switch netw {
	case "grpc":
		svc := ib.ServiceName
		if svc == "" {
			svc = "grpc"
		}
		v.Set("serviceName", svc)
		v.Set("mode", "gun")
		v.Set("authority", e.sni())
	}
	if netw == "xhttp" {
		v.Set("mode", "auto")
	}
	return fmt.Sprintf("vless://%s@%s:%d?%s#%s", u.UUID, nodeHost(e.node.Address), ib.Port, v.Encode(), qesc(e.name))
}

func linkVMess(e subEntry, u *User) string {
	ib := e.ib
	netw := e.network()
	obj := map[string]any{
		"v": "2", "ps": e.name, "add": e.node.Address, "port": strconv.Itoa(ib.Port),
		"id": u.UUID, "aid": "0", "scy": "auto", "type": "none", "net": netw,
		"host": ib.Host, "path": "", "tls": "", "sni": "", "alpn": "",
	}
	switch netw {
	case "ws", "httpupgrade", "http", "xhttp":
		obj["path"] = pathOr(ib.Path, "/")
	case "grpc":
		svc := ib.ServiceName
		if svc == "" {
			svc = "grpc"
		}
		obj["path"] = svc
	}
	if ib.Security == "tls" {
		obj["tls"] = "tls"
		obj["sni"] = e.sni()
	}
	b, _ := json.Marshal(obj)
	return "vmess://" + base64.StdEncoding.EncodeToString(b)
}

func linkTrojan(e subEntry, u *User) string {
	ib := e.ib
	v := url.Values{}
	netw := e.network()
	v.Set("type", netw)
	if ib.Security == "reality" {
		v.Set("security", "reality")
		v.Set("pbk", ib.RealityPublicKey)
		v.Set("sid", ib.RealityShortID)
		v.Set("fp", "chrome")
		v.Set("sni", e.sni())
		v.Set("spx", "/")
	} else {
		v.Set("security", "tls")
		v.Set("sni", e.sni())
		if e.insecure() {
			v.Set("allowInsecure", "1")
		}
	}
	switch netw {
	case "ws", "httpupgrade", "xhttp":
		v.Set("path", pathOr(ib.Path, "/"))
		if ib.Host != "" {
			v.Set("host", ib.Host)
		}
	case "grpc":
		svc := ib.ServiceName
		if svc == "" {
			svc = "grpc"
		}
		v.Set("serviceName", svc)
		v.Set("mode", "gun")
	}
	return fmt.Sprintf("trojan://%s@%s:%d?%s#%s", url.QueryEscape(u.Password), nodeHost(e.node.Address), ib.Port, v.Encode(), qesc(e.name))
}

func linkShadowsocks(e subEntry, u *User) string {
	method := e.ssMethod()
	userinfo := base64.RawURLEncoding.EncodeToString([]byte(method + ":" + e.ssPassword(u)))
	return fmt.Sprintf("ss://%s@%s:%d#%s", userinfo, nodeHost(e.node.Address), e.ib.Port, qesc(e.name))
}

func linkHysteria(e subEntry, u *User) string {
	ib := e.ib
	v := url.Values{}
	v.Set("protocol", "udp")
	v.Set("auth", u.Password)
	v.Set("peer", e.sni())
	v.Set("upmbps", strconv.Itoa(maxInt(ib.UpMbps, 100)))
	v.Set("downmbps", strconv.Itoa(maxInt(ib.DownMbps, 100)))
	if ib.ObfsPassword != "" {
		v.Set("obfs", "xplus")
		v.Set("obfsParam", ib.ObfsPassword)
	}
	v.Set("insecure", "1")
	v.Set("alpn", "hysteria")
	return fmt.Sprintf("hysteria://%s:%d?%s#%s", nodeHost(e.node.Address), ib.Port, v.Encode(), qesc(e.name))
}

func linkHysteria2(e subEntry, u *User) string {
	ib := e.ib
	v := url.Values{}
	v.Set("sni", e.sni())
	if e.insecure() {
		v.Set("insecure", "1")
	}
	if t, p := e.obfsHysteria2(); t != "" {
		v.Set("obfs", t)
		v.Set("obfs-password", p)
	}
	return fmt.Sprintf("hysteria2://%s@%s:%d?%s#%s", url.QueryEscape(u.Password), nodeHost(e.node.Address), ib.Port, v.Encode(), qesc(e.name))
}

func linkTUIC(e subEntry, u *User) string {
	ib := e.ib
	v := url.Values{}
	cc := ib.CongestionControl
	if cc == "" {
		cc = "bbr"
	}
	v.Set("congestion_control", cc)
	v.Set("udp_relay_mode", "native")
	v.Set("alpn", "h3")
	v.Set("sni", e.sni())
	if e.insecure() {
		v.Set("allow_insecure", "1")
	}
	return fmt.Sprintf("tuic://%s:%s@%s:%d?%s#%s", u.UUID, url.QueryEscape(u.Password), nodeHost(e.node.Address), ib.Port, v.Encode(), qesc(e.name))
}

func linkNaive(e subEntry, u *User) string {
	scheme := "naive+https"
	if e.ib.NaiveUDP {
		scheme = "naive+quic"
	}
	return fmt.Sprintf("%s://%s:%s@%s:%d#%s", scheme, url.QueryEscape(u.UUID), url.QueryEscape(u.Password), nodeHost(e.node.Address), e.ib.Port, qesc(e.name))
}

func linkSOCKS(e subEntry, u *User) string {
	ui := base64.RawURLEncoding.EncodeToString([]byte(u.UUID + ":" + u.Password))
	return fmt.Sprintf("socks://%s@%s:%d#%s", ui, nodeHost(e.node.Address), e.ib.Port, qesc(e.name))
}

func linkMTProxy(e subEntry) string {
	secret := mtgSecret(e.ib)
	return fmt.Sprintf("tg://proxy?server=%s&port=%d&secret=%s", url.QueryEscape(e.node.Address), e.ib.Port, url.QueryEscape(secret))
}

func linkAnyTLS(e subEntry, u *User) string {
	ib := e.ib
	v := url.Values{}
	v.Set("security", map[bool]string{true: "reality", false: "tls"}[ib.Security == "reality"])
	v.Set("sni", e.sni())
	v.Set("fp", "chrome")
	if ib.Security == "reality" {
		v.Set("pbk", ib.RealityPublicKey)
		v.Set("sid", ib.RealityShortID)
		v.Set("spx", "/")
	} else if e.insecure() {
		v.Set("insecure", "1")
		v.Set("allowInsecure", "1")
	}
	return fmt.Sprintf("anytls://%s@%s:%d?%s#%s", url.QueryEscape(u.Password), nodeHost(e.node.Address), ib.Port, v.Encode(), qesc(e.name))
}

// linkFor returns the share link for an entry, or "" when the protocol has none.
func linkFor(e subEntry, u *User) string {
	// VLESS Encryption links carry an encryption string normal clients cannot parse.
	switch e.ib.Protocol {
	case "vless":
		return linkVLESSScheme(e, u)
	case "vmess":
		return linkVMess(e, u)
	case "trojan":
		return linkTrojan(e, u)
	case "shadowsocks":
		return linkShadowsocks(e, u)
	case "hysteria":
		return linkHysteria(e, u)
	case "hysteria2":
		return linkHysteria2(e, u)
	case "tuic":
		return linkTUIC(e, u)
	case "naive":
		return linkNaive(e, u)
	case "anytls":
		return linkAnyTLS(e, u)
	case "socks":
		return linkSOCKS(e, u)
	case "mtproxy":
		return linkMTProxy(e)
	}
	return ""
}

func renderLinks(st *State, u *User) string {
	var sb strings.Builder
	for _, e := range buildEntries(st, u) {
		if l := linkFor(e, u); l != "" {
			sb.WriteString(l)
			sb.WriteString("\n")
		}
	}
	return sb.String()
}

func renderBase64(st *State, u *User) string {
	return base64.StdEncoding.EncodeToString([]byte(renderLinks(st, u)))
}

// ---------- WireGuard / OpenVPN files ----------

func renderWireGuardConf(st *State, u *User) string {
	var sb strings.Builder
	for _, e := range buildEntries(st, u) {
		if e.ib.Protocol != "wireguard" {
			continue
		}
		oct2 := 64 + int(e.node.ID%60)
		oct3 := int(e.ib.ID%250) + 1
		oct4 := int(u.ID%250) + 2
		upriv, _ := userWGKeys(u)
		_, spub := serverWGKeys(e.ib)
		sb.WriteString("# " + e.name + "\n")
		sb.WriteString("[Interface]\n")
		sb.WriteString("PrivateKey = " + upriv + "\n")
		sb.WriteString(fmt.Sprintf("Address = 10.%d.%d.%d/32\n", oct2, oct3, oct4))
		sb.WriteString("DNS = 1.1.1.1, 1.0.0.1\nMTU = 1420\n\n")
		sb.WriteString("[Peer]\n")
		sb.WriteString("PublicKey = " + spub + "\n")
		sb.WriteString(fmt.Sprintf("Endpoint = %s:%d\n", nodeHost(e.node.Address), e.ib.Port))
		sb.WriteString("AllowedIPs = 0.0.0.0/0, ::/0\nPersistentKeepalive = 25\n\n")
	}
	return sb.String()
}

func renderOpenVPNConf(st *State, u *User) string {
	var sb strings.Builder
	for _, e := range buildEntries(st, u) {
		if e.ib.Protocol != "openvpn" {
			continue
		}
		cert := certForInbound(st, e.ib)
		proto := "udp"
		if e.ib.Network == "tcp" {
			proto = "tcp"
		}
		sb.WriteString("# " + e.name + "\n")
		sb.WriteString("client\ndev tun\nproto " + proto + "\n")
		sb.WriteString(fmt.Sprintf("remote %s %d\n", e.node.Address, e.ib.Port))
		sb.WriteString("resolv-retry infinite\nnobind\npersist-key\npersist-tun\nremote-cert-tls server\nverb 3\n")
		sb.WriteString("auth-user-pass\n")
		if cert != nil {
			sb.WriteString("<ca>\n" + strings.TrimSpace(cert.CertPEM) + "\n</ca>\n")
		}
		sb.WriteString(fmt.Sprintf("<auth-user-pass>\n%s\n%s\n</auth-user-pass>\n\n", u.Login(), u.Password))
	}
	return sb.String()
}

// ---------- Clash / mihomo YAML ----------

func yq(s string) string { return strconv.Quote(s) }

func clashProxy(sb *strings.Builder, e subEntry, u *User) bool {
	ib := e.ib
	head := func(typ string) {
		sb.WriteString("  - name: " + yq(e.name) + "\n")
		sb.WriteString("    type: " + typ + "\n")
		sb.WriteString("    server: " + yq(e.node.Address) + "\n")
		sb.WriteString("    port: " + strconv.Itoa(ib.Port) + "\n")
	}
	netw := e.network()
	writeNetOpts := func() {
		switch netw {
		case "ws":
			sb.WriteString("    ws-opts:\n      path: " + yq(pathOr(ib.Path, "/")) + "\n")
			if ib.Host != "" {
				sb.WriteString("      headers:\n        Host: " + yq(ib.Host) + "\n")
			}
		case "httpupgrade":
			sb.WriteString("    network: ws\n    v2ray-http-upgrade: true\n")
			sb.WriteString("    ws-opts:\n      path: " + yq(pathOr(ib.Path, "/")) + "\n")
			if ib.Host != "" {
				sb.WriteString("      headers:\n        Host: " + yq(ib.Host) + "\n")
			}
		case "grpc":
			svc := ib.ServiceName
			if svc == "" {
				svc = "grpc"
			}
			sb.WriteString("    network: grpc\n    grpc-opts:\n      grpc-service-name: " + yq(svc) + "\n")
		case "http":
			sb.WriteString("    network: http\n    http-opts:\n      path:\n        - " + yq(pathOr(ib.Path, "/")) + "\n")
			if ib.Host != "" {
				sb.WriteString("      headers:\n        Host:\n          - " + yq(ib.Host) + "\n")
			}
		case "xhttp":
			sb.WriteString("    network: xhttp\n    xhttp-opts:\n      path: " + yq(pathOr(ib.Path, "/")) + "\n      mode: auto\n")
			if ib.Host != "" {
				sb.WriteString("      host: " + yq(ib.Host) + "\n")
			}
		case "quic":
			sb.WriteString("    network: quic\n")
		case "tcp":
			if ib.Protocol != "hysteria" && ib.Protocol != "hysteria2" && ib.Protocol != "tuic" && ib.Protocol != "wireguard" && ib.Protocol != "ssh" && ib.Protocol != "socks" && ib.Protocol != "mieru" && ib.Protocol != "naive" && ib.Protocol != "openvpn" {
				sb.WriteString("    network: tcp\n")
			}
		}
	}

	switch ib.Protocol {
	case "vless":
		if ib.Encryption != "" {
			return false
		}
		head("vless")
		sb.WriteString("    uuid: " + yq(u.UUID) + "\n    udp: true\n")
		if ib.Security == "reality" || ib.Security == "tls" {
			sb.WriteString("    tls: true\n    servername: " + yq(e.sni()) + "\n    client-fingerprint: chrome\n")
			if ib.Security == "reality" {
				sb.WriteString("    reality-opts:\n      public-key: " + yq(ib.RealityPublicKey) + "\n      short-id: " + yq(ib.RealityShortID) + "\n")
			} else if e.insecure() {
				sb.WriteString("    skip-cert-verify: true\n")
			}
		}
		if ib.Flow != "" && netw == "tcp" {
			sb.WriteString("    flow: " + ib.Flow + "\n")
		}
		writeNetOpts()

	case "vmess":
		head("vmess")
		sb.WriteString("    uuid: " + yq(u.UUID) + "\n    alterId: 0\n    cipher: auto\n    udp: true\n")
		if ib.Security == "tls" {
			sb.WriteString("    tls: true\n    servername: " + yq(e.sni()) + "\n")
			if e.insecure() {
				sb.WriteString("    skip-cert-verify: true\n")
			}
		}
		writeNetOpts()

	case "trojan":
		head("trojan")
		sb.WriteString("    password: " + yq(u.Password) + "\n    udp: true\n    sni: " + yq(e.sni()) + "\n    client-fingerprint: chrome\n")
		if ib.Security == "reality" {
			sb.WriteString("    reality-opts:\n      public-key: " + yq(ib.RealityPublicKey) + "\n      short-id: " + yq(ib.RealityShortID) + "\n")
		} else if e.insecure() {
			sb.WriteString("    skip-cert-verify: true\n")
		}
		if netw != "tcp" {
			writeNetOpts()
		}

	case "shadowsocks":
		head("ss")
		sb.WriteString("    cipher: " + e.ssMethod() + "\n    password: " + yq(e.ssPassword(u)) + "\n    udp: true\n")

	case "shadowtls":
		hs := ib.HandshakeServer
		if hs == "" {
			hs = "www.microsoft.com"
		}
		hp := ib.HandshakePort
		if hp == 0 {
			hp = 443
		}
		head("ss")
		sb.WriteString("    cipher: chacha20-ietf-poly1305\n    password: " + yq(u.Password) + "\n    udp: true\n")
		sb.WriteString("    plugin: shadow-tls\n    plugin-opts:\n      host: " + yq(hs) + "\n      port: " + strconv.Itoa(hp) + "\n      version: 3\n      password: " + yq(u.Password) + "\n")

	case "hysteria":
		head("hysteria")
		sb.WriteString("    auth-str: " + yq(u.Password) + "\n    up: " + yq(fmt.Sprintf("%d Mbps", maxInt(ib.UpMbps, 100))) + "\n    down: " + yq(fmt.Sprintf("%d Mbps", maxInt(ib.DownMbps, 100))) + "\n")
		if ib.ObfsPassword != "" {
			sb.WriteString("    obfs: " + yq(ib.ObfsPassword) + "\n")
		}
		sb.WriteString("    sni: " + yq(e.sni()) + "\n    skip-cert-verify: true\n    protocol: udp\n")

	case "hysteria2":
		head("hysteria2")
		sb.WriteString("    password: " + yq(u.Password) + "\n    up: " + yq(fmt.Sprintf("%d Mbps", maxInt(ib.UpMbps, 100))) + "\n    down: " + yq(fmt.Sprintf("%d Mbps", maxInt(ib.DownMbps, 100))) + "\n")
		sb.WriteString("    sni: " + yq(e.sni()) + "\n    skip-cert-verify: true\n")
		if t, p := e.obfsHysteria2(); t != "" {
			sb.WriteString("    obfs: " + t + "\n    obfs-password: " + yq(p) + "\n")
		}

	case "tuic":
		head("tuic")
		cc := ib.CongestionControl
		if cc == "" {
			cc = "bbr"
		}
		sb.WriteString("    uuid: " + yq(u.UUID) + "\n    password: " + yq(u.Password) + "\n    sni: " + yq(e.sni()) + "\n    alpn:\n      - h3\n    congestion-controller: " + cc + "\n    udp-relay-mode: native\n    skip-cert-verify: true\n")

	case "anytls":
		head("anytls")
		sb.WriteString("    password: " + yq(u.Password) + "\n    sni: " + yq(e.sni()) + "\n    client-fingerprint: chrome\n    udp: true\n")
		if ib.Security == "reality" {
			sb.WriteString("    reality-opts:\n      public-key: " + yq(ib.RealityPublicKey) + "\n      short-id: " + yq(ib.RealityShortID) + "\n")
		} else if e.insecure() {
			sb.WriteString("    skip-cert-verify: true\n")
		}

	case "socks":
		head("socks5")
		sb.WriteString("    username: " + yq(u.UUID) + "\n    password: " + yq(u.Password) + "\n    udp: true\n")

	case "http":
		head("http")
		sb.WriteString("    username: " + yq(u.UUID) + "\n    password: " + yq(u.Password) + "\n")
		if ib.Security == "tls" {
			sb.WriteString("    tls: true\n    sni: " + yq(e.sni()) + "\n    skip-cert-verify: true\n")
		}

	case "ssh":
		head("ssh")
		sb.WriteString("    username: " + yq(u.Login()) + "\n    password: " + yq(u.Password) + "\n")

	case "wireguard":
		oct2 := 64 + int(e.node.ID%60)
		oct3 := int(ib.ID%250) + 1
		oct4 := int(u.ID%250) + 2
		upriv, _ := userWGKeys(u)
		_, spub := serverWGKeys(ib)
		head("wireguard")
		sb.WriteString("    ip: " + yq(fmt.Sprintf("10.%d.%d.%d", oct2, oct3, oct4)) + "\n    private-key: " + yq(upriv) + "\n    public-key: " + yq(spub) + "\n    udp: true\n    mtu: 1420\n")

	case "mieru":
		head("mieru")
		transport := "TCP"
		if ib.Network == "udp" {
			transport = "UDP"
		}
		sb.WriteString("    transport: " + transport + "\n    username: " + yq(u.Login()) + "\n    password: " + yq(u.Password) + "\n")

	default:
		return false
	}
	return true
}

func renderClash(st *State, u *User) string {
	entries := buildEntries(st, u)
	var list strings.Builder
	names := make([]string, 0, len(entries))
	for _, e := range entries {
		var one strings.Builder
		if clashProxy(&one, e, u) {
			list.WriteString(one.String())
			names = append(names, e.name)
		}
	}
	var sb strings.Builder
	sb.WriteString("mixed-port: 7890\nallow-lan: false\nmode: rule\nlog-level: info\nipv6: true\n")
	sb.WriteString("proxies:\n")
	if len(names) == 0 {
		sb.WriteString("  []\n")
	} else {
		sb.WriteString(list.String())
	}
	sb.WriteString("proxy-groups:\n  - name: \"SpeedVPN\"\n    type: select\n    proxies:\n")
	if len(names) == 0 {
		sb.WriteString("      - DIRECT\n")
	}
	for _, n := range names {
		sb.WriteString("      - " + yq(n) + "\n")
	}
	sb.WriteString("rules:\n  - GEOIP,IR,DIRECT\n  - GEOIP,LAN,DIRECT\n  - MATCH,SpeedVPN\n")
	return sb.String()
}

// ---------- sing-box client config ----------

func sbClientTLS(e subEntry, force bool, alpn []string) map[string]any {
	ib := e.ib
	if !force && ib.Security != "tls" && ib.Security != "reality" {
		return nil
	}
	t := map[string]any{"enabled": true}
	if sni := e.sni(); sni != "" {
		t["server_name"] = sni
	}
	if ib.Security == "reality" {
		t["reality"] = map[string]any{"enabled": true, "public_key": ib.RealityPublicKey, "short_id": ib.RealityShortID}
		t["utls"] = map[string]any{"enabled": true, "fingerprint": "chrome"}
	} else if e.insecure() {
		t["insecure"] = true
	}
	if len(alpn) > 0 {
		t["alpn"] = alpn
	}
	return t
}

// sbClientOutbounds returns the sing-box outbounds for an entry and the tag
// that should be listed in the selector ("" when unsupported).
func sbClientOutbounds(st *State, e subEntry, u *User) ([]any, string) {
	ib := e.ib
	tag := e.name
	netw := e.network()
	server := e.node.Address
	port := ib.Port
	transport := func() map[string]any {
		if netw == "tcp" {
			return nil
		}
		return sbTransport(ib)
	}
	switch ib.Protocol {
	case "vless":
		if ib.Encryption != "" {
			return nil, ""
		}
		m := map[string]any{"type": "vless", "tag": tag, "server": server, "server_port": port, "uuid": u.UUID}
		if ib.Flow != "" && netw == "tcp" {
			m["flow"] = ib.Flow
		}
		if tr := transport(); tr != nil {
			m["transport"] = tr
		}
		if t := sbClientTLS(e, false, nil); t != nil {
			m["tls"] = t
		}
		return []any{m}, tag

	case "vmess":
		m := map[string]any{"type": "vmess", "tag": tag, "server": server, "server_port": port, "uuid": u.UUID, "security": "auto", "alter_id": 0}
		if tr := transport(); tr != nil {
			m["transport"] = tr
		}
		if t := sbClientTLS(e, false, nil); t != nil {
			m["tls"] = t
		}
		return []any{m}, tag

	case "trojan":
		m := map[string]any{"type": "trojan", "tag": tag, "server": server, "server_port": port, "password": u.Password}
		if tr := transport(); tr != nil {
			m["transport"] = tr
		}
		t := sbClientTLS(e, true, nil)
		if ib.Security != "reality" {
			t["utls"] = map[string]any{"enabled": true, "fingerprint": "chrome"}
		}
		m["tls"] = t
		return []any{m}, tag

	case "shadowsocks":
		return []any{map[string]any{
			"type": "shadowsocks", "tag": tag, "server": server, "server_port": port,
			"method": e.ssMethod(), "password": e.ssPassword(u),
		}}, tag

	case "shadowtls":
		hs := ib.HandshakeServer
		if hs == "" {
			hs = "www.microsoft.com"
		}
		hp := ib.HandshakePort
		if hp == 0 {
			hp = 443
		}
		stTag := tag + " (ShadowTLS)"
		st := map[string]any{
			"type": "shadowtls", "tag": stTag, "server": server, "server_port": port, "version": 3, "password": u.Password,
			"tls": map[string]any{"enabled": true, "server_name": hs, "insecure": true},
		}
		ss := map[string]any{
			"type": "shadowsocks", "tag": tag, "server": server, "server_port": port,
			"method": "chacha20-ietf-poly1305", "password": u.Password, "detour": stTag,
		}
		return []any{st, ss}, tag

	case "hysteria":
		m := map[string]any{
			"type": "hysteria", "tag": tag, "server": server, "server_port": port,
			"auth_str": u.Password, "up_mbps": maxInt(ib.UpMbps, 100), "down_mbps": maxInt(ib.DownMbps, 100),
		}
		if ib.ObfsPassword != "" {
			m["obfs"] = ib.ObfsPassword
		}
		m["tls"] = sbClientTLS(e, true, []string{"hysteria"})
		return []any{m}, tag

	case "hysteria2":
		m := map[string]any{"type": "hysteria2", "tag": tag, "server": server, "server_port": port, "password": u.Password}
		if t, p := e.obfsHysteria2(); t != "" {
			m["obfs"] = map[string]any{"type": t, "password": p}
		}
		m["tls"] = sbClientTLS(e, true, []string{"h3"})
		return []any{m}, tag

	case "tuic":
		cc := ib.CongestionControl
		if cc == "" {
			cc = "bbr"
		}
		m := map[string]any{
			"type": "tuic", "tag": tag, "server": server, "server_port": port,
			"uuid": u.UUID, "password": u.Password, "congestion_control": cc, "udp_relay_mode": "native",
			"tls": sbClientTLS(e, true, []string{"h3"}),
		}
		return []any{m}, tag

	case "naive":
		// The naive outbound rejects "insecure"; pin the server certificate instead.
		tls := map[string]any{"enabled": true, "server_name": e.sni()}
		if cert := certForInbound(st, ib); cert != nil && cert.CertPEM != "" {
			tls["certificate"] = []string{cert.CertPEM}
		}
		if !e.insecure() && ib.Security != "tls" {
			tls = nil
		}
		m := map[string]any{
			"type": "naive", "tag": tag, "server": server, "server_port": port,
			"username": u.UUID, "password": u.Password,
		}
		if tls != nil {
			m["tls"] = tls
		}
		if ib.NaiveUDP {
			m["quic"] = true
		}
		return []any{m}, tag

	case "anytls":
		m := map[string]any{"type": "anytls", "tag": tag, "server": server, "server_port": port, "password": u.Password}
		m["tls"] = sbClientTLS(e, true, nil)
		return []any{m}, tag

	case "snell":
		ver := 4
		if ib.SnellVersion == 6 {
			ver = 6
		}
		m := map[string]any{
			"type": "snell", "tag": tag, "server": server, "server_port": port,
			"version": ver, "psk": ib.Key, "userkey": u.Password,
		}
		if ver == 6 {
			mode := "default"
			if ib.ObfsType == "unshaped" || ib.ObfsType == "unsafe-raw" {
				mode = ib.ObfsType
			}
			m["mode"] = mode
		} else if ib.ObfsType == "http" {
			m["obfs_mode"] = "http"
		}
		return []any{m}, tag

	case "socks":
		return []any{map[string]any{
			"type": "socks", "tag": tag, "server": server, "server_port": port, "version": "5",
			"username": u.UUID, "password": u.Password,
		}}, tag

	case "http":
		m := map[string]any{"type": "http", "tag": tag, "server": server, "server_port": port, "username": u.UUID, "password": u.Password}
		if t := sbClientTLS(e, false, nil); t != nil {
			m["tls"] = t
		}
		return []any{m}, tag

	case "ssh":
		return []any{map[string]any{
			"type": "ssh", "tag": tag, "server": server, "server_port": port,
			"user": u.Login(), "password": u.Password,
		}}, tag

	case "wireguard":
		oct2 := 64 + int(e.node.ID%60)
		oct3 := int(ib.ID%250) + 1
		oct4 := int(u.ID%250) + 2
		upriv, _ := userWGKeys(u)
		_, spub := serverWGKeys(ib)
		ep := map[string]any{
			"type": "wireguard", "tag": tag,
			"address":     []string{fmt.Sprintf("10.%d.%d.%d/32", oct2, oct3, oct4)},
			"private_key": upriv, "mtu": 1420,
			"peers": []any{map[string]any{
				"address": server, "port": port, "public_key": spub,
				"allowed_ips": []string{"0.0.0.0/0", "::/0"}, "persistent_keepalive_interval": 25,
			}},
		}
		return []any{ep}, tag

	case "openvpn":
		netw := "udp"
		if ib.Network == "tcp" {
			netw = "tcp"
		}
		tls := map[string]any{"server_name": e.sni()}
		if cert := certForInbound(st, ib); cert != nil && cert.CertPEM != "" {
			tls["certificate"] = []string{cert.CertPEM}
		}
		ep := map[string]any{
			"type": "openvpn-client", "tag": tag, "mode": "tls",
			"server": server, "server_port": port, "network": netw,
			"username": u.Login(), "password": u.Password,
			"tls": tls,
		}
		return []any{ep}, tag

	case "openconnect":
		tls := map[string]any{"server_name": e.sni()}
		if cert := certForInbound(st, ib); cert != nil && cert.CertPEM != "" {
			tls["certificate_authority"] = []string{cert.CertPEM}
		}
		ep := map[string]any{
			"type": "openconnect", "tag": tag,
			"server":   fmt.Sprintf("https://%s:%d", server, port),
			"flavor":   "anyconnect",
			"username": u.Login(), "password": u.Password,
			"tls": tls,
		}
		return []any{ep}, tag
	}
	return nil, ""
}

func renderSingBox(st *State, u *User) string {
	entries := buildEntries(st, u)
	outbounds := make([]any, 0, len(entries)+2)
	endpoints := make([]any, 0)
	tags := make([]string, 0, len(entries))
	for _, e := range entries {
		obs, tag := sbClientOutbounds(st, e, u)
		if tag == "" || len(obs) == 0 {
			continue
		}
		switch e.ib.Protocol {
		case "wireguard", "openvpn", "openconnect":
			endpoints = append(endpoints, obs[0])
		default:
			outbounds = append(outbounds, obs...)
		}
		tags = append(tags, tag)
	}
	final := "direct"
	if len(tags) > 0 {
		outbounds = append(outbounds, map[string]any{
			"type": "selector", "tag": "proxy", "outbounds": tags, "default": tags[0],
		})
		final = "proxy"
	}
	outbounds = append(outbounds, map[string]any{"type": "direct", "tag": "direct"})
	cfg := map[string]any{
		"log": map[string]any{"level": "info"},
		"inbounds": []any{
			map[string]any{"type": "mixed", "tag": "mixed-in", "listen": "127.0.0.1", "listen_port": 2080},
		},
		"outbounds": outbounds,
		"route": map[string]any{
			"final":                 final,
			"auto_detect_interface": true,
		},
	}
	if len(endpoints) > 0 {
		cfg["endpoints"] = endpoints
	}
	b, _ := json.MarshalIndent(cfg, "", "  ")
	return string(b)
}

// ---------- Xray client config ----------

// certDERHash returns the hex SHA-256 of the certificate DER bytes, as
// expected by Xray's pinnedPeerCertSha256 TLS option.
func certDERHash(c *Certificate) string {
	if c == nil || c.CertPEM == "" {
		return ""
	}
	block, _ := pem.Decode([]byte(c.CertPEM))
	if block == nil {
		return ""
	}
	sum := sha256.Sum256(block.Bytes)
	return hex.EncodeToString(sum[:])
}

func xrayStreamSettings(e subEntry) map[string]any {
	ib := e.ib
	netw := e.network()
	sni := e.sni()
	stream := map[string]any{"network": netw}
	switch ib.Security {
	case "reality":
		stream["security"] = "reality"
		stream["realitySettings"] = map[string]any{
			"serverName": sni, "fingerprint": "chrome", "publicKey": ib.RealityPublicKey, "shortId": ib.RealityShortID, "spiderX": "/",
		}
	case "tls":
		stream["security"] = "tls"
		ts := map[string]any{"serverName": sni}
		if e.insecure() {
			// Xray 26.x removed allowInsecure; pin the self-signed certificate (SPKI-less, DER SHA-256).
			if pin := certDERHash(e.cert); pin != "" {
				ts["pinnedPeerCertSha256"] = pin
			} else {
				ts["verifyPeerCertByName"] = sni
			}
		}
		stream["tlsSettings"] = ts
	default:
		stream["security"] = "none"
	}
	path := pathOr(ib.Path, "/")
	switch netw {
	case "xhttp":
		xs := map[string]any{"path": path, "mode": "auto"}
		if ib.Host != "" {
			xs["host"] = ib.Host
		}
		stream["xhttpSettings"] = xs
	case "ws":
		ws := map[string]any{"path": path}
		if ib.Host != "" {
			ws["host"] = ib.Host
		}
		stream["wsSettings"] = ws
	case "httpupgrade":
		hu := map[string]any{"path": path}
		if ib.Host != "" {
			hu["host"] = ib.Host
		}
		stream["httpupgradeSettings"] = hu
	case "grpc":
		svc := ib.ServiceName
		if svc == "" {
			svc = "grpc"
		}
		stream["grpcSettings"] = map[string]any{"serviceName": svc}
	case "http":
		hs := map[string]any{"path": path}
		if ib.Host != "" {
			hs["host"] = []string{ib.Host}
		}
		stream["httpSettings"] = hs
	}
	return stream
}

func xrayOutbound(e subEntry, u *User) map[string]any {
	ib := e.ib
	tag := e.name
	addr, port := e.node.Address, ib.Port
	switch ib.Protocol {
	case "vless":
		if ib.Security != "tls" && ib.Security != "reality" && ib.Encryption == "" {
			return nil
		}
		user := map[string]any{"id": u.UUID, "encryption": "none"}
		if ib.Encryption != "" {
			user["encryption"] = ib.Encryption
		}
		if ib.Flow != "" && e.network() == "tcp" {
			user["flow"] = ib.Flow
		}
		return map[string]any{
			"tag": tag, "protocol": "vless",
			"settings":       map[string]any{"vnext": []any{map[string]any{"address": addr, "port": port, "users": []any{user}}}},
			"streamSettings": xrayStreamSettings(e),
		}
	case "vmess":
		return map[string]any{
			"tag": tag, "protocol": "vmess",
			"settings":       map[string]any{"vnext": []any{map[string]any{"address": addr, "port": port, "users": []any{map[string]any{"id": u.UUID, "alterId": 0, "security": "auto"}}}}},
			"streamSettings": xrayStreamSettings(e),
		}
	case "trojan":
		return map[string]any{
			"tag": tag, "protocol": "trojan",
			"settings":       map[string]any{"servers": []any{map[string]any{"address": addr, "port": port, "password": u.Password}}},
			"streamSettings": xrayStreamSettings(e),
		}
	case "shadowsocks":
		return map[string]any{
			"tag": tag, "protocol": "shadowsocks",
			"settings": map[string]any{"servers": []any{map[string]any{"address": addr, "port": port, "method": e.ssMethod(), "password": e.ssPassword(u)}}},
		}
	case "socks":
		return map[string]any{
			"tag": tag, "protocol": "socks",
			"settings": map[string]any{"servers": []any{map[string]any{"address": addr, "port": port, "users": []any{map[string]any{"user": u.UUID, "pass": u.Password}}}}},
		}
	case "http":
		ob := map[string]any{
			"tag": tag, "protocol": "http",
			"settings": map[string]any{"servers": []any{map[string]any{"address": addr, "port": port, "users": []any{map[string]any{"user": u.UUID, "pass": u.Password}}}}},
		}
		if ib.Security == "tls" {
			ob["streamSettings"] = xrayStreamSettings(e)
		}
		return ob
	case "wireguard":
		oct2 := 64 + int(e.node.ID%60)
		oct3 := int(ib.ID%250) + 1
		oct4 := int(u.ID%250) + 2
		upriv, _ := userWGKeys(u)
		_, spub := serverWGKeys(ib)
		return map[string]any{
			"tag": tag, "protocol": "wireguard",
			"settings": map[string]any{
				"secretKey": upriv,
				"address":   []string{fmt.Sprintf("10.%d.%d.%d/32", oct2, oct3, oct4)},
				"peers": []any{map[string]any{
					"publicKey": spub, "endpoint": fmt.Sprintf("%s:%d", nodeHost(addr), port),
					"allowedIPs": []string{"0.0.0.0/0", "::/0"}, "keepAlive": 25,
				}},
				"mtu": 1420,
			},
		}
	}
	return nil
}

func renderXray(st *State, u *User) string {
	entries := buildEntries(st, u)
	outbounds := make([]any, 0, len(entries)+1)
	for _, e := range entries {
		if ob := xrayOutbound(e, u); ob != nil {
			outbounds = append(outbounds, ob)
		}
	}
	outbounds = append(outbounds, map[string]any{"tag": "direct", "protocol": "freedom"})
	cfg := map[string]any{
		"log": map[string]any{"loglevel": "warning"},
		"inbounds": []any{
			map[string]any{"tag": "socks-in", "listen": "127.0.0.1", "port": 10808, "protocol": "socks", "settings": map[string]any{"auth": "noauth", "udp": true}},
		},
		"outbounds": outbounds,
		"routing": map[string]any{
			"domainStrategy": "AsIs",
			"rules": []any{
				map[string]any{"type": "field", "ip": []string{"geoip:private"}, "outboundTag": "direct"},
			},
		},
	}
	b, _ := json.MarshalIndent(cfg, "", "  ")
	return string(b)
}

// ---------- dispatcher ----------

func renderSubscription(format string, st *State, u *User) (body string, contentType string) {
	switch format {
	case fmtClash:
		return renderClash(st, u), "text/yaml; charset=utf-8"
	case fmtSingBox:
		return renderSingBox(st, u), "application/json; charset=utf-8"
	case fmtXray:
		return renderXray(st, u), "application/json; charset=utf-8"
	case fmtLinks:
		return renderLinks(st, u), "text/plain; charset=utf-8"
	case fmtWireGuard:
		return renderWireGuardConf(st, u), "text/plain; charset=utf-8"
	case fmtOpenVPN:
		return renderOpenVPNConf(st, u), "text/plain; charset=utf-8"
	default:
		return renderBase64(st, u), "text/plain; charset=utf-8"
	}
}

func detectFormat(ua string) string {
	l := strings.ToLower(ua)
	switch {
	case strings.Contains(l, "clash"), strings.Contains(l, "mihomo"), strings.Contains(l, "stash"):
		return fmtClash
	case strings.Contains(l, "sing-box"), strings.Contains(l, "singbox"):
		return fmtSingBox
	case strings.Contains(l, "xray"), strings.Contains(l, "v2rayn"), strings.Contains(l, "v2rayng"), strings.Contains(l, "nekobox"):
		return fmtXray
	case strings.Contains(l, "wireguard"):
		return fmtWireGuard
	case strings.Contains(l, "openvpn"):
		return fmtOpenVPN
	}
	return ""
}

func maxInt(a, b int) int {
	if a > b {
		return a
	}
	return b
}

// sortedStrings is a small helper for deterministic output in tests.
func sortedStrings(in []string) []string {
	out := append([]string(nil), in...)
	sort.Strings(out)
	return out
}
