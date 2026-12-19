package main

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log"
	"net/http"
	"net/url"
	"os"
	"strings"
	"time"
)

var errLicenseGate = errors.New("license gate rejected the action")

const (
	defaultLicenseServerURL = "https://morzonline.ir/license/api.php"
	defaultTrialLimit       = 20
	licenseHTTPTimeout      = 15 * time.Second
	licenseSyncInterval     = 10 * time.Minute
	licenseRetryInterval    = 2 * time.Minute
)

// licenseContact are the seller's support channels shown in the limit modal.
type licenseContact struct {
	Telegram  string `json:"telegram"`
	WhatsApp  string `json:"whatsapp"`
	ContactID string `json:"contact_id"`
}

// LicenseState is persisted inside state.json. The panel keeps a local cache of
// the last server verdict so it can keep working while the license server is
// briefly unreachable.
type LicenseState struct {
	InstallID   string         `json:"install_id"`
	Key         string         `json:"key,omitempty"`
	ServerURL   string         `json:"server_url,omitempty"`
	Status      string         `json:"status,omitempty"` // trial | licensed | pending | expired | invalid | disabled | in_use | blocked | released
	Message     string         `json:"message,omitempty"`
	Months      int            `json:"months,omitempty"`
	Lifetime    bool           `json:"lifetime,omitempty"`
	ExpiresAt   int64          `json:"expires_at,omitempty"`
	ActivatedAt int64          `json:"activated_at,omitempty"`
	ActivatedIP string         `json:"activated_ip,omitempty"`
	TrialLimit  int            `json:"trial_limit,omitempty"`
	Contact     licenseContact `json:"contact,omitempty"`
	LastCheck   int64          `json:"last_check,omitempty"`
	CheckedOK   bool           `json:"checked_ok,omitempty"`
}

func (l *LicenseState) trialLimit() int {
	if l.TrialLimit > 0 {
		return l.TrialLimit
	}
	return defaultTrialLimit
}

// effectiveStatus returns the local verdict, applying the cached expiry time
// even when the license server has not been reached recently.
func (l *LicenseState) effectiveStatus(now int64) string {
	st := l.Status
	if st == "licensed" && !l.Lifetime && l.ExpiresAt > 0 && now >= l.ExpiresAt {
		return "expired"
	}
	if st == "" {
		if l.Key != "" {
			return "pending"
		}
		return "trial"
	}
	return st
}

func (l *LicenseState) isLicensed(now int64) bool { return l.effectiveStatus(now) == "licensed" }

func licenseServerURL(st *State) string {
	u := strings.TrimSpace(st.License.ServerURL)
	if u == "" {
		u = defaultLicenseServerURL
	}
	return u
}

func licenseActionURL(base, action string) string {
	sep := "?"
	if strings.Contains(base, "?") {
		sep = "&"
	}
	return base + sep + "action=" + url.QueryEscape(action)
}

// ---------- wire types ----------

type licenseHeartbeatRequest struct {
	InstallID  string `json:"install_id"`
	LicenseKey string `json:"license_key,omitempty"`
	Reactivate bool   `json:"reactivate,omitempty"`
	PanelURL   string `json:"panel_url,omitempty"`
	Hostname   string `json:"hostname,omitempty"`
	Version    string `json:"version"`
	UserCount  int    `json:"user_count"`
}

type licenseInfoWire struct {
	ID          int64  `json:"id"`
	Months      int    `json:"months"`
	Lifetime    bool   `json:"lifetime"`
	ExpiresAt   int64  `json:"expires_at"`
	ActivatedAt int64  `json:"activated_at"`
	ActivatedIP string `json:"activated_ip"`
	Note        string `json:"note"`
}

type licenseHeartbeatResponse struct {
	OK         bool             `json:"ok"`
	Status     string           `json:"status"`
	Error      string           `json:"error"`
	TrialLimit int              `json:"trial_limit"`
	Contact    licenseContact   `json:"contact"`
	License    *licenseInfoWire `json:"license"`
	ServerTime int64            `json:"server_time"`
}

// ---------- client ----------

