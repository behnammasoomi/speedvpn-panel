package main

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"golang.org/x/crypto/ssh"
)

func TestParseStats(t *testing.T) {
	out := `
stat: <
  name: "user>>>11111111-1111-4111-8111-111111111111>>>traffic>>>uplink"
  value: 120
>
stat: <
  name: "user>>>11111111-1111-4111-8111-111111111111>>>traffic>>>downlink"
  value: 340
>
stat: <
  name: "user>>>22222222-2222-4222-8222-222222222222>>>traffic>>>downlink"
  value: 0
>
stat: <
  name: "inbound>>>vless-reality>>>traffic>>>uplink"
  value: 999
>
stat: <
  name: "user>>>11111111-1111-4111-8111-111111111111>>>traffic>>>uplink"
  value: 5
>
`
	got := parseStats(out)
	if len(got) != 1 {
		t.Fatalf("stats keys = %d, want 1 (zero and non-user stats ignored): %#v", len(got), got)
	}
	s := got["11111111-1111-4111-8111-111111111111"]
	if s == nil || s.Up != 125 || s.Down != 340 {
		t.Fatalf("unexpected stats: %#v", s)
	}
}

func TestParseStatsJSON(t *testing.T) {
	out := `{
    "stat": [
        {"name": "user>>>11111111-1111-4111-8111-111111111111>>>traffic>>>uplink", "value": 1200},
        {"name": "user>>>11111111-1111-4111-8111-111111111111>>>traffic>>>downlink", "value": 3400},
        {"name": "user>>>22222222-2222-4222-8222-222222222222>>>traffic>>>downlink", "value": 50},
        {"name": "user>>>not-a-uuid>>>traffic>>>uplink", "value": 99},
        {"name": "inbound>>>vless-reality>>>traffic>>>uplink", "value": 999}
    ]
}`
	got := parseStats(out)
	if len(got) != 2 {
		t.Fatalf("stats keys = %d, want 2: %#v", len(got), got)
	}
	s := got["11111111-1111-4111-8111-111111111111"]
	if s == nil || s.Up != 1200 || s.Down != 3400 {
		t.Fatalf("unexpected stats for first user: %#v", s)
	}
	other := got["22222222-2222-4222-8222-222222222222"]
	if other == nil || other.Up != 0 || other.Down != 50 {
		t.Fatalf("unexpected stats for second user: %#v", other)
	}
	if got := parseStats("{}"); len(got) != 0 {
		t.Fatalf("empty JSON object should produce no stats: %#v", got)
	}
	if got := parseStats(`{"stat":[{"name":"user>>>11111111-1111-4111-8111-111111111111>>>traffic>>>uplink","value":"77"}]}`); got["11111111-1111-4111-8111-111111111111"] == nil || got["11111111-1111-4111-8111-111111111111"].Up != 77 {
		t.Fatalf("string-encoded values should also parse: %#v", got)
	}
}

func TestParseStatsIgnoresGarbage(t *testing.T) {
	if got := parseStats(""); len(got) != 0 {
		t.Fatalf("empty output should produce no stats: %#v", got)
	}
	if got := parseStats("name: \"user>>>only-three>>>traffic>>>uplink\"\nvalue: 10\n"); len(got) != 0 {
		t.Fatalf("malformed name should be ignored: %#v", got)
	}
	if got := parseStats("name: \"user>>>not-a-uuid>>>traffic>>>uplink\"\nvalue: 10\n"); len(got) != 0 {
		t.Fatalf("non-UUID user key should be ignored: %#v", got)
	}
}

func TestParseWGShow(t *testing.T) {
	out := "priv\tpub\t51820\toff\n" +
		"peer1\t(none)\t1.2.3.4:5555\t10.64.1.2/32\t1700000000\t1234\t5678\toff\n" +
		"peer2\t(none)\t(none)\t10.64.1.3/32\t0\t0\t0\toff\n"
	got := parseWGShow(out)
	if got["peer1"] != [2]int64{1234, 5678} {
		t.Fatalf("unexpected peer1 counters: %v", got["peer1"])
	}
	if got["peer2"] != [2]int64{0, 0} {
		t.Fatalf("unexpected peer2 counters: %v", got["peer2"])
	}
}

