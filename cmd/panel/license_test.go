package main

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/http/cookiejar"
	"net/http/httptest"
	"net/url"
	"strings"
	"sync"
	"testing"
	"time"
)

// ---------- mock license server (emulates license-server/api.php) ----------

type mockLic struct {
	ID           int64
	Key          string
	Months       int
	Lifetime     bool
	Note         string
	Enabled      bool
	Bound        string
	BoundIP      string
	BoundAt      int64
	ExpiresAt    int64
	ReleasedFrom string
	Activations  int
	LastCheck    int64
}

type mockInstall struct {
	ID         string
	URL        string
	Host       string
	IP         string
	Version    string
	Users      int
	Blocked    bool
	Limit      int
	LastStatus string
	FirstSeen  int64
	LastSeen   int64
}

type mockLicenseServer struct {
	mu         sync.Mutex
	srv        *httptest.Server
	licenses   map[string]*mockLic
	installs   map[string]*mockInstall
	nextID     int64
	token      string
	adminPass  string
	contact    licenseContact
	trialLimit int
	heartbeats int
	down       bool
}

func newMockLicenseServer(t *testing.T) *mockLicenseServer {
	t.Helper()
	m := &mockLicenseServer{
		licenses:   map[string]*mockLic{},
		installs:   map[string]*mockInstall{},
		nextID:     1,
		token:      "0123456789abcdef0123456789abcdef",
		adminPass:  "licadmin-pass",
		contact:    licenseContact{Telegram: "@svpn_seller", WhatsApp: "989121234567", ContactID: "SVPN-100"},
		trialLimit: 20,
	}
	m.srv = httptest.NewServer(http.HandlerFunc(m.handle))
	t.Cleanup(func() {
		if m.srv != nil {
			m.srv.Close()
		}
	})
	return m
}

func (m *mockLicenseServer) addLicense(key string, months int, lifetime bool, note string) *mockLic {
	m.mu.Lock()
	defer m.mu.Unlock()
	l := &mockLic{ID: m.nextID, Key: key, Months: months, Lifetime: lifetime, Note: note, Enabled: true}
	m.nextID++
	m.licenses[key] = l
	return l
}

func (m *mockLicenseServer) url() string { return m.srv.URL + "/api.php" }

