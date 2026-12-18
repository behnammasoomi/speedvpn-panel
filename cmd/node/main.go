package main

import (
	"bytes"
	"context"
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
	"syscall"
	"time"
)

const nodeVersion = "0.1.0"

type Stat struct {
	Up   int64 `json:"up"`
	Down int64 `json:"down"`
}

type nodeState struct {
	Hash        string           `json:"hash"`
	Pending     map[string]*Stat `json:"pending"`
	ClientUUIDs []string         `json:"client_uuids,omitempty"`
}

type syncReq struct {
	Token    string           `json:"token"`
	Hostname string           `json:"hostname"`
	Version  string           `json:"version"`
	Stats    map[string]*Stat `json:"stats"`
}

type syncResp struct {
	Hash   string          `json:"hash"`
	Config json.RawMessage `json:"config"`
}

type config struct {
	panel      string
	token      string
	xrayBin    string
	xrayConfig string
	xrayUnit   string
	statePath  string
	dryRun     bool
	interval   time.Duration
	state      nodeState
	httpClient *http.Client
	hostname   string
}

func envOr(k, d string) string {
	if v := strings.TrimSpace(os.Getenv(k)); v != "" {
		return v
	}
	return d
}

func loadState(path string) nodeState {
	st := nodeState{Pending: map[string]*Stat{}}
	b, err := os.ReadFile(path)
	if err == nil {
		_ = json.Unmarshal(b, &st)
	}
	if st.Pending == nil {
		st.Pending = map[string]*Stat{}
	}
	return st
}

func saveState(path string, st *nodeState) {
	if path == "" {
		return
	}
	_ = os.MkdirAll(filepath.Dir(path), 0o700)
	b, _ := json.MarshalIndent(st, "", "  ")
	tmp := path + ".tmp"
	if err := os.WriteFile(tmp, b, 0o600); err == nil {
		_ = os.Rename(tmp, path)
	}
}

// parseStats reads the protobuf-text output of `xray api statsquery`.
func parseStats(out string) map[string]*Stat {
	res := map[string]*Stat{}
	curName := ""
	for _, raw := range strings.Split(out, "\n") {
		line := strings.TrimSpace(raw)
		if strings.HasPrefix(line, "name:") {
			q1 := strings.IndexByte(line, '"')
			q2 := strings.LastIndexByte(line, '"')
			if q1 >= 0 && q2 > q1 {
				curName = line[q1+1 : q2]
			}
			continue
		}
		if strings.HasPrefix(line, "value:") && curName != "" {
			parts := strings.Split(curName, ">>>")
			curName = ""
			if len(parts) != 4 || parts[0] != "user" || parts[2] != "traffic" {
				continue
			}
			val, err := strconv.ParseInt(strings.TrimSpace(strings.TrimPrefix(line, "value:")), 10, 64)
			if err != nil || val <= 0 {
				continue
			}
			uuid := parts[1]
			st := res[uuid]
			if st == nil {
				st = &Stat{}
				res[uuid] = st
			}
			if parts[3] == "uplink" {
				st.Up += val
			} else if parts[3] == "downlink" {
				st.Down += val
			}
		}
	}
	return res
}

func (c *config) runXray(ctx context.Context, args ...string) (string, error) {
	cctx, cancel := context.WithTimeout(ctx, 15*time.Second)
	defer cancel()
	cmd := exec.CommandContext(cctx, c.xrayBin, args...)
	out, err := cmd.CombinedOutput()
	return string(out), err
}

func (c *config) collectStats(ctx context.Context) (map[string]*Stat, error) {
	out, err := c.runXray(ctx, "api", "statsquery", "--server=127.0.0.1:10085", "-reset")
	if err == nil {
		return parseStats(out), nil
	}
	// Fallback: query every known user explicitly (older / unusual builds).
	res := map[string]*Stat{}
	for _, uuid := range c.state.ClientUUIDs {
		for _, dir := range []string{"uplink", "downlink"} {
			name := "user>>>" + uuid + ">>>traffic>>>" + dir
			o, e := c.runXray(ctx, "api", "statsquery", "--server=127.0.0.1:10085", "-reset", "-name", name)
			if e != nil {
				continue
			}
			m := parseStats(o)
			for id, s := range m {
				d := res[id]
				if d == nil {
					d = &Stat{}
					res[id] = d
				}
				d.Up += s.Up
				d.Down += s.Down
			}
		}
	}
	return res, nil
}

func extractUUIDs(cfg json.RawMessage) []string {
	var parsed struct {
		Inbounds []struct {
			Settings struct {
				Clients []struct {
					ID string `json:"id"`
				} `json:"clients"`
			} `json:"settings"`
		} `json:"inbounds"`
	}
	if err := json.Unmarshal(cfg, &parsed); err != nil {
		return nil
	}
	var ids []string
	for _, in := range parsed.Inbounds {
		for _, cl := range in.Settings.Clients {
			if cl.ID != "" {
				ids = append(ids, cl.ID)
			}
		}
	}
	return ids
}

