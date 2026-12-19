package main

import (
	"crypto/pbkdf2"
	"crypto/rand"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"
)

const (
	sessionTTL   = 30 * 24 * 3600 // 30 days
	pbkdf2Iter   = 120000
	pbkdf2KeyLen = 32
	schemaVer    = 2
)

type Admin struct {
	Username    string `json:"username"`
	Salt        string `json:"salt"`
	Hash        string `json:"hash"`
	Role        string `json:"role"` // owner | admin | viewer
	TOTPSecret  string `json:"totp_secret,omitempty"`
	TOTPEnabled bool   `json:"totp_enabled,omitempty"`
	CreatedAt   int64  `json:"created_at"`
}

type Session struct {
	Username  string `json:"username"`
	ExpiresAt int64  `json:"expires_at"`
}

type User struct {
	ID             int64  `json:"id"`
	Name           string `json:"name"`
	Note           string `json:"note"`
	UUID           string `json:"uuid"`
	Password       string `json:"password"`
	SubToken       string `json:"sub_token"`
	DataLimitBytes int64  `json:"data_limit_bytes"` // 0 = unlimited
	ExpireAt       int64  `json:"expire_at"`        // unix seconds, 0 = never
	UsedUp         int64  `json:"used_up"`
	UsedDown       int64  `json:"used_down"`
	Enabled        bool   `json:"enabled"`
	PlanID         int64  `json:"plan_id,omitempty"`
	CreatedAt      int64  `json:"created_at"`
	LastActive     int64  `json:"last_active,omitempty"`
}

func (u *User) Used() int64 { return u.UsedUp + u.UsedDown }

func (u *User) IsActive(now int64) bool {
	if !u.Enabled {
		return false
	}
	if u.ExpireAt > 0 && u.ExpireAt <= now {
		return false
	}
	if u.DataLimitBytes > 0 && u.Used() >= u.DataLimitBytes {
		return false
	}
	return true
}

// Login is the user name used for username/password based protocols.
func (u *User) Login() string { return "u" + itoa(u.ID) }

type Node struct {
	ID         int64  `json:"id"`
	Name       string `json:"name"`
	Address    string `json:"address"` // public address clients connect to
	Port       int    `json:"port"`    // legacy (0.1.x) single inbound port
	SNI        string `json:"sni"`     // legacy
	Flow       string `json:"flow"`    // legacy
	Token      string `json:"token"`
	PrivateKey string `json:"private_key"` // legacy
	PublicKey  string `json:"public_key"`  // legacy
	ShortID    string `json:"short_id"`    // legacy
	Enabled    bool   `json:"enabled"`
	CreatedAt  int64  `json:"created_at"`
	LastSeen   int64  `json:"last_seen"`
	RemoteHost string `json:"remote_host"`
	NodeVer    string `json:"node_version"`
	UsedUp     int64  `json:"used_up"`
	UsedDown   int64  `json:"used_down"`

	// Runtime status reported by the node agent.
	CoreVersions  map[string]string `json:"core_versions,omitempty"`
	ServiceStatus map[string]bool   `json:"service_status,omitempty"`
	ServiceErrors map[string]string `json:"service_errors,omitempty"`
	System        *NodeSystem       `json:"system,omitempty"`
	InstalledBins map[string]bool   `json:"installed_bins,omitempty"`
}

func (n *Node) Online(now int64) bool { return n.LastSeen > 0 && now-n.LastSeen < 90 }

// NodeSystem is the health snapshot sent by a node agent.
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

// Certificate is a TLS certificate/key pair stored in the panel.
type Certificate struct {
	ID         int64  `json:"id"`
	Name       string `json:"name"`
	Domain     string `json:"domain"`
	CertPEM    string `json:"cert_pem"`
	KeyPEM     string `json:"key_pem"`
	SelfSigned bool   `json:"self_signed"`
	NotBefore  int64  `json:"not_before"`
	NotAfter   int64  `json:"not_after"`
	CreatedAt  int64  `json:"created_at"`
}