func (m *mockLicenseServer) handle(w http.ResponseWriter, r *http.Request) {
	action := r.URL.Query().Get("action")
	w.Header().Set("Content-Type", "application/json")
	if m.down {
		http.Error(w, "down", http.StatusServiceUnavailable)
		return
	}
	var in map[string]any
	if r.Body != nil {
		raw, _ := io.ReadAll(r.Body)
		if len(bytes.TrimSpace(raw)) > 0 {
			_ = json.Unmarshal(raw, &in)
		}
	}
	if in == nil {
		in = map[string]any{}
	}
	now := time.Now().Unix()
	str := func(k string) string {
		if v, ok := in[k].(string); ok {
			return v
		}
		return ""
	}
	num := func(k string) int64 {
		if v, ok := in[k].(float64); ok {
			return int64(v)
		}
		return 0
	}
	reply := func(code int, v any) {
		w.WriteHeader(code)
		_ = json.NewEncoder(w).Encode(v)
	}
	fail := func(code int, msg string) { reply(code, map[string]any{"ok": false, "error": msg}) }

	m.mu.Lock()
	defer m.mu.Unlock()

	switch action {
	case "ping", "":
		reply(200, map[string]any{"ok": true})
		return
	case "heartbeat":
		m.heartbeats++
		iid := str("install_id")
		ip, _, _ := net.SplitHostPort(r.RemoteAddr)
		ins := m.installs[iid]
		if ins == nil {
			ins = &mockInstall{ID: iid, FirstSeen: now}
			m.installs[iid] = ins
		}
		ins.URL = str("panel_url")
		ins.Host = str("hostname")
		ins.Version = str("version")
		ins.IP = ip
		ins.Users = int(num("user_count"))
		ins.LastSeen = now
		base := func() map[string]any {
			lim := m.trialLimit
			if ins.Limit > 0 {
				lim = ins.Limit
			}
			return map[string]any{"ok": true, "server_time": now, "contact": m.contact, "trial_limit": lim}
		}
		key := strings.ToUpper(strings.TrimSpace(str("license_key")))
		if key == "" {
			if ins.Blocked {
				ins.LastStatus = "blocked"
				v := base()
				v["ok"] = false
				v["status"] = "blocked"
				v["error"] = "this installation has been blocked by the administrator"
				reply(200, v)
				return
			}
			ins.LastStatus = "trial"
			v := base()
			v["status"] = "trial"
			reply(200, v)
			return
		}
		lic := m.licenses[key]
		if lic == nil {
			ins.LastStatus = "invalid"
			v := base()
			v["ok"] = false
			v["status"] = "invalid"
			v["error"] = "license key not found"
			reply(200, v)
			return
		}
		if !lic.Enabled {
			ins.LastStatus = "disabled"
			v := base()
			v["ok"] = false
			v["status"] = "disabled"
			v["error"] = "license is disabled"
			reply(200, v)
			return
		}
		if lic.Bound != "" && lic.Bound != iid {
			ins.LastStatus = "in_use"
			v := base()
			v["ok"] = false
			v["status"] = "in_use"
			v["error"] = "license is already activated on another server"
			reply(200, v)
			return
		}
		if lic.Bound == "" && lic.ReleasedFrom == iid && in["reactivate"] != true {
			ins.LastStatus = "released"
			v := base()
			v["ok"] = false
			v["status"] = "released"
			v["error"] = "license was released from this server; activate it again or use it on a new server"
			reply(200, v)
			return
		}
		if lic.Bound != "" && !lic.Lifetime && lic.ExpiresAt > 0 && now >= lic.ExpiresAt {
			ins.LastStatus = "expired"
			v := base()
			v["ok"] = false
			v["status"] = "expired"
			v["error"] = "license has expired"
			reply(200, v)
			return
		}
		if lic.Bound == "" {
			lic.Bound = iid
			lic.BoundIP = ip
			lic.BoundAt = now
			if lic.Lifetime {
				lic.ExpiresAt = 0
			} else {
				lic.ExpiresAt = now + int64(lic.Months)*30*86400
			}
			lic.Activations++
			lic.ReleasedFrom = ""
		}
		lic.LastCheck = now
		ins.LastStatus = "licensed"
		v := base()
		v["status"] = "licensed"
		v["trial_limit"] = 0
		v["license"] = map[string]any{
			"id": lic.ID, "months": lic.Months, "lifetime": lic.Lifetime, "expires_at": lic.ExpiresAt,
			"activated_at": lic.BoundAt, "activated_ip": lic.BoundIP, "note": lic.Note,
		}
		reply(200, v)
		return
	}

	// ---- admin actions ----
	authed := r.Header.Get("X-Admin-Token") == m.token
	if action == "admin_login" {
		if str("password") != m.adminPass {
			fail(401, "incorrect admin password")
			return
		}
		reply(200, map[string]any{"ok": true, "token": m.token, "expires_at": now + 3600})
		return
	}
	if !authed {
		fail(401, "unauthorized")
		return
	}
	licOut := func(l *mockLic) map[string]any {
		state := "unused"
		if !l.Enabled {
			state = "disabled"
		} else if l.Bound != "" {
			state = "active"
			if !l.Lifetime && l.ExpiresAt > 0 && now >= l.ExpiresAt {
				state = "expired"
			}
		}
		var inst map[string]any
		if l.Bound != "" {
			if ins := m.installs[l.Bound]; ins != nil {
				inst = map[string]any{
					"install_id": ins.ID, "panel_url": ins.URL, "hostname": ins.Host, "ip": ins.IP,
					"user_count": ins.Users, "last_seen": ins.LastSeen, "version": ins.Version,
				}
			}
		}
		return map[string]any{
			"id": l.ID, "key": l.Key, "months": l.Months, "lifetime": l.Lifetime, "note": l.Note,
			"enabled": l.Enabled, "state": state, "created_at": now, "bound_install_id": l.Bound,
			"bound_ip": l.BoundIP, "bound_at": l.BoundAt, "expires_at": l.ExpiresAt, "last_check_at": l.LastCheck,
			"activations": l.Activations, "released_from": l.ReleasedFrom, "install": inst,
		}
	}
	switch action {
	case "admin_data":
		licenses := []map[string]any{}
		for _, l := range m.licenses {
			licenses = append(licenses, licOut(l))
		}
		installs := []map[string]any{}
		for _, ins := range m.installs {
			lim := m.trialLimit
			if ins.Limit > 0 {
				lim = ins.Limit
			}
			installs = append(installs, map[string]any{
				"install_id": ins.ID, "type": "trial", "panel_url": ins.URL, "hostname": ins.Host,
				"version": ins.Version, "ip": ins.IP, "user_count": ins.Users, "first_seen": ins.FirstSeen,
				"last_seen": ins.LastSeen, "blocked": ins.Blocked, "trial_limit": ins.Limit,
				"effective_trial_limit": lim, "last_status": ins.LastStatus, "license": nil,
			})
		}
		reply(200, map[string]any{
			"ok": true, "server_time": now,
			"settings": map[string]any{"telegram": m.contact.Telegram, "whatsapp": m.contact.WhatsApp, "contact_id": m.contact.ContactID, "trial_limit": m.trialLimit},
			"stats":    map[string]any{"installs_total": len(m.installs), "licenses_total": len(m.licenses)},
			"installs": installs, "licenses": licenses, "events": []any{},
		})
	case "admin_create_licenses":
		lifetime, _ := in["lifetime"].(bool)
		months := int(num("months"))
		count := int(num("count"))
		if !lifetime && (months < 1 || months > 12) {
			fail(400, "months must be between 1 and 12")
			return
		}
		if count < 1 || count > 50 {
			fail(400, "count must be between 1 and 50")
			return
		}
		keys := []map[string]any{}
		for i := 0; i < count; i++ {
			key := fmt.Sprintf("SVPN-TEST-%04d-AAAA-BBBB", m.nextID)
			l := &mockLic{ID: m.nextID, Key: key, Months: months, Lifetime: lifetime, Note: str("note"), Enabled: true}
			m.nextID++
			m.licenses[key] = l
			keys = append(keys, map[string]any{"id": l.ID, "key": l.Key})
		}
		reply(200, map[string]any{"ok": true, "keys": keys})
	case "admin_license_action":
		id := num("id")
		act := str("action")
		var target *mockLic
		for _, l := range m.licenses {
			if l.ID == id {
				target = l
				break
			}
		}
		if target == nil {
			fail(400, "license not found")
			return
		}
		switch act {
		case "enable":
			target.Enabled = true
		case "disable":
			target.Enabled = false
		case "release":
			if target.Bound != "" {
				target.ReleasedFrom = target.Bound
				target.Bound = ""
				target.BoundIP = ""
				target.BoundAt = 0
				target.ExpiresAt = 0
			} else {
				target.ReleasedFrom = ""
			}
		case "extend":
			months := num("months")
			if months < 1 || months > 12 {
				fail(400, "months must be between 1 and 12")
				return
			}
			base := now
			if target.ExpiresAt > base {
				base = target.ExpiresAt
			}
			target.ExpiresAt = base + months*30*86400
			target.Months += int(months)
		case "delete":
			delete(m.licenses, target.Key)
		default:
			fail(400, "unknown action")
			return
		}
		reply(200, map[string]any{"ok": true})
	case "admin_install_action":
		iid := str("install_id")
		ins := m.installs[iid]
		if ins == nil {
			fail(400, "installation not found")
			return
		}
		switch str("action") {
		case "block":
			ins.Blocked = true
		case "unblock":
			ins.Blocked = false
		case "set_limit":
			ins.Limit = int(num("limit"))
		case "delete":
			delete(m.installs, iid)
		default:
			fail(400, "unknown action")
			return
		}
		reply(200, map[string]any{"ok": true})
	case "admin_save_settings":
		m.contact = licenseContact{Telegram: str("telegram"), WhatsApp: str("whatsapp"), ContactID: str("contact_id")}
		if n := num("trial_limit"); n >= 1 {
			m.trialLimit = int(n)
		}
		reply(200, map[string]any{"ok": true})
	default:
		fail(404, "unknown action")
	}
}

