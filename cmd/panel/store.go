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
)

type Admin struct {
	Username  string `json:"username"`
	Salt      string `json:"salt"`
	Hash      string `json:"hash"`
	CreatedAt int64  `json:"created_at"`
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
	SubToken       string `json:"sub_token"`
	DataLimitBytes int64  `json:"data_limit_bytes"` // 0 = unlimited
	ExpireAt       int64  `json:"expire_at"`        // unix seconds, 0 = never
	UsedUp         int64  `json:"used_up"`
	UsedDown       int64  `json:"used_down"`
	Enabled        bool   `json:"enabled"`
	CreatedAt      int64  `json:"created_at"`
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

type Node struct {
	ID         int64  `json:"id"`
	Name       string `json:"name"`
	Address    string `json:"address"` // public address clients connect to
	Port       int    `json:"port"`
	SNI        string `json:"sni"`
	Flow       string `json:"flow"` // "" or "xtls-rprx-vision"
	Token      string `json:"token"`
	PrivateKey string `json:"private_key"`
	PublicKey  string `json:"public_key"`
	ShortID    string `json:"short_id"`
	Enabled    bool   `json:"enabled"`
	CreatedAt  int64  `json:"created_at"`
	LastSeen   int64  `json:"last_seen"`
	RemoteHost string `json:"remote_host"`
	NodeVer    string `json:"node_version"`
	UsedUp     int64  `json:"used_up"`
	UsedDown   int64  `json:"used_down"`
}

func (n *Node) Online(now int64) bool { return n.LastSeen > 0 && now-n.LastSeen < 90 }

type Settings struct {
	PanelBaseURL     string `json:"panel_base_url"`
	SubTitle         string `json:"sub_title"`
	SubUpdateHours   int    `json:"sub_update_hours"`
	DefaultFormat    string `json:"default_format"` // base64 | links | clash | singbox
	NodeScriptURL    string `json:"node_script_url"`
	SnapshotInterval int    `json:"snapshot_interval"`
}

type State struct {
	SetupDone   bool                `json:"setup_done"`
	SetupToken  string              `json:"setup_token,omitempty"`
	Admins      []*Admin            `json:"admins"`
	Sessions    map[string]*Session `json:"sessions"`
	Users       []*User             `json:"users"`
	Nodes       []*Node             `json:"nodes"`
	Settings    Settings            `json:"settings"`
	NextUserID  int64               `json:"next_user_id"`
	NextNodeID  int64               `json:"next_node_id"`
	CreatedAt   int64               `json:"created_at"`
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
			Admins:     []*Admin{},
			Sessions:   map[string]*Session{},
			Users:      []*User{},
			Nodes:      []*Node{},
			Settings:   defaultSettings(),
			NextUserID: 1,
			NextNodeID: 1,
			CreatedAt:  time.Now().Unix(),
		}
	} else {
		return nil, err
	}
	if s.st.Sessions == nil {
		s.st.Sessions = map[string]*Session{}
	}
	if s.st.Users == nil {
		s.st.Users = []*User{}
	}
	if s.st.Nodes == nil {
		s.st.Nodes = []*Node{}
	}
	if s.st.Admins == nil {
		s.st.Admins = []*Admin{}
	}
	// fill defaults for zero fields
	if s.st.Settings.SubTitle == "" {
		s.st.Settings.SubTitle = "SpeedVPN"
	}
	if s.st.Settings.SubUpdateHours <= 0 {
		s.st.Settings.SubUpdateHours = 12
	}
	if s.st.Settings.DefaultFormat == "" {
		s.st.Settings.DefaultFormat = "base64"
	}
	if s.st.Settings.NodeScriptURL == "" {
		s.st.Settings.NodeScriptURL = defaultNodeScriptURL
	}
	if s.st.Settings.SnapshotInterval <= 0 {
		s.st.Settings.SnapshotInterval = 10
	}
	if !s.st.SetupDone && s.st.SetupToken == "" {
		s.st.SetupToken = randHex(16)
	}
	if err := s.saveLocked(); err != nil {
		return nil, err
	}
	return s, nil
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

func validFormat(f string) bool {
	switch f {
	case "base64", "links", "clash", "singbox":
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
