package main

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"strings"
)

// ---------- node desired-state types (sent to the node agent) ----------

type fileSpec struct {
	Path    string `json:"path"`
	Content string `json:"content"`
	Mode    int    `json:"mode,omitempty"`
}

type coreConfig struct {
	Enabled bool            `json:"enabled"`
	Hash    string          `json:"hash"`
	Config  json.RawMessage `json:"config,omitempty"`
	Files   []fileSpec      `json:"files,omitempty"`
}

type daemonConfig struct {
	Name     string     `json:"name"`
	Unit     string     `json:"unit"`
	UnitFile string     `json:"unit_file,omitempty"`
	Files    []fileSpec `json:"files,omitempty"`
	Binary   string     `json:"binary,omitempty"`
	Hash     string     `json:"hash"`
}

type tunnelConfig struct {
	ID         int64  `json:"id"`
	Name       string `json:"name"`
	Hash       string `json:"hash"`
	Network    string `json:"network"` // tcp | udp | both
	Ports      []int  `json:"ports"`
	TargetHost string `json:"target_host"`
	TargetPort int    `json:"target_port"`
}

type sshUser struct {
	Name     string `json:"name"`
	Password string `json:"password"`
	UUID     string `json:"uuid"`
}

type sshInbound struct {
	Tag   string    `json:"tag"`
	Port  int       `json:"port"`
	Users []sshUser `json:"users"`
}

type wgPeerMap struct {
	Interface string            `json:"interface"`
	Peers     map[string]string `json:"peers"` // peer public key -> user UUID
}

type nodeConfig struct {
	Hash    string         `json:"hash"`
	SingBox *coreConfig    `json:"singbox,omitempty"`
	Xray    *coreConfig    `json:"xray,omitempty"`
	Daemons []daemonConfig `json:"daemons,omitempty"`
	SSH     []sshInbound   `json:"ssh,omitempty"`
	Tunnels []tunnelConfig `json:"tunnels,omitempty"`
	WGPeers []wgPeerMap    `json:"wg_peers,omitempty"`
}

// panel-side fixed paths on the node host.
const (
	nodeConfRoot   = "/etc/speedvpn"
	sbConfigPath   = nodeConfRoot + "/sing-box/config.json"
	sbWorkDir      = nodeConfRoot + "/sing-box"
	xrayConfigPath = nodeConfRoot + "/xray/config.json"
	xrayCertDir    = nodeConfRoot + "/xray/certs"
	daemonRoot     = nodeConfRoot + "/daemons"
	wgConfigDir    = "/etc/wireguard"
	systemdUnitDir = "/etc/systemd/system"
	sbStatsListen  = "127.0.0.1:10086"
)

func sha256Hex(b []byte) string {
	sum := sha256.Sum256(b)
	return hex.EncodeToString(sum[:])
}

func jsonHash(v any) string {
	b, _ := json.Marshal(v)
	return sha256Hex(b)
}

// activeNodes returns enabled nodes in creation order.
func activeNodes(st *State) []*Node {
	out := make([]*Node, 0, len(st.Nodes))
	for _, n := range st.Nodes {
		if n.Enabled {
			out = append(out, n)
		}
	}
	return out
}

func activeUsers(st *State, now int64) []*User {
	out := make([]*User, 0, len(st.Users))
	for _, u := range st.Users {
		if u.IsActive(now) {
			out = append(out, u)
		}
	}
	return out
}

// activeInbounds returns enabled inbounds on enabled nodes.
func activeInbounds(st *State) []*Inbound {
	out := make([]*Inbound, 0, len(st.Inbounds))
	for _, n := range st.Nodes {
		if !n.Enabled {
			continue
		}
		for _, ib := range st.Inbounds {
			if ib.NodeID == n.ID && ib.Enabled {
				out = append(out, ib)
			}
		}
	}
	return out
}

// ---------- sing-box server config ----------

func sbTag(ib *Inbound) string { return fmt.Sprintf("in-%d", ib.ID) }