// ---------- panel test helpers ----------

func jsonReq(t *testing.T, c *http.Client, method, u string, body any) (int, map[string]any) {
	t.Helper()
	var rdr io.Reader
	if body != nil {
		b, err := json.Marshal(body)
		if err != nil {
			t.Fatalf("marshal: %v", err)
		}
		rdr = bytes.NewReader(b)
	}
	req, err := http.NewRequest(method, u, rdr)
	if err != nil {
		t.Fatalf("request: %v", err)
	}
	if body != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	resp, err := c.Do(req)
	if err != nil {
		t.Fatalf("%s %s: %v", method, u, err)
	}
	defer resp.Body.Close()
	raw, _ := io.ReadAll(resp.Body)
	var out map[string]any
	_ = json.Unmarshal(raw, &out)
	if out == nil {
		out = map[string]any{"_raw": string(raw)}
	}
	return resp.StatusCode, out
}

func newLicTestPanel(t *testing.T, licURL string) (string, *http.Client, *Store) {
	t.Helper()
	store, err := OpenStore(t.TempDir())
	if err != nil {
		t.Fatalf("open store: %v", err)
	}
	if licURL != "" {
		if err := store.Write(func(st *State) error {
			st.License.ServerURL = licURL
			return nil
		}); err != nil {
			t.Fatalf("save store: %v", err)
		}
	}
	app := newAPI(store)
	ts := httptest.NewServer(app.routes())
	t.Cleanup(ts.Close)
	jar, _ := cookiejar.New(nil)
	client := &http.Client{Jar: jar}
	var tok string
	store.Read(func(st *State) { tok = st.SetupToken })
	code, out := jsonReq(t, client, "POST", ts.URL+"/api/setup", map[string]any{"token": tok, "username": "owner", "password": "ownerpass123"})
	if code != http.StatusOK {
		t.Fatalf("setup failed: %d %v", code, out)
	}
	return ts.URL, client, store
}

func loginClient(t *testing.T, base, username, password string) *http.Client {
	t.Helper()
	jar, _ := cookiejar.New(nil)
	c := &http.Client{Jar: jar}
	code, out := jsonReq(t, c, "POST", base+"/api/login", map[string]any{"username": username, "password": password})
	if code != http.StatusOK {
		t.Fatalf("login %s failed: %d %v", username, code, out)
	}
	return c
}

