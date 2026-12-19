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
	panelVersion = "0.3.0"
)

type userView struct {
	ID             int64  `json:"id"`
	Name           string `json:"name"`
	Note           string `json:"note"`
	UUID           string `json:"uuid"`
	Login          string `json:"login"`
	SubToken       string `json:"sub_token"`
	SubPath        string `json:"sub_path"`
	DataLimitBytes int64  `json:"data_limit_bytes"`
	ExpireAt       int64  `json:"expire_at"`
	UsedUp         int64  `json:"used_up"`
	UsedDown       int64  `json:"used_down"`
	Used           int64  `json:"used"`
	Enabled        bool   `json:"enabled"`
	Active         bool   `json:"active"`
	Online         bool   `json:"online"`
	PlanID         int64  `json:"plan_id,omitempty"`
	LastActive     int64  `json:"last_active"`
	CreatedAt      int64  `json:"created_at"`
}

func viewUser(u *User, now int64) userView {
	return userView{
		ID: u.ID, Name: u.Name, Note: u.Note, UUID: u.UUID, Login: u.Login(), SubToken: u.SubToken,
		SubPath: "/sub/" + u.SubToken, DataLimitBytes: u.DataLimitBytes, ExpireAt: u.ExpireAt,
		UsedUp: u.UsedUp, UsedDown: u.UsedDown, Used: u.Used(), Enabled: u.Enabled,
		Active: u.IsActive(now), Online: u.LastActive > 0 && now-u.LastActive < 300,
		PlanID: u.PlanID, LastActive: u.LastActive, CreatedAt: u.CreatedAt,
	}
}

type nodeView struct {
	ID             int64             `json:"id"`
	Name           string            `json:"name"`
	Address        string            `json:"address"`
	Port           int               `json:"port"`
	SNI            string            `json:"sni"`
	Flow           string            `json:"flow"`
	Enabled        bool              `json:"enabled"`
	Online         bool              `json:"online"`
	LastSeen       int64             `json:"last_seen"`
	RemoteHost     string            `json:"remote_host"`
	NodeVer        string            `json:"node_version"`
	UsedUp         int64             `json:"used_up"`
	UsedDown       int64             `json:"used_down"`
	CreatedAt      int64             `json:"created_at"`
	Token          string            `json:"token"`
	PublicKey      string            `json:"public_key"`
	ShortID        string            `json:"short_id"`
	InstallCommand string            `json:"install_command"`
	InboundsCount  int               `json:"inbounds_count"`
	CoreVersions   map[string]string `json:"core_versions,omitempty"`
	ServiceStatus  map[string]bool   `json:"service_status,omitempty"`
	ServiceErrors  map[string]string `json:"service_errors,omitempty"`
	System         *NodeSystem       `json:"system,omitempty"`
	InstalledBins  map[string]bool   `json:"installed_bins,omitempty"`
}

type principal struct {
	Username string
	Role     string // owner | admin | viewer | token
	IsToken  bool
	Scopes   map[string]bool
	TokenID  int64
}

func (p *principal) canWrite() bool {
	if p == nil {
		return false
	}
	if p.IsToken {
		return p.Scopes["write"]
	}
	return p.Role == "owner" || p.Role == "admin"
}

func (p *principal) isOwner() bool {
	return p != nil && !p.IsToken && p.Role == "owner"
}

type api struct {
	store *Store

	loginMu sync.Mutex
	logins  map[string]*loginState

	// licensing
	licHTTP       *http.Client
	licSyncMu     sync.Mutex
	licAdminMu    sync.Mutex
	licAdminToken string
	licAdminExp   int64
}

type loginState struct {
	fails int
	until time.Time
}

func newAPI(s *Store) *api {
	return &api{
		store:   s,
		logins:  map[string]*loginState{},
		licHTTP: &http.Client{Timeout: licenseHTTPTimeout},
	}
}

// ---------- helpers ----------

func writeJSON(w http.ResponseWriter, code int, v any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.Header().Set("Cache-Control", "no-store")
	w.WriteHeader(code)
	_ = json.NewEncoder(w).Encode(v)
}

func writeErr(w http.ResponseWriter, code int, msg string) {
	writeJSON(w, code, map[string]any{"error": msg})
}

func readJSON(r *http.Request, dst any) error {
	ct := r.Header.Get("Content-Type")
	if ct != "" && !strings.HasPrefix(strings.ToLower(ct), "application/json") {
		return errors.New("content type must be application/json")
	}
	defer r.Body.Close()
	dec := json.NewDecoder(io.LimitReader(r.Body, 2<<20))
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
		Name: cookieName, Value: token, Path: "/", HttpOnly: true,
		SameSite: http.SameSiteLaxMode, Secure: isHTTPS(r), MaxAge: sessionTTL,
	})
}

