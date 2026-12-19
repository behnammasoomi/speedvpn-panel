package main

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"
)

func unitHeader(desc string) string {
	return fmt.Sprintf("[Unit]\nDescription=%s\nAfter=network-online.target\nWants=network-online.target\n\n[Service]\n", desc)
}

const unitFooter = "\n[Install]\nWantedBy=multi-user.target\n"

func simpleUnit(desc, execStart, workDir string, extra string) string {
	var sb strings.Builder
	sb.WriteString(unitHeader(desc))
	sb.WriteString("Type=simple\nExecStart=" + execStart + "\nRestart=always\nRestartSec=3\n")
	if workDir != "" {
		sb.WriteString("WorkingDirectory=" + workDir + "\n")
	}
	if extra != "" {
		sb.WriteString(strings.TrimRight(extra, "\n") + "\n")
	}
	sb.WriteString(unitFooter)
	return sb.String()
}

func daemonHash(d *daemonConfig) string {
	return jsonHash(struct {
		Unit     string     `json:"unit"`
		UnitFile string     `json:"unit_file"`
		Files    []fileSpec `json:"files"`
	}{d.Unit, d.UnitFile, d.Files})
}

// buildExternalServices renders configs/units for all non-sing-box, non-xray
// engines on a node plus its tunnels' helper data.
func buildExternalServices(st *State, node *Node, users []*User, now int64) ([]daemonConfig, []sshInbound, []wgPeerMap) {
	daemons := make([]daemonConfig, 0)
	sshList := make([]sshInbound, 0)
	wgPeers := make([]wgPeerMap, 0)
	type mieruBind struct {
		port     int
		protocol string
	}
	mieruBinds := make([]mieruBind, 0)
	mieruUsers := make(map[string]map[string]any)
	mieruName := ""
	mieruFirstID := int64(0)

	for _, ib := range nodeInbounds(st, node.ID) {
		if !ib.Enabled {
			continue
		}
		var cert *Certificate
		if inboundNeedsCert(ib) {
			cert = certForInbound(st, ib)
		}
		dir := fmt.Sprintf("%s/%s-%d", daemonRoot, ib.Protocol, ib.ID)
		tag := sbTag(ib)
		switch inboundEngine(ib) {
		case "ssh":
			su := make([]sshUser, 0, len(users))
			for _, u := range users {
				su = append(su, sshUser{Name: u.Login(), Password: u.Password, UUID: u.UUID})
			}
			sshList = append(sshList, sshInbound{Tag: tag, Port: ib.Port, Users: su})

		case "wireguard":
			ifname := fmt.Sprintf("svwg%d", ib.ID)
			srvPriv, _ := serverWGKeys(ib)
			oct2 := 64 + int(node.ID%60)
			oct3 := int(ib.ID%250) + 1
			var cfg strings.Builder
			cfg.WriteString("[Interface]\n")
			cfg.WriteString(fmt.Sprintf("Address = 10.%d.%d.1/24\n", oct2, oct3))
			cfg.WriteString(fmt.Sprintf("ListenPort = %d\n", ib.Port))
			cfg.WriteString("PrivateKey = " + srvPriv + "\n")
			cfg.WriteString("MTU = 1420\n")
			cfg.WriteString(fmt.Sprintf("PostUp = /bin/sh %s/wg-%d/up.sh %%i\n", daemonRoot, ib.ID))
			cfg.WriteString(fmt.Sprintf("PostDown = /bin/sh %s/wg-%d/down.sh %%i\n", daemonRoot, ib.ID))
			peers := map[string]string{}
			for _, u := range users {
				_, upub := userWGKeys(u)
				last := int(u.ID%250) + 2
				cfg.WriteString(fmt.Sprintf("\n[Peer]\n# %s\nPublicKey = %s\nAllowedIPs = 10.%d.%d.%d/32\n", cleanName(u.Name), upub, oct2, oct3, last))
				peers[upub] = u.UUID
			}
			upSh := `#!/bin/sh
IF="$1"
sysctl -w net.ipv4.ip_forward=1 >/dev/null 2>&1 || true
iptables -I FORWARD -i "$IF" -j ACCEPT 2>/dev/null || true
iptables -I FORWARD -o "$IF" -j ACCEPT 2>/dev/null || true
WAN=$(ip route show default 2>/dev/null | awk '{print $5; exit}')
[ -n "$WAN" ] && iptables -t nat -A POSTROUTING -o "$WAN" -j MASQUERADE 2>/dev/null || true
exit 0
`
			downSh := `#!/bin/sh
IF="$1"
iptables -D FORWARD -i "$IF" -j ACCEPT 2>/dev/null || true
iptables -D FORWARD -o "$IF" -j ACCEPT 2>/dev/null || true
WAN=$(ip route show default 2>/dev/null | awk '{print $5; exit}')
[ -n "$WAN" ] && iptables -t nat -D POSTROUTING -o "$WAN" -j MASQUERADE 2>/dev/null || true
exit 0
`
			unit := unitHeader("SpeedVPN WireGuard "+ib.Name) +
				fmt.Sprintf("Type=oneshot\nRemainAfterExit=yes\nExecStart=/usr/bin/wg-quick up %s\nExecStop=/usr/bin/wg-quick down %s\nExecStartPost=/bin/sh %s/wg-%d/up.sh %s\nExecStopPost=/bin/sh %s/wg-%d/down.sh %s\n", ifname, ifname, daemonRoot, ib.ID, ifname, daemonRoot, ib.ID, ifname) +
				unitFooter
			d := daemonConfig{
				Name: "wg-" + itoa(ib.ID), Unit: fmt.Sprintf("speedvpn-wg-%d", ib.ID), UnitFile: unit, Binary: "wg-quick",
				Files: []fileSpec{
					{Path: wgConfigDir + "/" + ifname + ".conf", Content: cfg.String(), Mode: 0o600},
					{Path: fmt.Sprintf("%s/wg-%d/up.sh", daemonRoot, ib.ID), Content: upSh, Mode: 0o700},
					{Path: fmt.Sprintf("%s/wg-%d/down.sh", daemonRoot, ib.ID), Content: downSh, Mode: 0o700},
				},
			}
			d.Hash = daemonHash(&d)
			daemons = append(daemons, d)
			wgPeers = append(wgPeers, wgPeerMap{Interface: ifname, Peers: peers})

		case "mtg":
			secret := mtgSecret(ib)
			toml := fmt.Sprintf("secret = %q\nbind-to = \"0.0.0.0:%d\"\n", secret, ib.Port)
			unit := simpleUnit("SpeedVPN MTProxy "+ib.Name, fmt.Sprintf("/usr/local/bin/mtg run %s/mtg-%d/config.toml", daemonRoot, ib.ID), "", "")
			d := daemonConfig{
				Name: "mtg-" + itoa(ib.ID), Unit: fmt.Sprintf("speedvpn-mtg-%d", ib.ID), UnitFile: unit, Binary: "mtg",
				Files: []fileSpec{{Path: fmt.Sprintf("%s/mtg-%d/config.toml", daemonRoot, ib.ID), Content: toml, Mode: 0o600}},
			}
			d.Hash = daemonHash(&d)
			daemons = append(daemons, d)

		case "mieru":
			if mieruFirstID == 0 {
				mieruFirstID = ib.ID
				mieruName = ib.Name
			}
			if ib.Network == "udp" || ib.Network == "" || ib.Network == "both" {
				mieruBinds = append(mieruBinds, mieruBind{ib.Port, "UDP"})
			}
			if ib.Network != "udp" {
				mieruBinds = append(mieruBinds, mieruBind{ib.Port, "TCP"})
			}
			for _, u := range users {
				mieruUsers[u.Login()] = map[string]any{"name": u.Login(), "password": u.Password}
			}

		case "trusttunnel":
			sni := ib.SNI
			if sni == "" {
				sni = "www.example.com"
			}
			if cert == nil {
				cert = certForInbound(st, ib)
			}
			certPath := dir + "/cert.pem"
			keyPath := dir + "/key.pem"
			vpn := fmt.Sprintf(`listen_address = "0.0.0.0:%d"
ipv6_available = true
allow_private_network_connections = false
credentials_file = "%s/credentials.toml"
rules_file = "%s/rules.toml"

[listen_protocols]
[listen_protocols.http1]
upload_buffer_size = 32768

[listen_protocols.http2]
initial_connection_window_size = 8388608
initial_stream_window_size = 131072
max_concurrent_streams = 1000
max_frame_size = 16384
header_table_size = 65536

[listen_protocols.quic]
recv_udp_payload_size = 1350
send_udp_payload_size = 1350
initial_max_data = 104857600
initial_max_stream_data_bidi_local = 1048576
initial_max_stream_data_bidi_remote = 1048576
initial_max_stream_data_uni = 1048576
initial_max_streams_bidi = 4096
initial_max_streams_uni = 4096
max_connection_window = 25165824
max_stream_window = 16777216
disable_active_migration = true
enable_early_data = true
message_queue_capacity = 4096

[forward_protocol]
direct = {}
`, ib.Port, dir, dir)
			hosts := fmt.Sprintf("[[main_hosts]]\nhostname = %q\ncert_chain_path = %q\nprivate_key_path = %q\n", sni, certPath, keyPath)
			var cred strings.Builder
			for _, u := range users {
				cred.WriteString(fmt.Sprintf("[[client]]\nusername = %q\npassword = %q\n\n", u.Login(), u.Password))
			}
			rules := "# SpeedVPN: allow everything by default\n"
			unit := simpleUnit("SpeedVPN TrustTunnel "+ib.Name, "/usr/local/bin/trusttunnel_endpoint "+dir+"/vpn.toml "+dir+"/hosts.toml", dir, "")
			d := daemonConfig{
				Name: "trusttunnel-" + itoa(ib.ID), Unit: fmt.Sprintf("speedvpn-trusttunnel-%d", ib.ID), UnitFile: unit, Binary: "trusttunnel_endpoint",
				Files: []fileSpec{
					{Path: dir + "/vpn.toml", Content: vpn, Mode: 0o600},
					{Path: dir + "/hosts.toml", Content: hosts, Mode: 0o600},
					{Path: dir + "/credentials.toml", Content: cred.String(), Mode: 0o600},
					{Path: dir + "/rules.toml", Content: rules, Mode: 0o600},
					{Path: certPath, Content: cert.CertPEM, Mode: 0o600},
					{Path: keyPath, Content: cert.KeyPEM, Mode: 0o600},
				},
			}
			d.Hash = daemonHash(&d)
			daemons = append(daemons, d)

		case "sudoku":
			key := ib.Key
			if key == "" {
				key = randomSecret(24)
			}
			cfgObj := map[string]any{
				"log": map[string]any{"level": "warn"},
				"inbounds": []any{map[string]any{
					"type": "sudoku", "tag": tag, "listen": "::", "listen_port": ib.Port, "key": key,
				}},
				"outbounds": []any{map[string]any{"type": "direct", "tag": "direct"}},
				"route":     map[string]any{"final": "direct"},
			}
			if v, ok := ib.Extra["sudoku"]; ok {
				if m, ok := v.(map[string]any); ok {
					if in, ok := cfgObj["inbounds"].([]any)[0].(map[string]any); ok {
						for k, vv := range m {
							in[k] = vv
						}
					}
				}
			}
			raw, _ := json.MarshalIndent(cfgObj, "", "  ")
			confPath := fmt.Sprintf("%s/sudoku-%d/config.json", daemonRoot, ib.ID)
			unit := simpleUnit("SpeedVPN Sudoku "+ib.Name, "/usr/local/bin/sing-box-extended run -c "+confPath, dir, "")
			d := daemonConfig{
				Name: "sudoku-" + itoa(ib.ID), Unit: fmt.Sprintf("speedvpn-sudoku-%d", ib.ID), UnitFile: unit, Binary: "sing-box-extended",
				Files: []fileSpec{{Path: confPath, Content: string(raw), Mode: 0o600}},
			}
			d.Hash = daemonHash(&d)
			daemons = append(daemons, d)

		case "ocserv":
			if cert == nil {
				cert = certForInbound(st, ib)
			}
			oct2 := 64 + int(node.ID%60)
			oct3 := int(ib.ID%250) + 1
			certPath := dir + "/cert.pem"
			keyPath := dir + "/key.pem"
			passwdPath := dir + "/passwd"
			conf := fmt.Sprintf(`auth = "plain[passwd=%s]"
tcp-port = %d
udp-port = %d
server-cert = %s
server-key = %s
ipv4-network = 10.%d.%d.0
ipv4-netmask = 255.255.255.0
route = default
device = vpns
try-common-name = false
max-clients = 0
keepalive = 30
dpd = 60
mobile-dpd = 180
`, passwdPath, ib.Port, ib.Port, certPath, keyPath, oct2, oct3)
			var prep strings.Builder
			prep.WriteString("#!/bin/sh\nset -e\nF=\"" + passwdPath + "\"\nrm -f \"$F\"\ntouch \"$F\"\nchmod 600 \"$F\"\n")
			for _, u := range users {
				prep.WriteString(fmt.Sprintf("printf '%%s\\n%%s\\n' '%s' '%s' | ocpasswd -c \"$F\" '%s' >/dev/null 2>&1 || true\n", shellSingle(u.Password), shellSingle(u.Password), shellSingle(u.Login())))
			}
			unit := unitHeader("SpeedVPN OpenConnect (ocserv) "+ib.Name) +
				fmt.Sprintf("Type=simple\nExecStartPre=/bin/sh %s/prep.sh\nExecStart=/usr/sbin/ocserv --foreground --config %s/ocserv.conf\nRestart=always\nRestartSec=3\nWorkingDirectory=%s\n", dir, dir, dir) +
				unitFooter
			d := daemonConfig{
				Name: "ocserv-" + itoa(ib.ID), Unit: fmt.Sprintf("speedvpn-ocserv-%d", ib.ID), UnitFile: unit, Binary: "ocserv",
				Files: []fileSpec{
					{Path: dir + "/ocserv.conf", Content: conf, Mode: 0o600},
					{Path: dir + "/prep.sh", Content: prep.String(), Mode: 0o700},
					{Path: certPath, Content: cert.CertPEM, Mode: 0o600},
					{Path: keyPath, Content: cert.KeyPEM, Mode: 0o600},
				},
			}
			d.Hash = daemonHash(&d)
			daemons = append(daemons, d)
		}
	}

	// One mita process serves every Mieru inbound on the node.
	if mieruFirstID != 0 {
		bindings := make([]map[string]any, 0, len(mieruBinds))
		seen := map[string]bool{}
		for _, b := range mieruBinds {
			key := fmt.Sprintf("%d/%s", b.port, b.protocol)
			if seen[key] {
				continue
			}
			seen[key] = true
			bindings = append(bindings, map[string]any{"port": b.port, "protocol": b.protocol})
		}
		mu := make([]map[string]any, 0, len(mieruUsers))
		mieruNames := make([]string, 0, len(mieruUsers))
		for name := range mieruUsers {
			mieruNames = append(mieruNames, name)
		}
		sort.Strings(mieruNames)
		for _, name := range mieruNames {
			mu = append(mu, mieruUsers[name])
		}
		cfgObj := map[string]any{
			"portBindings": bindings,
			"users":        mu,
			"loggingLevel": "INFO",
			"mtu":          1400,
		}
		raw, _ := json.MarshalIndent(cfgObj, "", "  ")
		confPath := daemonRoot + "/mieru/server_config.json"
		unit := unitHeader("SpeedVPN Mieru " + mieruName)
		unit += "Type=simple\nExecStartPre=/usr/local/bin/mita replace config " + confPath + "\nExecStart=/usr/local/bin/mita start\nRestart=always\nRestartSec=3\n" + unitFooter
		d := daemonConfig{
			Name: "mieru", Unit: "speedvpn-mieru", UnitFile: unit, Binary: "mita",
			Files: []fileSpec{{Path: confPath, Content: string(raw), Mode: 0o600}},
		}
		d.Hash = daemonHash(&d)
		daemons = append(daemons, d)
	}
	return daemons, sshList, wgPeers
}