func pathOr(p, def string) string {
	if strings.TrimSpace(p) == "" {
		return def
	}
	if !strings.HasPrefix(p, "/") {
		return "/" + p
	}
	return p
}

// certForInbound returns the certificate assigned to an inbound, generating a
// transient self-signed one if the reference is missing.
func certForInbound(st *State, ib *Inbound) *Certificate {
	if ib.CertID != 0 {
		if c := findCert(st, ib.CertID); c != nil && c.CertPEM != "" && c.KeyPEM != "" {
			return c
		}
	}
	domain := ib.SNI
	if domain == "" {
		domain = "speedvpn.local"
	}
	certPEM, keyPEM, nb, na, err := generateSelfSignedCert(domain)
	if err != nil {
		return nil
	}
	return &Certificate{Domain: domain, CertPEM: certPEM, KeyPEM: keyPEM, SelfSigned: true, NotBefore: nb, NotAfter: na}
}

func sbTLS(ib *Inbound, cert *Certificate) map[string]any {
	sni := ib.SNI
	if sni == "" {
		sni = "www.yahoo.com"
	}
	if ib.Security == "reality" {
		target := ib.HandshakeServer
		if target == "" {
			target = sni
		}
		port := ib.HandshakePort
		if port == 0 {
			port = 443
		}
		sid := ib.RealityShortID
		shortIDs := []string{}
		if sid != "" {
			shortIDs = append(shortIDs, sid)
		}
		reality := map[string]any{
			"enabled":     true,
			"handshake":   map[string]any{"server": target, "server_port": port},
			"private_key": ib.RealityPrivateKey,
		}
		if len(shortIDs) > 0 {
			reality["short_id"] = shortIDs
		}
		return map[string]any{"enabled": true, "server_name": sni, "reality": reality}
	}
	t := map[string]any{"enabled": true}
	if cert != nil {
		if cert.CertPEM != "" {
			t["certificate"] = []string{cert.CertPEM}
		}
		if cert.KeyPEM != "" {
			t["key"] = []string{cert.KeyPEM}
		}
	}
	switch ib.Protocol {
	case "hysteria":
		t["alpn"] = []string{"hysteria"}
	case "hysteria2":
		t["alpn"] = []string{"h3"}
	case "tuic":
		t["alpn"] = []string{"h3"}
	case "naive":
		t["alpn"] = []string{"h2", "http/1.1"}
	}
	return t
}

func sbTransport(ib *Inbound) map[string]any {
	path := pathOr(ib.Path, "/")
	switch ib.Network {
	case "ws":
		m := map[string]any{"type": "ws", "path": path}
		if ib.Host != "" {
			m["headers"] = map[string]any{"Host": ib.Host}
		}
		return m
	case "grpc":
		svc := ib.ServiceName
		if svc == "" {
			svc = "grpc"
		}
		return map[string]any{"type": "grpc", "service_name": svc}
	case "httpupgrade":
		m := map[string]any{"type": "httpupgrade", "path": path}
		if ib.Host != "" {
			m["host"] = ib.Host
		}
		return m
	case "http":
		m := map[string]any{"type": "http", "path": path}
		if ib.Host != "" {
			m["host"] = []string{ib.Host}
		}
		return m
	case "quic":
		return map[string]any{"type": "quic"}
	}
	return nil
}

// sbUserID is the identifier each protocol uses to authenticate a user and
// that sing-box puts into stats metadata as the user name.
func sbUserID(u *User) string { return u.UUID }

func sbUsers(ib *Inbound, users []*User) map[string][]map[string]any {
	return map[string][]map[string]any{}
}

