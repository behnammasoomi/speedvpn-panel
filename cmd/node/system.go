package main

import (
	"context"
	"runtime"
	"strings"
)

func (c *config) collectSystem() NodeSystem {
	s := NodeSystem{
		Hostname: c.hostname,
		OS:       runtime.GOOS,
		Arch:     runtime.GOARCH,
		CPUCores: runtime.NumCPU(),
	}
	s.UptimeSec = readUptime()
	s.MemTotal, s.MemUsed = readMem()
	s.DiskTotal, s.DiskUsed = diskUsage("/")
	s.Load1, s.Load5, s.Load15 = readLoad()
	s.CPUPercent = c.cpuPercent()
	return s
}

// cpuPercent computes CPU utilisation between two syncs.
func (c *config) cpuPercent() float64 {
	cur := readCPUSample()
	prev := c.lastCPU
	c.lastCPU = cur
	if prev.total == 0 || cur.total <= prev.total {
		return 0
	}
	dt := float64(cur.total - prev.total)
	di := float64(cur.idle - prev.idle)
	p := (dt - di) / dt * 100
	if p < 0 {
		p = 0
	}
	if p > 100 {
		p = 100
	}
	return float64(int(p*10)) / 10
}

// collectServices reports systemd unit state for every engine the agent knows.
func (c *config) collectServices(ctx context.Context) (map[string]bool, map[string]string) {
	status := map[string]bool{}
	errors := map[string]string{}
	if c.dryRun {
		return status, errors
	}
	if c.binaryPath("systemctl") == "" {
		return status, errors
	}
	units := []string{"speedvpn-sing-box", "speedvpn-xray", "speedvpn-node"}
	seen := map[string]bool{}
	for _, u := range units {
		seen[u] = true
	}
	if c.current != nil {
		for _, d := range c.current.Daemons {
			if d.Unit != "" && !seen[d.Unit] {
				units = append(units, d.Unit)
				seen[d.Unit] = true
			}
		}
	}
	for _, u := range units {
		out, err := c.systemctl(ctx, "is-active", u)
		active := err == nil && strings.TrimSpace(out) == "active"
		status[u] = active
		if !active {
			msg := strings.TrimSpace(out)
			if msg == "" {
				msg = "inactive"
			}
			errors[u] = msg
		}
	}
	return status, errors
}

// collectVersions reads the version banner of every installed core.
func (c *config) collectVersions(ctx context.Context) map[string]string {
	out := map[string]string{}
	cores := []struct{ name, bin string }{
		{"sing-box", c.singboxBin},
		{"xray", c.xrayBin},
		{"mita", "mita"},
		{"mtg", "mtg"},
		{"sing-box-extended", "sing-box-extended"},
		{"ocserv", "ocserv"},
		{"wg-quick", "wg-quick"},
	}
	for _, core := range cores {
		if v := c.describeCore(core.name, core.bin); v != "" {
			out[core.name] = v
		}
	}
	return out
}

// collectBins reports which helper binaries are installed on the node.
func (c *config) collectBins() map[string]bool {
	out := map[string]bool{}
	for _, name := range []string{
		"sing-box", "xray", "mita", "mtg", "sing-box-extended", "ocserv",
		"wg-quick", "wg", "iptables", "systemctl", "mita", "ocpasswd",
	} {
		out[name] = c.binaryPath(name) != ""
	}
	return out
}