func (c *config) writeXrayConfig(cfg json.RawMessage) error {
	var pretty bytes.Buffer
	if err := json.Indent(&pretty, cfg, "", "  "); err != nil {
		pretty.Write(cfg)
	}
	if err := os.MkdirAll(filepath.Dir(c.xrayConfig), 0o755); err != nil {
		return err
	}
	tmp := c.xrayConfig + ".tmp"
	if err := os.WriteFile(tmp, pretty.Bytes(), 0o600); err != nil {
		return err
	}
	return os.Rename(tmp, c.xrayConfig)
}

func (c *config) restartXray(ctx context.Context) error {
	if c.dryRun {
		return nil
	}
	cctx, cancel := context.WithTimeout(ctx, 40*time.Second)
	defer cancel()
	cmd := exec.CommandContext(cctx, "systemctl", "restart", c.xrayUnit)
	out, err := cmd.CombinedOutput()
	if err != nil {
		return fmt.Errorf("systemctl restart %s: %v: %s", c.xrayUnit, err, strings.TrimSpace(string(out)))
	}
	return nil
}

func (c *config) runOnce(ctx context.Context) {
	// 1. gather traffic deltas from xray
	if !c.dryRun {
		if stats, err := c.collectStats(ctx); err != nil {
			log.Printf("stats query failed: %v", err)
		} else {
			for id, s := range stats {
				d := c.state.Pending[id]
				if d == nil {
					d = &Stat{}
					c.state.Pending[id] = d
				}
				d.Up += s.Up
				d.Down += s.Down
			}
		}
	}

	// 2. sync with panel
	body, _ := json.Marshal(syncReq{
		Token:    c.token,
		Hostname: c.hostname,
		Version:  "speedvpn-node/" + nodeVersion,
		Stats:    c.state.Pending,
	})
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, strings.TrimRight(c.panel, "/")+"/api/node/sync", bytes.NewReader(body))
	if err != nil {
		log.Printf("sync request error: %v", err)
		return
	}
	req.Header.Set("Content-Type", "application/json")
	resp, err := c.httpClient.Do(req)
	if err != nil {
		log.Printf("sync failed: %v", err)
		saveState(c.statePath, &c.state)
		return
	}
	defer resp.Body.Close()
	respBody, _ := io.ReadAll(io.LimitReader(resp.Body, 8<<20))
	if resp.StatusCode != http.StatusOK {
		log.Printf("sync rejected (%d): %s", resp.StatusCode, strings.TrimSpace(string(respBody)))
		saveState(c.statePath, &c.state)
		return
	}
	var sr syncResp
	if err := json.Unmarshal(respBody, &sr); err != nil {
		log.Printf("invalid sync response: %v", err)
		return
	}

	// 3. apply config if it changed
	if sr.Hash != "" && sr.Hash != c.state.Hash && len(sr.Config) > 0 {
		if err := c.writeXrayConfig(sr.Config); err != nil {
			log.Printf("write config failed: %v", err)
			saveState(c.statePath, &c.state)
			return
		}
		if err := c.restartXray(ctx); err != nil {
			log.Printf("apply config failed: %v", err)
			saveState(c.statePath, &c.state)
			return
		}
		uuids := extractUUIDs(sr.Config)
		log.Printf("config applied (hash %.12s, %d clients)", sr.Hash, len(uuids))
		c.state.Hash = sr.Hash
		c.state.ClientUUIDs = uuids
	}

	// 4. panel accepted stats: clear pending
	c.state.Pending = map[string]*Stat{}
	saveState(c.statePath, &c.state)
}

func main() {
	var c config
	flag.StringVar(&c.panel, "panel", envOr("PANEL_URL", ""), "panel base URL (e.g. http://1.2.3.4:2095)")
	flag.StringVar(&c.token, "token", envOr("NODE_TOKEN", ""), "node token from panel")
	flag.StringVar(&c.xrayBin, "xray", envOr("XRAY_BIN", "xray"), "path to xray binary")
	flag.StringVar(&c.xrayConfig, "xray-config", envOr("XRAY_CONFIG", "/usr/local/etc/xray/config.json"), "path to xray config.json")
	flag.StringVar(&c.xrayUnit, "xray-unit", envOr("XRAY_UNIT", "xray"), "systemd unit name of xray")
	flag.StringVar(&c.statePath, "state", envOr("NODE_STATE", "/var/lib/speedvpn-node/state.json"), "state file path")
	flag.BoolVar(&c.dryRun, "dry-run", false, "do not query stats or restart xray (only write config)")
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
	c.httpClient = &http.Client{Timeout: 25 * time.Second}
	c.state = loadState(c.statePath)
	if c.dryRun && c.statePath == envOr("NODE_STATE", "/var/lib/speedvpn-node/state.json") {
		c.statePath = "node-state.json"
	}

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
			return
		case <-ticker.C:
			c.runOnce(ctx)
		}
	}
}
