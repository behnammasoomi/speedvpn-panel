package main

import (
	"crypto/ecdh"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"net/url"
	"sort"
	"strconv"
	"strings"
)

// generateRealityKeys creates an X25519 key pair in the raw URL-safe base64
// form that Xray-core expects for REALITY.
func generateRealityKeys() (priv string, pub string, err error) {
	key, err := ecdh.X25519().GenerateKey(rand.Reader)
	if err != nil {
		return "", "", err
	}
	return base64.RawURLEncoding.EncodeToString(key.Bytes()),
		base64.RawURLEncoding.EncodeToString(key.PublicKey().Bytes()), nil
}

func newShortID() string { return randHex(4) }

// activeNodes returns enabled nodes in creation order.
func activeNodes(st *State) []*Node {
	out := make([]*Node, 0, len(st.Nodes))
	for _, n := range st.Nodes {
		if n.Enabled {
			out = append(out, n)
		}
	}
	sort.Slice(out, func(i, j int) bool { return out[i].ID < out[j].ID })
	return out
}

func activeUsers(st *State, now int64) []*User {
	out := make([]*User, 0, len(st.Users))
	for _, u := range st.Users {
		if u.IsActive(now) {
			out = append(out, u)
		}
	}
	sort.Slice(out, func(i, j int) bool { return out[i].ID < out[j].ID })
	return out
}