func (a *api) postLicenseHeartbeat(serverURL string, req licenseHeartbeatRequest) (*licenseHeartbeatResponse, error) {
	body, err := json.Marshal(req)
	if err != nil {
		return nil, err
	}
	httpReq, err := http.NewRequest(http.MethodPost, licenseActionURL(serverURL, "heartbeat"), bytes.NewReader(body))
	if err != nil {
		return nil, err
	}
	httpReq.Header.Set("Content-Type", "application/json")
	httpReq.Header.Set("Accept", "application/json")
	httpReq.Header.Set("User-Agent", "SpeedVPN-Panel/"+panelVersion)
	resp, err := a.licHTTP.Do(httpReq)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	raw, err := io.ReadAll(io.LimitReader(resp.Body, 1<<20))
	if err != nil {
		return nil, err
	}
	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("license server returned HTTP %d", resp.StatusCode)
	}
	var out licenseHeartbeatResponse
	if err := json.Unmarshal(raw, &out); err != nil {
		return nil, errors.New("invalid response from license server")
	}
	if out.Status == "" {
		return nil, errors.New("invalid response from license server")
	}
	return &out, nil
}

// licenseSync performs one heartbeat with the license server and stores the
// verdict in state.json. A network failure is returned as an error; the cached
// license data is kept and only the check bookkeeping fields are updated.
func (a *api) licenseSync(reactivate bool) (LicenseState, error) {
	a.licSyncMu.Lock()
	defer a.licSyncMu.Unlock()

	hostname, _ := os.Hostname()
	var req licenseHeartbeatRequest
	var serverURL string
	a.store.Read(func(st *State) {
		serverURL = licenseServerURL(st)
		req = licenseHeartbeatRequest{
			InstallID:  st.License.InstallID,
			LicenseKey: st.License.Key,
			Reactivate: reactivate && strings.TrimSpace(st.License.Key) != "",
			PanelURL:   strings.TrimRight(strings.TrimSpace(st.Settings.PanelBaseURL), "/"),
			Hostname:   hostname,
			Version:    panelVersion,
			UserCount:  len(st.Users),
		}
	})

	now := time.Now().Unix()
	resp, err := a.postLicenseHeartbeat(serverURL, req)
	if err != nil {
		var out LicenseState
		_ = a.store.Write(func(st *State) error {
			l := &st.License
			if l.InstallID == "" {
				l.InstallID = randHex(16)
			}
			l.LastCheck = now
			l.CheckedOK = false
			l.Message = "license server unreachable: " + err.Error()
			if l.Key == "" {
				if l.Status == "" || l.Status == "pending" {
					l.Status = "trial"
				}
			} else if l.Status == "" {
				l.Status = "pending"
			}
			if l.TrialLimit <= 0 {
				l.TrialLimit = defaultTrialLimit
			}
			out = *l
			return nil
		})
		return out, err
	}

	var out LicenseState
	_ = a.store.Write(func(st *State) error {
		l := &st.License
		if l.InstallID == "" {
			l.InstallID = randHex(16)
		}
		l.LastCheck = now
		l.CheckedOK = true
		l.Contact = resp.Contact
		if resp.TrialLimit > 0 {
			l.TrialLimit = resp.TrialLimit
		} else if l.TrialLimit <= 0 {
			l.TrialLimit = defaultTrialLimit
		}
		switch resp.Status {
		case "licensed":
			l.Status = "licensed"
			l.Message = ""
			if resp.License != nil {
				l.Months = resp.License.Months
				l.Lifetime = resp.License.Lifetime
				l.ExpiresAt = resp.License.ExpiresAt
				l.ActivatedAt = resp.License.ActivatedAt
				l.ActivatedIP = resp.License.ActivatedIP
			}
		case "trial":
			l.Status = "trial"
			l.Message = ""
			l.Months = 0
			l.Lifetime = false
			l.ExpiresAt = 0
			l.ActivatedAt = 0
			l.ActivatedIP = ""
			l.Key = ""
		case "expired":
			l.Status = "expired"
			l.Message = resp.Error
			if resp.License != nil {
				l.Months = resp.License.Months
				l.Lifetime = false
				l.ExpiresAt = resp.License.ExpiresAt
				l.ActivatedAt = resp.License.ActivatedAt
				l.ActivatedIP = resp.License.ActivatedIP
			}
		default:
			// invalid, disabled, in_use, blocked, released, ...
			l.Status = resp.Status
			l.Message = resp.Error
		}
		out = *l
		return nil
	})
	return out, nil
}

