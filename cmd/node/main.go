package main

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"flag"
	"fmt"
	"io"
	"log"
	"net/http"
	"os"
	"os/exec"
	"os/signal"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"syscall"
	"time"
)

const nodeVersion = "0.2.0"

// Fixed paths shared with the panel (see cmd/panel/render.go).
const (
	sbConfigPath   = "/etc/speedvpn/sing-box/config.json"
	xrayConfigPath = "/etc/speedvpn/xray/config.json"
	sbStatsURL     = "http://127.0.0.1:10086/stats?reset=1"
	xrayAPIAddr    = "127.0.0.1:10085"
)

// ---------- desired-state types (must match cmd/panel/render.go) ----------

type Stat struct {
	Up   int64 `json:"up"`
	Down int64 `json:"down"`
}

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
	Network    string `json:"network"`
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
	Peers     map[string]string `json:"peers"`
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

// ---------- panel protocol ----------

type NodeSystem struct {
	Hostname   string  `json:"hostname"`
	OS         string  `json:"os"`
	Arch       string  `json:"arch"`
	UptimeSec  int64   `json:"uptime_sec"`
	CPUPercent float64 `json:"cpu_percent"`
	CPUCores   int     `json:"cpu_cores"`
	Load1      float64 `json:"load1"`
	Load5      float64 `json:"load5"`
	Load15     float64 `json:"load15"`
	MemTotal   uint64  `json:"mem_total"`
	MemUsed    uint64  `json:"mem_used"`
	DiskTotal  uint64  `json:"disk_total"`
	DiskUsed   uint64  `json:"disk_used"`
}

type syncReq struct {
	Token         string            `json:"token"`
	Hostname      string            `json:"hostname"`
	Version       string            `json:"version"`
	Stats         map[string]*Stat  `json:"stats"`
	System        *NodeSystem       `json:"system,omitempty"`
	ServiceStatus map[string]bool   `json:"service_status,omitempty"`
	ServiceErrors map[string]string `json:"service_errors,omitempty"`
	CoreVersions  map[string]string `json:"core_versions,omitempty"`
	InstalledBins map[string]bool   `json:"installed_bins,omitempty"`
}

type syncResp struct {
	Hash   string      `json:"hash"`
	Config *nodeConfig `json:"config"`
}

// ---------- agent state ----------

type nodeState struct {
	Hash       string            `json:"hash"`
	Pending    map[string]*Stat  `json:"pending"`
	Applied    map[string]string `json:"applied,omitempty"`
	SSHHostKey string            `json:"ssh_host_key,omitempty"`
	WGLast     map[string]int64  `json:"wg_last,omitempty"`
}

func loadState(path string) nodeState {
	st := nodeState{Pending: map[string]*Stat{}, Applied: map[string]string{}, WGLast: map[string]int64{}}
	if path != "" {
		if b, err := os.ReadFile(path); err == nil {
			_ = json.Unmarshal(b, &st)
		}
	}
	if st.Pending == nil {
		st.Pending = map[string]*Stat{}
	}
	if st.Applied == nil {
		st.Applied = map[string]string{}
	}
	if st.WGLast == nil {
		st.WGLast = map[string]int64{}
	}
	return st
}

func saveState(path string, st *nodeState) {
	if path == "" {
		return
	}
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		return
	}
	b, _ := json.MarshalIndent(st, "", "  ")
	tmp := path + ".tmp"
	if err := os.WriteFile(tmp, b, 0o600); err == nil {
		_ = os.Rename(tmp, path)
	}
}

// ---------- config ----------

type config struct {
	panel      string
	token      string
	root       string
	singboxBin string
	xrayBin    string
	statePath  string
	dryRun     bool
	interval   time.Duration
	httpClient *http.Client
	hostname   string

	mu         sync.Mutex
	state      nodeState
	current    *nodeConfig
	sshServers map[string]*sshServer
	tunnels    *tunnelManager
	lastCPU    cpuSample
	iteration  int
	sysInfo    NodeSystem
	binCache   map[string]bool
	verCache   map[string]string
}

func envOr(k, d string) string {
	if v := strings.TrimSpace(os.Getenv(k)); v != "" {
		return v
	}
	return d
}

// hostPath maps a panel-provided absolute path into the configured root. In
// production root is empty and paths are used as-is.
func (c *config) hostPath(p string) string {
	if c.root == "" || c.root == "/" {
		return p
	}
	return filepath.Join(c.root, filepath.FromSlash(strings.TrimPrefix(p, "/")))
}

