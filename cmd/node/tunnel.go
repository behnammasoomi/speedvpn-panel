package main

import (
	"context"
	"fmt"
	"io"
	"log"
	"net"
	"strconv"
	"strings"
	"sync"
	"time"
)

// tunnelManager runs TCP/UDP port forwarders (the panel "Tunnels" page).
type tunnelManager struct {
	dryRun  bool
	mu      sync.Mutex
	runners map[int64]*tunnelRunner
}

type tunnelRunner struct {
	cfg     tunnelConfig
	cancel  context.CancelFunc
	closers []io.Closer
	wg      sync.WaitGroup
}

func newTunnelManager(dryRun bool) *tunnelManager {
	return &tunnelManager{dryRun: dryRun, runners: map[int64]*tunnelRunner{}}
}

func (m *tunnelManager) Reconcile(list []tunnelConfig) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	want := map[int64]tunnelConfig{}
	for _, t := range list {
		want[t.ID] = t
	}
	for id, r := range m.runners {
		t, keep := want[id]
		if !keep || t.Hash != r.cfg.Hash {
			r.stop()
			delete(m.runners, id)
		}
	}
	var errs []string
	for id, t := range want {
		if _, ok := m.runners[id]; ok {
			continue
		}
		r := &tunnelRunner{cfg: t}
		if m.dryRun {
			m.runners[id] = r
			continue
		}
		if err := r.start(); err != nil {
			errs = append(errs, fmt.Sprintf("tunnel %s: %v", t.Name, err))
			continue
		}
		m.runners[id] = r
	}
	if len(errs) > 0 {
		return fmt.Errorf("%s", strings.Join(errs, "; "))
	}
	return nil
}

func (m *tunnelManager) Close() {
	m.mu.Lock()
	defer m.mu.Unlock()
	for id, r := range m.runners {
		r.stop()
		delete(m.runners, id)
	}
}

func (r *tunnelRunner) start() error {
	ctx, cancel := context.WithCancel(context.Background())
	r.cancel = cancel
	for _, port := range r.cfg.Ports {
		if r.cfg.Network == "tcp" || r.cfg.Network == "both" || r.cfg.Network == "" {
			ln, err := net.Listen("tcp", fmt.Sprintf(":%d", port))
			if err != nil {
				r.stop()
				return fmt.Errorf("tcp :%d: %w", port, err)
			}
			r.closers = append(r.closers, ln)
			r.wg.Add(1)
			go r.serveTCP(ctx, ln)
		}
		if r.cfg.Network == "udp" || r.cfg.Network == "both" {
			pc, err := net.ListenPacket("udp", fmt.Sprintf(":%d", port))
			if err != nil {
				r.stop()
				return fmt.Errorf("udp :%d: %w", port, err)
			}
			r.closers = append(r.closers, pc)
			r.wg.Add(1)
			go r.serveUDP(ctx, pc)
		}
	}
	log.Printf("tunnel %q started (%s ports=%v -> %s:%d)", r.cfg.Name, r.cfg.Network, r.cfg.Ports, r.cfg.TargetHost, r.cfg.TargetPort)
	return nil
}

func (r *tunnelRunner) serveTCP(ctx context.Context, ln net.Listener) {
	defer r.wg.Done()
	for {
		conn, err := ln.Accept()
		if err != nil {
			return
		}
		go r.pipe(conn)
	}
}

func (r *tunnelRunner) pipe(client net.Conn) {
	defer client.Close()
	target := net.JoinHostPort(r.cfg.TargetHost, strconv.Itoa(r.cfg.TargetPort))
	upstream, err := net.DialTimeout("tcp", target, 15*time.Second)
	if err != nil {
		return
	}
	defer upstream.Close()
	done := make(chan struct{}, 2)
	go func() {
		_, _ = io.Copy(upstream, client)
		if c, ok := upstream.(*net.TCPConn); ok {
			_ = c.CloseWrite()
		}
		done <- struct{}{}
	}()
	go func() {
		_, _ = io.Copy(client, upstream)
		if c, ok := client.(*net.TCPConn); ok {
			_ = c.CloseWrite()
		}
		done <- struct{}{}
	}()
	<-done
}

func (r *tunnelRunner) serveUDP(ctx context.Context, pc net.PacketConn) {
	defer r.wg.Done()
	buf := make([]byte, 65535)
	target := net.JoinHostPort(r.cfg.TargetHost, strconv.Itoa(r.cfg.TargetPort))
	for {
		n, addr, err := pc.ReadFrom(buf)
		if err != nil {
			return
		}
		payload := make([]byte, n)
		copy(payload, buf[:n])
		go func() {
			out, err := net.DialTimeout("udp", target, 10*time.Second)
			if err != nil {
				return
			}
			defer out.Close()
			_ = out.SetDeadline(time.Now().Add(30 * time.Second))
			if _, err := out.Write(payload); err != nil {
				return
			}
			resp := make([]byte, 65535)
			rn, err := out.Read(resp)
			if err != nil {
				return
			}
			_, _ = pc.WriteTo(resp[:rn], addr)
		}()
	}
}

func (r *tunnelRunner) stop() {
	if r.cancel != nil {
		r.cancel()
	}
	for _, c := range r.closers {
		_ = c.Close()
	}
	r.closers = nil
}