// licenseLoop keeps the local license cache fresh in the background.
func (a *api) licenseLoop(ctx context.Context) {
	delay := 2 * time.Second
	for {
		select {
		case <-ctx.Done():
			return
		case <-time.After(delay):
		}
		if _, err := a.licenseSync(false); err != nil {
			log.Printf("license: %v", err)
			delay = licenseRetryInterval
			continue
		}
		delay = licenseSyncInterval
	}
}

// ---------- enforcement ----------

type licenseGateResult struct {
	OK         bool
	Code       string
	Message    string
	Status     string
	TrialLimit int
	UsersUsed  int
	Contact    licenseContact
}

func licenseCreateGate(st *State, now int64) licenseGateResult {
	l := &st.License
	stt := l.effectiveStatus(now)
	res := licenseGateResult{Status: stt, TrialLimit: l.trialLimit(), UsersUsed: len(st.Users), Contact: l.Contact}
	if stt == "licensed" {
		res.OK = true
		return res
	}
	hard := map[string][2]string{
		"blocked":  {"license_blocked", "this installation has been blocked by the license administrator"},
		"disabled": {"license_disabled", "the license key for this installation has been disabled"},
		"invalid":  {"license_invalid", "the license key for this installation is not valid"},
		"in_use":   {"license_in_use", "this license key is already activated on another server"},
		"released": {"license_released", "the license key was released from this server; re-enter the key or contact support"},
		"expired":  {"license_expired", "the license for this installation has expired"},
	}
	if pair, ok := hard[stt]; ok {
		res.Code = pair[0]
		res.Message = pair[1]
		if l.CheckedOK && l.Message != "" {
			res.Message = l.Message
		}
		return res
	}
	// trial, pending (key set but never verified), unknown
	limit := l.trialLimit()
	if len(st.Users) >= limit {
		res.Status = "trial"
		res.Code = "license_limit"
		res.Message = fmt.Sprintf("trial limit reached (%d users). Activate a license key to add more users.", limit)
		return res
	}
	res.OK = true
	return res
}

// licensePublicInfo is the non-sensitive summary exposed to any signed-in
// admin (used by the Users page to detect a full trial and open the limit modal).
func licensePublicInfo(st *State, now int64) map[string]any {
	l := &st.License
	stt := l.effectiveStatus(now)
	licensed := stt == "licensed"
	limit := 0
	remaining := 0
	if !licensed {
		limit = l.trialLimit()
		remaining = limit - len(st.Users)
		if remaining < 0 {
			remaining = 0
		}
	}
	return map[string]any{
		"status":      stt,
		"licensed":    licensed,
		"trial_limit": l.trialLimit(),
		"users_used":  len(st.Users),
		"users_limit": limit,
		"remaining":   remaining,
		"contact":     l.Contact,
		"install_id":  l.InstallID,
	}
}

func (a *api) licenseView(st *State, now int64) map[string]any {
	l := &st.License
	stt := l.effectiveStatus(now)
	licensed := stt == "licensed"
	limit := 0
	if !licensed {
		limit = l.trialLimit()
	}
	remaining := 0
	if !licensed {
		remaining = limit - len(st.Users)
		if remaining < 0 {
			remaining = 0
		}
	}
	daysLeft := 0
	if licensed && !l.Lifetime && l.ExpiresAt > now {
		daysLeft = int((l.ExpiresAt - now + 86399) / 86400)
	}
	return map[string]any{
		"install_id":    l.InstallID,
		"key":           l.Key,
		"key_set":       strings.TrimSpace(l.Key) != "",
		"status":        stt,
		"server_status": l.Status,
		"message":       l.Message,
		"licensed":      licensed,
		"months":        l.Months,
		"lifetime":      l.Lifetime,
		"expires_at":    l.ExpiresAt,
		"days_left":     daysLeft,
		"activated_at":  l.ActivatedAt,
		"activated_ip":  l.ActivatedIP,
		"trial_limit":   l.trialLimit(),
		"users_used":    len(st.Users),
		"users_limit":   limit,
		"remaining":     remaining,
		"checked_ok":    l.CheckedOK,
		"last_check":    l.LastCheck,
		"contact":       l.Contact,
		"server_url":    licenseServerURL(st),
		"server_time":   now,
	}
}