func addTestUser(t *testing.T, base string, c *http.Client, name string) (int, map[string]any) {
	t.Helper()
	return jsonReq(t, c, "POST", base+"/api/users", map[string]any{"name": name, "enabled": true})
}

func licenseOf(t *testing.T, out map[string]any) map[string]any {
	t.Helper()
	v, ok := out["license"].(map[string]any)
	if !ok {
		t.Fatalf("response has no license object: %v", out)
	}
	return v
}

func TestLicenseTrialLimitAndActivation(t *testing.T) {
	mock := newMockLicenseServer(t)
	base, owner, _ := newLicTestPanel(t, mock.url())

	// First sync registers the install as trial and pulls contact info.
	code, out := jsonReq(t, owner, "POST", base+"/api/license/check", map[string]any{})
	if code != 200 {
		t.Fatalf("check: %d %v", code, out)
	}
	lic := licenseOf(t, out)
	if lic["status"] != "trial" || lic["trial_limit"].(float64) != 20 || lic["users_used"].(float64) != 0 {
		t.Fatalf("unexpected initial license: %v", lic)
	}
	contact := lic["contact"].(map[string]any)
	if contact["telegram"] != "@svpn_seller" || contact["whatsapp"] != "989121234567" {
		t.Fatalf("contact not cached: %v", contact)
	}
	installID, _ := lic["install_id"].(string)
	if len(installID) < 8 {
		t.Fatalf("missing install id: %v", lic["install_id"])
	}

	// 20 users are allowed in trial; the 21st is rejected with license info.
	for i := 1; i <= 20; i++ {
		if code, out := addTestUser(t, base, owner, fmt.Sprintf("trial-%02d", i)); code != http.StatusCreated {
			t.Fatalf("user %d: expected 201, got %d %v", i, code, out)
		}
	}
	code, out = addTestUser(t, base, owner, "trial-21")
	if code != http.StatusForbidden {
		t.Fatalf("21st user: expected 403, got %d %v", code, out)
	}
	if out["code"] != "license_limit" {
		t.Fatalf("expected code license_limit, got %v", out["code"])
	}
	gateLic := licenseOf(t, out)
	if gateLic["status"] != "trial" || gateLic["users_used"].(float64) != 20 || gateLic["users_limit"].(float64) != 20 {
		t.Fatalf("gate license info wrong: %v", gateLic)
	}
	if gateLic["contact"].(map[string]any)["telegram"] != "@svpn_seller" {
		t.Fatalf("gate contact missing: %v", gateLic)
	}
	// The rejected attempt must not have created a user.
	_, usersOut := jsonReq(t, owner, "GET", base+"/api/users", nil)
	// /api/users returns a JSON array, not an object, so count via state instead.
	_, stateOut := jsonReq(t, owner, "GET", base+"/api/state", nil)
	if stateOut["license"].(map[string]any)["users_used"].(float64) != 20 {
		t.Fatalf("state license users_used = %v", stateOut["license"])
	}
	_ = usersOut

	// Invalid key is rejected and rolled back.
	code, out = jsonReq(t, owner, "PUT", base+"/api/license", map[string]any{"key": "SVPN-NOPE-NOPE-NOPE-NOPE"})
	if code != http.StatusBadRequest || out["status"] != "invalid" {
		t.Fatalf("invalid key: expected 400/invalid, got %d %v", code, out)
	}
	if licenseOf(t, out)["status"] != "trial" {
		t.Fatalf("trial state should be restored after invalid key: %v", out)
	}

	// Valid key activates the license.
	key := "SVPN-GOOD-AAAA-BBBB-CCCC"
	mock.addLicense(key, 2, false, "customer A")
	code, out = jsonReq(t, owner, "PUT", base+"/api/license", map[string]any{"key": key})
	if code != http.StatusOK {
		t.Fatalf("activate: %d %v", code, out)
	}
	lic = licenseOf(t, out)
	if lic["status"] != "licensed" || lic["licensed"] != true || lic["months"].(float64) != 2 || lic["users_limit"].(float64) != 0 {
		t.Fatalf("unexpected licensed state: %v", lic)
	}
	if lic["activated_ip"] == "" || lic["expires_at"].(float64) <= float64(time.Now().Unix()) {
		t.Fatalf("missing activation info: %v", lic)
	}
	// 21st user now works.
	if code, out := addTestUser(t, base, owner, "trial-21"); code != http.StatusCreated {
		t.Fatalf("user after activation: expected 201, got %d %v", code, out)
	}

	// The same key cannot be activated on a second panel (server binding).
	base2, owner2, _ := newLicTestPanel(t, mock.url())
	code, out = jsonReq(t, owner2, "PUT", base2+"/api/license", map[string]any{"key": key})
	if code != http.StatusBadRequest || out["status"] != "in_use" {
		t.Fatalf("second panel activation: expected 400/in_use, got %d %v", code, out)
	}
	if licenseOf(t, out)["status"] != "trial" {
		t.Fatalf("second panel should still be trial: %v", out)
	}

	// Seller releases the license from panel 1.
	code, out = jsonReq(t, owner, "POST", base+"/api/license/admin/login", map[string]any{"password": mock.adminPass})
	if code != 200 {
		t.Fatalf("admin login: %d %v", code, out)
	}
	code, data := jsonReq(t, owner, "GET", base+"/api/license/admin/data", nil)
	if code != 200 || data["ok"] != true {
		t.Fatalf("admin data: %d %v", code, data)
	}
	if data["self_install_id"] != installID {
		t.Fatalf("self_install_id mismatch: %v vs %v", data["self_install_id"], installID)
	}
	installs := data["installs"].([]any)
	if len(installs) == 0 {
		t.Fatalf("admin data has no installs")
	}
	var licID float64
	for _, l := range data["licenses"].([]any) {
		lm := l.(map[string]any)
		if lm["key"] == key {
			licID = lm["id"].(float64)
		}
	}
	if licID == 0 {
		t.Fatalf("license not listed in admin data: %v", data["licenses"])
	}
	code, out = jsonReq(t, owner, "POST", base+"/api/license/admin/license", map[string]any{"id": licID, "action": "release"})
	if code != 200 {
		t.Fatalf("release: %d %v", code, out)
	}

	// Panel 1 now learns that its license was released and cannot add users.
	code, out = jsonReq(t, owner, "POST", base+"/api/license/check", map[string]any{})
	if code != 200 || licenseOf(t, out)["status"] != "released" {
		t.Fatalf("panel1 after release: %d %v", code, out)
	}
	code, out = addTestUser(t, base, owner, "after-release")
	if code != http.StatusForbidden || out["code"] != "license_released" {
		t.Fatalf("user after release: expected 403/license_released, got %d %v", code, out)
	}

	// Panel 2 can now bind the released license.
	code, out = jsonReq(t, owner2, "PUT", base2+"/api/license", map[string]any{"key": key})
	if code != 200 || licenseOf(t, out)["status"] != "licensed" {
		t.Fatalf("panel2 bind after release: %d %v", code, out)
	}
	// Panel 1 reactivating the same key fails with in_use while panel 2 holds it.
	code, out = jsonReq(t, owner, "PUT", base+"/api/license", map[string]any{"key": key})
	if code != http.StatusBadRequest || out["status"] != "in_use" {
		t.Fatalf("panel1 re-activate while bound elsewhere: %d %v", code, out)
	}
	// Panel 1 ends up back on trial after the rejected key (previous state was released -> trial? No:
	// previous cached state was released, which stays as-is).
	// Disable the license: panel 2's next check reports disabled.
	code, out = jsonReq(t, owner, "POST", base+"/api/license/admin/license", map[string]any{"id": licID, "action": "disable"})
	if code != 200 {
		t.Fatalf("disable: %d %v", code, out)
	}
	code, out = jsonReq(t, owner2, "POST", base2+"/api/license/check", map[string]any{})
	if code != 200 || licenseOf(t, out)["status"] != "disabled" {
		t.Fatalf("panel2 after disable: %d %v", code, out)
	}
	code, out = addTestUser(t, base2, owner2, "after-disable")
	if code != http.StatusForbidden || out["code"] != "license_disabled" {
		t.Fatalf("user after disable: expected 403/license_disabled, got %d %v", code, out)
	}
	// Re-enable -> licensed again, user creation works.
	jsonReq(t, owner, "POST", base+"/api/license/admin/license", map[string]any{"id": licID, "action": "enable"})
	code, out = jsonReq(t, owner2, "POST", base2+"/api/license/check", map[string]any{})
	if code != 200 || licenseOf(t, out)["status"] != "licensed" {
		t.Fatalf("panel2 after enable: %d %v", code, out)
	}
	if code, out := addTestUser(t, base2, owner2, "after-enable"); code != http.StatusCreated {
		t.Fatalf("user after re-enable: %d %v", code, out)
	}

	// Remove key on panel 2 -> back to trial (limit 20 applies again, 1 user exists).
	code, out = jsonReq(t, owner2, "DELETE", base2+"/api/license", nil)
	if code != 200 || licenseOf(t, out)["status"] != "trial" || licenseOf(t, out)["key_set"] != false {
		t.Fatalf("remove key: %d %v", code, out)
	}
}

