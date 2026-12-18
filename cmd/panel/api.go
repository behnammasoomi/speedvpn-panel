package main

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"
)

const (
	cookieName   = "sv_session"
	panelVersion = "0.1.0"
)

type userView struct {
	ID             int64  `json:"id"`
	Name           string `json:"name"`
	Note           string `json:"note"`
	UUID           string `json:"uuid"`
	SubToken       string `json:"sub_token"`
	SubPath        string `json:"sub_path"`
	DataLimitBytes int64  `json:"data_limit_bytes"`
	ExpireAt       int64  `json:"expire_at"`
	UsedUp         int64  `json:"used_up"`
	UsedDown       int64  `json:"used_down"`
	Used           int64  `json:"used"`
	Enabled        bool   `json:"enabled"`
	Active         bool   `json:"active"`
	CreatedAt      int64  `json:"created_at"`
}

func viewUser(u *User, now int64) userView {
	return userView{
		ID: u.ID, Name: u.Name, Note: u.Note, UUID: u.UUID, SubToken: u.SubToken,
		SubPath: "/sub/" + u.SubToken, DataLimitBytes: u.DataLimitBytes, ExpireAt: u.ExpireAt,
		UsedUp: u.UsedUp, UsedDown: u.UsedDown, Used: u.Used(), Enabled: u.Enabled,
		Active: u.IsActive(now), CreatedAt: u.CreatedAt,
	}
}

type nodeView struct {
	ID             int64  `json:"id"`
	Name           string `json:"name"`
	Address        string `json:"address"`
	Port           int    `json:"port"`
	SNI            string `json:"sni"`
	Flow           string `json:"flow"`
	Enabled        bool   `json:"enabled"`
	Online         bool   `json:"online"`
	LastSeen       int64  `json:"last_seen"`
	RemoteHost     string `json:"remote_host"`
	NodeVer        string `json:"node_version"`
	UsedUp         int64  `json:"used_up"`
	UsedDown       int64  `json:"used_down"`
	CreatedAt      int64  `json:"created_at"`
	Token          string `json:"token"`
	PublicKey      string `json:"public_key"`
	ShortID        string `json:"short_id"`
	InstallCommand string `json:"install_command"`
}

type api struct {
	store *Store

	loginMu sync.Mutex
	logins  map[string]*loginState
}

type loginState struct {
	fails int
	until time.Time
}

func newAPI(s *Store) *api {
	return &api{store: s, logins: map[string]*loginState{}}
}

// ---------- helpers ----------

func writeJSON(w http.ResponseWriter, code int, v any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.Header().Set("Cache-Control", "no-store")
	w.WriteHeader(code)
	_ = json.NewEncoder(w).Encode(v)
}

func writeErr(w http.ResponseWriter, code int, msg string) {
	writeJSON(w, code, map[string]string{"error": msg})
}

func readJSON(r *http.Request, dst any) error {
	ct := r.Header.Get("Content-Type")
	if ct != "" && !strings.HasPrefix(strings.ToLower(ct), "application/json") {
		return errors.New("content type must be application/json")
	}
	defer r.Body.Close()
	dec := json.NewDecoder(io.LimitReader(r.Body, 1<<20))
	if err := dec.Decode(dst); err != nil {
		return errors.New("invalid JSON body")
	}
	return nil
}

func pathID(r *http.Request) (int64, bool) {
	id, err := strconv.ParseInt(r.PathValue("id"), 10, 64)
	return id, err == nil && id > 0
}

func baseURL(r *http.Request, st *State) string {
	if b := strings.TrimRight(strings.TrimSpace(st.Settings.PanelBaseURL), "/"); b != "" {
		return b
	}
	scheme := "http"
	if r.TLS != nil || strings.EqualFold(r.Header.Get("X-Forwarded-Proto"), "https") {
		scheme = "https"
	}
	host := r.Host
	if host == "" {
		host = "localhost"
	}
	return scheme + "://" + host
}

func isHTTPS(r *http.Request) bool {
	return r.TLS != nil || strings.EqualFold(r.Header.Get("X-Forwarded-Proto"), "https")
}

func setSessionCookie(w http.ResponseWriter, r *http.Request, token string) {
	http.SetCookie(w, &http.Cookie{
		Name:     cookieName,
		Value:    token,
		Path:     "/",
		HttpOnly: true,
		SameSite: http.SameSiteLaxMode,
		Secure:   isHTTPS(r),
		MaxAge:   sessionTTL,
	})
}

func clearSessionCookie(w http.ResponseWriter, r *http.Request) {
	http.SetCookie(w, &http.Cookie{
		Name:     cookieName,
		Value:    "",
		Path:     "/",
		HttpOnly: true,
		SameSite: http.SameSiteLaxMode,
		Secure:   isHTTPS(r),
		MaxAge:   -1,
	})
}