// sbInbounds renders the sing-box inbounds for one protocol inbound.
// It returns zero (for unsupported) or more sing-box inbound objects.
func sbInbounds(ib *Inbound, users []*User, cert *Certificate) (out []any, extraTags []string) {
	base := func(typ, tag string, port int) map[string]any {
		return map[string]any{"type": typ, "tag": tag, "listen": "::", "listen_port": port}
	}
	tag := sbTag(ib)
	switch ib.Protocol {
	case "vless":
		m := base("vless", tag, ib.Port)
		list := make([]map[string]any, 0, len(users))
		for _, u := range users {
			c := map[string]any{"name": u.UUID, "uuid": u.UUID}
			if ib.Flow != "" && (ib.Network == "" || ib.Network == "tcp") {
				c["flow"] = ib.Flow
			}
			list = append(list, c)
		}
		m["users"] = list
		if tr := sbTransport(ib); tr != nil {
			m["transport"] = tr
		}
		if ib.Security == "tls" || ib.Security == "reality" {
			m["tls"] = sbTLS(ib, cert)
		}
		return []any{m}, nil

	case "vmess":
		m := base("vmess", tag, ib.Port)
		list := make([]map[string]any, 0, len(users))
		for _, u := range users {
			list = append(list, map[string]any{"name": u.UUID, "uuid": u.UUID})
		}
		m["users"] = list
		if tr := sbTransport(ib); tr != nil {
			m["transport"] = tr
		}
		if ib.Security == "tls" {
			m["tls"] = sbTLS(ib, cert)
		}
		return []any{m}, nil

	case "trojan":
		m := base("trojan", tag, ib.Port)
		list := make([]map[string]any, 0, len(users))
		for _, u := range users {
			list = append(list, map[string]any{"name": u.UUID, "password": u.Password})
		}
		m["users"] = list
		if tr := sbTransport(ib); tr != nil {
			m["transport"] = tr
		}
		m["tls"] = sbTLS(ib, cert)
		return []any{m}, nil

	case "shadowsocks":
		method := ib.SSMethod
		if method == "" {
			method = "chacha20-ietf-poly1305"
		}
		if !isSSMethod(method) {
			method = "chacha20-ietf-poly1305"
		}
		m := base("shadowsocks", tag, ib.Port)
		m["method"] = method
		list := make([]map[string]any, 0, len(users))
		if isSS2022(method) {
			m["password"] = ss2022ServerKey(ib)
			for _, u := range users {
				list = append(list, map[string]any{"name": u.UUID, "password": ssUserKey(method, u)})
			}
		} else {
			for _, u := range users {
				list = append(list, map[string]any{"name": u.UUID, "password": u.Password})
			}
		}
		m["users"] = list
		return []any{m}, nil

	case "hysteria":
		m := base("hysteria", tag, ib.Port)
		up, down := ib.UpMbps, ib.DownMbps
		if up <= 0 {
			up = 100
		}
		if down <= 0 {
			down = 100
		}
		m["up_mbps"] = up
		m["down_mbps"] = down
		if ib.ObfsPassword != "" {
			m["obfs"] = ib.ObfsPassword
		}
		list := make([]map[string]any, 0, len(users))
		for _, u := range users {
			list = append(list, map[string]any{"name": u.UUID, "auth_str": u.Password})
		}
		m["users"] = list
		m["tls"] = sbTLS(ib, cert)
		return []any{m}, nil

	case "hysteria2":
		m := base("hysteria2", tag, ib.Port)
		up, down := ib.UpMbps, ib.DownMbps
		if up <= 0 {
			up = 100
		}
		if down <= 0 {
			down = 100
		}
		m["up_mbps"] = up
		m["down_mbps"] = down
		m["ignore_client_bandwidth"] = true
		if ib.ObfsType != "" && ib.ObfsPassword != "" {
			m["obfs"] = map[string]any{"type": ib.ObfsType, "password": ib.ObfsPassword}
		}
		list := make([]map[string]any, 0, len(users))
		for _, u := range users {
			list = append(list, map[string]any{"name": u.UUID, "password": u.Password})
		}
		m["users"] = list
		m["tls"] = sbTLS(ib, cert)
		return []any{m}, nil

	case "tuic":
		m := base("tuic", tag, ib.Port)
		list := make([]map[string]any, 0, len(users))
		for _, u := range users {
			list = append(list, map[string]any{"name": u.UUID, "uuid": u.UUID, "password": u.Password})
		}
		m["users"] = list
		cc := ib.CongestionControl
		if cc == "" {
			cc = "bbr"
		}
		m["congestion_control"] = cc
		m["tls"] = sbTLS(ib, cert)
		return []any{m}, nil

	case "naive":
		m := base("naive", tag, ib.Port)
		if !ib.NaiveUDP {
			m["network"] = "tcp"
		}
		list := make([]map[string]any, 0, len(users))
		for _, u := range users {
			list = append(list, map[string]any{"username": u.UUID, "password": u.Password})
		}
		m["users"] = list
		if ib.CongestionControl != "" {
			m["quic_congestion_control"] = ib.CongestionControl
		}
		m["tls"] = sbTLS(ib, cert)
		return []any{m}, nil

	case "anytls":
		m := base("anytls", tag, ib.Port)
		list := make([]map[string]any, 0, len(users))
		for _, u := range users {
			list = append(list, map[string]any{"name": u.UUID, "password": u.Password})
		}
		m["users"] = list
		if ib.Security == "reality" {
			m["tls"] = sbTLS(ib, cert)
		} else {
			m["tls"] = sbTLS(ib, cert)
		}
		return []any{m}, nil

	case "shadowtls":
		// Inner Shadowsocks inbound (injectable, receives decrypted streams from ShadowTLS).
		innerTag := tag + "-ss"
		inner := map[string]any{
			"type": "shadowsocks", "tag": innerTag,
			"listen": "127.0.0.1", "listen_port": 20000 + int(ib.ID%20000),
			"method": "chacha20-ietf-poly1305",
		}
		innerUsers := make([]map[string]any, 0, len(users))
		for _, u := range users {
			innerUsers = append(innerUsers, map[string]any{"name": u.UUID, "password": u.Password})
		}
		inner["users"] = innerUsers
		st := base("shadowtls", tag, ib.Port)
		st["version"] = 3
		st["detour"] = innerTag
		stUsers := make([]map[string]any, 0, len(users))
		for _, u := range users {
			stUsers = append(stUsers, map[string]any{"name": u.UUID, "password": u.Password})
		}
		st["users"] = stUsers
		hs := ib.HandshakeServer
		if hs == "" {
			hs = "www.microsoft.com"
		}
		hp := ib.HandshakePort
		if hp == 0 {
			hp = 443
		}
		st["handshake"] = map[string]any{"server": hs, "server_port": hp}
		return []any{inner, st}, []string{tag}

	case "snell":
		m := base("snell", tag, ib.Port)
		ver := ib.SnellVersion
		if ver != 6 {
			ver = 5
		}
		m["version"] = ver
		psk := ib.Key
		if psk == "" {
			psk = "speedvpn-snell-" + itoa(ib.ID)
		}
		m["psk"] = psk
		list := make([]map[string]any, 0, len(users))
		for _, u := range users {
			list = append(list, map[string]any{"name": u.UUID, "userkey": u.Password})
		}
		m["users"] = list
		if ver == 5 {
			mode := "none"
			if ib.ObfsType == "http" {
				mode = "http"
			}
			m["obfs_mode"] = mode
		} else {
			mode := "default"
			switch ib.ObfsType {
			case "unshaped", "unsafe-raw":
				mode = ib.ObfsType
			}
			m["mode"] = mode
		}
		return []any{m}, nil

	case "socks":
		m := base("socks", tag, ib.Port)
		list := make([]map[string]any, 0, len(users))
		for _, u := range users {
			list = append(list, map[string]any{"username": u.UUID, "password": u.Password})
		}
		m["users"] = list
		return []any{m}, nil

	case "http":
		m := base("http", tag, ib.Port)
		list := make([]map[string]any, 0, len(users))
		for _, u := range users {
			list = append(list, map[string]any{"username": u.UUID, "password": u.Password})
		}
		m["users"] = list
		if ib.Security == "tls" || ib.Security == "reality" {
			m["tls"] = sbTLS(ib, cert)
		}
		return []any{m}, nil
	}
	return nil, nil
}