func TestLicenseOwnerOnly(t *testing.T) {
	mock := newMockLicenseServer(t)
	base, owner, _ := newLicTestPanel(t, mock.url())
	// Register trial install + contact.
	jsonReq(t, owner, "POST", base+"/api/license/check", map[string]any{})

	// Create an admin and a viewer.
	for _, acc := range []map[string]any{
		{"username": "staff", "password": "staffpass123", "role": "admin"},
		{"username": "watcher", "password": "viewerpass123", "role": "viewer"},
	} {
		if code, out := jsonReq(t, owner, "POST", base+"/api/admins", acc); code != http.StatusCreated {
			t.Fatalf("create admin %v: %d %v", acc["username"], code, out)
		}
	}
	staff := loginClient(t, base, "staff", "staffpass123")
	viewer := loginClient(t, base, "watcher", "viewerpass123")

	denied := []struct{ method, path string }{
		{"GET", "/api/license"},
		{"PUT", "/api/license"},
		{"DELETE", "/api/license"},
		{"POST", "/api/license/check"},
		{"POST", "/api/license/admin/login"},
		{"POST", "/api/license/admin/logout"},
		{"GET", "/api/license/admin/data"},
		{"POST", "/api/license/admin/create"},
		{"POST", "/api/license/admin/license"},
		{"POST", "/api/license/admin/install"},
		{"PUT", "/api/license/admin/settings"},
		{"POST", "/api/license/admin/password"},
	}
	for _, c := range []*http.Client{staff, viewer} {
		for _, d := range denied {
			var body any
			if d.method != "GET" && d.method != "DELETE" {
				body = map[string]any{"key": "SVPN-XXXX-XXXX-XXXX-XXXX", "password": "x", "action": "release", "id": 1}
			}
			code, out := jsonReq(t, c, d.method, base+d.path, body)
			if code != http.StatusForbidden {
				t.Fatalf("non-owner %s %s: expected 403, got %d %v", d.method, d.path, code, out)
			}
		}
		// /api/state still carries the license summary for the staff limit modal.
		_, st := jsonReq(t, c, "GET", base+"/api/state", nil)
		li, ok := st["license"].(map[string]any)
		if !ok || li["trial_limit"].(float64) != 20 || li["users_used"].(float64) != 0 {
			t.Fatalf("state license summary missing for staff: %v", st)
		}
		if _, hasKey := li["key"]; hasKey {
			t.Fatalf("license summary must not expose the key: %v", li)
		}
	}

	// Fill 20 users, then staff hitting the 21st user gets 403 with contact info for the modal.
	for i := 1; i <= 20; i++ {
		if code, out := addTestUser(t, base, owner, fmt.Sprintf("staff-trial-%02d", i)); code != http.StatusCreated {
			t.Fatalf("user %d: %d %v", i, code, out)
		}
	}
	code, out := addTestUser(t, base, staff, "staff-21")
	if code != http.StatusForbidden || out["code"] != "license_limit" {
		t.Fatalf("staff 21st user: expected 403/license_limit, got %d %v", code, out)
	}
	gl := licenseOf(t, out)
	if gl["contact"].(map[string]any)["telegram"] != "@svpn_seller" || gl["contact"].(map[string]any)["contact_id"] != "SVPN-100" {
		t.Fatalf("staff gate response lacks contact: %v", gl)
	}
	if gl["install_id"] == "" {
		t.Fatalf("staff gate response lacks install id: %v", gl)
	}

	// Owner can unlock seller management; admin password errors are relayed.
	code, out = jsonReq(t, owner, "POST", base+"/api/license/admin/login", map[string]any{"password": "wrong-password"})
	if code != http.StatusUnauthorized {
		t.Fatalf("wrong admin password: expected 401, got %d %v", code, out)
	}
	code, out = jsonReq(t, owner, "GET", base+"/api/license/admin/data", nil)
	if code != http.StatusForbidden || out["code"] != "license_admin_locked" {
		t.Fatalf("admin data before login: expected 403/locked, got %d %v", code, out)
	}
	code, out = jsonReq(t, owner, "POST", base+"/api/license/admin/login", map[string]any{"password": mock.adminPass})
	if code != 200 {
		t.Fatalf("admin login: %d %v", code, out)
	}
	code, out = jsonReq(t, owner, "POST", base+"/api/license/admin/create", map[string]any{"months": 0, "lifetime": true, "count": 2, "note": "vip"})
	if code != 200 {
		t.Fatalf("create licenses: %d %v", code, out)
	}
	keys := out["keys"].([]any)
	if len(keys) != 2 {
		t.Fatalf("expected 2 keys, got %v", out)
	}
	key := keys[0].(map[string]any)["key"].(string)
	if !strings.HasPrefix(key, "SVPN-") {
		t.Fatalf("unexpected key format: %s", key)
	}
	// Settings update + sync contact.
	code, out = jsonReq(t, owner, "PUT", base+"/api/license/admin/settings", map[string]any{
		"telegram": "https://t.me/new_seller", "whatsapp": "989120000000", "contact_id": "ID-42", "trial_limit": 25,
	})
	if code != 200 {
		t.Fatalf("save settings: %d %v", code, out)
	}
	code, out = jsonReq(t, owner, "POST", base+"/api/license/check", map[string]any{})
	if code != 200 {
		t.Fatalf("check after settings: %d %v", code, out)
	}
	if lic := licenseOf(t, out); lic["trial_limit"].(float64) != 25 || lic["contact"].(map[string]any)["telegram"] != "https://t.me/new_seller" {
		t.Fatalf("settings not reflected: %v", lic)
	}

	// Lock clears the in-memory admin token.
	jsonReq(t, owner, "POST", base+"/api/license/admin/logout", map[string]any{})
	code, out = jsonReq(t, owner, "GET", base+"/api/license/admin/data", nil)
	if code != http.StatusForbidden || out["code"] != "license_admin_locked" {
		t.Fatalf("admin data after lock: expected 403/locked, got %d %v", code, out)
	}
}