func clearSessionCookie(w http.ResponseWriter, r *http.Request) {
	http.SetCookie(w, &http.Cookie{
		Name: cookieName, Value: "", Path: "/", HttpOnly: true,
		SameSite: http.SameSiteLaxMode, Secure: isHTTPS(r), MaxAge: -1,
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
	count := 0
	for _, ib := range st.Inbounds {
		if ib.NodeID == n.ID {
			count++
		}
	}
	return nodeView{
		ID: n.ID, Name: n.Name, Address: n.Address, Port: n.Port, SNI: n.SNI, Flow: n.Flow,
		Enabled: n.Enabled, Online: n.Online(now), LastSeen: n.LastSeen, RemoteHost: n.RemoteHost,
		NodeVer: n.NodeVer, UsedUp: n.UsedUp, UsedDown: n.UsedDown, CreatedAt: n.CreatedAt,
		Token: n.Token, PublicKey: n.PublicKey, ShortID: n.ShortID, InstallCommand: cmd,
		InboundsCount: count, CoreVersions: n.CoreVersions, ServiceStatus: n.ServiceStatus,
		ServiceErrors: n.ServiceErrors, System: n.System, InstalledBins: n.InstalledBins,
	}
}

// snapshotState returns a shallow copy of the state with copied slices so it
// can be handed to a renderer without holding the store lock.
func snapshotState(st *State) *State {
	cp := *st
	cp.Users = append([]*User(nil), st.Users...)
	cp.Nodes = append([]*Node(nil), st.Nodes...)
	cp.Inbounds = append([]*Inbound(nil), st.Inbounds...)
	cp.Certificates = append([]*Certificate(nil), st.Certificates...)
	cp.Templates = append([]*Template(nil), st.Templates...)
	cp.Plans = append([]*Plan(nil), st.Plans...)
	cp.Tunnels = append([]*Tunnel(nil), st.Tunnels...)
	cp.APITokens = append([]*APIToken(nil), st.APITokens...)
	cp.Audit = append([]*AuditEntry(nil), st.Audit...)
	return &cp
}

// ---------- auth middleware ----------

type ctxKey string

const ctxPrincipal ctxKey = "principal"

func principalOf(r *http.Request) *principal {
	p, _ := r.Context().Value(ctxPrincipal).(*principal)
	return p
}

func (a *api) authenticate(r *http.Request) *principal {
	if h := r.Header.Get("Authorization"); strings.HasPrefix(strings.ToLower(h), "bearer ") {
		tok := strings.TrimSpace(h[7:])
		if tok != "" {
			var p *principal
			now := time.Now().Unix()
			_ = a.store.Write(func(st *State) error {
				for _, t := range st.APITokens {
					if constantTimeEqual(t.Token, tok) {
						scopes := map[string]bool{}
						for _, s := range t.Scopes {
							scopes[s] = true
						}
						p = &principal{Username: t.Name, Role: "token", IsToken: true, Scopes: scopes, TokenID: t.ID}
						if now-t.LastUsed > 60 {
							t.LastUsed = now
						}
						break
					}
				}
				return nil
			})
			if p != nil {
				return p
			}
			return nil
		}
	}
	c, err := r.Cookie(cookieName)
	if err != nil {
		return nil
	}
	user, ok := a.store.sessionUser(c.Value)
	if !ok {
		return nil
	}
	p := &principal{Username: user, Role: "admin"}
	a.store.Read(func(st *State) {
		for _, ad := range st.Admins {
			if ad.Username == user {
				if ad.Role != "" {
					p.Role = ad.Role
				}
				break
			}
		}
	})
	return p
}

func (a *api) requireAuth(next http.HandlerFunc) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		p := a.authenticate(r)
		if p == nil {
			writeErr(w, http.StatusUnauthorized, "authentication required")
			return
		}
		next(w, r.WithContext(context.WithValue(r.Context(), ctxPrincipal, p)))
	}
}

func (a *api) requireWrite(next http.HandlerFunc) http.HandlerFunc {
	return a.requireAuth(func(w http.ResponseWriter, r *http.Request) {
		if !principalOf(r).canWrite() {
			writeErr(w, http.StatusForbidden, "write access is not allowed for this account")
			return
		}
		next(w, r)
	})
}

func (a *api) requireOwner(next http.HandlerFunc) http.HandlerFunc {
	return a.requireAuth(func(w http.ResponseWriter, r *http.Request) {
		if !principalOf(r).isOwner() {
			writeErr(w, http.StatusForbidden, "only the owner account can do this")
			return
		}
		next(w, r)
	})
}

func (a *api) audit(r *http.Request, action, detail string) {
	p := principalOf(r)
	if p == nil {
		return
	}
	who := p.Username
	if p.IsToken {
		who = "token:" + p.Username
	}
	ip := clientIP(r)
	_ = a.store.Write(func(st *State) error {
		addAudit(st, who, action, detail, ip)
		return nil
	})
}

// ---------- public state / meta ----------

func (a *api) handleState(w http.ResponseWriter, r *http.Request) {
	resp := map[string]any{
		"setup_done": false, "authenticated": false, "username": "", "role": "",
		"version": panelVersion, "language": "en", "sub_title": "SpeedVPN",
	}
	var setupDone bool
	var lang, subTitle string
	a.store.Read(func(st *State) {
		setupDone = st.SetupDone
		lang = st.Settings.Language
		subTitle = st.Settings.SubTitle
	})
	resp["setup_done"] = setupDone
	resp["language"] = lang
	resp["sub_title"] = subTitle
	if p := a.authenticate(r); p != nil && !p.IsToken {
		resp["authenticated"] = true
		resp["username"] = p.Username
		resp["role"] = p.Role
		now := time.Now().Unix()
		a.store.Read(func(st *State) { resp["license"] = licensePublicInfo(st, now) })
	}
	writeJSON(w, http.StatusOK, resp)
}