func clientIP(r *http.Request) string {
	host, _, err := net.SplitHostPort(r.RemoteAddr)
	if err != nil {
		return r.RemoteAddr
	}
	return host
}

func viewNode(n *Node, st *State, now int64, base string) nodeView {
	script := st.Settings.NodeScriptURL
	if script == "" {
		script = defaultNodeScriptURL
	}
	cmd := fmt.Sprintf("bash <(curl -fsSL '%s') --panel '%s' --token '%s'", script, base, n.Token)
	return nodeView{
		ID: n.ID, Name: n.Name, Address: n.Address, Port: n.Port, SNI: n.SNI, Flow: n.Flow,
		Enabled: n.Enabled, Online: n.Online(now), LastSeen: n.LastSeen, RemoteHost: n.RemoteHost,
		NodeVer: n.NodeVer, UsedUp: n.UsedUp, UsedDown: n.UsedDown, CreatedAt: n.CreatedAt,
		Token: n.Token, PublicKey: n.PublicKey, ShortID: n.ShortID, InstallCommand: cmd,
	}
}

// ---------- auth middleware ----------

type ctxKey string

const ctxAdmin ctxKey = "admin"

func (a *api) requireAuth(next http.HandlerFunc) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		c, err := r.Cookie(cookieName)
		if err != nil {
			writeErr(w, http.StatusUnauthorized, "برای دسترسی باید وارد شوید")
			return
		}
		user, ok := a.store.sessionUser(c.Value)
		if !ok {
			writeErr(w, http.StatusUnauthorized, "نشست شما منقضی شده است؛ دوباره وارد شوید")
			return
		}
		next(w, r.WithContext(context.WithValue(r.Context(), ctxAdmin, user)))
	}
}

// ---------- public state ----------

func (a *api) handleState(w http.ResponseWriter, r *http.Request) {
	resp := map[string]any{"setup_done": false, "authenticated": false, "username": "", "version": panelVersion}
	var setupDone bool
	a.store.Read(func(st *State) { setupDone = st.SetupDone })
	resp["setup_done"] = setupDone
	if c, err := r.Cookie(cookieName); err == nil {
		if user, ok := a.store.sessionUser(c.Value); ok {
			resp["authenticated"] = true
			resp["username"] = user
		}
	}
	writeJSON(w, http.StatusOK, resp)
}

// ---------- setup ----------

type setupReq struct {
	Token    string `json:"token"`
	Username string `json:"username"`
	Password string `json:"password"`
}

func validUsername(u string) bool {
	if len(u) < 3 || len(u) > 32 {
		return false
	}
	for _, r := range u {
		if !(r >= 'a' && r <= 'z' || r >= 'A' && r <= 'Z' || r >= '0' && r <= '9' || r == '_' || r == '-' || r == '.') {
			return false
		}
	}
	return true
}

func (a *api) handleSetup(w http.ResponseWriter, r *http.Request) {
	var req setupReq
	if err := readJSON(r, &req); err != nil {
		writeErr(w, http.StatusBadRequest, "درخواست نامعتبر است")
		return
	}
	req.Username = strings.TrimSpace(req.Username)
	if !validUsername(req.Username) {
		writeErr(w, http.StatusBadRequest, "نام کاربری باید ۳ تا ۳۲ کاراکتر انگلیسی، عدد یا . _ - باشد")
		return
	}
	if len(req.Password) < 8 {
		writeErr(w, http.StatusBadRequest, "رمز عبور باید حداقل ۸ کاراکتر باشد")
		return
	}
	var session string
	err := a.store.Write(func(st *State) error {
		if st.SetupDone {
			return errors.New("پنل قبلاً راه‌اندازی شده است")
		}
		if !constantTimeEqual(req.Token, st.SetupToken) {
			return errors.New("توکن راه‌اندازی نامعتبر یا منقضی است")
		}
		salt, hash := newPasswordRecord(req.Password)
		now := time.Now().Unix()
		st.Admins = append(st.Admins, &Admin{Username: req.Username, Salt: salt, Hash: hash, CreatedAt: now})
		st.SetupDone = true
		st.SetupToken = ""
		tok := randHex(32)
		st.Sessions[tok] = &Session{Username: req.Username, ExpiresAt: now + sessionTTL}
		session = tok
		return nil
	})
	if err != nil {
		writeErr(w, http.StatusBadRequest, err.Error())
		return
	}
	a.store.removeSetupTokenFile()
	setSessionCookie(w, r, session)
	writeJSON(w, http.StatusOK, map[string]any{"ok": true, "username": req.Username})
}