// Inbound is one listening endpoint (protocol instance) on a node.
type Inbound struct {
	ID                int64          `json:"id"`
	Name              string         `json:"name"`
	NodeID            int64          `json:"node_id"`
	Protocol          string         `json:"protocol"`
	Port              int            `json:"port"`
	Enabled           bool           `json:"enabled"`
	Network           string         `json:"network,omitempty"`
	Security          string         `json:"security,omitempty"`
	SNI               string         `json:"sni,omitempty"`
	CertID            int64          `json:"cert_id,omitempty"`
	Flow              string         `json:"flow,omitempty"`
	Path              string         `json:"path,omitempty"`
	Host              string         `json:"host,omitempty"`
	ServiceName       string         `json:"service_name,omitempty"`
	RealityPrivateKey string         `json:"reality_private_key,omitempty"`
	RealityPublicKey  string         `json:"reality_public_key,omitempty"`
	RealityShortID    string         `json:"reality_short_id,omitempty"`
	UpMbps            int            `json:"up_mbps,omitempty"`
	DownMbps          int            `json:"down_mbps,omitempty"`
	ObfsType          string         `json:"obfs_type,omitempty"`
	ObfsPassword      string         `json:"obfs_password,omitempty"`
	HandshakeServer   string         `json:"handshake_server,omitempty"`
	HandshakePort     int            `json:"handshake_port,omitempty"`
	SSMethod          string         `json:"ss_method,omitempty"`
	ShadowTLSVersion  int            `json:"shadowtls_version,omitempty"`
	SnellVersion      int            `json:"snell_version,omitempty"`
	CongestionControl string         `json:"congestion_control,omitempty"`
	NaiveUDP          bool           `json:"naive_udp,omitempty"`
	Key               string         `json:"key,omitempty"`
	Encryption        string         `json:"encryption,omitempty"`
	Extra             map[string]any `json:"extra,omitempty"`
	CreatedAt         int64          `json:"created_at"`
}

// Template is a reusable inbound preset.
type Template struct {
	ID          int64          `json:"id"`
	Name        string         `json:"name"`
	Description string         `json:"description,omitempty"`
	Protocol    string         `json:"protocol"`
	Fields      map[string]any `json:"fields"`
	CreatedAt   int64          `json:"created_at"`
}

// Plan is a sellable user quota/expiry bundle.
type Plan struct {
	ID             int64  `json:"id"`
	Name           string `json:"name"`
	DataLimitBytes int64  `json:"data_limit_bytes"`
	DurationDays   int    `json:"duration_days"`
	Price          string `json:"price"`
	Description    string `json:"description"`
	Enabled        bool   `json:"enabled"`
	CreatedAt      int64  `json:"created_at"`
}

// Tunnel forwards ports on a relay node to a target host:port (the origin).
type Tunnel struct {
	ID          int64  `json:"id"`
	Name        string `json:"name"`
	RelayNodeID int64  `json:"relay_node_id"`
	TargetHost  string `json:"target_host"`
	TargetPort  int    `json:"target_port"`
	Ports       []int  `json:"ports"`
	Network     string `json:"network"` // tcp | udp | both
	Enabled     bool   `json:"enabled"`
	CreatedAt   int64  `json:"created_at"`
}

// APIToken is a scoped automation token for the panel HTTP API.
type APIToken struct {
	ID        int64    `json:"id"`
	Name      string   `json:"name"`
	Token     string   `json:"token"`
	Scopes    []string `json:"scopes"` // "read", "write" (empty = read)
	CreatedAt int64    `json:"created_at"`
	LastUsed  int64    `json:"last_used"`
}

// AuditEntry is one mutation performed through the panel.
type AuditEntry struct {
	ID     int64  `json:"id"`
	Time   int64  `json:"time"`
	Admin  string `json:"admin"`
	Action string `json:"action"`
	Detail string `json:"detail"`
	IP     string `json:"ip"`
}

type Settings struct {
	PanelBaseURL     string `json:"panel_base_url"`
	SubTitle         string `json:"sub_title"`
	SubUpdateHours   int    `json:"sub_update_hours"`
	DefaultFormat    string `json:"default_format"` // base64 | links | clash | singbox | xray
	NodeScriptURL    string `json:"node_script_url"`
	SnapshotInterval int    `json:"snapshot_interval"`
	Language         string `json:"language"` // default UI language: en | fa
}