func shellSingle(s string) string {
	return strings.ReplaceAll(s, "'", `'\''`)
}

// buildTunnels renders relay-side forwarder configs for a node.
func buildTunnels(st *State, node *Node) []tunnelConfig {
	out := make([]tunnelConfig, 0)
	for _, t := range st.Tunnels {
		if !t.Enabled || t.RelayNodeID != node.ID || t.TargetHost == "" || t.TargetPort <= 0 {
			continue
		}
		ports := make([]int, 0, len(t.Ports))
		for _, p := range t.Ports {
			if p > 0 && p <= 65535 {
				ports = append(ports, p)
			}
		}
		if len(ports) == 0 {
			continue
		}
		network := t.Network
		if network != "udp" && network != "both" {
			network = "tcp"
		}
		tc := tunnelConfig{ID: t.ID, Name: t.Name, Network: network, Ports: ports, TargetHost: t.TargetHost, TargetPort: t.TargetPort}
		b, _ := json.Marshal(tc)
		tc.Hash = sha256Hex(b)
		out = append(out, tc)
	}
	return out
}

// nodeDaemonBinary is a helper used by tests / diagnostics.
func daemonBinaryExists(name string) bool {
	_, err := os.Stat(filepath.Join("/usr/local/bin", name))
	return err == nil
}