// ---------- HTTP handlers (owner only) ----------

func (a *api) handleLicenseGet(w http.ResponseWriter, r *http.Request) {
	now := time.Now().Unix()
	var view map[string]any
	a.store.Read(func(st *State) { view = a.licenseView(st, now) })
	writeJSON(w, http.StatusOK, view)
}

func normalizeLicenseKey(s string) string {
	s = strings.ToUpper(strings.TrimSpace(s))
	var b strings.Builder
	for _, c := range s {
		if (c >= 'A' && c <= 'Z') || (c >= '0' && c <= '9') || c == '-' {
			b.WriteRune(c)
		}
	}
	return b.String()
}

func (a *api) handleLicensePut(w http.ResponseWriter, r *http.Request) {
	var in struct {
		Key string `json:"key"`
	}
	if err := readJSON(r, &in); err != nil {
		writeErr(w, http.StatusBadRequest, "invalid request")
		return
	}
	key := normalizeLicenseKey(in.Key)
	if len(key) < 8 || len(key) > 64 {
		writeErr(w, http.StatusBadRequest, "license key is required")
		return
	}
	var prev LicenseState
	err := a.store.Write(func(st *State) error {
		prev = st.License
		st.License.Key = key
		st.License.Status = "pending"
		st.License.Message = ""
		st.License.CheckedOK = false
		return nil
	})
	if err != nil {
		writeErr(w, http.StatusInternalServerError, err.Error())
		return
	}
	cur, syncErr := a.licenseSync(true)
	now := time.Now().Unix()
	if syncErr != nil {
		// Keep the key; it will be verified on the next background retry.
		var view map[string]any
		a.store.Read(func(st *State) { view = a.licenseView(st, now) })
		a.audit(r, "license.set", "license key saved (server unreachable, pending verification)")
		writeJSON(w, http.StatusOK, map[string]any{"ok": true, "pending": true, "license": view})
		return
	}
	if cur.Status == "licensed" {
		var view map[string]any
		a.store.Read(func(st *State) { view = a.licenseView(st, now) })
		a.audit(r, "license.activate", fmt.Sprintf("license activated (%s, expires %d, ip %s)", key, cur.ExpiresAt, cur.ActivatedIP))
		writeJSON(w, http.StatusOK, map[string]any{"ok": true, "license": view})
		return
	}
	// Rejected: roll the stored key and cached verdict back to the previous state.
	rejectedStatus := cur.Status
	rejectedMsg := cur.Message
	if rejectedMsg == "" {
		rejectedMsg = "license key was rejected"
	}
	var curContact licenseContact
	_ = a.store.Write(func(st *State) error {
		curContact = st.License.Contact
		curTrial := st.License.TrialLimit
		curLast := st.License.LastCheck
		curOK := st.License.CheckedOK
		prev.Contact = curContact
		if curTrial > 0 {
			prev.TrialLimit = curTrial
		}
		prev.LastCheck = curLast
		prev.CheckedOK = curOK
		if prev.Key == "" && (prev.Status == "" || prev.Status == "pending") {
			prev.Status = "trial"
		}
		st.License = prev
		return nil
	})
	a.audit(r, "license.activate.failed", fmt.Sprintf("%s: %s", key, rejectedStatus))
	var view map[string]any
	a.store.Read(func(st *State) { view = a.licenseView(st, now) })
	writeJSON(w, http.StatusBadRequest, map[string]any{
		"ok": false, "error": rejectedMsg, "status": rejectedStatus, "license": view,
		"contact": curContact,
	})
}

func (a *api) handleLicenseDelete(w http.ResponseWriter, r *http.Request) {
	_ = a.store.Write(func(st *State) error {
		st.License.Key = ""
		st.License.Status = "pending"
		st.License.Message = ""
		st.License.Months = 0
		st.License.Lifetime = false
		st.License.ExpiresAt = 0
		st.License.ActivatedAt = 0
		st.License.ActivatedIP = ""
		return nil
	})
	_, _ = a.licenseSync(false)
	now := time.Now().Unix()
	var view map[string]any
	a.store.Read(func(st *State) { view = a.licenseView(st, now) })
	a.audit(r, "license.remove", "license key removed from panel")
	writeJSON(w, http.StatusOK, map[string]any{"ok": true, "license": view})
}

