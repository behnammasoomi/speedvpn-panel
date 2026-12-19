package main

import (
	"crypto/ed25519"
	"crypto/rand"
	"crypto/subtle"
	"crypto/x509"
	"encoding/pem"
	"fmt"
	"io"
	"log"
	"net"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"golang.org/x/crypto/ssh"
)

// countingConn tracks raw bytes read/written on an SSH connection so the
// agent can report per-user traffic. SSH handshake bytes are included, which
// is negligible for long-lived tunnel connections.
type countingConn struct {
	net.Conn
	read  atomic.Int64
	write atomic.Int64
}

func (c *countingConn) Read(b []byte) (int, error) {
	n, err := c.Conn.Read(b)
	c.read.Add(int64(n))
	return n, err
}

func (c *countingConn) Write(b []byte) (int, error) {
	n, err := c.Conn.Write(b)
	c.write.Add(int64(n))
	return n, err
}

// sshServer is the built-in SSH proxy server of the node agent. It supports
// password authentication and TCP forwarding (ssh -D / ssh -L).
type sshServer struct {
	tag      string
	port     int
	users    map[string]sshUser
	ln       net.Listener
	config   *ssh.ServerConfig
	counters map[string]*Stat
	mu       sync.Mutex
	closed   atomic.Bool
	wg       sync.WaitGroup
}

func ensureSSHHostKey(c *config) (string, error) {
	if c.state.SSHHostKey != "" {
		return c.state.SSHHostKey, nil
	}
	_, priv, err := ed25519.GenerateKey(rand.Reader)
	if err != nil {
		return "", err
	}
	der, err := x509.MarshalPKCS8PrivateKey(priv)
	if err != nil {
		return "", err
	}
	pemKey := string(pem.EncodeToMemory(&pem.Block{Type: "PRIVATE KEY", Bytes: der}))
	c.state.SSHHostKey = pemKey
	return pemKey, nil
}

func newSSHServer(hostKeyPEM string, in sshInbound) (*sshServer, error) {
	signer, err := ssh.ParsePrivateKey([]byte(hostKeyPEM))
	if err != nil {
		return nil, fmt.Errorf("parse ssh host key: %w", err)
	}
	s := &sshServer{tag: in.Tag, port: in.Port, users: map[string]sshUser{}, counters: map[string]*Stat{}}
	for _, u := range in.Users {
		s.users[u.Name] = u
	}
	cfg := &ssh.ServerConfig{
		ServerVersion: "SSH-2.0-SpeedVPN",
		PasswordCallback: func(meta ssh.ConnMetadata, password []byte) (*ssh.Permissions, error) {
			u, ok := s.users[meta.User()]
			if !ok {
				return nil, fmt.Errorf("unknown user")
			}
			if subtle.ConstantTimeCompare([]byte(u.Password), password) != 1 {
				return nil, fmt.Errorf("invalid password")
			}
			return &ssh.Permissions{Extensions: map[string]string{"uuid": u.UUID}}, nil
		},
	}
	cfg.AddHostKey(signer)
	s.config = cfg
	ln, err := net.Listen("tcp", fmt.Sprintf(":%d", in.Port))
	if err != nil {
		return nil, fmt.Errorf("listen :%d: %w", in.Port, err)
	}
	s.ln = ln
	s.wg.Add(1)
	go s.serve()
	log.Printf("ssh server listening on :%d (%d users)", in.Port, len(s.users))
	return s, nil
}

func (s *sshServer) serve() {
	defer s.wg.Done()
	for {
		conn, err := s.ln.Accept()
		if err != nil {
			if s.closed.Load() {
				return
			}
			log.Printf("ssh accept: %v", err)
			time.Sleep(200 * time.Millisecond)
			continue
		}
		s.wg.Add(1)
		go func() {
			defer s.wg.Done()
			s.handleConn(conn)
		}()
	}
}

func (s *sshServer) handleConn(raw net.Conn) {
	cc := &countingConn{Conn: raw}
	defer func() {
		_ = raw.Close()
	}()
	sshConn, chans, reqs, err := ssh.NewServerConn(cc, s.config)
	if err != nil {
		return
	}
	defer sshConn.Close()
	uuid := sshConn.Permissions.Extensions["uuid"]
	go ssh.DiscardRequests(reqs)
	for newCh := range chans {
		switch newCh.ChannelType() {
		case "direct-tcpip":
			go s.handleDirect(newCh)
		case "session":
			go s.handleSession(newCh)
		default:
			_ = newCh.Reject(ssh.UnknownChannelType, "unsupported channel type")
		}
	}
	if uuid != "" {
		// Bytes read from the socket were sent by the client (client upload);
		// bytes written to the socket were sent to the client (client download).
		up := cc.read.Load()
		down := cc.write.Load()
		s.mu.Lock()
		st := s.counters[uuid]
		if st == nil {
			st = &Stat{}
			s.counters[uuid] = st
		}
		st.Up += up
		st.Down += down
		s.mu.Unlock()
	}
}