func (a *api) handleMeta(w http.ResponseWriter, r *http.Request) {
	writeJSON(w, http.StatusOK, map[string]any{
		"protocols":  protocolList,
		"formats":    formats,
		"version":    panelVersion,
		"engines":    []string{"sing-box", "xray", "ssh", "wireguard", "mieru", "mtg", "trusttunnel", "sing-box-extended", "ocserv", "sing-box-endpoint"},
		"templates":  builtinTemplates(),
		"ss_methods": []string{"2022-blake3-aes-128-gcm", "2022-blake3-aes-256-gcm", "2022-blake3-chacha20-poly1305", "chacha20-ietf-poly1305", "aes-128-gcm", "aes-256-gcm", "xchacha20-ietf-poly1305"},
		"flows":      []string{"", "xtls-rprx-vision"},
	})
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
		writeErr(w, http.StatusBadRequest, "invalid request")
		return
	}
	req.Username = strings.TrimSpace(req.Username)
	if !validUsername(req.Username) {
		writeErr(w, http.StatusBadRequest, "username must be 3-32 characters (letters, digits, . _ -)")
		return
	}
	if len(req.Password) < 8 {
		writeErr(w, http.StatusBadRequest, "password must be at least 8 characters")
		return
	}
	var session string
	err := a.store.Write(func(st *State) error {
		if st.SetupDone {
			return errors.New("panel is already initialized")
		}
		if !constantTimeEqual(req.Token, st.SetupToken) {
			return errors.New("setup token is invalid or expired")
		}
		salt, hash := newPasswordRecord(req.Password)
		now := time.Now().Unix()
		st.Admins = append(st.Admins, &Admin{Username: req.Username, Salt: salt, Hash: hash, Role: "owner", CreatedAt: now})
		st.SetupDone = true
		st.SetupToken = ""
		tok := randHex(32)
		st.Sessions[tok] = &Session{Username: req.Username, ExpiresAt: now + sessionTTL}
		addAudit(st, req.Username, "setup", "initial owner account created", clientIP(r))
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
	TOTP     string `json:"totp"`
}

func (a *api) handleLogin(w http.ResponseWriter, r *http.Request) {
	var req loginReq
	if err := readJSON(r, &req); err != nil {
		writeErr(w, http.StatusBadRequest, "invalid request")
		return
	}
	ip := clientIP(r)
	a.loginMu.Lock()
	ls := a.logins[ip]
	if ls != nil && time.Now().Before(ls.until) {
		a.loginMu.Unlock()
		writeErr(w, http.StatusTooManyRequests, "too many failed attempts; try again in a few minutes")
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
	fail := func(msg string, extra map[string]any) {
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
		if extra == nil {
			extra = map[string]any{}
		}
		extra["error"] = msg
		writeJSON(w, http.StatusUnauthorized, extra)
	}
	if admin == nil || !checkPassword(admin, req.Password) {
		fail("invalid username or password", nil)
		return
	}
	if admin.TOTPEnabled {
		if strings.TrimSpace(req.TOTP) == "" {
			fail("two-factor code required", map[string]any{"totp_required": true})
			return
		}
		if !verifyTOTP(admin.TOTPSecret, req.TOTP) {
			fail("invalid two-factor code", map[string]any{"totp_required": true})
			return
		}
	}
	a.loginMu.Lock()
	delete(a.logins, ip)
	a.loginMu.Unlock()
	tok, err := a.store.createSession(admin.Username)
	if err != nil {
		writeErr(w, http.StatusInternalServerError, "internal server error")
		return
	}
	_ = a.store.Write(func(st *State) error {
		addAudit(st, admin.Username, "login", "successful login", ip)
		return nil
	})
	setSessionCookie(w, r, tok)
	writeJSON(w, http.StatusOK, map[string]any{"ok": true, "username": admin.Username, "role": admin.Role})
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

// ---------- 2FA ----------

func (a *api) handle2FASetup(w http.ResponseWriter, r *http.Request) {
	p := principalOf(r)
	if p.IsToken {
		writeErr(w, http.StatusForbidden, "not available for API tokens")
		return
	}
	secret := newTOTPSecret()
	err := a.store.Write(func(st *State) error {
		for _, ad := range st.Admins {
			if ad.Username == p.Username {
				if ad.TOTPEnabled {
					return errors.New("two-factor authentication is already enabled")
				}
				ad.TOTPSecret = secret
				return nil
			}
		}
		return errors.New("account not found")
	})
	if err != nil {
		writeErr(w, http.StatusBadRequest, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"secret":      secret,
		"otpauth_url": totpURL("SpeedVPN", p.Username, secret),
	})
}

type totpCodeReq struct {
	Code     string `json:"code"`
	Password string `json:"password"`
}

func (a *api) handle2FAEnable(w http.ResponseWriter, r *http.Request) {
	p := principalOf(r)
	var req totpCodeReq
	if err := readJSON(r, &req); err != nil {
		writeErr(w, http.StatusBadRequest, "invalid request")
		return
	}
	err := a.store.Write(func(st *State) error {
		for _, ad := range st.Admins {
			if ad.Username == p.Username {
				if ad.TOTPSecret == "" {
					return errors.New("start two-factor setup first")
				}
				if !verifyTOTP(ad.TOTPSecret, req.Code) {
					return errors.New("invalid authentication code")
				}
				ad.TOTPEnabled = true
				return nil
			}
		}
		return errors.New("account not found")
	})
	if err != nil {
		writeErr(w, http.StatusBadRequest, err.Error())
		return
	}
	a.audit(r, "2fa.enable", "two-factor authentication enabled for "+p.Username)
	writeJSON(w, http.StatusOK, map[string]any{"ok": true})
}

func (a *api) handle2FADisable(w http.ResponseWriter, r *http.Request) {
	p := principalOf(r)
	var req totpCodeReq
	if err := readJSON(r, &req); err != nil {
		writeErr(w, http.StatusBadRequest, "invalid request")
		return
	}
	err := a.store.Write(func(st *State) error {
		for _, ad := range st.Admins {
			if ad.Username == p.Username {
				if !checkPassword(ad, req.Password) {
					return errors.New("password is incorrect")
				}
				ad.TOTPEnabled = false
				ad.TOTPSecret = ""
				return nil
			}
		}
		return errors.New("account not found")
	})
	if err != nil {
		writeErr(w, http.StatusBadRequest, err.Error())
		return
	}
	a.audit(r, "2fa.disable", "two-factor authentication disabled for "+p.Username)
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
	PlanID         int64  `json:"plan_id"`
}

func (in *userInput) validate() error {
	in.Name = cleanName(in.Name)
	if in.Name == "" {
		return errors.New("user name is required")
	}
	if len([]rune(in.Note)) > 300 {
		return errors.New("note is too long")
	}
	if in.DataLimitBytes < 0 {
		return errors.New("invalid data limit")
	}
	if in.DataLimitBytes > (1 << 50) {
		return errors.New("data limit is too large")
	}
	if in.ExpireAt < 0 {
		return errors.New("invalid expiry date")
	}
	if in.ExpireAt > 0 && in.ExpireAt < time.Now().Unix()-86400*365*20 {
		return errors.New("invalid expiry date")
	}
	return nil
}

// applyPlan copies quota/duration from a plan to a user (caller holds lock).
func applyPlan(st *State, u *User, planID int64, now int64, setExpiry bool) {
	u.PlanID = planID
	if planID == 0 {
		return
	}
	pl := findPlan(st, planID)
	if pl == nil {
		return
	}
	u.DataLimitBytes = pl.DataLimitBytes
	if setExpiry && pl.DurationDays > 0 {
		u.ExpireAt = now + int64(pl.DurationDays)*86400
	}
}

func (a *api) handleUserCreate(w http.ResponseWriter, r *http.Request) {
	var in userInput
	if err := readJSON(r, &in); err != nil {
		writeErr(w, http.StatusBadRequest, "invalid request")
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
	var gate licenseGateResult
	err := a.store.Write(func(st *State) error {
		if res := licenseCreateGate(st, now); !res.OK {
			gate = res
			return errLicenseGate
		}
		u := &User{
			ID: st.NextUserID, Name: in.Name, Note: strings.TrimSpace(in.Note),
			UUID: newUUID(), Password: randPassword(), SubToken: randHex(16),
			DataLimitBytes: in.DataLimitBytes, ExpireAt: in.ExpireAt, Enabled: enabled, CreatedAt: now,
		}
		if in.PlanID > 0 {
			if findPlan(st, in.PlanID) == nil {
				return errors.New("plan not found")
			}
			applyPlan(st, u, in.PlanID, now, in.ExpireAt == 0)
		}
		st.NextUserID++
		st.Users = append(st.Users, u)
		created = u
		return nil
	})
	if err != nil {
		if errors.Is(err, errLicenseGate) {
			now2 := time.Now().Unix()
			var view map[string]any
			a.store.Read(func(st *State) { view = a.licenseView(st, now2) })
			writeJSON(w, http.StatusForbidden, map[string]any{
				"error": gate.Message, "code": gate.Code, "license": view,
			})
			return
		}
		writeErr(w, http.StatusBadRequest, err.Error())
		return
	}
	a.audit(r, "user.create", fmt.Sprintf("%s (#%d)", created.Name, created.ID))
	writeJSON(w, http.StatusCreated, viewUser(created, now))
}

func (a *api) handleUserUpdate(w http.ResponseWriter, r *http.Request) {
	id, ok := pathID(r)
	if !ok {
		writeErr(w, http.StatusBadRequest, "invalid id")
		return
	}
	var in userInput
	if err := readJSON(r, &in); err != nil {
		writeErr(w, http.StatusBadRequest, "invalid request")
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
			return errors.New("user not found")
		}
		u.Name = in.Name
		u.Note = strings.TrimSpace(in.Note)
		u.DataLimitBytes = in.DataLimitBytes
		u.ExpireAt = in.ExpireAt
		if in.Enabled != nil {
			u.Enabled = *in.Enabled
		}
		if in.PlanID != u.PlanID && in.PlanID > 0 {
			if findPlan(st, in.PlanID) == nil {
				return errors.New("plan not found")
			}
			applyPlan(st, u, in.PlanID, now, u.ExpireAt == 0)
		} else if in.PlanID == 0 {
			u.PlanID = 0
		}
		v := viewUser(u, now)
		view = &v
		return nil
	})
	if err != nil {
		code := http.StatusNotFound
		if strings.Contains(err.Error(), "plan") {
			code = http.StatusBadRequest
		}
		writeErr(w, code, err.Error())
		return
	}
	a.audit(r, "user.update", fmt.Sprintf("%s (#%d)", view.Name, view.ID))
	writeJSON(w, http.StatusOK, view)
}

func (a *api) handleUserDelete(w http.ResponseWriter, r *http.Request) {
	id, ok := pathID(r)
	if !ok {
		writeErr(w, http.StatusBadRequest, "invalid id")
		return
	}
	err := a.store.Write(func(st *State) error {
		for i, u := range st.Users {
			if u.ID == id {
				st.Users = append(st.Users[:i], st.Users[i+1:]...)
				return nil
			}
		}
		return errors.New("user not found")
	})
	if err != nil {
		writeErr(w, http.StatusNotFound, err.Error())
		return
	}
	a.audit(r, "user.delete", fmt.Sprintf("#%d", id))
	writeJSON(w, http.StatusOK, map[string]any{"ok": true})
}

func (a *api) handleUserAction(action string) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		id, ok := pathID(r)
		if !ok {
			writeErr(w, http.StatusBadRequest, "invalid id")
			return
		}
		now := time.Now().Unix()
		var view *userView
		err := a.store.Write(func(st *State) error {
			u := a.store.findUser(st, id)
			if u == nil {
				return errors.New("user not found")
			}
			switch action {
			case "reset-traffic":
				u.UsedUp = 0
				u.UsedDown = 0
			case "revoke":
				u.UUID = newUUID()
				u.Password = randPassword()
				u.SubToken = randHex(16)
			case "enable":
				u.Enabled = true
			case "disable":
				u.Enabled = false
			}
			v := viewUser(u, now)
			view = &v
			return nil
		})
		if err != nil {
			writeErr(w, http.StatusNotFound, err.Error())
			return
		}
		a.audit(r, "user."+action, fmt.Sprintf("%s (#%d)", view.Name, view.ID))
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
	Name             string `json:"name"`
	Address          string `json:"address"`
	Port             int    `json:"port"`
	SNI              string `json:"sni"`
	Flow             string `json:"flow"`
	Enabled          *bool  `json:"enabled"`
	NoDefaultInbound bool   `json:"no_default_inbound"`
}

func (in *nodeInput) normalizeAndValidate() error {
	in.Name = cleanName(in.Name)
	if in.Name == "" {
		return errors.New("node name is required")
	}
	in.Address = strings.TrimSpace(in.Address)
	if !validHost(in.Address) {
		return errors.New("node address (IP or domain) is invalid")
	}
	if strings.HasPrefix(in.Address, "[") && strings.HasSuffix(in.Address, "]") {
		in.Address = strings.TrimSuffix(strings.TrimPrefix(in.Address, "["), "]")
	}
	if in.Port == 0 {
		in.Port = 443
	}
	if in.Port < 1 || in.Port > 65535 {
		return errors.New("port must be between 1 and 65535")
	}
	in.SNI = strings.TrimSpace(in.SNI)
	if in.SNI == "" {
		in.SNI = "www.yahoo.com"
	}
	if !validHost(in.SNI) {
		return errors.New("SNI domain is invalid")
	}
	in.Flow = strings.TrimSpace(in.Flow)
	if in.Flow != "" && in.Flow != "xtls-rprx-vision" {
		return errors.New("flow must be empty or xtls-rprx-vision")
	}
	return nil
}

func (a *api) handleNodeCreate(w http.ResponseWriter, r *http.Request) {
	var in nodeInput
	if err := readJSON(r, &in); err != nil {
		writeErr(w, http.StatusBadRequest, "invalid request")
		return
	}
	if err := in.normalizeAndValidate(); err != nil {
		writeErr(w, http.StatusBadRequest, err.Error())
		return
	}
	priv, pub, err := generateRealityKeys()
	if err != nil {
		writeErr(w, http.StatusInternalServerError, "failed to generate keys")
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
		if !in.NoDefaultInbound {
			ib := &Inbound{
				ID: st.NextInboundID, Name: "VLESS REALITY", NodeID: n.ID, Protocol: "vless",
				Port: in.Port, Enabled: true, Network: "tcp", Security: "reality", SNI: in.SNI,
				Flow: in.Flow, RealityPrivateKey: priv, RealityPublicKey: pub, RealityShortID: n.ShortID,
				CreatedAt: now,
			}
			st.NextInboundID++
			st.Inbounds = append(st.Inbounds, ib)
		}
		view = viewNode(n, st, now, baseURL(r, st))
		return nil
	})
	if err != nil {
		writeErr(w, http.StatusInternalServerError, "failed to save")
		return
	}
	a.audit(r, "node.create", fmt.Sprintf("%s (#%d) %s", view.Name, view.ID, view.Address))
	writeJSON(w, http.StatusCreated, view)
}