func TestLoadSaveState(t *testing.T) {
	path := filepath.Join(t.TempDir(), "state.json")
	st := loadState(path)
	st.Hash = "abc"
	st.Pending["u1"] = &Stat{Up: 10, Down: 20}
	st.Applied["singbox"] = "h1"
	saveState(path, &st)

	got := loadState(path)
	if got.Hash != "abc" || got.Pending["u1"] == nil || got.Pending["u1"].Down != 20 || got.Applied["singbox"] != "h1" {
		t.Fatalf("state did not round-trip: %#v", got)
	}
}

func TestRunOnceDryRunAppliesConfigAndClearsPending(t *testing.T) {
	var seen syncReq
	sbCfg := json.RawMessage(`{"inbounds":[{"type":"vless","tag":"in-1","users":[{"name":"u","uuid":"11111111-1111-4111-8111-111111111111"}]}]}`)
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/api/node/sync" || r.Method != http.MethodPost {
			http.NotFound(w, r)
			return
		}
		if err := json.NewDecoder(r.Body).Decode(&seen); err != nil {
			t.Errorf("decode sync request: %v", err)
		}
		cfg := &nodeConfig{
			Hash:    "hash-1",
			SingBox: &coreConfig{Enabled: true, Hash: "sb-1", Config: sbCfg},
			Xray:    &coreConfig{Enabled: true, Hash: "xr-1", Config: json.RawMessage(`{"inbounds":[]}`), Files: []fileSpec{{Path: "/etc/speedvpn/xray/certs/1.crt", Content: "CERT", Mode: 0o600}}},
			Daemons: []daemonConfig{{Name: "wg-1", Unit: "speedvpn-wg-1", UnitFile: "[Unit]\nDescription=test\n", Binary: "", Hash: "d1", Files: []fileSpec{{Path: "/etc/wireguard/svwg1.conf", Content: "[Interface]\n", Mode: 0o600}}}},
			SSH:     []sshInbound{{Tag: "in-9", Port: 2222, Users: []sshUser{{Name: "u1", Password: "pw", UUID: "11111111-1111-4111-8111-111111111111"}}}},
			Tunnels: []tunnelConfig{{ID: 1, Name: "t", Hash: "t1", Network: "tcp", Ports: []int{8080}, TargetHost: "example.com", TargetPort: 80}},
		}
		_ = json.NewEncoder(w).Encode(syncResp{Hash: "hash-1", Config: cfg})
	}))
	defer srv.Close()

	dir := t.TempDir()
	c := &config{
		panel:      srv.URL,
		token:      "tok",
		root:       dir,
		statePath:  filepath.Join(dir, "state.json"),
		dryRun:     true,
		state:      nodeState{Hash: "old", Pending: map[string]*Stat{"11111111-1111-4111-8111-111111111111": {Up: 7, Down: 9}}, Applied: map[string]string{}, WGLast: map[string]int64{}},
		httpClient: srv.Client(),
		hostname:   "node-1",
	}

	c.runOnce(context.Background())

	if seen.Token != "tok" || seen.Hostname != "node-1" || seen.Stats["11111111-1111-4111-8111-111111111111"] == nil || seen.Stats["11111111-1111-4111-8111-111111111111"].Up != 7 {
		t.Fatalf("unexpected sync request: %#v", seen)
	}
	for _, p := range []string{
		"/etc/speedvpn/sing-box/config.json",
		"/etc/speedvpn/xray/config.json",
		"/etc/speedvpn/xray/certs/1.crt",
		"/etc/systemd/system/speedvpn-wg-1.service",
		"/etc/wireguard/svwg1.conf",
	} {
		if _, err := os.Stat(filepath.Join(dir, filepath.FromSlash(p))); err != nil {
			t.Errorf("expected file %s to be written: %v", p, err)
		}
	}
	if c.state.Hash != "hash-1" {
		t.Errorf("state hash = %q, want hash-1", c.state.Hash)
	}
	if len(c.state.Pending) != 0 {
		t.Errorf("pending stats not cleared: %#v", c.state.Pending)
	}
	if c.state.Applied["singbox"] != "sb-1" || c.state.Applied["xray"] != "xr-1" || c.state.Applied["daemon:wg-1"] != "d1" {
		t.Errorf("applied hashes not recorded: %#v", c.state.Applied)
	}
	saved := loadState(c.statePath)
	if saved.Hash != "hash-1" || saved.Applied["singbox"] != "sb-1" {
		t.Errorf("state file not saved correctly: %#v", saved)
	}
}