// ---------- login / logout ----------

type loginReq struct {
	Username string `json:"username"`
	Password string `json:"password"`
}

func (a *api) handleLogin(w http.ResponseWriter, r *http.Request) {
	var req loginReq
	if err := readJSON(r, &req); err != nil {
		writeErr(w, http.StatusBadRequest, "درخواست نامعتبر است")
		return
	}
	ip := clientIP(r)
	a.loginMu.Lock()
	ls := a.logins[ip]
	if ls != nil && time.Now().Before(ls.until) {
		a.loginMu.Unlock()
		writeErr(w, http.StatusTooManyRequests, "تلاش‌های ناموفق زیاد بود؛ چند دقیقه دیگر دوباره امتحان کنید")
		return
	}
	a.loginMu.Unlock()

	var admin *Admin
	a.store.Read(func(st *State) {
		for _, ad := range st.Admins {
			if strings.EqualFold(ad.Username, strings.TrimSpace(req.Username)) {
				admin = ad
				break
			}
		}
	})
	ok := admin != nil && checkPassword(admin, req.Password)
	if !ok {
		a.loginMu.Lock()
		if ls == nil {
			ls = &loginState{}
			a.logins[ip] = ls
		}
		ls.fails++
		if ls.fails >= 8 {
			ls.until = time.Now().Add(5 * time.Minute)
			ls.fails = 0
		}
		a.loginMu.Unlock()
		time.Sleep(350 * time.Millisecond)
		writeErr(w, http.StatusUnauthorized, "نام کاربری یا رمز عبور اشتباه است")
		return
	}
	a.loginMu.Lock()
	delete(a.logins, ip)
	a.loginMu.Unlock()
	tok, err := a.store.createSession(admin.Username)
	if err != nil {
		writeErr(w, http.StatusInternalServerError, "خطای داخلی سرور")
		return
	}
	setSessionCookie(w, r, tok)
	writeJSON(w, http.StatusOK, map[string]any{"ok": true, "username": admin.Username})
}

func (a *api) handleLogout(w http.ResponseWriter, r *http.Request) {
	if c, err := r.Cookie(cookieName); err == nil {
		_ = a.store.Write(func(st *State) error {
			delete(st.Sessions, c.Value)
			return nil
		})
	}
	clearSessionCookie(w, r)
	writeJSON(w, http.StatusOK, map[string]any{"ok": true})
}

// ---------- users ----------

func (a *api) handleUsersList(w http.ResponseWriter, r *http.Request) {
	now := time.Now().Unix()
	var out []userView
	a.store.Read(func(st *State) {
		users := append([]*User(nil), st.Users...)
		sort.Slice(users, func(i, j int) bool { return users[i].ID > users[j].ID })
		out = make([]userView, 0, len(users))
		for _, u := range users {
			out = append(out, viewUser(u, now))
		}
	})
	if out == nil {
		out = []userView{}
	}
	writeJSON(w, http.StatusOK, out)
}

type userInput struct {
	Name           string `json:"name"`
	Note           string `json:"note"`
	DataLimitBytes int64  `json:"data_limit_bytes"`
	ExpireAt       int64  `json:"expire_at"`
	Enabled        *bool  `json:"enabled"`
}

func (in *userInput) validate() error {
	in.Name = cleanName(in.Name)
	if in.Name == "" {
		return errors.New("نام کاربر را وارد کنید")
	}
	if len([]rune(in.Note)) > 300 {
		return errors.New("یادداشت خیلی طولانی است")
	}
	if in.DataLimitBytes < 0 {
		return errors.New("حجم نامعتبر است")
	}
	if in.DataLimitBytes > (1 << 50) {
		return errors.New("حجم بیش از حد مجاز است")
	}
	if in.ExpireAt < 0 {
		return errors.New("تاریخ انقضای نامعتبر است")
	}
	if in.ExpireAt > 0 && in.ExpireAt < time.Now().Unix()-86400*365*20 {
		return errors.New("تاریخ انقضای نامعتبر است")
	}
	return nil
}