// buildXrayConfig renders the complete Xray server config for one node.
func buildXrayConfig(n *Node, users []*User) map[string]any {
	clients := make([]map[string]any, 0, len(users))
	for _, u := range users {
		c := map[string]any{
			"id":    u.UUID,
			"email": u.UUID,
			"level": 0,
		}
		if n.Flow != "" {
			c["flow"] = n.Flow
		}
		clients = append(clients, c)
	}
	sni := n.SNI
	if sni == "" {
		sni = "www.yahoo.com"
	}
	cfg := map[string]any{
		"log":   map[string]any{"loglevel": "warning"},
		"api":   map[string]any{"tag": "api", "listen": "127.0.0.1:10085", "services": []string{"StatsService"}},
		"stats": map[string]any{},
		"policy": map[string]any{
			"levels": map[string]any{
				"0": map[string]any{"statsUserUplink": true, "statsUserDownlink": true},
			},
		},
		"inbounds": []any{
			map[string]any{
				"tag":      "vless-reality",
				"listen":   "0.0.0.0",
				"port":     n.Port,
				"protocol": "vless",
				"settings": map[string]any{
					"clients":    clients,
					"decryption": "none",
				},
				"streamSettings": map[string]any{
					"network":  "tcp",
					"security": "reality",
					"realitySettings": map[string]any{
						"show":        false,
						"target":      sni + ":443",
						"xver":        0,
						"serverNames": []string{sni},
						"privateKey":  n.PrivateKey,
						"shortIds":    []string{n.ShortID},
					},
				},
				"sniffing": map[string]any{
					"enabled":      true,
					"destOverride": []string{"http", "tls", "quic"},
					"routeOnly":    true,
				},
			},
		},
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
	return cfg
}

func configHash(cfg map[string]any) string {
	b, _ := json.Marshal(cfg)
	sum := sha256.Sum256(b)
	return hex.EncodeToString(sum[:])
}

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

type subEntry struct {
	node *Node
	name string
}

func buildEntries(st *State, u *User) []subEntry {
	title := strings.TrimSpace(st.Settings.SubTitle)
	if title == "" {
		title = "SpeedVPN"
	}
	nodes := activeNodes(st)
	entries := make([]subEntry, 0, len(nodes))
	seen := map[string]int{}
	for _, n := range nodes {
		name := fmt.Sprintf("%s - %s", title, n.Name)
		seen[name]++
		if c := seen[name]; c > 1 {
			name = fmt.Sprintf("%s (%d)", name, c)
		}
		entries = append(entries, subEntry{node: n, name: name})
	}
	return entries
}

func buildVLESSLink(n *Node, u *User, name string) string {
	q := url.Values{}
	q.Set("type", "tcp")
	q.Set("encryption", "none")
	q.Set("security", "reality")
	q.Set("pbk", n.PublicKey)
	q.Set("fp", "chrome")
	q.Set("sni", n.SNI)
	q.Set("sid", n.ShortID)
	if n.Flow != "" {
		q.Set("flow", n.Flow)
	}
	q.Set("spx", "/")
	return fmt.Sprintf("vless://%s@%s:%d?%s#%s", u.UUID, nodeHost(n.Address), n.Port, q.Encode(), url.PathEscape(name))
}

func renderLinks(st *State, u *User) string {
	var sb strings.Builder
	for _, e := range buildEntries(st, u) {
		sb.WriteString(buildVLESSLink(e.node, u, e.name))
		sb.WriteString("\n")
	}
	return sb.String()
}

func renderBase64(st *State, u *User) string {
	return base64.StdEncoding.EncodeToString([]byte(renderLinks(st, u)))
}

func renderClash(st *State, u *User) string {
	entries := buildEntries(st, u)
	var sb strings.Builder
	sb.WriteString("mixed-port: 7890\n")
	sb.WriteString("allow-lan: false\n")
	sb.WriteString("mode: rule\n")
	sb.WriteString("log-level: info\n")
	sb.WriteString("ipv6: true\n")
	sb.WriteString("proxies:\n")
	if len(entries) == 0 {
		sb.WriteString("  []\n")
	}
	for _, e := range entries {
		n := e.node
		sb.WriteString("  - name: " + strconv.Quote(e.name) + "\n")
		sb.WriteString("    type: vless\n")
		sb.WriteString("    server: " + strconv.Quote(n.Address) + "\n")
		sb.WriteString("    port: " + strconv.Itoa(n.Port) + "\n")
		sb.WriteString("    uuid: " + strconv.Quote(u.UUID) + "\n")
		sb.WriteString("    network: tcp\n")
		sb.WriteString("    tls: true\n")
		sb.WriteString("    udp: true\n")
		if n.Flow != "" {
			sb.WriteString("    flow: " + n.Flow + "\n")
		}
		sb.WriteString("    servername: " + strconv.Quote(n.SNI) + "\n")
		sb.WriteString("    client-fingerprint: chrome\n")
		sb.WriteString("    reality-opts:\n")
		sb.WriteString("      public-key: " + strconv.Quote(n.PublicKey) + "\n")
		sb.WriteString("      short-id: " + strconv.Quote(n.ShortID) + "\n")
	}
	sb.WriteString("proxy-groups:\n")
	sb.WriteString("  - name: \"SpeedVPN\"\n")
	sb.WriteString("    type: select\n")
	sb.WriteString("    proxies:\n")
	if len(entries) == 0 {
		sb.WriteString("      - DIRECT\n")
	}
	for _, e := range entries {
		sb.WriteString("      - " + strconv.Quote(e.name) + "\n")
	}
	sb.WriteString("rules:\n")
	sb.WriteString("  - GEOIP,IR,DIRECT\n")
	sb.WriteString("  - GEOIP,LAN,DIRECT\n")
	sb.WriteString("  - MATCH,SpeedVPN\n")
	return sb.String()
}

func renderSingBox(st *State, u *User) string {
	entries := buildEntries(st, u)
	outbounds := make([]any, 0, len(entries)+1)
	tags := make([]string, 0, len(entries))
	for _, e := range entries {
		n := e.node
		ob := map[string]any{
			"type":        "vless",
			"tag":         e.name,
			"server":      n.Address,
			"server_port": n.Port,
			"uuid":        u.UUID,
			"tls": map[string]any{
				"enabled":     true,
				"server_name": n.SNI,
				"utls": map[string]any{
					"enabled":     true,
					"fingerprint": "chrome",
				},
				"reality": map[string]any{
					"enabled":    true,
					"public_key": n.PublicKey,
					"short_id":   n.ShortID,
				},
			},
		}
		if n.Flow != "" {
			ob["flow"] = n.Flow
		}
		outbounds = append(outbounds, ob)
		tags = append(tags, e.name)
	}
	if len(tags) > 0 {
		outbounds = append(outbounds, map[string]any{
			"type":      "selector",
			"tag":       "proxy",
			"outbounds": tags,
			"default":   tags[0],
		})
	}
	cfg := map[string]any{
		"log":       map[string]any{"level": "info"},
		"outbounds": outbounds,
		"route": map[string]any{
			"final":                 "proxy",
			"auto_detect_interface": true,
		},
	}
	b, _ := json.MarshalIndent(cfg, "", "  ")
	return string(b)
}

func renderSubscription(format string, st *State, u *User) (body string, contentType string) {
	switch format {
	case "clash":
		return renderClash(st, u), "text/yaml; charset=utf-8"
	case "singbox":
		return renderSingBox(st, u), "application/json; charset=utf-8"
	case "links":
		return renderLinks(st, u), "text/plain; charset=utf-8"
	default:
		return renderBase64(st, u), "text/plain; charset=utf-8"
	}
}

func detectFormat(ua string) string {
	l := strings.ToLower(ua)
	switch {
	case strings.Contains(l, "clash"), strings.Contains(l, "mihomo"), strings.Contains(l, "stash"):
		return "clash"
	case strings.Contains(l, "sing-box"), strings.Contains(l, "singbox"):
		return "singbox"
	}
	return ""
}