func TestRunOnceKeepsPendingWhenPanelUnreachable(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		http.Error(w, "maintenance", http.StatusServiceUnavailable)
	}))
	defer srv.Close()

	dir := t.TempDir()
	c := &config{
		panel: srv.URL, token: "tok", root: dir,
		statePath: filepath.Join(dir, "state.json"), dryRun: true,
		state:      nodeState{Pending: map[string]*Stat{"11111111-1111-4111-8111-111111111111": {Up: 7, Down: 9}}, Applied: map[string]string{}, WGLast: map[string]int64{}},
		httpClient: &http.Client{Timeout: 5 * time.Second}, hostname: "node-1",
	}
	c.runOnce(context.Background())
	if len(c.state.Pending) != 1 || c.state.Pending["11111111-1111-4111-8111-111111111111"].Up != 7 {
		t.Fatalf("pending stats should be kept when sync fails: %#v", c.state.Pending)
	}
	if saved := loadState(c.statePath); saved.Pending["11111111-1111-4111-8111-111111111111"] == nil {
		t.Fatalf("pending stats should be persisted when sync fails: %#v", saved)
	}
}

func TestTunnelManagerDryRunReconcile(t *testing.T) {
	m := newTunnelManager(true)
	defer m.Close()
	list := []tunnelConfig{{ID: 1, Name: "a", Hash: "h1", Network: "tcp", Ports: []int{1000}, TargetHost: "127.0.0.1", TargetPort: 80}}
	if err := m.Reconcile(list); err != nil {
		t.Fatal(err)
	}
	if len(m.runners) != 1 {
		t.Fatalf("expected 1 runner, got %d", len(m.runners))
	}
	// changed hash restarts, removed tunnel stops
	list[0].Hash = "h2"
	if err := m.Reconcile(list); err != nil {
		t.Fatal(err)
	}
	if len(m.runners) != 1 || m.runners[1].cfg.Hash != "h2" {
		t.Fatalf("runner not replaced: %#v", m.runners)
	}
	if err := m.Reconcile(nil); err != nil {
		t.Fatal(err)
	}
	if len(m.runners) != 0 {
		t.Fatalf("runner not stopped: %#v", m.runners)
	}
}

func TestTunnelRunnerForwardsTCP(t *testing.T) {
	target, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer target.Close()
	go func() {
		for {
			c, err := target.Accept()
			if err != nil {
				return
			}
			go func() {
				defer c.Close()
				_, _ = io.Copy(c, c)
			}()
		}
	}()
	free, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	port := free.Addr().(*net.TCPAddr).Port
	_ = free.Close()

	m := newTunnelManager(false)
	defer m.Close()
	if err := m.Reconcile([]tunnelConfig{{
		ID: 7, Name: "echo", Hash: "h1", Network: "tcp", Ports: []int{port},
		TargetHost: "127.0.0.1", TargetPort: target.Addr().(*net.TCPAddr).Port,
	}}); err != nil {
		t.Fatal(err)
	}
	conn, err := net.DialTimeout("tcp", fmt.Sprintf("127.0.0.1:%d", port), 3*time.Second)
	if err != nil {
		t.Fatal(err)
	}
	defer conn.Close()
	_ = conn.SetDeadline(time.Now().Add(5 * time.Second))
	msg := "tunnel-payload-123"
	if _, err := io.WriteString(conn, msg); err != nil {
		t.Fatal(err)
	}
	buf := make([]byte, len(msg))
	if _, err := io.ReadFull(conn, buf); err != nil {
		t.Fatal(err)
	}
	if string(buf) != msg {
		t.Fatalf("tunnel echo mismatch: %q", string(buf))
	}
	if err := m.Reconcile(nil); err != nil {
		t.Fatal(err)
	}
	if len(m.runners) != 0 {
		t.Fatal("tunnel runner was not stopped")
	}
}