func (c *config) writeFiles(files []fileSpec) error {
	for _, f := range files {
		if strings.TrimSpace(f.Path) == "" {
			continue
		}
		p := c.hostPath(f.Path)
		mode := os.FileMode(0o600)
		if f.Mode == 0o700 {
			mode = 0o700
		}
		if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
			return fmt.Errorf("mkdir %s: %w", filepath.Dir(p), err)
		}
		if err := os.WriteFile(p, []byte(f.Content), mode); err != nil {
			return fmt.Errorf("write %s: %w", p, err)
		}
		_ = os.Chmod(p, mode)
	}
	return nil
}

func (c *config) writeCoreConfig(cfg *coreConfig, panelPath string) (string, error) {
	if cfg == nil || !cfg.Enabled || len(cfg.Config) == 0 {
		return "", nil
	}
	var pretty bytes.Buffer
	if err := json.Indent(&pretty, cfg.Config, "", "  "); err != nil {
		pretty.Write(cfg.Config)
	}
	p := c.hostPath(panelPath)
	if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
		return "", err
	}
	tmp := p + ".tmp"
	if err := os.WriteFile(tmp, pretty.Bytes(), 0o600); err != nil {
		return "", err
	}
	if err := os.Rename(tmp, p); err != nil {
		return "", err
	}
	if err := c.writeFiles(cfg.Files); err != nil {
		return "", err
	}
	return p, nil
}

// systemctl reports whether systemd is available.
func (c *config) systemctl(ctx context.Context, args ...string) (string, error) {
	if c.dryRun {
		return "", nil
	}
	cctx, cancel := context.WithTimeout(ctx, 40*time.Second)
	defer cancel()
	cmd := exec.CommandContext(cctx, "systemctl", args...)
	out, err := cmd.CombinedOutput()
	return strings.TrimSpace(string(out)), err
}

func (c *config) unitActive(ctx context.Context, unit string) bool {
	if c.dryRun {
		return false
	}
	out, err := c.systemctl(ctx, "is-active", unit)
	return err == nil && strings.TrimSpace(out) == "active"
}

func (c *config) restartUnit(ctx context.Context, unit string) error {
	if c.dryRun {
		log.Printf("dry-run: would restart %s", unit)
		return nil
	}
	if _, err := c.systemctl(ctx, "enable", unit); err != nil {
		// enable can fail on transient units; restart is what matters
		log.Printf("systemctl enable %s: %v", unit, err)
	}
	out, err := c.systemctl(ctx, "restart", unit)
	if err != nil {
		return fmt.Errorf("systemctl restart %s: %v: %s", unit, err, out)
	}
	return nil
}

func (c *config) stopUnit(ctx context.Context, unit string) {
	if c.dryRun {
		return
	}
	_, _ = c.systemctl(ctx, "stop", unit)
	_, _ = c.systemctl(ctx, "disable", unit)
}