func (a *api) handleLicenseCheck(w http.ResponseWriter, r *http.Request) {
	reactivate := false
	if r.Body != nil {
		var in struct {
			Reactivate bool `json:"reactivate"`
		}
		if err := readJSON(r, &in); err == nil {
			reactivate = in.Reactivate
		}
	}
	_, syncErr := a.licenseSync(reactivate)
	now := time.Now().Unix()
	var view map[string]any
	a.store.Read(func(st *State) { view = a.licenseView(st, now) })
	resp := map[string]any{"ok": syncErr == nil, "license": view}
	if syncErr != nil {
		resp["error"] = "license server unreachable"
	}
	writeJSON(w, http.StatusOK, resp)
}

// ---------- seller-side management proxy ----------

func (a *api) licenseAdminPost(action string, payload any, token string) (int, []byte, error) {
	var serverURL string
	a.store.Read(func(st *State) { serverURL = licenseServerURL(st) })
	body, err := json.Marshal(payload)
	if err != nil {
		return 0, nil, err
	}
	httpReq, err := http.NewRequest(http.MethodPost, licenseActionURL(serverURL, action), bytes.NewReader(body))
	if err != nil {
		return 0, nil, err
	}
	httpReq.Header.Set("Content-Type", "application/json")
	httpReq.Header.Set("Accept", "application/json")
	httpReq.Header.Set("User-Agent", "SpeedVPN-Panel/"+panelVersion)
	if token != "" {
		httpReq.Header.Set("X-Admin-Token", token)
	}
	resp, err := a.licHTTP.Do(httpReq)
	if err != nil {
		return 0, nil, err
	}
	defer resp.Body.Close()
	raw, err := io.ReadAll(io.LimitReader(resp.Body, 4<<20))
	if err != nil {
		return 0, nil, err
	}
	return resp.StatusCode, raw, nil
}

func (a *api) licenseAdminToken() string {
	a.licAdminMu.Lock()
	defer a.licAdminMu.Unlock()
	if a.licAdminToken == "" || (a.licAdminExp > 0 && time.Now().Unix() >= a.licAdminExp) {
		a.licAdminToken = ""
		return ""
	}
	return a.licAdminToken
}

func (a *api) clearLicenseAdminToken() {
	a.licAdminMu.Lock()
	a.licAdminToken = ""
	a.licAdminExp = 0
	a.licAdminMu.Unlock()
}

func writeRawJSON(w http.ResponseWriter, status int, raw []byte) {
	if !json.Valid(raw) {
		writeErr(w, http.StatusBadGateway, "invalid response from license server")
		return
	}
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.Header().Set("Cache-Control", "no-store")
	w.WriteHeader(status)
	_, _ = w.Write(raw)
}

func (a *api) handleLicenseAdminLogin(w http.ResponseWriter, r *http.Request) {
	var in struct {
		Password string `json:"password"`
	}
	if err := readJSON(r, &in); err != nil || in.Password == "" {
		writeErr(w, http.StatusBadRequest, "password is required")
		return
	}
	status, raw, err := a.licenseAdminPost("admin_login", map[string]any{"password": in.Password}, "")
	if err != nil {
		writeErr(w, http.StatusBadGateway, "license server unreachable")
		return
	}
	if status != http.StatusOK {
		var e struct {
			Error string `json:"error"`
		}
		_ = json.Unmarshal(raw, &e)
		if e.Error == "" {
			e.Error = "license admin login failed"
		}
		writeErr(w, status, e.Error)
		return
	}
	var out struct {
		OK        bool   `json:"ok"`
		Token     string `json:"token"`
		ExpiresAt int64  `json:"expires_at"`
	}
	if err := json.Unmarshal(raw, &out); err != nil || out.Token == "" {
		writeErr(w, http.StatusBadGateway, "invalid response from license server")
		return
	}
	a.licAdminMu.Lock()
	a.licAdminToken = out.Token
	a.licAdminExp = out.ExpiresAt
	a.licAdminMu.Unlock()
	a.audit(r, "license.admin.login", "license management unlocked")
	writeJSON(w, http.StatusOK, map[string]any{"ok": true, "expires_at": out.ExpiresAt})
}