type directTCPIPRequest struct {
	DestAddr string
	DestPort uint32
	OrigAddr string
	OrigPort uint32
}

func (s *sshServer) handleDirect(newCh ssh.NewChannel) {
	var req directTCPIPRequest
	if err := ssh.Unmarshal(newCh.ExtraData(), &req); err != nil {
		_ = newCh.Reject(ssh.ConnectionFailed, "invalid request")
		return
	}
	target := net.JoinHostPort(req.DestAddr, strconv.Itoa(int(req.DestPort)))
	out, err := net.DialTimeout("tcp", target, 15*time.Second)
	if err != nil {
		_ = newCh.Reject(ssh.ConnectionFailed, err.Error())
		return
	}
	ch, requests, err := newCh.Accept()
	if err != nil {
		_ = out.Close()
		return
	}
	go ssh.DiscardRequests(requests)
	done := make(chan struct{}, 2)
	go func() {
		_, _ = io.Copy(out, ch)
		if c, ok := out.(*net.TCPConn); ok {
			_ = c.CloseWrite()
		}
		done <- struct{}{}
	}()
	go func() {
		_, _ = io.Copy(ch, out)
		_ = ch.CloseWrite()
		done <- struct{}{}
	}()
	<-done
	_ = out.Close()
	_ = ch.Close()
}

// handleSession answers the minimal set of session requests a client needs to
// probe the account; the proxy itself works through direct-tcpip channels.
func (s *sshServer) handleSession(newCh ssh.NewChannel) {
	ch, requests, err := newCh.Accept()
	if err != nil {
		return
	}
	defer ch.Close()
	for req := range requests {
		switch req.Type {
		case "shell", "exec":
			_ = req.Reply(true, nil)
			_, _ = ch.Write([]byte("SpeedVPN SSH proxy. Use dynamic port forwarding (ssh -D).\r\n"))
			_ = ch.CloseWrite()
			return
		case "pty-req", "env", "window-change":
			_ = req.Reply(true, nil)
		default:
			_ = req.Reply(false, nil)
		}
	}
}

// Drain returns and resets the per-user counters.
func (s *sshServer) Drain() map[string]*Stat {
	s.mu.Lock()
	defer s.mu.Unlock()
	out := s.counters
	s.counters = map[string]*Stat{}
	return out
}

func (s *sshServer) Close() {
	if s.closed.Swap(true) {
		return
	}
	if s.ln != nil {
		_ = s.ln.Close()
	}
}

// applySSH reconciles the built-in SSH servers with the desired state.
func (c *config) applySSH(list []sshInbound) error {
	if c.sshServers == nil {
		c.sshServers = map[string]*sshServer{}
	}
	want := map[string]sshInbound{}
	for _, in := range list {
		if in.Port > 0 {
			want[in.Tag] = in
		}
	}
	// stop servers that are no longer desired or whose definition changed
	for tag, srv := range c.sshServers {
		in, keep := want[tag]
		if !keep || in.Port != srv.port || sshInboundHash(in) != c.state.Applied["ssh:"+tag] {
			srv.Close()
			delete(c.sshServers, tag)
			delete(c.state.Applied, "ssh:"+tag)
		}
	}
	var errs []string
	for tag, in := range want {
		if _, ok := c.sshServers[tag]; ok {
			continue
		}
		if c.dryRun {
			c.state.Applied["ssh:"+tag] = sshInboundHash(in)
			continue
		}
		hostKey, err := ensureSSHHostKey(c)
		if err != nil {
			errs = append(errs, "ssh host key: "+err.Error())
			continue
		}
		srv, err := newSSHServer(hostKey, in)
		if err != nil {
			errs = append(errs, err.Error())
			continue
		}
		c.sshServers[tag] = srv
		c.state.Applied["ssh:"+tag] = sshInboundHash(in)
	}
	if len(errs) > 0 {
		return fmt.Errorf("%s", strings.Join(errs, "; "))
	}
	return nil
}

func sshInboundHash(in sshInbound) string {
	var b strings.Builder
	b.WriteString(in.Tag)
	b.WriteString("|")
	b.WriteString(strconv.Itoa(in.Port))
	for _, u := range in.Users {
		b.WriteString("|")
		b.WriteString(u.Name)
		b.WriteString(":")
		b.WriteString(u.Password)
		b.WriteString(":")
		b.WriteString(u.UUID)
	}
	return hashString(b.String())
}
