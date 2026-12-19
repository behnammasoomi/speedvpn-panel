package main

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"os/exec"
	"strconv"
	"strings"
	"time"
)

// isUUID reports whether s looks like a canonical 8-4-4-4-12 hex UUID.
func isUUID(s string) bool {
	if len(s) != 36 {
		return false
	}
	for i := 0; i < len(s); i++ {
		c := s[i]
		if i == 8 || i == 13 || i == 18 || i == 23 {
			if c != '-' {
				return false
			}
			continue
		}
		if !(c >= '0' && c <= '9' || c >= 'a' && c <= 'f' || c >= 'A' && c <= 'F') {
			return false
		}
	}
	return true
}

// addUserStat accumulates one `user>>><uuid>>>>traffic>>>uplink|downlink` counter.
func addUserStat(res map[string]*Stat, name string, val int64) {
	if val <= 0 {
		return
	}
	parts := strings.Split(name, ">>>")
	if len(parts) != 4 || parts[0] != "user" || parts[2] != "traffic" || !isUUID(parts[1]) {
		return
	}
	st := res[parts[1]]
	if st == nil {
		st = &Stat{}
		res[parts[1]] = st
	}
	switch parts[3] {
	case "uplink":
		st.Up += val
	case "downlink":
		st.Down += val
	}
}

type statJSONValue int64

func (v *statJSONValue) UnmarshalJSON(b []byte) error {
	s := strings.Trim(strings.TrimSpace(string(b)), `"`)
	if s == "" || s == "null" {
		*v = 0
		return nil
	}
	n, err := strconv.ParseInt(s, 10, 64)
	if err != nil {
		return err
	}
	*v = statJSONValue(n)
	return nil
}

// parseStats reads the stats output of sing-box (HTTP JSON) or xray
// (`xray api statsquery`, JSON in current releases, protobuf text in older).
func parseStats(out string) map[string]*Stat {
	res := map[string]*Stat{}
	trimmed := strings.TrimSpace(out)

	if strings.HasPrefix(trimmed, "{") {
		var resp struct {
			Stat []struct {
				Name  string        `json:"name"`
				Value statJSONValue `json:"value"`
			} `json:"stat"`
		}
		if err := json.Unmarshal([]byte(trimmed), &resp); err == nil {
			for _, item := range resp.Stat {
				addUserStat(res, item.Name, int64(item.Value))
			}
			return res
		}
	}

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
			val, err := strconv.ParseInt(strings.TrimSpace(strings.TrimPrefix(line, "value:")), 10, 64)
			if err == nil {
				addUserStat(res, curName, val)
			}
			curName = ""
		}
	}
	return res
}

func mergeStats(dst map[string]*Stat, src map[string]*Stat) {
	for id, s := range src {
		if s == nil || (s.Up == 0 && s.Down == 0) {
			continue
		}
		d := dst[id]
		if d == nil {
			d = &Stat{}
			dst[id] = d
		}
		d.Up += s.Up
		d.Down += s.Down
	}
}