func (c *config) binaryPath(name string) string {
	if name == "" {
		return ""
	}
	if strings.ContainsAny(name, `/\`) {
		if st, err := os.Stat(name); err == nil && !st.IsDir() {
			return name
		}
		return ""
	}
	if p, err := exec.LookPath(name); err == nil {
		return p
	}
	return ""
}

// ---------- main loop ----------

func (c *config) runOnce(ctx context.Context) {
	c.iteration++

	// 1. collect traffic counters (never in dry-run)
	if !c.dryRun {
		c.collectAllStats(ctx)
	}

	// 2. build the sync request
	sysInfo := c.collectSystem()
	status, serrs := c.collectServices(ctx)
	req := syncReq{
		Token:         c.token,
		Hostname:      c.hostname,
		Version:       "speedvpn-node/" + nodeVersion,
		Stats:         c.state.Pending,
		System:        &sysInfo,
		ServiceStatus: status,
		ServiceErrors: serrs,
	}
	if c.iteration == 1 || c.iteration%6 == 0 {
		req.CoreVersions = c.collectVersions(ctx)
		req.InstalledBins = c.collectBins()
	}
	body, _ := json.Marshal(req)
	httpReq, err := http.NewRequestWithContext(ctx, http.MethodPost, strings.TrimRight(c.panel, "/")+"/api/node/sync", bytes.NewReader(body))
	if err != nil {
		log.Printf("sync request error: %v", err)
		return
	}
	httpReq.Header.Set("Content-Type", "application/json")
	resp, err := c.httpClient.Do(httpReq)
	if err != nil {
		log.Printf("sync failed: %v", err)
		c.persist()
		return
	}
	defer resp.Body.Close()
	respBody, _ := io.ReadAll(io.LimitReader(resp.Body, 16<<20))
	if resp.StatusCode != http.StatusOK {
		log.Printf("sync rejected (%d): %s", resp.StatusCode, strings.TrimSpace(string(respBody)))
		c.persist()
		return
	}
	var sr syncResp
	if err := json.Unmarshal(respBody, &sr); err != nil {
		log.Printf("invalid sync response: %v", err)
		return
	}

	// 3. the panel accepted the stats in this sync: clear them before applying
	//    a new config so a failed restart can never double count traffic.
	c.state.Pending = map[string]*Stat{}
	c.state.Hash = sr.Hash
	c.persist()

	// 4. apply the desired state
	if sr.Config == nil {
		return
	}
	if err := c.applyNodeConfig(ctx, sr.Config); err != nil {
		log.Printf("apply config: %v", err)
	}
	c.current = sr.Config
	c.persist()
}

func (c *config) persist() {
	c.mu.Lock()
	defer c.mu.Unlock()
	saveState(c.statePath, &c.state)
}

// applyNodeConfig reconciles every engine on the node with the panel state.
func (c *config) applyNodeConfig(ctx context.Context, cfg *nodeConfig) error {
	var problems []string
	record := func(what string, err error) {
		if err != nil {
			log.Printf("%s: %v", what, err)
			problems = append(problems, what+": "+err.Error())
		}
	}

	// --- sing-box ---
	if cfg.SingBox != nil && cfg.SingBox.Enabled {
		record("sing-box", c.applyCore(ctx, "singbox", "speedvpn-sing-box", sbConfigPath, cfg.SingBox, c.singboxBin, []string{"check", "-c"}))
	} else if _, ok := c.state.Applied["singbox"]; ok {
		c.stopUnit(ctx, "speedvpn-sing-box")
		delete(c.state.Applied, "singbox")
	}

	// --- xray ---
	if cfg.Xray != nil && cfg.Xray.Enabled {
		record("xray", c.applyCore(ctx, "xray", "speedvpn-xray", xrayConfigPath, cfg.Xray, c.xrayBin, []string{"run", "-test", "-config"}))
	} else if _, ok := c.state.Applied["xray"]; ok {
		c.stopUnit(ctx, "speedvpn-xray")
		delete(c.state.Applied, "xray")
	}

	// --- external daemons ---
	record("daemons", c.applyDaemons(ctx, cfg.Daemons))

	// --- ssh server ---
	if err := c.applySSH(cfg.SSH); err != nil {
		record("ssh", err)
	}

	// --- tunnels ---
	if c.tunnels == nil {
		c.tunnels = newTunnelManager(c.dryRun)
	}
	if err := c.tunnels.Reconcile(cfg.Tunnels); err != nil {
		record("tunnels", err)
	}

	// --- wireguard peer map for stats ---
	c.current = cfg

	if len(problems) > 0 {
		return fmt.Errorf("%s", strings.Join(problems, "; "))
	}
	return nil
}

// applyCore writes a core config and restarts its unit when the hash changed.
func (c *config) applyCore(ctx context.Context, key, unit, panelPath string, cc *coreConfig, bin string, checkArgs []string) error {
	path, err := c.writeCoreConfig(cc, panelPath)
	if err != nil {
		return err
	}
	if path == "" {
		return nil
	}
	// validate with the core binary when available
	if bp := c.binaryPath(bin); bp != "" {
		args := append([]string{}, checkArgs...)
		args = append(args, path)
		cctx, cancel := context.WithTimeout(ctx, 30*time.Second)
		out, cerr := exec.CommandContext(cctx, bp, args...).CombinedOutput()
		cancel()
		if cerr != nil {
			return fmt.Errorf("%s validation failed: %v: %s", key, cerr, strings.TrimSpace(string(out)))
		}
	}
	if c.state.Applied[key] == cc.Hash && c.unitActive(ctx, unit) {
		return nil
	}
	if err := c.restartUnit(ctx, unit); err != nil {
		return err
	}
	c.state.Applied[key] = cc.Hash
	return nil
}

// applyDaemons writes unit files and reconciles systemd units.
func (c *config) applyDaemons(ctx context.Context, daemons []daemonConfig) error {
	want := map[string]bool{}
	var unitChanged bool
	var errs []string
	for _, d := range daemons {
		if d.Unit == "" {
			continue
		}
		want[d.Unit] = true
		unitPath := c.hostPath("/etc/systemd/system/" + d.Unit + ".service")
		if d.UnitFile != "" {
			if err := c.writeFiles([]fileSpec{{Path: "/etc/systemd/system/" + d.Unit + ".service", Content: d.UnitFile, Mode: 0o600}}); err != nil {
				errs = append(errs, d.Name+": "+err.Error())
				continue
			}
			_ = unitPath
			unitChanged = true
		}
		if err := c.writeFiles(d.Files); err != nil {
			errs = append(errs, d.Name+": "+err.Error())
			continue
		}
		if d.Binary != "" && c.binaryPath(d.Binary) == "" {
			errs = append(errs, d.Name+": binary "+d.Binary+" is not installed")
			continue
		}
		if c.state.Applied["daemon:"+d.Name] == d.Hash && c.unitActive(ctx, d.Unit) {
			continue
		}
		if err := c.restartUnit(ctx, d.Unit); err != nil {
			errs = append(errs, d.Name+": "+err.Error())
			continue
		}
		c.state.Applied["daemon:"+d.Name] = d.Hash
	}
	// stop units that disappeared from the desired state
	for key := range c.state.Applied {
		if !strings.HasPrefix(key, "daemon:") {
			continue
		}
		name := strings.TrimPrefix(key, "daemon:")
		found := false
		for _, d := range daemons {
			if d.Name == name {
				found = true
				break
			}
		}
		if found {
			continue
		}
		// find the unit name from the previous config
		if c.current != nil {
			for _, d := range c.current.Daemons {
				if d.Name == name && d.Unit != "" && !want[d.Unit] {
					c.stopUnit(ctx, d.Unit)
					_ = os.Remove(c.hostPath("/etc/systemd/system/" + d.Unit + ".service"))
					unitChanged = true
				}
			}
		}
		delete(c.state.Applied, key)
	}
	if unitChanged && !c.dryRun {
		_, _ = c.systemctl(ctx, "daemon-reload")
	}
	if len(errs) > 0 {
		return fmt.Errorf("%s", strings.Join(errs, "; "))
	}
	return nil
}

func main() {
	var c config
	flag.StringVar(&c.panel, "panel", envOr("PANEL_URL", ""), "panel base URL (e.g. http://1.2.3.4:2095)")
	flag.StringVar(&c.token, "token", envOr("NODE_TOKEN", ""), "node token from the panel")
	flag.StringVar(&c.root, "root", envOr("NODE_ROOT", "/"), "root prefix used for all written files (testing only)")
	flag.StringVar(&c.singboxBin, "singbox-bin", envOr("SINGBOX_BIN", "sing-box"), "path to the sing-box binary")
	flag.StringVar(&c.xrayBin, "xray-bin", envOr("XRAY_BIN", "xray"), "path to the xray binary")
	flag.StringVar(&c.statePath, "state", envOr("NODE_STATE", "/var/lib/speedvpn-node/state.json"), "state file path")
	flag.BoolVar(&c.dryRun, "dry-run", false, "write configs but never restart services or open ports")
	flag.DurationVar(&c.interval, "interval", 10*time.Second, "sync interval")
	showVersion := flag.Bool("version", false, "print version and exit")
	flag.Parse()

	if *showVersion {
		fmt.Println("speedvpn-node", nodeVersion)
		return
	}
	if c.panel == "" || c.token == "" {
		log.Fatalf("both --panel and --token are required (or set PANEL_URL / NODE_TOKEN)")
	}
	c.hostname, _ = os.Hostname()
	c.httpClient = &http.Client{Timeout: 30 * time.Second}
	c.binCache = map[string]bool{}
	c.verCache = map[string]string{}
	if c.dryRun && (c.root == "" || c.root == "/") {
		c.root = "node-dryrun"
	}
	if c.dryRun && c.statePath == envOr("NODE_STATE", "/var/lib/speedvpn-node/state.json") {
		c.statePath = "node-state.json"
	}
	c.state = loadState(c.statePath)

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	log.Printf("speedvpn-node %s starting (panel=%s host=%s interval=%s dry-run=%v)", nodeVersion, c.panel, c.hostname, c.interval, c.dryRun)
	c.runOnce(ctx)
	ticker := time.NewTicker(c.interval)
	defer ticker.Stop()
	for {
		select {
		case <-ctx.Done():
			log.Printf("shutting down")
			if c.sshServers != nil {
				for _, s := range c.sshServers {
					s.Close()
				}
			}
			if c.tunnels != nil {
				c.tunnels.Close()
			}
			c.persist()
			return
		case <-ticker.C:
			c.runOnce(ctx)
		}
	}
}

func itoa(n int64) string { return strconv.FormatInt(n, 10) }

func hashString(s string) string {
	sum := sha256.Sum256([]byte(s))
	return hex.EncodeToString(sum[:])
}