// openvpnAddress returns the tunnel IPv4 prefix for an openvpn inbound.
func openvpnAddress(nodeID, inboundID int64) string {
	return fmt.Sprintf("10.8.%d.1/24", int(inboundID%250)+1)
}

func sbOpenVPNServer(ib *Inbound, users []*User, cert *Certificate) map[string]any {
	tag := sbTag(ib)
	netw := ib.Network
	if netw != "tcp" {
		netw = "udp"
	}
	m := map[string]any{
		"type": "openvpn-server", "tag": tag, "listen": "::", "listen_port": ib.Port,
		"network": netw,
		"address": []string{openvpnAddress(0, ib.ID)},
	}
	if ib.Extra != nil {
		if a, ok := ib.Extra["address"]; ok {
			if s, ok := a.(string); ok && s != "" {
				m["address"] = []string{s}
			}
		}
	}
	if cert == nil || cert.CertPEM == "" {
		return m
	}
	list := make([]map[string]any, 0, len(users))
	for _, u := range users {
		list = append(list, map[string]any{"username": u.Login(), "password": u.Password})
	}
	m["users"] = list
	m["tls"] = map[string]any{
		"certificate":               []string{cert.CertPEM},
		"key":                       []string{cert.KeyPEM},
		"verify_client_certificate": "none",
	}
	return m
}