type State struct {
	SchemaVersion  int                 `json:"schema_version"`
	SetupDone      bool                `json:"setup_done"`
	SetupToken     string              `json:"setup_token,omitempty"`
	Admins         []*Admin            `json:"admins"`
	Sessions       map[string]*Session `json:"sessions"`
	Users          []*User             `json:"users"`
	Nodes          []*Node             `json:"nodes"`
	Inbounds       []*Inbound          `json:"inbounds"`
	Certificates   []*Certificate      `json:"certificates"`
	Templates      []*Template         `json:"templates"`
	Plans          []*Plan             `json:"plans"`
	Tunnels        []*Tunnel           `json:"tunnels"`
	APITokens      []*APIToken         `json:"api_tokens"`
	Audit          []*AuditEntry       `json:"audit"`
	Settings       Settings            `json:"settings"`
	License        LicenseState        `json:"license"`
	NextUserID     int64               `json:"next_user_id"`
	NextNodeID     int64               `json:"next_node_id"`
	NextInboundID  int64               `json:"next_inbound_id"`
	NextCertID     int64               `json:"next_cert_id"`
	NextTemplateID int64               `json:"next_template_id"`
	NextPlanID     int64               `json:"next_plan_id"`
	NextTunnelID   int64               `json:"next_tunnel_id"`
	NextTokenID    int64               `json:"next_token_id"`
	NextAuditID    int64               `json:"next_audit_id"`
	CreatedAt      int64               `json:"created_at"`
}

type Store struct {
	mu   sync.RWMutex
	path string
	dir  string
	st   *State
}

const defaultNodeScriptURL = "https://raw.githubusercontent.com/behnammasoomi/speedvpn-panel/main/scripts/install-node.sh"

func defaultSettings() Settings {
	return Settings{
		SubTitle:         "SpeedVPN",
		SubUpdateHours:   12,
		DefaultFormat:    "base64",
		NodeScriptURL:    defaultNodeScriptURL,
		SnapshotInterval: 10,
		Language:         "en",
	}
}

func OpenStore(dataDir string) (*Store, error) {
	if err := os.MkdirAll(dataDir, 0o700); err != nil {
		return nil, err
	}
	s := &Store{path: filepath.Join(dataDir, "state.json"), dir: dataDir}
	if b, err := os.ReadFile(s.path); err == nil {
		var st State
		if err := json.Unmarshal(b, &st); err != nil {
			return nil, fmt.Errorf("state.json is corrupted: %w", err)
		}
		s.st = &st
	} else if errors.Is(err, os.ErrNotExist) {
		s.st = &State{
			SchemaVersion:  schemaVer,
			Admins:         []*Admin{},
			Sessions:       map[string]*Session{},
			Users:          []*User{},
			Nodes:          []*Node{},
			Inbounds:       []*Inbound{},
			Certificates:   []*Certificate{},
			Templates:      []*Template{},
			Plans:          []*Plan{},
			Tunnels:        []*Tunnel{},
			APITokens:      []*APIToken{},
			Audit:          []*AuditEntry{},
			Settings:       defaultSettings(),
			NextUserID:     1,
			NextNodeID:     1,
			NextInboundID:  1,
			NextCertID:     1,
			NextTemplateID: 1,
			NextPlanID:     1,
			NextTunnelID:   1,
			NextTokenID:    1,
			NextAuditID:    1,
			CreatedAt:      time.Now().Unix(),
		}
	} else {
		return nil, err
	}
	s.normalize()
	if err := s.saveLocked(); err != nil {
		return nil, err
	}
	return s, nil
}