func (a *api) handleUserCreate(w http.ResponseWriter, r *http.Request) {
	var in userInput
	if err := readJSON(r, &in); err != nil {
		writeErr(w, http.StatusBadRequest, "درخواست نامعتبر است")
		return
	}
	if err := in.validate(); err != nil {
		writeErr(w, http.StatusBadRequest, err.Error())
		return
	}
	enabled := true
	if in.Enabled != nil {
		enabled = *in.Enabled
	}
	now := time.Now().Unix()
	var created *User
	err := a.store.Write(func(st *State) error {
		u := &User{
			ID: st.NextUserID, Name: in.Name, Note: strings.TrimSpace(in.Note),
			UUID: newUUID(), SubToken: randHex(16), DataLimitBytes: in.DataLimitBytes,
			ExpireAt: in.ExpireAt, Enabled: enabled, CreatedAt: now,
		}
		st.NextUserID++
		st.Users = append(st.Users, u)
		created = u
		return nil
	})
	if err != nil {
		writeErr(w, http.StatusInternalServerError, "ذخیره‌سازی ناموفق بود")
		return
	}
	writeJSON(w, http.StatusCreated, viewUser(created, now))
}

func (a *api) handleUserUpdate(w http.ResponseWriter, r *http.Request) {
	id, ok := pathID(r)
	if !ok {
		writeErr(w, http.StatusBadRequest, "شناسه نامعتبر است")
		return
	}
	var in userInput
	if err := readJSON(r, &in); err != nil {
		writeErr(w, http.StatusBadRequest, "درخواست نامعتبر است")
		return
	}
	if err := in.validate(); err != nil {
		writeErr(w, http.StatusBadRequest, err.Error())
		return
	}
	now := time.Now().Unix()
	var view *userView
	err := a.store.Write(func(st *State) error {
		u := a.store.findUser(st, id)
		if u == nil {
			return errors.New("کاربر پیدا نشد")
		}
		u.Name = in.Name
		u.Note = strings.TrimSpace(in.Note)
		u.DataLimitBytes = in.DataLimitBytes
		u.ExpireAt = in.ExpireAt
		if in.Enabled != nil {
			u.Enabled = *in.Enabled
		}
		v := viewUser(u, now)
		view = &v
		return nil
	})
	if err != nil {
		writeErr(w, http.StatusNotFound, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, view)
}

func (a *api) handleUserDelete(w http.ResponseWriter, r *http.Request) {
	id, ok := pathID(r)
	if !ok {
		writeErr(w, http.StatusBadRequest, "شناسه نامعتبر است")
		return
	}
	err := a.store.Write(func(st *State) error {
		for i, u := range st.Users {
			if u.ID == id {
				st.Users = append(st.Users[:i], st.Users[i+1:]...)
				return nil
			}
		}
		return errors.New("کاربر پیدا نشد")
	})
	if err != nil {
		writeErr(w, http.StatusNotFound, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"ok": true})
}

func (a *api) handleUserAction(action string) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		id, ok := pathID(r)
		if !ok {
			writeErr(w, http.StatusBadRequest, "شناسه نامعتبر است")
			return
		}
		now := time.Now().Unix()
		var view *userView
		err := a.store.Write(func(st *State) error {
			u := a.store.findUser(st, id)
			if u == nil {
				return errors.New("کاربر پیدا نشد")
			}
			switch action {
			case "reset-traffic":
				u.UsedUp = 0
				u.UsedDown = 0
			case "revoke":
				u.UUID = newUUID()
				u.SubToken = randHex(16)
			}
			v := viewUser(u, now)
			view = &v
			return nil
		})
		if err != nil {
			writeErr(w, http.StatusNotFound, err.Error())
			return
		}
		writeJSON(w, http.StatusOK, view)
	}
}

// ---------- nodes ----------

func (a *api) handleNodesList(w http.ResponseWriter, r *http.Request) {
	now := time.Now().Unix()
	var out []nodeView
	a.store.Read(func(st *State) {
		base := baseURL(r, st)
		nodes := append([]*Node(nil), st.Nodes...)
		sort.Slice(nodes, func(i, j int) bool { return nodes[i].ID > nodes[j].ID })
		out = make([]nodeView, 0, len(nodes))
		for _, n := range nodes {
			out = append(out, viewNode(n, st, now, base))
		}
	})
	if out == nil {
		out = []nodeView{}
	}
	writeJSON(w, http.StatusOK, out)
}

type nodeInput struct {
	Name    string `json:"name"`
	Address string `json:"address"`
	Port    int    `json:"port"`
	SNI     string `json:"sni"`
	Flow    string `json:"flow"`
	Enabled *bool  `json:"enabled"`
}