func (a *api) handleNodeUpdate(w http.ResponseWriter, r *http.Request) {
	id, ok := pathID(r)
	if !ok {
		writeErr(w, http.StatusBadRequest, "invalid id")
		return
	}
	var in nodeInput
	if err := readJSON(r, &in); err != nil {
		writeErr(w, http.StatusBadRequest, "invalid request")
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
			return errors.New("node not found")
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
	a.audit(r, "node.update", fmt.Sprintf("%s (#%d)", view.Name, view.ID))
	writeJSON(w, http.StatusOK, view)
}

func (a *api) handleNodeDelete(w http.ResponseWriter, r *http.Request) {
	id, ok := pathID(r)
	if !ok {
		writeErr(w, http.StatusBadRequest, "invalid id")
		return
	}
	err := a.store.Write(func(st *State) error {
		for i, n := range st.Nodes {
			if n.ID == id {
				st.Nodes = append(st.Nodes[:i], st.Nodes[i+1:]...)
				kept := st.Inbounds[:0]
				for _, ib := range st.Inbounds {
					if ib.NodeID != id {
						kept = append(kept, ib)
					}
				}
				st.Inbounds = kept
				kt := st.Tunnels[:0]
				for _, t := range st.Tunnels {
					if t.RelayNodeID != id {
						kt = append(kt, t)
					}
				}
				st.Tunnels = kt
				return nil
			}
		}
		return errors.New("node not found")
	})
	if err != nil {
		writeErr(w, http.StatusNotFound, err.Error())
		return
	}
	a.audit(r, "node.delete", fmt.Sprintf("#%d", id))
	writeJSON(w, http.StatusOK, map[string]any{"ok": true})
}

func (a *api) handleNodeResetTraffic(w http.ResponseWriter, r *http.Request) {
	id, ok := pathID(r)
	if !ok {
		writeErr(w, http.StatusBadRequest, "invalid id")
		return
	}
	now := time.Now().Unix()
	var view nodeView
	err := a.store.Write(func(st *State) error {
		n := a.store.findNode(st, id)
		if n == nil {
			return errors.New("node not found")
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
	a.audit(r, "node.reset_traffic", fmt.Sprintf("%s (#%d)", view.Name, view.ID))
	writeJSON(w, http.StatusOK, view)
}

func (a *api) handleNodeRotateToken(w http.ResponseWriter, r *http.Request) {
	id, ok := pathID(r)
	if !ok {
		writeErr(w, http.StatusBadRequest, "invalid id")
		return
	}
	now := time.Now().Unix()
	var view nodeView
	err := a.store.Write(func(st *State) error {
		n := a.store.findNode(st, id)
		if n == nil {
			return errors.New("node not found")
		}
		n.Token = randHex(24)
		view = viewNode(n, st, now, baseURL(r, st))
		return nil
	})
	if err != nil {
		writeErr(w, http.StatusNotFound, err.Error())
		return
	}
	a.audit(r, "node.rotate_token", fmt.Sprintf("%s (#%d)", view.Name, view.ID))
	writeJSON(w, http.StatusOK, view)
}

// ---------- node sync (data plane) ----------

type syncStats struct {
	Up   int64 `json:"up"`
	Down int64 `json:"down"`
}

type syncReq struct {
	Token         string               `json:"token"`
	Hostname      string               `json:"hostname"`
	Version       string               `json:"version"`
	Stats         map[string]syncStats `json:"stats"`
	System        *NodeSystem          `json:"system,omitempty"`
	ServiceStatus map[string]bool      `json:"service_status,omitempty"`
	ServiceErrors map[string]string    `json:"service_errors,omitempty"`
	CoreVersions  map[string]string    `json:"core_versions,omitempty"`
	InstalledBins map[string]bool      `json:"installed_bins,omitempty"`
}

type syncResp struct {
	Hash   string      `json:"hash"`
	Config *nodeConfig `json:"config"`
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
		if req.System != nil {
			sys := *req.System
			if sys.Hostname == "" {
				sys.Hostname = node.RemoteHost
			}
			node.System = &sys
		}
		if req.ServiceStatus != nil {
			node.ServiceStatus = req.ServiceStatus
		}
		if req.ServiceErrors != nil {
			node.ServiceErrors = req.ServiceErrors
		}
		if req.CoreVersions != nil {
			node.CoreVersions = req.CoreVersions
		}
		if req.InstalledBins != nil {
			node.InstalledBins = req.InstalledBins
		}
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
				if up+down > 0 {
					u.LastActive = now
				}
			}
		}
		cfg := buildNodeConfig(st, node, activeUsers(st, now), now)
		resp = syncResp{Hash: cfg.Hash, Config: cfg}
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
			stCopy = snapshotState(st)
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
	UsersTotal      int           `json:"users_total"`
	UsersActive     int           `json:"users_active"`
	UsersOnline     int           `json:"users_online"`
	UsersInactive   int           `json:"users_inactive"`
	NodesTotal      int           `json:"nodes_total"`
	NodesOnline     int           `json:"nodes_online"`
	InboundsTotal   int           `json:"inbounds_total"`
	InboundsEnabled int           `json:"inbounds_enabled"`
	TemplatesTotal  int           `json:"templates_total"`
	Certificates    int           `json:"certificates"`
	TrafficUp       int64         `json:"traffic_up"`
	TrafficDown     int64         `json:"traffic_down"`
	Nodes           []nodeView    `json:"nodes"`
	TopUsers        []userView    `json:"top_users"`
	RecentUsers     []userView    `json:"recent_users"`
	RecentAudit     []*AuditEntry `json:"recent_audit"`
	ServiceOK       int           `json:"service_ok"`
	ServiceFailed   int           `json:"service_failed"`
	ServiceUnknown  int           `json:"service_unknown"`
	SubTitle        string        `json:"sub_title"`
}

func (a *api) handleDashboard(w http.ResponseWriter, r *http.Request) {
	now := time.Now().Unix()
	resp := dashboardResp{Nodes: []nodeView{}, TopUsers: []userView{}, RecentUsers: []userView{}, RecentAudit: []*AuditEntry{}}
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
			if u.LastActive > 0 && now-u.LastActive < 300 {
				resp.UsersOnline++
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
			for _, ok := range n.ServiceStatus {
				switch {
				case ok:
					resp.ServiceOK++
				default:
					resp.ServiceFailed++
				}
			}
			if len(n.ServiceStatus) == 0 && n.Online(now) {
				resp.ServiceUnknown++
			}
		}
		resp.InboundsTotal = len(st.Inbounds)
		for _, ib := range st.Inbounds {
			if ib.Enabled {
				resp.InboundsEnabled++
			}
		}
		resp.TemplatesTotal = len(st.Templates) + len(builtinTemplates())
		resp.Certificates = len(st.Certificates)
		users := append([]*User(nil), st.Users...)
		sort.Slice(users, func(i, j int) bool { return users[i].Used() > users[j].Used() })
		for i := 0; i < len(users) && i < 5; i++ {
			resp.TopUsers = append(resp.TopUsers, viewUser(users[i], now))
		}
		recent := append([]*User(nil), st.Users...)
		sort.Slice(recent, func(i, j int) bool { return recent[i].CreatedAt > recent[j].CreatedAt })
		for i := 0; i < len(recent) && i < 5; i++ {
			resp.RecentUsers = append(resp.RecentUsers, viewUser(recent[i], now))
		}
		if n := len(st.Audit); n > 0 {
			start := n - 12
			if start < 0 {
				start = 0
			}
			for i := n - 1; i >= start; i-- {
				resp.RecentAudit = append(resp.RecentAudit, st.Audit[i])
			}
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
			"snapshot_interval": st.Settings.SnapshotInterval,
			"language":          st.Settings.Language,
			"default_script":    defaultNodeScriptURL,
			"version":           panelVersion,
			"detected_base_url": baseURL(r, st),
		}
	})
	writeJSON(w, http.StatusOK, resp)
}