// normalize fills defaults, repairs slices and migrates older state files.
func (s *Store) normalize() {
	st := s.st
	if st.Sessions == nil {
		st.Sessions = map[string]*Session{}
	}
	if st.Admins == nil {
		st.Admins = []*Admin{}
	}
	if st.Users == nil {
		st.Users = []*User{}
	}
	if st.Nodes == nil {
		st.Nodes = []*Node{}
	}
	if st.Inbounds == nil {
		st.Inbounds = []*Inbound{}
	}
	if st.Certificates == nil {
		st.Certificates = []*Certificate{}
	}
	if st.Templates == nil {
		st.Templates = []*Template{}
	}
	if st.Plans == nil {
		st.Plans = []*Plan{}
	}
	if st.Tunnels == nil {
		st.Tunnels = []*Tunnel{}
	}
	if st.APITokens == nil {
		st.APITokens = []*APIToken{}
	}
	if st.Audit == nil {
		st.Audit = []*AuditEntry{}
	}
	if st.NextUserID < 1 {
		st.NextUserID = 1
	}
	if st.NextNodeID < 1 {
		st.NextNodeID = 1
	}
	if st.NextInboundID < 1 {
		st.NextInboundID = 1
	}
	if st.NextCertID < 1 {
		st.NextCertID = 1
	}
	if st.NextTemplateID < 1 {
		st.NextTemplateID = 1
	}
	if st.NextPlanID < 1 {
		st.NextPlanID = 1
	}
	if st.NextTunnelID < 1 {
		st.NextTunnelID = 1
	}
	if st.NextTokenID < 1 {
		st.NextTokenID = 1
	}
	if st.NextAuditID < 1 {
		st.NextAuditID = 1
	}
	if st.Settings.SubTitle == "" {
		st.Settings.SubTitle = "SpeedVPN"
	}
	if st.Settings.SubUpdateHours <= 0 {
		st.Settings.SubUpdateHours = 12
	}
	if !validFormat(st.Settings.DefaultFormat) {
		st.Settings.DefaultFormat = "base64"
	}
	if st.Settings.NodeScriptURL == "" {
		st.Settings.NodeScriptURL = defaultNodeScriptURL
	}
	if st.Settings.SnapshotInterval <= 0 {
		st.Settings.SnapshotInterval = 10
	}
	if st.Settings.Language != "fa" {
		st.Settings.Language = "en"
	}
	if !st.SetupDone && st.SetupToken == "" {
		st.SetupToken = randHex(16)
	}
	if st.License.InstallID == "" {
		st.License.InstallID = randHex(16)
	}
	if strings.TrimSpace(st.License.ServerURL) == "" {
		u := strings.TrimSpace(os.Getenv("SPEEDVPN_LICENSE_SERVER"))
		if u == "" {
			u = defaultLicenseServerURL
		}
		st.License.ServerURL = u
	}
	if st.License.TrialLimit <= 0 {
		st.License.TrialLimit = defaultTrialLimit
	}

	if st.SchemaVersion < schemaVer {
		s.migrateV2()
		st.SchemaVersion = schemaVer
	}
	for _, a := range st.Admins {
		if a.Role == "" {
			a.Role = "owner"
		}
	}
}

// migrateV2 upgrades a 0.1.x state (single VLESS-REALITY inbound per node).
func (s *Store) migrateV2() {
	st := s.st
	for _, a := range st.Admins {
		if a.Role == "" {
			a.Role = "owner"
		}
	}
	for _, u := range st.Users {
		if u.Password == "" {
			u.Password = randPassword()
		}
	}
	for _, n := range st.Nodes {
		has := false
		for _, ib := range st.Inbounds {
			if ib.NodeID == n.ID {
				has = true
				break
			}
		}
		if has {
			continue
		}
		if n.PrivateKey == "" || n.PublicKey == "" {
			n.PrivateKey, n.PublicKey, _ = generateRealityKeys()
		}
		if n.ShortID == "" {
			n.ShortID = newShortID()
		}
		if n.Port == 0 {
			n.Port = 443
		}
		if n.SNI == "" {
			n.SNI = "www.yahoo.com"
		}
		ib := &Inbound{
			ID: st.NextInboundID, Name: "VLESS REALITY", NodeID: n.ID, Protocol: "vless",
			Port: n.Port, Enabled: true, Network: "tcp", Security: "reality", SNI: n.SNI,
			Flow: n.Flow, RealityPrivateKey: n.PrivateKey, RealityPublicKey: n.PublicKey,
			RealityShortID: n.ShortID, CreatedAt: n.CreatedAt,
		}
		st.NextInboundID++
		st.Inbounds = append(st.Inbounds, ib)
	}
}

func (s *Store) saveLocked() error {
	b, err := json.MarshalIndent(s.st, "", "  ")
	if err != nil {
		return err
	}
	tmp := s.path + ".tmp"
	if err := os.WriteFile(tmp, b, 0o600); err != nil {
		return err
	}
	return os.Rename(tmp, s.path)
}

func (s *Store) removeSetupTokenFile() {
	if s.dir != "" {
		_ = os.Remove(filepath.Join(s.dir, "setup_token.txt"))
	}
}

func (s *Store) Save() error {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.saveLocked()
}

func (s *Store) Read(fn func(st *State)) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	fn(s.st)
}

func (s *Store) Write(fn func(st *State) error) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if err := fn(s.st); err != nil {
		return err
	}
	return s.saveLocked()
}

// --- helpers ---

func randBytes(n int) []byte {
	b := make([]byte, n)
	if _, err := rand.Read(b); err != nil {
		panic("crypto/rand failed: " + err.Error())
	}
	return b
}

func randHex(n int) string { return hex.EncodeToString(randBytes(n)) }

func randPassword() string { return randHex(8) }