func (in *nodeInput) normalizeAndValidate() error {
	in.Name = cleanName(in.Name)
	if in.Name == "" {
		return errors.New("نام نود را وارد کنید")
	}
	in.Address = strings.TrimSpace(in.Address)
	if !validHost(in.Address) {
		return errors.New("آدرس نود (IP یا دامنه) نامعتبر است")
	}
	if strings.HasPrefix(in.Address, "[") && strings.HasSuffix(in.Address, "]") {
		in.Address = strings.TrimSuffix(strings.TrimPrefix(in.Address, "["), "]")
	}
	if in.Port == 0 {
		in.Port = 443
	}
	if in.Port < 1 || in.Port > 65535 {
		return errors.New("پورت باید بین ۱ تا ۶۵۵۳۵ باشد")
	}
	in.SNI = strings.TrimSpace(in.SNI)
	if in.SNI == "" {
		in.SNI = "www.yahoo.com"
	}
	if !validHost(in.SNI) {
		return errors.New("دامنه SNI نامعتبر است")
	}
	in.Flow = strings.TrimSpace(in.Flow)
	if in.Flow != "" && in.Flow != "xtls-rprx-vision" {
		return errors.New("flow فقط می‌تواند خالی یا xtls-rprx-vision باشد")
	}
	return nil
}

func (a *api) handleNodeCreate(w http.ResponseWriter, r *http.Request) {
	var in nodeInput
	if err := readJSON(r, &in); err != nil {
		writeErr(w, http.StatusBadRequest, "درخواست نامعتبر است")
		return
	}
	if err := in.normalizeAndValidate(); err != nil {
		writeErr(w, http.StatusBadRequest, err.Error())
		return
	}
	priv, pub, err := generateRealityKeys()
	if err != nil {
		writeErr(w, http.StatusInternalServerError, "تولید کلید ناموفق بود")
		return
	}
	enabled := true
	if in.Enabled != nil {
		enabled = *in.Enabled
	}
	now := time.Now().Unix()
	var view nodeView
	err = a.store.Write(func(st *State) error {
		n := &Node{
			ID: st.NextNodeID, Name: in.Name, Address: in.Address, Port: in.Port, SNI: in.SNI,
			Flow: in.Flow, Token: randHex(24), PrivateKey: priv, PublicKey: pub, ShortID: newShortID(),
			Enabled: enabled, CreatedAt: now,
		}
		st.NextNodeID++
		st.Nodes = append(st.Nodes, n)
		view = viewNode(n, st, now, baseURL(r, st))
		return nil
	})
	if err != nil {
		writeErr(w, http.StatusInternalServerError, "ذخیره‌سازی ناموفق بود")
		return
	}
	writeJSON(w, http.StatusCreated, view)
}