func (a *api) handleLicenseAdminLogout(w http.ResponseWriter, r *http.Request) {
	a.clearLicenseAdminToken()
	writeJSON(w, http.StatusOK, map[string]any{"ok": true})
}

func licenseAdminLocked(w http.ResponseWriter) {
	writeJSON(w, http.StatusForbidden, map[string]any{"error": "license admin login required", "code": "license_admin_locked"})
}

func (a *api) handleLicenseAdminData(w http.ResponseWriter, r *http.Request) {
	tok := a.licenseAdminToken()
	if tok == "" {
		licenseAdminLocked(w)
		return
	}
	status, raw, err := a.licenseAdminPost("admin_data", map[string]any{}, tok)
	if err != nil {
		writeErr(w, http.StatusBadGateway, "license server unreachable")
		return
	}
	if status == http.StatusUnauthorized {
		a.clearLicenseAdminToken()
		licenseAdminLocked(w)
		return
	}
	if status != http.StatusOK {
		writeRawJSON(w, status, raw)
		return
	}
	var parsed map[string]any
	if err := json.Unmarshal(raw, &parsed); err != nil {
		writeErr(w, http.StatusBadGateway, "invalid response from license server")
		return
	}
	a.store.Read(func(st *State) {
		parsed["self_install_id"] = st.License.InstallID
		parsed["self_key"] = st.License.Key
	})
	writeJSON(w, http.StatusOK, parsed)
}

func (a *api) handleLicenseAdminProxy(action string) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		tok := a.licenseAdminToken()
		if tok == "" {
			licenseAdminLocked(w)
			return
		}
		var payload any
		if r.Body != nil {
			rawBody, _ := io.ReadAll(io.LimitReader(r.Body, 1<<20))
			if len(bytes.TrimSpace(rawBody)) == 0 {
				payload = map[string]any{}
			} else if err := json.Unmarshal(rawBody, &payload); err != nil {
				writeErr(w, http.StatusBadRequest, "invalid request")
				return
			}
		}
		status, raw, err := a.licenseAdminPost(action, payload, tok)
		if err != nil {
			writeErr(w, http.StatusBadGateway, "license server unreachable")
			return
		}
		if status == http.StatusUnauthorized {
			a.clearLicenseAdminToken()
			licenseAdminLocked(w)
			return
		}
		if r.Method != http.MethodGet {
			a.audit(r, "license.admin."+action, fmt.Sprintf("proxied %s (%d)", action, status))
			// Manager actions can change this very installation's verdict
			// (release, disable, block, delete, settings). Refresh the local
			// cache right away so the panel reflects it on the next render.
			if status == http.StatusOK {
				_, _ = a.licenseSync(false)
			}
		}
		writeRawJSON(w, status, raw)
	}
}

func (a *api) handleLicenseAdminPassword(w http.ResponseWriter, r *http.Request) {
	tok := a.licenseAdminToken()
	if tok == "" {
		licenseAdminLocked(w)
		return
	}
	var in struct {
		CurrentPassword string `json:"current_password"`
		NewPassword     string `json:"new_password"`
	}
	if err := readJSON(r, &in); err != nil {
		writeErr(w, http.StatusBadRequest, "invalid request")
		return
	}
	status, raw, err := a.licenseAdminPost("admin_change_password", map[string]any{
		"current_password": in.CurrentPassword, "new_password": in.NewPassword,
	}, tok)
	if err != nil {
		writeErr(w, http.StatusBadGateway, "license server unreachable")
		return
	}
	if status == http.StatusUnauthorized {
		a.clearLicenseAdminToken()
		licenseAdminLocked(w)
		return
	}
	if status == http.StatusOK {
		var out struct {
			OK        bool   `json:"ok"`
			Token     string `json:"token"`
			ExpiresAt int64  `json:"expires_at"`
		}
		if err := json.Unmarshal(raw, &out); err == nil && out.Token != "" {
			a.licAdminMu.Lock()
			a.licAdminToken = out.Token
			a.licAdminExp = out.ExpiresAt
			a.licAdminMu.Unlock()
			a.audit(r, "license.admin.password", "license admin password changed")
			writeJSON(w, http.StatusOK, map[string]any{"ok": true, "expires_at": out.ExpiresAt})
			return
		}
	}
	writeRawJSON(w, status, raw)
}