type settingsInput struct {
	PanelBaseURL     string `json:"panel_base_url"`
	SubTitle         string `json:"sub_title"`
	SubUpdateHours   int    `json:"sub_update_hours"`
	DefaultFormat    string `json:"default_format"`
	NodeScriptURL    string `json:"node_script_url"`
	SnapshotInterval int    `json:"snapshot_interval"`
	Language         string `json:"language"`
}

func validHTTPURL(s string) bool {
	l := strings.ToLower(s)
	return strings.HasPrefix(l, "http://") || strings.HasPrefix(l, "https://")
}

func (a *api) handleSettingsPut(w http.ResponseWriter, r *http.Request) {
	var in settingsInput
	if err := readJSON(r, &in); err != nil {
		writeErr(w, http.StatusBadRequest, "invalid request")
		return
	}
	in.PanelBaseURL = strings.TrimRight(strings.TrimSpace(in.PanelBaseURL), "/")
	if in.PanelBaseURL != "" && (!validHTTPURL(in.PanelBaseURL) || strings.ContainsAny(in.PanelBaseURL, " \t\n'\"<>")) {
		writeErr(w, http.StatusBadRequest, "panel URL must start with http:// or https://")
		return
	}
	in.SubTitle = cleanName(in.SubTitle)
	if in.SubTitle == "" {
		writeErr(w, http.StatusBadRequest, "subscription title cannot be empty")
		return
	}
	if len([]rune(in.SubTitle)) > 40 {
		writeErr(w, http.StatusBadRequest, "subscription title must be at most 40 characters")
		return
	}
	if in.SubUpdateHours == 0 {
		in.SubUpdateHours = 12
	}
	if in.SubUpdateHours < 1 || in.SubUpdateHours > 168 {
		writeErr(w, http.StatusBadRequest, "update interval must be between 1 and 168 hours")
		return
	}
	if !validFormat(in.DefaultFormat) {
		writeErr(w, http.StatusBadRequest, "invalid default format")
		return
	}
	in.NodeScriptURL = strings.TrimSpace(in.NodeScriptURL)
	if in.NodeScriptURL == "" {
		in.NodeScriptURL = defaultNodeScriptURL
	}
	if !validHTTPURL(in.NodeScriptURL) || strings.ContainsAny(in.NodeScriptURL, " \t\n'\"<>") {
		writeErr(w, http.StatusBadRequest, "node script URL is invalid")
		return
	}
	if in.SnapshotInterval == 0 {
		in.SnapshotInterval = 10
	}
	if in.SnapshotInterval < 3 || in.SnapshotInterval > 300 {
		writeErr(w, http.StatusBadRequest, "snapshot interval must be between 3 and 300 seconds")
		return
	}
	if in.Language != "fa" {
		in.Language = "en"
	}
	err := a.store.Write(func(st *State) error {
		st.Settings.PanelBaseURL = in.PanelBaseURL
		st.Settings.SubTitle = in.SubTitle
		st.Settings.SubUpdateHours = in.SubUpdateHours
		st.Settings.DefaultFormat = in.DefaultFormat
		st.Settings.NodeScriptURL = in.NodeScriptURL
		st.Settings.SnapshotInterval = in.SnapshotInterval
		st.Settings.Language = in.Language
		return nil
	})
	if err != nil {
		writeErr(w, http.StatusInternalServerError, "failed to save")
		return
	}
	a.audit(r, "settings.update", "panel settings updated")
	writeJSON(w, http.StatusOK, map[string]any{"ok": true})
}