// mtgSecret returns the stable MTProxy secret for an inbound.
func mtgSecret(ib *Inbound) string {
	if ib.Key != "" {
		return ib.Key
	}
	return "dd" + sha256Hex([]byte("speedvpn-mtg:" + itoa(ib.ID)))[:32]
}

func sbTailscaleEndpoint(ib *Inbound) map[string]any {
	tag := sbTag(ib)
	m := map[string]any{
		"type":            "tailscale",
		"tag":             tag,
		"state_directory": fmt.Sprintf("%s/ts-%d", sbWorkDir, ib.ID),
		"auth_key":        ib.Key,
	}
	if ib.Extra != nil {
		for _, k := range []string{"hostname", "control_url", "ephemeral", "accept_routes", "exit_node", "advertise_routes", "advertise_exit_node", "advertise_tags", "ssh_server", "exit_node_allow_lan_access"} {
			if v, ok := ib.Extra[k]; ok {
				m[k] = v
			}
		}
	}
	return m
}

// buildSingBoxConfig assembles the complete sing-box server config for a node.
// It returns nil when the node has no sing-box-served inbounds.
func buildSingBoxConfig(st *State, node *Node, users []*User) (map[string]any, error) {
	inbounds := make([]any, 0)
	endpoints := make([]any, 0)
	statsTags := make([]string, 0)
	statsUsers := make([]string, 0)
	seenUser := map[string]bool{}
	for _, u := range users {
		if !seenUser[u.UUID] {
			seenUser[u.UUID] = true
			statsUsers = append(statsUsers, u.UUID)
		}
	}
	for _, ib := range nodeInbounds(st, node.ID) {
		if !ib.Enabled {
			continue
		}
		eng := inboundEngine(ib)
		switch eng {
		case "singbox":
			var cert *Certificate
			if inboundNeedsCert(ib) {
				cert = certForInbound(st, ib)
			}
			items, _ := sbInbounds(ib, users, cert)
			for _, it := range items {
				if m, ok := it.(map[string]any); ok {
					if tg, ok := m["tag"].(string); ok {
						statsTags = append(statsTags, tg)
					}
				}
				inbounds = append(inbounds, it)
			}
		case "singbox-endpoint":
			tag := sbTag(ib)
			statsTags = append(statsTags, tag)
			if ib.Protocol == "openvpn" {
				cert := certForInbound(st, ib)
				ep := sbOpenVPNServer(ib, users, cert)
				if extra, ok := ib.Extra["address"]; ok {
					ep["address"] = []string{extra.(string)}
				}
				endpoints = append(endpoints, ep)
			} else if ib.Protocol == "tailscale" {
				endpoints = append(endpoints, sbTailscaleEndpoint(ib))
			}
		}
	}
	if len(inbounds) == 0 && len(endpoints) == 0 {
		return nil, nil
	}
	cfg := map[string]any{
		"log": map[string]any{"level": "warn", "timestamp": true},
		"experimental": map[string]any{
			"v2ray_api": map[string]any{
				"listen": sbStatsListen,
				"stats": map[string]any{
					"enabled":   true,
					"inbounds":  statsTags,
					"outbounds": []string{"direct"},
					"users":     statsUsers,
				},
			},
		},
		"inbounds":  inbounds,
		"outbounds": []any{map[string]any{"type": "direct", "tag": "direct"}},
		"route":     map[string]any{"final": "direct", "auto_detect_interface": true},
	}
	if len(endpoints) > 0 {
		cfg["endpoints"] = endpoints
	}
	return cfg, nil
}