// collectAllStats gathers per-user counters from every engine that supports
// accounting and adds them to the pending map that will be sent to the panel.
func (c *config) collectAllStats(ctx context.Context) {
	res := map[string]*Stat{}
	mergeStats(res, c.singboxStats(ctx))
	mergeStats(res, c.xrayStats(ctx))
	mergeStats(res, c.wireguardStats(ctx))
	for _, s := range c.sshServers {
		if s != nil {
			mergeStats(res, s.Drain())
		}
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	for id, s := range res {
		d := c.state.Pending[id]
		if d == nil {
			d = &Stat{}
			c.state.Pending[id] = d
		}
		d.Up += s.Up
		d.Down += s.Down
	}
}

// singboxStats fetches the SpeedVPN HTTP stats endpoint of the patched
// sing-box build. The endpoint resets counters after each read.
func (c *config) singboxStats(ctx context.Context) map[string]*Stat {
	cctx, cancel := context.WithTimeout(ctx, 6*time.Second)
	defer cancel()
	req, err := http.NewRequestWithContext(cctx, http.MethodGet, sbStatsURL, nil)
	if err != nil {
		return nil
	}
	client := &http.Client{Timeout: 6 * time.Second}
	resp, err := client.Do(req)
	if err != nil {
		return nil
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return nil
	}
	body, err := io.ReadAll(io.LimitReader(resp.Body, 8<<20))
	if err != nil {
		return nil
	}
	return parseStats(string(body))
}

// xrayStats queries the Xray stats API.
func (c *config) xrayStats(ctx context.Context) map[string]*Stat {
	bin := c.binaryPath(c.xrayBin)
	if bin == "" {
		return nil
	}
	cctx, cancel := context.WithTimeout(ctx, 15*time.Second)
	defer cancel()
	out, err := exec.CommandContext(cctx, bin, "api", "statsquery", "--server="+xrayAPIAddr, "-reset").CombinedOutput()
	if err != nil {
		return nil
	}
	return parseStats(string(out))
}

// wireguardStats computes per-peer deltas from `wg show <iface> dump`.
// From the server's point of view rx is the peer's upload and tx its download.
func (c *config) wireguardStats(ctx context.Context) map[string]*Stat {
	if c.current == nil || len(c.current.WGPeers) == 0 {
		return nil
	}
	bin := c.binaryPath("wg")
	if bin == "" {
		return nil
	}
	res := map[string]*Stat{}
	c.mu.Lock()
	defer c.mu.Unlock()
	for _, wm := range c.current.WGPeers {
		if wm.Interface == "" || len(wm.Peers) == 0 {
			continue
		}
		cctx, cancel := context.WithTimeout(ctx, 10*time.Second)
		out, err := exec.CommandContext(cctx, bin, "show", wm.Interface, "dump").Output()
		cancel()
		if err != nil {
			continue
		}
		lines := strings.Split(strings.TrimSpace(string(out)), "\n")
		for _, line := range lines[1:] { // first line describes the interface itself
			fields := strings.Split(line, "\t")
			if len(fields) < 8 {
				continue
			}
			pub := fields[0]
			uuid, ok := wm.Peers[pub]
			if !ok {
				continue
			}
			rx, err1 := strconv.ParseInt(fields[5], 10, 64)
			tx, err2 := strconv.ParseInt(fields[6], 10, 64)
			if err1 != nil || err2 != nil {
				continue
			}
			keyRx := wm.Interface + "|" + pub + "|rx"
			keyTx := wm.Interface + "|" + pub + "|tx"
			dRx := rx - c.state.WGLast[keyRx]
			dTx := tx - c.state.WGLast[keyTx]
			if dRx < 0 {
				dRx = 0
			}
			if dTx < 0 {
				dTx = 0
			}
			c.state.WGLast[keyRx] = rx
			c.state.WGLast[keyTx] = tx
			if dRx == 0 && dTx == 0 {
				continue
			}
			s := res[uuid]
			if s == nil {
				s = &Stat{}
				res[uuid] = s
			}
			s.Up += dRx
			s.Down += dTx
		}
	}
	return res
}

// parseWGShow is a small helper used by tests.
func parseWGShow(out string) map[string][2]int64 {
	res := map[string][2]int64{}
	lines := strings.Split(strings.TrimSpace(out), "\n")
	for i, line := range lines {
		if i == 0 {
			continue
		}
		fields := strings.Split(line, "\t")
		if len(fields) < 8 {
			continue
		}
		rx, err1 := strconv.ParseInt(fields[5], 10, 64)
		tx, err2 := strconv.ParseInt(fields[6], 10, 64)
		if err1 != nil || err2 != nil {
			continue
		}
		res[fields[0]] = [2]int64{rx, tx}
	}
	return res
}

func (c *config) describeCore(name, bin string) string {
	if bin == "" {
		return ""
	}
	bp := c.binaryPath(bin)
	if bp == "" {
		return ""
	}
	cctx, cancel := context.WithTimeout(context.Background(), 4*time.Second)
	defer cancel()
	out, err := exec.CommandContext(cctx, bp, "version").CombinedOutput()
	if err != nil {
		return ""
	}
	line := strings.TrimSpace(strings.SplitN(string(out), "\n", 2)[0])
	if len(line) > 120 {
		line = line[:120]
	}
	return fmt.Sprintf("%s", line)
}