func newUUID() string {
	b := randBytes(16)
	b[6] = (b[6] & 0x0f) | 0x40
	b[8] = (b[8] & 0x3f) | 0x80
	return fmt.Sprintf("%x-%x-%x-%x-%x", b[0:4], b[4:6], b[6:8], b[8:10], b[10:16])
}

func hashPassword(password, saltHex string) string {
	salt, _ := hex.DecodeString(saltHex)
	key, err := pbkdf2.Key(sha256.New, password, salt, pbkdf2Iter, pbkdf2KeyLen)
	if err != nil {
		panic(err)
	}
	return hex.EncodeToString(key)
}

func newPasswordRecord(password string) (saltHex, hashHex string) {
	saltHex = randHex(16)
	return saltHex, hashPassword(password, saltHex)
}

func checkPassword(a *Admin, password string) bool {
	h := hashPassword(password, a.Salt)
	return subtle.ConstantTimeCompare([]byte(h), []byte(a.Hash)) == 1
}

func constantTimeEqual(a, b string) bool {
	if len(a) != len(b) {
		return false
	}
	return subtle.ConstantTimeCompare([]byte(a), []byte(b)) == 1
}

func (s *Store) createSession(username string) (string, error) {
	tok := randHex(32)
	err := s.Write(func(st *State) error {
		now := time.Now().Unix()
		for k, v := range st.Sessions {
			if v.ExpiresAt <= now {
				delete(st.Sessions, k)
			}
		}
		st.Sessions[tok] = &Session{Username: username, ExpiresAt: now + sessionTTL}
		return nil
	})
	return tok, err
}

func (s *Store) sessionUser(tok string) (string, bool) {
	if tok == "" {
		return "", false
	}
	var user string
	var ok bool
	s.Read(func(st *State) {
		sess, found := st.Sessions[tok]
		if found && sess.ExpiresAt > time.Now().Unix() {
			user, ok = sess.Username, true
		}
	})
	return user, ok
}

func (s *Store) findUser(st *State, id int64) *User {
	for _, u := range st.Users {
		if u.ID == id {
			return u
		}
	}
	return nil
}

func (s *Store) findNode(st *State, id int64) *Node {
	for _, n := range st.Nodes {
		if n.ID == id {
			return n
		}
	}
	return nil
}

func findInbound(st *State, id int64) *Inbound {
	for _, ib := range st.Inbounds {
		if ib.ID == id {
			return ib
		}
	}
	return nil
}

func findCert(st *State, id int64) *Certificate {
	for _, c := range st.Certificates {
		if c.ID == id {
			return c
		}
	}
	return nil
}

func findPlan(st *State, id int64) *Plan {
	for _, p := range st.Plans {
		if p.ID == id {
			return p
		}
	}
	return nil
}

func findTemplate(st *State, id int64) *Template {
	for _, t := range st.Templates {
		if t.ID == id {
			return t
		}
	}
	return nil
}

func findTunnel(st *State, id int64) *Tunnel {
	for _, t := range st.Tunnels {
		if t.ID == id {
			return t
		}
	}
	return nil
}

// addAudit appends an audit entry; caller must hold the store write lock.
func addAudit(st *State, admin, action, detail, ip string) {
	if st.NextAuditID < 1 {
		st.NextAuditID = 1
	}
	e := &AuditEntry{ID: st.NextAuditID, Time: time.Now().Unix(), Admin: admin, Action: action, Detail: detail, IP: ip}
	st.NextAuditID++
	st.Audit = append(st.Audit, e)
	if len(st.Audit) > 1000 {
		st.Audit = st.Audit[len(st.Audit)-1000:]
	}
}

// nodeInbounds returns the inbounds that belong to a node in creation order.
func nodeInbounds(st *State, nodeID int64) []*Inbound {
	out := make([]*Inbound, 0, 4)
	for _, ib := range st.Inbounds {
		if ib.NodeID == nodeID {
			out = append(out, ib)
		}
	}
	return out
}

func validFormat(f string) bool {
	switch f {
	case fmtBase64, fmtLinks, fmtClash, fmtSingBox, fmtXray, fmtWireGuard, fmtOpenVPN:
		return true
	}
	return false
}

func cleanName(s string) string {
	s = strings.TrimSpace(s)
	s = strings.ReplaceAll(s, "\r", " ")
	s = strings.ReplaceAll(s, "\n", " ")
	if len([]rune(s)) > 80 {
		s = string([]rune(s)[:80])
	}
	return s
}