func TestLicenseOfflineCacheAndExpiry(t *testing.T) {
	mock := newMockLicenseServer(t)
	base, owner, store := newLicTestPanel(t, mock.url())
	key := "SVPN-LIFE-AAAA-BBBB-CCCC"
	mock.addLicense(key, 0, true, "lifetime")
	code, out := jsonReq(t, owner, "PUT", base+"/api/license", map[string]any{"key": key})
	if code != 200 || licenseOf(t, out)["lifetime"] != true || licenseOf(t, out)["status"] != "licensed" {
		t.Fatalf("lifetime activation: %d %v", code, out)
	}

	// Server becomes unreachable: cached license stays valid and CheckedOK=false.
	mock.down = true
	code, out = jsonReq(t, owner, "POST", base+"/api/license/check", map[string]any{})
	if code != 200 {
		t.Fatalf("offline check: %d %v", code, out)
	}
	lic := licenseOf(t, out)
	if lic["status"] != "licensed" || lic["checked_ok"] != false || lic["message"] == "" {
		t.Fatalf("offline cache not kept: %v", lic)
	}
	if code, out := addTestUser(t, base, owner, "offline-user"); code != http.StatusCreated {
		t.Fatalf("user while offline-licensed: %d %v", code, out)
	}

	// Locally expired non-lifetime license is rejected even when offline.
	_ = store.Write(func(st *State) error {
		st.License.Lifetime = false
		st.License.ExpiresAt = time.Now().Unix() - 5
		return nil
	})
	_, st := jsonReq(t, owner, "GET", base+"/api/license", nil)
	if st["status"] != "expired" || st["licensed"] != false {
		t.Fatalf("local expiry not applied: %v", st)
	}
	code, out = addTestUser(t, base, owner, "after-expiry")
	if code != http.StatusForbidden || out["code"] != "license_expired" {
		t.Fatalf("user after local expiry: expected 403/license_expired, got %d %v", code, out)
	}

	// Server back up: expired status from server is reported and stored.
	mock.down = false
	mock.mu.Lock()
	ml := mock.licenses[key]
	ml.Lifetime = false
	ml.Months = 1
	ml.ExpiresAt = time.Now().Unix() - 1
	mock.mu.Unlock()
	code, out = jsonReq(t, owner, "POST", base+"/api/license/check", map[string]any{})
	if code != 200 || licenseOf(t, out)["status"] != "expired" || licenseOf(t, out)["checked_ok"] != true {
		t.Fatalf("server expiry: %d %v", code, out)
	}
}