func (a *api) handleNodeUpdate(w http.ResponseWriter, r *http.Request) {
	id, ok := pathID(r)
	if !ok {
		writeErr(w, http.StatusBadRequest, "شناسه نامعتبر است")
		return
	}
	var in nodeInput
	if err := readJSON(r, &in); err != nil {
		writeErr(w, http.StatusBadRequest, "درخواست نامعتبر است")
		return
	}
	if err := in.normalizeAndValidate(); err != nil {
		writeErr(w, http.StatusBadRequest, err.Error())
		return
	}
	now := time.Now().Unix()
	var view nodeView
	err := a.store.Write(func(st *State) error {
		n := a.store.findNode(st, id)
		if n == nil {
			return errors.New("نود پیدا نشد")
		}
		n.Name = in.Name
		n.Address = in.Address
		n.Port = in.Port
		n.SNI = in.SNI
		n.Flow = in.Flow
		if in.Enabled != nil {
			n.Enabled = *in.Enabled
		}
		view = viewNode(n, st, now, baseURL(r, st))
		return nil
	})
	if err != nil {
		writeErr(w, http.StatusNotFound, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, view)
}

func (a *api) handleNodeDelete(w http.ResponseWriter, r *http.Request) {
	id, ok := pathID(r)
	if !ok {
		writeErr(w, http.StatusBadRequest, "شناسه نامعتبر است")
		return
	}
	err := a.store.Write(func(st *State) error {
		for i, n := range st.Nodes {
			if n.ID == id {
				st.Nodes = append(st.Nodes[:i], st.Nodes[i+1:]...)
				return nil
			}
		}
		return errors.New("نود پیدا نشد")
	})
	if err != nil {
		writeErr(w, http.StatusNotFound, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"ok": true})
}

func (a *api) handleNodeResetTraffic(w http.ResponseWriter, r *http.Request) {
	id, ok := pathID(r)
	if !ok {
		writeErr(w, http.StatusBadRequest, "شناسه نامعتبر است")
		return
	}
	now := time.Now().Unix()
	var view nodeView
	err := a.store.Write(func(st *State) error {
		n := a.store.findNode(st, id)
		if n == nil {
			return errors.New("نود پیدا نشد")
		}
		n.UsedUp = 0
		n.UsedDown = 0
		view = viewNode(n, st, now, baseURL(r, st))
		return nil
	})
	if err != nil {
		writeErr(w, http.StatusNotFound, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, view)
}

// ---------- node sync (data plane) ----------

type syncStats struct {
	Up   int64 `json:"up"`
	Down int64 `json:"down"`
}

type syncReq struct {
	Token    string               `json:"token"`
	Hostname string               `json:"hostname"`
	Version  string               `json:"version"`
	Stats    map[string]syncStats `json:"stats"`
}

type syncResp struct {
	Hash   string         `json:"hash"`
	Config map[string]any `json:"config"`
}

const maxSyncBytes = int64(1) << 50 // 1 PiB sanity clamp

func (a *api) handleNodeSync(w http.ResponseWriter, r *http.Request) {
	var req syncReq
	if err := readJSON(r, &req); err != nil {
		writeErr(w, http.StatusBadRequest, "invalid json")
		return
	}
	if req.Token == "" {
		writeErr(w, http.StatusUnauthorized, "missing token")
		return
	}
	now := time.Now().Unix()
	var resp syncResp
	err := a.store.Write(func(st *State) error {
		var node *Node
		for _, n := range st.Nodes {
			if constantTimeEqual(n.Token, req.Token) {
				node = n
				break
			}
		}
		if node == nil {
			return errors.New("unauthorized")
		}
		node.LastSeen = now
		node.RemoteHost = cleanName(req.Hostname)
		node.NodeVer = cleanName(req.Version)
		userByUUID := make(map[string]*User, len(st.Users))
		for _, u := range st.Users {
			userByUUID[u.UUID] = u
		}
		for uuid, s := range req.Stats {
			up, down := s.Up, s.Down
			if up < 0 {
				up = 0
			}
			if down < 0 {
				down = 0
			}
			if up > maxSyncBytes {
				up = maxSyncBytes
			}
			if down > maxSyncBytes {
				down = maxSyncBytes
			}
			node.UsedUp += up
			node.UsedDown += down
			if u := userByUUID[uuid]; u != nil {
				u.UsedUp += up
				u.UsedDown += down
			}
		}
		cfg := buildXrayConfig(node, activeUsers(st, now))
		resp = syncResp{Hash: configHash(cfg), Config: cfg}
		return nil
	})
	if err != nil {
		writeErr(w, http.StatusUnauthorized, "unauthorized")
		return
	}
	writeJSON(w, http.StatusOK, resp)
}

// ---------- subscription ----------

func (a *api) handleSub(w http.ResponseWriter, r *http.Request) {
	token := r.PathValue("token")
	if token == "" {
		http.NotFound(w, r)
		return
	}
	now := time.Now().Unix()
	var user *User
	var stCopy *State
	a.store.Read(func(st *State) {
		var found *User
		for _, u := range st.Users {
			if constantTimeEqual(u.SubToken, token) {
				found = u
				break
			}
		}
		if found != nil {
			uc := *found
			user = &uc
			cp := *st
			cp.Nodes = append([]*Node(nil), st.Nodes...)
			stCopy = &cp
		}
	})
	if user == nil {
		http.Error(w, "not found", http.StatusNotFound)
		return
	}
	if !user.IsActive(now) {
		http.Error(w, "user is not active", http.StatusForbidden)
		return
	}
	format := strings.TrimSpace(strings.ToLower(r.URL.Query().Get("format")))
	if !validFormat(format) {
		format = detectFormat(r.UserAgent())
	}
	if format == "" {
		format = stCopy.Settings.DefaultFormat
	}
	body, ctype := renderSubscription(format, stCopy, user)
	title := stCopy.Settings.SubTitle
	if title == "" {
		title = "SpeedVPN"
	}
	h := w.Header()
	h.Set("Content-Type", ctype)
	h.Set("Cache-Control", "no-store")
	h.Set("Subscription-Userinfo", fmt.Sprintf("upload=%d; download=%d; total=%d; expire=%d", user.UsedUp, user.UsedDown, user.DataLimitBytes, user.ExpireAt))
	h.Set("Profile-Update-Interval", strconv.Itoa(stCopy.Settings.SubUpdateHours))
	if isASCII(title) {
		h.Set("Profile-Title", title)
	} else {
		h.Set("Profile-Title", "base64:"+base64.StdEncoding.EncodeToString([]byte(title)))
	}
	h.Set("Content-Disposition", fmt.Sprintf("inline; filename=\"speedvpn-%d.txt\"", user.ID))
	_, _ = io.WriteString(w, body)
}

func isASCII(s string) bool {
	for _, r := range s {
		if r > 127 {
			return false
		}
	}
	return true
}

// ---------- dashboard ----------

type dashboardResp struct {
	UsersTotal    int        `json:"users_total"`
	UsersActive   int        `json:"users_active"`
	UsersInactive int        `json:"users_inactive"`
	NodesTotal    int        `json:"nodes_total"`
	NodesOnline   int        `json:"nodes_online"`
	TrafficUp     int64      `json:"traffic_up"`
	TrafficDown   int64      `json:"traffic_down"`
	Nodes         []nodeView `json:"nodes"`
	TopUsers      []userView `json:"top_users"`
	SubTitle      string     `json:"sub_title"`
}

func (a *api) handleDashboard(w http.ResponseWriter, r *http.Request) {
	now := time.Now().Unix()
	resp := dashboardResp{Nodes: []nodeView{}, TopUsers: []userView{}}
	a.store.Read(func(st *State) {
		base := baseURL(r, st)
		resp.SubTitle = st.Settings.SubTitle
		resp.UsersTotal = len(st.Users)
		for _, u := range st.Users {
			resp.TrafficUp += u.UsedUp
			resp.TrafficDown += u.UsedDown
			if u.IsActive(now) {
				resp.UsersActive++
			} else {
				resp.UsersInactive++
			}
		}
		nodes := append([]*Node(nil), st.Nodes...)
		sort.Slice(nodes, func(i, j int) bool { return nodes[i].ID < nodes[j].ID })
		resp.NodesTotal = len(nodes)
		for _, n := range nodes {
			if n.Online(now) {
				resp.NodesOnline++
			}
			resp.Nodes = append(resp.Nodes, viewNode(n, st, now, base))
		}
		users := append([]*User(nil), st.Users...)
		sort.Slice(users, func(i, j int) bool { return users[i].Used() > users[j].Used() })
		for i := 0; i < len(users) && i < 5; i++ {
			resp.TopUsers = append(resp.TopUsers, viewUser(users[i], now))
		}
	})
	writeJSON(w, http.StatusOK, resp)
}

// ---------- settings ----------

func (a *api) handleSettingsGet(w http.ResponseWriter, r *http.Request) {
	var resp map[string]any
	a.store.Read(func(st *State) {
		resp = map[string]any{
			"panel_base_url":    st.Settings.PanelBaseURL,
			"sub_title":         st.Settings.SubTitle,
			"sub_update_hours":  st.Settings.SubUpdateHours,
			"default_format":    st.Settings.DefaultFormat,
			"node_script_url":   st.Settings.NodeScriptURL,
			"default_script":    defaultNodeScriptURL,
			"version":           panelVersion,
			"detected_base_url": baseURL(r, st),
		}
	})
	writeJSON(w, http.StatusOK, resp)
}

type settingsInput struct {
	PanelBaseURL   string `json:"panel_base_url"`
	SubTitle       string `json:"sub_title"`
	SubUpdateHours int    `json:"sub_update_hours"`
	DefaultFormat  string `json:"default_format"`
	NodeScriptURL  string `json:"node_script_url"`
}

func validHTTPURL(s string) bool {
	l := strings.ToLower(s)
	return strings.HasPrefix(l, "http://") || strings.HasPrefix(l, "https://")
}

func (a *api) handleSettingsPut(w http.ResponseWriter, r *http.Request) {
	var in settingsInput
	if err := readJSON(r, &in); err != nil {
		writeErr(w, http.StatusBadRequest, "درخواست نامعتبر است")
		return
	}
	in.PanelBaseURL = strings.TrimRight(strings.TrimSpace(in.PanelBaseURL), "/")
	if in.PanelBaseURL != "" && (!validHTTPURL(in.PanelBaseURL) || strings.ContainsAny(in.PanelBaseURL, " \t\n'\"<>")) {
		writeErr(w, http.StatusBadRequest, "آدرس پنل باید با http:// یا https:// شروع شود")
		return
	}
	in.SubTitle = cleanName(in.SubTitle)
	if in.SubTitle == "" {
		writeErr(w, http.StatusBadRequest, "عنوان اشتراک نمی‌تواند خالی باشد")
		return
	}
	if len([]rune(in.SubTitle)) > 40 {
		writeErr(w, http.StatusBadRequest, "عنوان اشتراک حداکثر ۴۰ کاراکتر است")
		return
	}
	if in.SubUpdateHours == 0 {
		in.SubUpdateHours = 12
	}
	if in.SubUpdateHours < 1 || in.SubUpdateHours > 168 {
		writeErr(w, http.StatusBadRequest, "بازه به‌روزرسانی باید بین ۱ تا ۱۶۸ ساعت باشد")
		return
	}
	if !validFormat(in.DefaultFormat) {
		writeErr(w, http.StatusBadRequest, "فرمت پیش‌فرض نامعتبر است")
		return
	}
	in.NodeScriptURL = strings.TrimSpace(in.NodeScriptURL)
	if in.NodeScriptURL == "" {
		in.NodeScriptURL = defaultNodeScriptURL
	}
	if !validHTTPURL(in.NodeScriptURL) || strings.ContainsAny(in.NodeScriptURL, " \t\n'\"<>") {
		writeErr(w, http.StatusBadRequest, "آدرس اسکریپت نود نامعتبر است")
		return
	}
	err := a.store.Write(func(st *State) error {
		st.Settings.PanelBaseURL = in.PanelBaseURL
		st.Settings.SubTitle = in.SubTitle
		st.Settings.SubUpdateHours = in.SubUpdateHours
		st.Settings.DefaultFormat = in.DefaultFormat
		st.Settings.NodeScriptURL = in.NodeScriptURL
		return nil
	})
	if err != nil {
		writeErr(w, http.StatusInternalServerError, "ذخیره‌سازی ناموفق بود")
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"ok": true})
}

type changePasswordReq struct {
	CurrentPassword string `json:"current_password"`
	NewPassword     string `json:"new_password"`
}

func (a *api) handleChangePassword(w http.ResponseWriter, r *http.Request) {
	var req changePasswordReq
	if err := readJSON(r, &req); err != nil {
		writeErr(w, http.StatusBadRequest, "درخواست نامعتبر است")
		return
	}
	if len(req.NewPassword) < 8 {
		writeErr(w, http.StatusBadRequest, "رمز جدید باید حداقل ۸ کاراکتر باشد")
		return
	}
	username, _ := r.Context().Value(ctxAdmin).(string)
	err := a.store.Write(func(st *State) error {
		var admin *Admin
		for _, ad := range st.Admins {
			if ad.Username == username {
				admin = ad
				break
			}
		}
		if admin == nil {
			return errors.New("حساب مدیر پیدا نشد")
		}
		if !checkPassword(admin, req.CurrentPassword) {
			return errors.New("رمز فعلی اشتباه است")
		}
		admin.Salt, admin.Hash = newPasswordRecord(req.NewPassword)
		// invalidate every other session of this admin
		if c, err := r.Cookie(cookieName); err == nil {
			for tok, sess := range st.Sessions {
				if sess.Username == username && tok != c.Value {
					delete(st.Sessions, tok)
				}
			}
		}
		return nil
	})
	if err != nil {
		writeErr(w, http.StatusBadRequest, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"ok": true})
}

// ---------- router ----------

func (a *api) routes() *http.ServeMux {
	mux := http.NewServeMux()

	mux.HandleFunc("GET /api/state", a.handleState)
	mux.HandleFunc("POST /api/setup", a.handleSetup)
	mux.HandleFunc("POST /api/login", a.handleLogin)
	mux.HandleFunc("POST /api/logout", a.requireAuth(a.handleLogout))
	mux.HandleFunc("GET /api/dashboard", a.requireAuth(a.handleDashboard))

	mux.HandleFunc("GET /api/users", a.requireAuth(a.handleUsersList))
	mux.HandleFunc("POST /api/users", a.requireAuth(a.handleUserCreate))
	mux.HandleFunc("PUT /api/users/{id}", a.requireAuth(a.handleUserUpdate))
	mux.HandleFunc("DELETE /api/users/{id}", a.requireAuth(a.handleUserDelete))
	mux.HandleFunc("POST /api/users/{id}/reset-traffic", a.requireAuth(a.handleUserAction("reset-traffic")))
	mux.HandleFunc("POST /api/users/{id}/revoke", a.requireAuth(a.handleUserAction("revoke")))

	mux.HandleFunc("GET /api/nodes", a.requireAuth(a.handleNodesList))
	mux.HandleFunc("POST /api/nodes", a.requireAuth(a.handleNodeCreate))
	mux.HandleFunc("PUT /api/nodes/{id}", a.requireAuth(a.handleNodeUpdate))
	mux.HandleFunc("DELETE /api/nodes/{id}", a.requireAuth(a.handleNodeDelete))
	mux.HandleFunc("POST /api/nodes/{id}/reset-traffic", a.requireAuth(a.handleNodeResetTraffic))

	mux.HandleFunc("GET /api/settings", a.requireAuth(a.handleSettingsGet))
	mux.HandleFunc("PUT /api/settings", a.requireAuth(a.handleSettingsPut))
	mux.HandleFunc("POST /api/change-password", a.requireAuth(a.handleChangePassword))

	mux.HandleFunc("POST /api/node/sync", a.handleNodeSync)
	mux.HandleFunc("GET /sub/{token}", a.handleSub)

	return mux
}