// ---------- Xray server config (XHTTP / VLESS Encryption) ----------

func buildXrayConfig(st *State, node *Node, users []*User) (map[string]any, []fileSpec) {
	clientsInbounds := make([]any, 0)
	files := make([]fileSpec, 0)
	for _, ib := range nodeInbounds(st, node.ID) {
		if !ib.Enabled || inboundEngine(ib) != "xray" {
			continue
		}
		tag := sbTag(ib)
		port := ib.Port
		sni := ib.SNI
		if sni == "" {
			sni = "www.yahoo.com"
		}
		stream := map[string]any{"network": ib.Network}
		switch ib.Security {
		case "tls":
			cert := certForInbound(st, ib)
			stream["security"] = "tls"
			ts := map[string]any{"serverName": sni}
			if cert != nil {
				certPath := fmt.Sprintf("%s/%d.crt", xrayCertDir, cert.ID)
				keyPath := fmt.Sprintf("%s/%d.key", xrayCertDir, cert.ID)
				if cert.ID == 0 {
					certPath = fmt.Sprintf("%s/auto-%d.crt", xrayCertDir, ib.ID)
					keyPath = fmt.Sprintf("%s/auto-%d.key", xrayCertDir, ib.ID)
				}
				ts["certificates"] = []any{map[string]any{"certificateFile": certPath, "keyFile": keyPath}}
				files = append(files, fileSpec{Path: certPath, Content: cert.CertPEM, Mode: 0o600}, fileSpec{Path: keyPath, Content: cert.KeyPEM, Mode: 0o600})
			}
			stream["tlsSettings"] = ts
		case "reality":
			target := ib.HandshakeServer
			if target == "" {
				target = sni
			}
			hport := ib.HandshakePort
			if hport == 0 {
				hport = 443
			}
			stream["security"] = "reality"
			stream["realitySettings"] = map[string]any{
				"show": false, "target": fmt.Sprintf("%s:%d", target, hport), "xver": 0,
				"serverNames": []string{sni}, "privateKey": ib.RealityPrivateKey, "shortIds": []string{ib.RealityShortID},
			}
		default:
			stream["security"] = "none"
		}
		path := pathOr(ib.Path, "/")
		switch ib.Network {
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
		case "grpc":
			svc := ib.ServiceName
			if svc == "" {
				svc = "grpc"
			}
			stream["grpcSettings"] = map[string]any{"serviceName": svc}
		}

		switch ib.Protocol {
		case "vless":
			clients := make([]map[string]any, 0, len(users))
			for _, u := range users {
				c := map[string]any{"id": u.UUID, "email": u.UUID, "level": 0}
				if ib.Flow != "" && ib.Network == "tcp" {
					c["flow"] = ib.Flow
				}
				clients = append(clients, c)
			}
			dec := "none"
			if ib.Encryption != "" {
				dec = ib.Encryption
			}
			clientsInbounds = append(clientsInbounds, map[string]any{
				"tag": tag, "listen": "0.0.0.0", "port": port, "protocol": "vless",
				"settings":       map[string]any{"clients": clients, "decryption": dec},
				"streamSettings": stream,
				"sniffing":       map[string]any{"enabled": true, "destOverride": []string{"http", "tls", "quic"}, "routeOnly": true},
			})
		case "vmess":
			clients := make([]map[string]any, 0, len(users))
			for _, u := range users {
				clients = append(clients, map[string]any{"id": u.UUID, "email": u.UUID, "level": 0})
			}
			clientsInbounds = append(clientsInbounds, map[string]any{
				"tag": tag, "listen": "0.0.0.0", "port": port, "protocol": "vmess",
				"settings":       map[string]any{"clients": clients},
				"streamSettings": stream,
				"sniffing":       map[string]any{"enabled": true, "destOverride": []string{"http", "tls", "quic"}, "routeOnly": true},
			})
		case "trojan":
			clients := make([]map[string]any, 0, len(users))
			for _, u := range users {
				clients = append(clients, map[string]any{"password": u.Password, "email": u.UUID, "level": 0})
			}
			clientsInbounds = append(clientsInbounds, map[string]any{
				"tag": tag, "listen": "0.0.0.0", "port": port, "protocol": "trojan",
				"settings":       map[string]any{"clients": clients},
				"streamSettings": stream,
				"sniffing":       map[string]any{"enabled": true, "destOverride": []string{"http", "tls", "quic"}, "routeOnly": true},
			})
		}
	}
	if len(clientsInbounds) == 0 {
		return nil, nil
	}
	cfg := map[string]any{
		"log":   map[string]any{"loglevel": "warning"},
		"api":   map[string]any{"tag": "api", "listen": "127.0.0.1:10085", "services": []string{"StatsService"}},
		"stats": map[string]any{},
		"policy": map[string]any{
			"levels": map[string]any{"0": map[string]any{"statsUserUplink": true, "statsUserDownlink": true}},
		},
		"inbounds": clientsInbounds,
		"outbounds": []any{
			map[string]any{"tag": "direct", "protocol": "freedom"},
			map[string]any{"tag": "block", "protocol": "blackhole"},
		},
		"routing": map[string]any{
			"domainStrategy": "AsIs",
			"rules": []any{
				map[string]any{"type": "field", "ip": []string{"geoip:private"}, "outboundTag": "block"},
			},
		},
	}
	return cfg, files
}