func TestLicenseReleasedOldInstall(t *testing.T) {
	// While the license is unbound after release, the old install reports
	// "released" and does not auto-rebind; a fresh install can bind it.
	mock := newMockLicenseServer(t)
	baseA, ownerA, _ := newLicTestPanel(t, mock.url())
	baseB, ownerB, _ := newLicTestPanel(t, mock.url())
	key := "SVPN-MOVE-AAAA-BBBB-CCCC"
	ml := mock.addLicense(key, 1, false, "moving")
	code, out := jsonReq(t, ownerA, "PUT", baseA+"/api/license", map[string]any{"key": key})
	if code != 200 || licenseOf(t, out)["status"] != "licensed" {
		t.Fatalf("A bind: %d %v", code, out)
	}
	mock.mu.Lock()
	ml.Bound = ""
	ml.ReleasedFrom = ""
	for ins := range mock.installs {
		// figure out install A by matching the license's previous binding below
		_ = ins
	}
	mock.mu.Unlock()
	// Re-bind A then use the seller proxy to release it (proper path).
	_ = mock
	jsonReq(t, ownerA, "PUT", baseA+"/api/license", map[string]any{"key": key})
	// Simulate seller release via mock directly using A's install id.
	var installA string
	_, licOut := jsonReq(t, ownerA, "GET", baseA+"/api/license", nil)
	installA = licOut["install_id"].(string)
	mock.mu.Lock()
	ml.Bound = ""
	ml.ReleasedFrom = installA
	ml.BoundIP = ""
	ml.BoundAt = 0
	ml.ExpiresAt = 0
	mock.mu.Unlock()

	// Old install A gets "released" (not auto-bound) and is gated.
	code, out = jsonReq(t, ownerA, "POST", baseA+"/api/license/check", map[string]any{})
	if code != 200 || licenseOf(t, out)["status"] != "released" {
		t.Fatalf("A after release: %d %v", code, out)
	}
	if code, out := addTestUser(t, baseA, ownerA, "released-u"); code != http.StatusForbidden || out["code"] != "license_released" {
		t.Fatalf("A user after release: expected 403/license_released, got %d %v", code, out)
	}
	// New install B binds it normally.
	code, out = jsonReq(t, ownerB, "PUT", baseB+"/api/license", map[string]any{"key": key})
	if code != 200 || licenseOf(t, out)["status"] != "licensed" {
		t.Fatalf("B bind after release: %d %v", code, out)
	}
	// A re-entering the key while B holds it is rejected in_use and stays gated.
	code, out = jsonReq(t, ownerA, "PUT", baseA+"/api/license", map[string]any{"key": key})
	if code != http.StatusBadRequest || out["status"] != "in_use" {
		t.Fatalf("A reactivate while B bound: %d %v", code, out)
	}
	// A's cached state is still "released".
	_, licOut = jsonReq(t, ownerA, "GET", baseA+"/api/license", nil)
	if licOut["status"] != "released" {
		t.Fatalf("A should remain released: %v", licOut)
	}
}

