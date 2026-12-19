package main

import (
	"encoding/json"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func testUser(id int64, name string) *User {
	return &User{
		ID: id, Name: name, UUID: fmt.Sprintf("11111111-2222-4333-8444-%012d", id),
		Password: fmt.Sprintf("pass%08d", id), SubToken: fmt.Sprintf("sub%012d", id),
		Enabled: true, CreatedAt: 1700000000,
	}
}

func testNode(id int64, name string) *Node {
	priv, pub, _ := generateRealityKeys()
	return &Node{
		ID: id, Name: name, Address: "203.0.113.10", Port: 443, SNI: "www.yahoo.com",
		Token: fmt.Sprintf("nodetoken%016d", id), PrivateKey: priv, PublicKey: pub,
		ShortID: newShortID(), Enabled: true, CreatedAt: 1700000000,
	}
}

func newTestState(t *testing.T) (*State, *Store) {
	t.Helper()
	dir := t.TempDir()
	s, err := OpenStore(dir)
	if err != nil {
		t.Fatalf("open store: %v", err)
	}
	st := s.st
	st.SetupDone = true
	st.Users = append(st.Users, testUser(1, "Alice"), testUser(2, "Bob"))
	st.Nodes = append(st.Nodes, testNode(1, "Germany"))
	return st, s
}

func applyTemplate(t *testing.T, st *State, key string) *Inbound {
	t.Helper()
	var tmpl *templateView
	for _, bt := range builtinTemplates() {
		if bt.Key == key {
			c := bt
			tmpl = &c
			break
		}
	}
	if tmpl == nil {
		t.Fatalf("template %s not found", key)
	}
	raw, _ := json.Marshal(tmpl.Fields)
	var inp inboundInput
	if err := json.Unmarshal(raw, &inp); err != nil {
		t.Fatalf("template %s fields: %v", key, err)
	}
	inp.NodeID = 1
	inp.Protocol = tmpl.Protocol
	if inp.Extra == nil {
		inp.Extra = map[string]any{}
	}
	ib := inp.toInbound()
	if err := normalizeInbound(st, ib, time.Now().Unix()); err != nil {
		return nil
	}
	return ib
}

// TestAllProtocolsRender builds a complete server config containing every
// protocol (on non-conflicting ports) and validates it with the local
// sing-box / xray binaries when SINGBOX_BIN / XRAY_BIN are set.
func TestAllProtocolsRender(t *testing.T) {
	st, _ := newTestState(t)
	st.Inbounds = nil
	// Make every inbound use full TCP+UDP capable distinct ports.
	port := 20000
	for _, tmpl := range builtinTemplates() {
		port++
		var bt templateView
		for _, x := range builtinTemplates() {
			if x.Key == tmpl.Key {
				bt = x
			}
		}
		raw, _ := json.Marshal(bt.Fields)
		var inp inboundInput
		_ = json.Unmarshal(raw, &inp)
		inp.NodeID = 1
		inp.Protocol = bt.Protocol
		inp.Port = port
		inp.Name = bt.Name
		if bt.Protocol == "tailscale" {
			inp.Port = 0
			inp.Key = "tskey-auth-test"
		}
		ib := inp.toInbound()
		if err := normalizeInbound(st, ib, time.Now().Unix()); err != nil {
			t.Fatalf("normalize %s: %v", bt.Key, err)
		}
		// Mieru bindings share a single daemon; keep a unique port for every
		// mieru inbound too. WireGuard/OpenVPN etc. have their own ports.
		ib.ID = st.NextInboundID
		st.NextInboundID++
		ib.CreatedAt = time.Now().Unix()
		st.Inbounds = append(st.Inbounds, ib)
	}
	users := activeUsers(st, time.Now().Unix())
	if len(users) != 2 {
		t.Fatalf("expected 2 active users, got %d", len(users))
	}

	// sing-box config
	sbCfg, err := buildSingBoxConfig(st, st.Nodes[0], users)
	if err != nil {
		t.Fatalf("build sing-box config: %v", err)
	}
	if sbCfg == nil {
		t.Fatal("expected a sing-box config")
	}
	// verify every protocol except external-only/xray ones produced something
	rawSB, _ := json.MarshalIndent(sbCfg, "", "  ")
	inb := sbCfg["inbounds"].([]any)
	t.Logf("sing-box inbounds: %d, endpoints: %d", len(inb), len(sbCfg["endpoints"].([]any)))
	if len(inb) < 18 {
		t.Errorf("expected many sing-box inbounds, got %d", len(inb))
	}
	if bin := os.Getenv("SINGBOX_BIN"); bin != "" {
		dir := t.TempDir()
		p := filepath.Join(dir, "config.json")
		if err := os.WriteFile(p, rawSB, 0o600); err != nil {
			t.Fatal(err)
		}
		out, err := exec.Command(bin, "check", "-c", p).CombinedOutput()
		if err != nil {
			t.Fatalf("sing-box check failed: %v\n%s\nconfig:\n%s", err, out, truncateForLog(string(rawSB), 12000))
		}
	}

	// xray config
	xrCfg, files := buildXrayConfig(st, st.Nodes[0], users)
	if xrCfg == nil {
		t.Fatal("expected an xray config for xhttp/vless-encryption inbounds")
	}
	rawXR, _ := json.MarshalIndent(xrCfg, "", "  ")
	t.Logf("xray inbounds: %d files: %d", len(xrCfg["inbounds"].([]any)), len(files))
	if bin := os.Getenv("XRAY_BIN"); bin != "" {
		dir := t.TempDir()
		p := filepath.Join(dir, "config.json")
		// The config references Linux paths; materialize the cert files in the
		// temp dir and rewrite the paths so the local Xray binary can verify it.
		certDir := filepath.Join(dir, "certs")
		_ = os.MkdirAll(certDir, 0o700)
		rewritten := string(rawXR)
		for _, f := range files {
			local := filepath.Join(certDir, filepath.Base(f.Path))
			if err := os.WriteFile(local, []byte(f.Content), 0o600); err != nil {
				t.Fatal(err)
			}
			quotedOld, _ := json.Marshal(f.Path)
			quotedNew, _ := json.Marshal(local)
			rewritten = strings.ReplaceAll(rewritten, string(quotedOld), string(quotedNew))
		}
		if err := os.WriteFile(p, []byte(rewritten), 0o600); err != nil {
			t.Fatal(err)
		}
		out, err := exec.Command(bin, "run", "-test", "-config", p).CombinedOutput()
		if err != nil {
			t.Fatalf("xray config test failed: %v\n%s\nconfig:\n%s", err, out, truncateForLog(rewritten, 12000))
		}
	}

	// External daemons & ssh & wireguard configs
	daemons, sshList, wgPeers := buildExternalServices(st, st.Nodes[0], users, time.Now().Unix())
	t.Logf("daemons: %d ssh: %d wg: %d", len(daemons), len(sshList), len(wgPeers))
	if len(daemons) < 6 {
		t.Errorf("expected external daemons for mieru/trusttunnel/mtg/sudoku/ocserv/wireguard, got %d", len(daemons))
	}
	if len(sshList) != 1 {
		t.Errorf("expected 1 ssh inbound, got %d", len(sshList))
	}
	if len(wgPeers) != 1 {
		t.Errorf("expected 1 wireguard peer map, got %d", len(wgPeers))
	}
	for _, d := range daemons {
		if d.Hash == "" || d.UnitFile == "" {
			t.Errorf("daemon %s missing hash/unit", d.Name)
		}
		if d.Binary == "" {
			continue
		}
		if strings.Contains(d.Binary, " ") {
			t.Errorf("daemon %s binary invalid", d.Name)
		}
	}
	// whole node config must be stable across builds
	nc1 := buildNodeConfig(st, st.Nodes[0], users, time.Now().Unix())
	nc2 := buildNodeConfig(st, st.Nodes[0], users, time.Now().Unix())
	if nc1.Hash != nc2.Hash {
		t.Errorf("node config hash is not deterministic: %s != %s", nc1.Hash, nc2.Hash)
	}
	if nc1.SingBox == nil || !nc1.SingBox.Enabled {
		t.Error("expected sing-box enabled")
	}
}

func truncateForLog(s string, n int) string {
	if len(s) > n {
		return s[:n] + "\n...(truncated)"
	}
	return s
}

func TestConfigHashStableAcrossCalls(t *testing.T) {
	st, _ := newTestState(t)
	ib := applyTemplate(t, st, "vless-reality")
	if ib == nil {
		t.Fatal("vless-reality template failed")
	}
	ib.ID = 1
	st.Inbounds = append(st.Inbounds, ib)
	// add a TLS inbound which auto-creates a certificate
	ib2 := applyTemplate(t, st, "trojan-tls")
	if ib2 == nil {
		t.Fatal("trojan-tls template failed")
	}
	ib2.ID = 2
	st.Inbounds = append(st.Inbounds, ib2)
	users := activeUsers(st, time.Now().Unix())
	a := buildNodeConfig(st, st.Nodes[0], users, time.Now().Unix())
	b := buildNodeConfig(st, st.Nodes[0], users, time.Now().Unix())
	if a.Hash != b.Hash {
		t.Fatalf("hash changed between identical builds: %s vs %s", a.Hash, b.Hash)
	}
	if ib2.CertID == 0 {
		t.Error("expected a certificate to be auto-created for trojan-tls")
	}
}

func TestSubscriptionFormats(t *testing.T) {
	st, _ := newTestState(t)
	port := 21000
	for _, tmpl := range builtinTemplates() {
		port++
		var bt templateView
		for _, x := range builtinTemplates() {
			if x.Key == tmpl.Key {
				bt = x
			}
		}
		raw, _ := json.Marshal(bt.Fields)
		var inp inboundInput
		_ = json.Unmarshal(raw, &inp)
		inp.NodeID = 1
		inp.Protocol = bt.Protocol
		inp.Port = port
		inp.Name = bt.Name
		if bt.Protocol == "tailscale" {
			inp.Port = 0
		}
		ib := inp.toInbound()
		if err := normalizeInbound(st, ib, time.Now().Unix()); err != nil {
			t.Fatalf("normalize %s: %v", bt.Key, err)
		}
		ib.ID = st.NextInboundID
		st.NextInboundID++
		st.Inbounds = append(st.Inbounds, ib)
	}
	u := st.Users[0]
	for _, f := range formats {
		body, ctype := renderSubscription(f, st, u)
		if body == "" {
			t.Errorf("format %s rendered empty", f)
		}
		if ctype == "" {
			t.Errorf("format %s missing content type", f)
		}
	}
	links := renderLinks(st, u)
	for _, scheme := range []string{"vless://", "vmess://", "trojan://", "ss://", "hysteria://", "hysteria2://", "tuic://", "naive+https://", "anytls://", "socks://", "tg://proxy"} {
		if !strings.Contains(links, scheme) {
			t.Errorf("links missing %s", scheme)
		}
	}
	clash := renderClash(st, u)
	for _, typ := range []string{"type: vless", "type: vmess", "type: trojan", "type: ss", "type: hysteria", "type: hysteria2", "type: tuic", "type: anytls", "type: socks5", "type: http", "type: ssh", "type: wireguard", "type: mieru", "plugin: shadow-tls"} {
		if !strings.Contains(clash, typ) {
			t.Errorf("clash config missing %q", typ)
		}
	}
	sb := renderSingBox(st, u)
	for _, typ := range []string{`"type": "vless"`, `"type": "vmess"`, `"type": "trojan"`, `"type": "shadowsocks"`, `"type": "hysteria"`, `"type": "hysteria2"`, `"type": "tuic"`, `"type": "naive"`, `"type": "anytls"`, `"type": "shadowtls"`, `"type": "snell"`, `"type": "socks"`, `"type": "http"`, `"type": "ssh"`, `"type": "wireguard"`, `"type": "openvpn-client"`, `"type": "openconnect"`} {
		if !strings.Contains(sb, typ) {
			t.Errorf("sing-box client config missing %s", typ)
		}
	}
	if !json.Valid([]byte(sb)) {
		t.Error("sing-box client config is not valid JSON")
	}
	if bin := os.Getenv("SINGBOX_CLIENT_BIN"); bin != "" {
		p := filepath.Join(t.TempDir(), "client.json")
		if err := os.WriteFile(p, []byte(sb), 0o600); err != nil {
			t.Fatal(err)
		}
		out, err := exec.Command(bin, "check", "-c", p).CombinedOutput()
		if err != nil {
			t.Fatalf("sing-box client config check failed: %v\n%s\n%s", err, out, truncateForLog(sb, 6000))
		}
	}
	xr := renderXray(st, u)
	if !json.Valid([]byte(xr)) {
		t.Error("xray client config is not valid JSON")
	}
	if bin := os.Getenv("XRAY_BIN"); bin != "" {
		p := filepath.Join(t.TempDir(), "xclient.json")
		if err := os.WriteFile(p, []byte(xr), 0o600); err != nil {
			t.Fatal(err)
		}
		out, err := exec.Command(bin, "run", "-test", "-config", p).CombinedOutput()
		if err != nil {
			t.Fatalf("xray client config test failed: %v\n%s\n%s", err, out, truncateForLog(xr, 6000))
		}
	}
	wg := renderWireGuardConf(st, u)
	if !strings.Contains(wg, "[Interface]") || !strings.Contains(wg, "PrivateKey") || !strings.Contains(wg, "Endpoint = 203.0.113.10:") {
		t.Errorf("wireguard conf invalid:\n%s", wg)
	}
	ov := renderOpenVPNConf(st, u)
	if !strings.Contains(ov, "remote 203.0.113.10") || !strings.Contains(ov, "<auth-user-pass>") {
		t.Errorf("openvpn conf invalid:\n%s", ov)
	}
	_ = detectFormat("ClashMeta/1.0")
	if detectFormat("ClashMeta/1.0") != fmtClash || detectFormat("sing-box 1.14") != fmtSingBox || detectFormat("v2rayN/7") != fmtXray {
		t.Error("user agent detection failed")
	}
}

func TestNodeInputValidation(t *testing.T) {
	st, _ := newTestState(t)
	// port conflict
	in1 := inboundInput{NodeID: 1, Protocol: "vless", Port: 443, Network: "tcp", Security: "reality", SNI: "www.yahoo.com"}
	ib1 := in1.toInbound()
	if err := normalizeInbound(st, ib1, time.Now().Unix()); err != nil {
		t.Fatal(err)
	}
	ib1.ID = 1
	st.Inbounds = append(st.Inbounds, ib1)
	in2 := inboundInput{NodeID: 1, Protocol: "trojan", Port: 443, Network: "tcp", Security: "tls", SNI: "www.example.com"}
	ib2 := in2.toInbound()
	if err := normalizeInbound(st, ib2, time.Now().Unix()); err == nil {
		t.Error("expected port conflict error for tcp/443")
	}
	// UDP on same port should be allowed
	in3 := inboundInput{NodeID: 1, Protocol: "hysteria2", Port: 443, Network: "udp", Security: "tls", SNI: "www.example.com"}
	ib3 := in3.toInbound()
	if err := normalizeInbound(st, ib3, time.Now().Unix()); err != nil {
		t.Errorf("udp/443 should not conflict with tcp/443: %v", err)
	}
	if ib3.CertID == 0 || findCert(st, ib3.CertID) == nil {
		t.Error("expected a certificate for hysteria2")
	}
	// invalid inputs
	bad := []inboundInput{
		{NodeID: 99, Protocol: "vless", Port: 443, Network: "tcp", Security: "none"},
		{NodeID: 1, Protocol: "nope", Port: 443},
		{NodeID: 1, Protocol: "vless", Port: 70000, Network: "tcp", Security: "none"},
		{NodeID: 1, Protocol: "vless", Port: 500, Network: "carrier-pigeon", Security: "none"},
		{NodeID: 1, Protocol: "shadowsocks", Port: 500, SSMethod: "rot13"},
		{NodeID: 1, Protocol: "hysteria2", Port: 500, ObfsType: "bogus"},
	}
	for i, b := range bad {
		ib := b.toInbound()
		if err := normalizeInbound(st, ib, time.Now().Unix()); err == nil {
			t.Errorf("case %d: expected validation error for %+v", i, b)
		}
	}
}

func TestDetectFormat(t *testing.T) {
	cases := map[string]string{
		"clash-verge/v1.7": fmtClash,
		"mihomo/1.18":      fmtClash,
		"sing-box 1.14.10": fmtSingBox,
		"v2rayNG/1.9":      fmtXray,
		"WireGuard/1.0":    fmtWireGuard,
		"OpenVPN/2.6":      fmtOpenVPN,
		"Mozilla/5.0":      "",
	}
	for ua, want := range cases {
		if got := detectFormat(ua); got != want {
			t.Errorf("detectFormat(%q) = %q, want %q", ua, got, want)
		}
	}
}