// buildNodeConfig renders the complete desired state for one node.
func buildNodeConfig(st *State, node *Node, users []*User, now int64) *nodeConfig {
	nc := &nodeConfig{}
	active := node.Enabled

	// --- sing-box ---
	if active {
		if sbCfg, err := buildSingBoxConfig(st, node, users); err == nil && sbCfg != nil {
			raw, _ := json.Marshal(sbCfg)
			nc.SingBox = &coreConfig{Enabled: true, Config: raw, Hash: sha256Hex(raw)}
		}
	}
	if nc.SingBox == nil {
		nc.SingBox = &coreConfig{Enabled: false}
	}

	// --- xray ---
	if active {
		if xrCfg, files := buildXrayConfig(st, node, users); xrCfg != nil {
			raw, _ := json.Marshal(xrCfg)
			nc.Xray = &coreConfig{Enabled: true, Config: raw, Files: files, Hash: sha256Hex(raw) + ":" + jsonHash(files)}
		}
	}
	if nc.Xray == nil {
		nc.Xray = &coreConfig{Enabled: false}
	}

	// --- external daemons, ssh, wireguard, tunnels ---
	if active {
		nc.Daemons, nc.SSH, nc.WGPeers = buildExternalServices(st, node, users, now)
		nc.Tunnels = buildTunnels(st, node)
	}
	if len(nc.Tunnels) == 0 {
		nc.Tunnels = nil
	}
	nc.Hash = jsonHash(struct {
		SingBox *coreConfig    `json:"singbox,omitempty"`
		Xray    *coreConfig    `json:"xray,omitempty"`
		Daemons []daemonConfig `json:"daemons,omitempty"`
		SSH     []sshInbound   `json:"ssh,omitempty"`
		Tunnels []tunnelConfig `json:"tunnels,omitempty"`
		WGPeers []wgPeerMap    `json:"wg_peers,omitempty"`
	}{nc.SingBox, nc.Xray, nc.Daemons, nc.SSH, nc.Tunnels, nc.WGPeers})
	return nc
}