func TestLicenseInstallGateOnBlockedInstall(t *testing.T) {
	mock := newMockLicenseServer(t)
	base, owner, _ := newLicTestPanel(t, mock.url())
	jsonReq(t, owner, "POST", base+"/api/license/check", map[string]any{})
	_, lic := jsonReq(t, owner, "GET", base+"/api/license", nil)
	iid := lic["install_id"].(string)
	mock.mu.Lock()
	mock.installs[iid].Blocked = true
	mock.mu.Unlock()
	code, out := jsonReq(t, owner, "POST", base+"/api/license/check", map[string]any{})
	if code != 200 || licenseOf(t, out)["status"] != "blocked" {
		t.Fatalf("blocked status: %d %v", code, out)
	}
	code, out = addTestUser(t, base, owner, "blocked-u")
	if code != http.StatusForbidden || out["code"] != "license_blocked" {
		t.Fatalf("blocked install user create: expected 403/license_blocked, got %d %v", code, out)
	}
	// Unblock through the owner admin proxy.
	jsonReq(t, owner, "POST", base+"/api/license/admin/login", map[string]any{"password": mock.adminPass})
	code, out = jsonReq(t, owner, "POST", base+"/api/license/admin/install", map[string]any{"install_id": iid, "action": "unblock"})
	if code != 200 {
		t.Fatalf("unblock: %d %v", code, out)
	}
	code, out = jsonReq(t, owner, "POST", base+"/api/license/check", map[string]any{})
	if code != 200 || licenseOf(t, out)["status"] != "trial" {
		t.Fatalf("after unblock: %d %v", code, out)
	}
}

func TestLicenseAdminProxyValidation(t *testing.T) {
	mock := newMockLicenseServer(t)
	base, owner, _ := newLicTestPanel(t, mock.url())
	jsonReq(t, owner, "POST", base+"/api/license/admin/login", map[string]any{"password": mock.adminPass})

	// Upstream validation errors are relayed with their status code.
	code, out := jsonReq(t, owner, "POST", base+"/api/license/admin/create", map[string]any{"months": 99, "count": 1})
	if code == 200 {
		// mock only validates extend; the real PHP validates create too. Ensure proxy relays upstream status when present.
		t.Fatalf("unexpected success for invalid months: %v", out)
	}
	// Extend validation happens in the mock just like in the PHP server.
	code, keysOut := jsonReq(t, owner, "POST", base+"/api/license/admin/create", map[string]any{"months": 1, "count": 1, "note": "x"})
	if code != 200 {
		t.Fatalf("create: %d %v", code, keysOut)
	}
	id := keysOut["keys"].([]any)[0].(map[string]any)["id"].(float64)
	code, out = jsonReq(t, owner, "POST", base+"/api/license/admin/license", map[string]any{"id": id, "action": "extend", "months": 99})
	if code != 400 || out["ok"] != false {
		t.Fatalf("extend validation relay: expected 400, got %d %v", code, out)
	}

	// Unreachable license server -> 502 from proxy and check reports unreachable.
	mock.down = true
	code, out = jsonReq(t, owner, "GET", base+"/api/license/admin/data", nil)
	if code != http.StatusBadGateway {
		t.Fatalf("admin data while server down: expected 502, got %d %v", code, out)
	}
	code, out = jsonReq(t, owner, "POST", base+"/api/license/check", map[string]any{})
	if code != 200 || out["ok"] != false || licenseOf(t, out)["checked_ok"] != false {
		t.Fatalf("check while server down: %d %v", code, out)
	}
}

// Silence unused import warning if helpers change.
var _ = url.Parse