func TestSSHServerProxyAndStats(t *testing.T) {
	// Simple TCP echo target.
	target, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer target.Close()
	go func() {
		for {
			c, err := target.Accept()
			if err != nil {
				return
			}
			go func() {
				defer c.Close()
				_, _ = io.Copy(c, c)
			}()
		}
	}()

	c := &config{state: nodeState{Applied: map[string]string{}, Pending: map[string]*Stat{}, WGLast: map[string]int64{}}}
	hostKey, err := ensureSSHHostKey(c)
	if err != nil {
		t.Fatal(err)
	}
	// Reserve a free port, then hand it to the SSH server.
	tmp, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	port := tmp.Addr().(*net.TCPAddr).Port
	_ = tmp.Close()

	const uuid = "11111111-1111-4111-8111-111111111111"
	srv, err := newSSHServer(hostKey, sshInbound{Tag: "in-9", Port: port, Users: []sshUser{{Name: "u1", Password: "pw", UUID: uuid}}})
	if err != nil {
		t.Fatal(err)
	}
	defer srv.Close()

	addr := fmt.Sprintf("127.0.0.1:%d", port)
	badCfg := &ssh.ClientConfig{User: "u1", Auth: []ssh.AuthMethod{ssh.Password("wrong")}, HostKeyCallback: ssh.InsecureIgnoreHostKey(), Timeout: 5 * time.Second}
	if cl, err := ssh.Dial("tcp", addr, badCfg); err == nil {
		_ = cl.Close()
		t.Fatal("SSH login with wrong password should fail")
	}

	client, err := ssh.Dial("tcp", addr, &ssh.ClientConfig{
		User: "u1", Auth: []ssh.AuthMethod{ssh.Password("pw")},
		HostKeyCallback: ssh.InsecureIgnoreHostKey(), Timeout: 5 * time.Second,
	})
	if err != nil {
		t.Fatalf("ssh dial: %v", err)
	}
	conn, err := client.Dial("tcp", target.Addr().String())
	if err != nil {
		t.Fatalf("ssh direct-tcpip dial: %v", err)
	}
	msg := strings.Repeat("hello-speedvpn", 64)
	if _, err := io.WriteString(conn, msg); err != nil {
		t.Fatal(err)
	}
	buf := make([]byte, len(msg))
	if _, err := io.ReadFull(conn, buf); err != nil {
		t.Fatal(err)
	}
	if string(buf) != msg {
		t.Fatal("echo payload mismatch through SSH tunnel")
	}
	_ = conn.Close()
	_ = client.Close()

	// Once the connection is closed the server reports the per-user counters.
	deadline := time.Now().Add(3 * time.Second)
	var got *Stat
	for time.Now().Before(deadline) {
		if d := srv.Drain(); d[uuid] != nil {
			got = d[uuid]
			break
		}
		time.Sleep(20 * time.Millisecond)
	}
	if got == nil {
		t.Fatal("no SSH traffic counters recorded")
	}
	if got.Up < int64(len(msg)) || got.Down < int64(len(msg)) {
		t.Fatalf("unexpected SSH counters: %#v", got)
	}
}

func TestSSHInboundHashStable(t *testing.T) {
	a := sshInbound{Tag: "in-1", Port: 2222, Users: []sshUser{{Name: "u1", Password: "p", UUID: "x"}}}
	b := sshInbound{Tag: "in-1", Port: 2222, Users: []sshUser{{Name: "u1", Password: "p", UUID: "x"}}}
	if sshInboundHash(a) != sshInboundHash(b) {
		t.Fatal("ssh inbound hash is not stable")
	}
	b.Users[0].Password = "q"
	if sshInboundHash(a) == sshInboundHash(b) {
		t.Fatal("ssh inbound hash ignores password changes")
	}
}