type changePasswordReq struct {
	CurrentPassword string `json:"current_password"`
	NewPassword     string `json:"new_password"`
}

func (a *api) handleChangePassword(w http.ResponseWriter, r *http.Request) {
	p := principalOf(r)
	if p.IsToken {
		writeErr(w, http.StatusForbidden, "not available for API tokens")
		return
	}
	var req changePasswordReq
	if err := readJSON(r, &req); err != nil {
		writeErr(w, http.StatusBadRequest, "invalid request")
		return
	}
	if len(req.NewPassword) < 8 {
		writeErr(w, http.StatusBadRequest, "new password must be at least 8 characters")
		return
	}
	username := p.Username
	err := a.store.Write(func(st *State) error {
		var admin *Admin
		for _, ad := range st.Admins {
			if ad.Username == username {
				admin = ad
				break
			}
		}
		if admin == nil {
			return errors.New("account not found")
		}
		if !checkPassword(admin, req.CurrentPassword) {
			return errors.New("current password is incorrect")
		}
		admin.Salt, admin.Hash = newPasswordRecord(req.NewPassword)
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
	a.audit(r, "password.change", "password changed for "+username)
	writeJSON(w, http.StatusOK, map[string]any{"ok": true})
}

// ---------- router ----------

func (a *api) routes() *http.ServeMux {
	mux := http.NewServeMux()

	mux.HandleFunc("GET /api/state", a.handleState)
	mux.HandleFunc("GET /api/meta", a.handleMeta)
	mux.HandleFunc("POST /api/setup", a.handleSetup)
	mux.HandleFunc("POST /api/login", a.handleLogin)
	mux.HandleFunc("POST /api/logout", a.requireAuth(a.handleLogout))
	mux.HandleFunc("GET /api/dashboard", a.requireAuth(a.handleDashboard))

	mux.HandleFunc("POST /api/2fa/setup", a.requireWrite(a.handle2FASetup))
	mux.HandleFunc("POST /api/2fa/enable", a.requireWrite(a.handle2FAEnable))
	mux.HandleFunc("POST /api/2fa/disable", a.requireWrite(a.handle2FADisable))

	mux.HandleFunc("GET /api/users", a.requireAuth(a.handleUsersList))
	mux.HandleFunc("POST /api/users", a.requireWrite(a.handleUserCreate))
	mux.HandleFunc("PUT /api/users/{id}", a.requireWrite(a.handleUserUpdate))
	mux.HandleFunc("DELETE /api/users/{id}", a.requireWrite(a.handleUserDelete))
	mux.HandleFunc("POST /api/users/{id}/reset-traffic", a.requireWrite(a.handleUserAction("reset-traffic")))
	mux.HandleFunc("POST /api/users/{id}/revoke", a.requireWrite(a.handleUserAction("revoke")))
	mux.HandleFunc("POST /api/users/{id}/enable", a.requireWrite(a.handleUserAction("enable")))
	mux.HandleFunc("POST /api/users/{id}/disable", a.requireWrite(a.handleUserAction("disable")))

	mux.HandleFunc("GET /api/nodes", a.requireAuth(a.handleNodesList))
	mux.HandleFunc("POST /api/nodes", a.requireWrite(a.handleNodeCreate))
	mux.HandleFunc("PUT /api/nodes/{id}", a.requireWrite(a.handleNodeUpdate))
	mux.HandleFunc("DELETE /api/nodes/{id}", a.requireWrite(a.handleNodeDelete))
	mux.HandleFunc("POST /api/nodes/{id}/reset-traffic", a.requireWrite(a.handleNodeResetTraffic))
	mux.HandleFunc("POST /api/nodes/{id}/rotate-token", a.requireWrite(a.handleNodeRotateToken))

	// inbounds
	mux.HandleFunc("GET /api/inbounds", a.requireAuth(a.handleInboundsList))
	mux.HandleFunc("POST /api/inbounds", a.requireWrite(a.handleInboundCreate))
	mux.HandleFunc("PUT /api/inbounds/{id}", a.requireWrite(a.handleInboundUpdate))
	mux.HandleFunc("DELETE /api/inbounds/{id}", a.requireWrite(a.handleInboundDelete))
	mux.HandleFunc("POST /api/inbounds/{id}/rotate-keys", a.requireWrite(a.handleInboundRotateKeys))

	// certificates
	mux.HandleFunc("GET /api/certificates", a.requireAuth(a.handleCertsList))
	mux.HandleFunc("POST /api/certificates", a.requireWrite(a.handleCertCreate))
	mux.HandleFunc("POST /api/certificates/self-signed", a.requireWrite(a.handleCertSelfSigned))
	mux.HandleFunc("DELETE /api/certificates/{id}", a.requireWrite(a.handleCertDelete))

	// plans
	mux.HandleFunc("GET /api/plans", a.requireAuth(a.handlePlansList))
	mux.HandleFunc("POST /api/plans", a.requireWrite(a.handlePlanCreate))
	mux.HandleFunc("PUT /api/plans/{id}", a.requireWrite(a.handlePlanUpdate))
	mux.HandleFunc("DELETE /api/plans/{id}", a.requireWrite(a.handlePlanDelete))

	// templates
	mux.HandleFunc("GET /api/templates", a.requireAuth(a.handleTemplatesList))
	mux.HandleFunc("POST /api/templates", a.requireWrite(a.handleTemplateCreate))
	mux.HandleFunc("POST /api/templates/apply", a.requireWrite(a.handleTemplateApply))
	mux.HandleFunc("DELETE /api/templates/{id}", a.requireWrite(a.handleTemplateDelete))

	// tunnels
	mux.HandleFunc("GET /api/tunnels", a.requireAuth(a.handleTunnelsList))
	mux.HandleFunc("POST /api/tunnels", a.requireWrite(a.handleTunnelCreate))
	mux.HandleFunc("PUT /api/tunnels/{id}", a.requireWrite(a.handleTunnelUpdate))
	mux.HandleFunc("DELETE /api/tunnels/{id}", a.requireWrite(a.handleTunnelDelete))

	// access: admins, api tokens, audit
	mux.HandleFunc("GET /api/admins", a.requireAuth(a.handleAdminsList))
	mux.HandleFunc("POST /api/admins", a.requireOwner(a.handleAdminCreate))
	mux.HandleFunc("PUT /api/admins/{username}", a.requireOwner(a.handleAdminUpdate))
	mux.HandleFunc("DELETE /api/admins/{username}", a.requireOwner(a.handleAdminDelete))
	mux.HandleFunc("GET /api/tokens", a.requireAuth(a.handleTokensList))
	mux.HandleFunc("POST /api/tokens", a.requireWrite(a.handleTokenCreate))
	mux.HandleFunc("DELETE /api/tokens/{id}", a.requireWrite(a.handleTokenDelete))
	mux.HandleFunc("GET /api/audit", a.requireAuth(a.handleAuditList))

	// services / overview
	mux.HandleFunc("GET /api/services", a.requireAuth(a.handleServicesList))

	mux.HandleFunc("GET /api/settings", a.requireAuth(a.handleSettingsGet))
	mux.HandleFunc("PUT /api/settings", a.requireWrite(a.handleSettingsPut))
	mux.HandleFunc("POST /api/change-password", a.requireWrite(a.handleChangePassword))

	// licensing (owner only)
	mux.HandleFunc("GET /api/license", a.requireOwner(a.handleLicenseGet))
	mux.HandleFunc("PUT /api/license", a.requireOwner(a.handleLicensePut))
	mux.HandleFunc("DELETE /api/license", a.requireOwner(a.handleLicenseDelete))
	mux.HandleFunc("POST /api/license/check", a.requireOwner(a.handleLicenseCheck))
	mux.HandleFunc("POST /api/license/admin/login", a.requireOwner(a.handleLicenseAdminLogin))
	mux.HandleFunc("POST /api/license/admin/logout", a.requireOwner(a.handleLicenseAdminLogout))
	mux.HandleFunc("GET /api/license/admin/data", a.requireOwner(a.handleLicenseAdminData))
	mux.HandleFunc("POST /api/license/admin/create", a.requireOwner(a.handleLicenseAdminProxy("admin_create_licenses")))
	mux.HandleFunc("POST /api/license/admin/license", a.requireOwner(a.handleLicenseAdminProxy("admin_license_action")))
	mux.HandleFunc("POST /api/license/admin/install", a.requireOwner(a.handleLicenseAdminProxy("admin_install_action")))
	mux.HandleFunc("PUT /api/license/admin/settings", a.requireOwner(a.handleLicenseAdminProxy("admin_save_settings")))
	mux.HandleFunc("POST /api/license/admin/password", a.requireOwner(a.handleLicenseAdminPassword))

	mux.HandleFunc("POST /api/node/sync", a.handleNodeSync)
	mux.HandleFunc("GET /sub/{token}", a.handleSub)

	return mux
}
