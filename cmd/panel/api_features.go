package main

import (
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"sort"
	"strconv"
	"strings"
	"time"
)

// ---------- inbound inputs / validation ----------

type inboundInput struct {
	Name              string         `json:"name"`
	NodeID            int64          `json:"node_id"`
	Protocol          string         `json:"protocol"`
	Port              int            `json:"port"`
	Enabled           *bool          `json:"enabled"`
	Network           string         `json:"network"`
	Security          string         `json:"security"`
	SNI               string         `json:"sni"`
	CertID            int64          `json:"cert_id"`
	Flow              string         `json:"flow"`
	Path              string         `json:"path"`
	Host              string         `json:"host"`
	ServiceName       string         `json:"service_name"`
	Encryption        string         `json:"encryption"`
	UpMbps            int            `json:"up_mbps"`
	DownMbps          int            `json:"down_mbps"`
	ObfsType          string         `json:"obfs_type"`
	ObfsPassword      string         `json:"obfs_password"`
	HandshakeServer   string         `json:"handshake_server"`
	HandshakePort     int            `json:"handshake_port"`
	SSMethod          string         `json:"ss_method"`
	ShadowTLSVersion  int            `json:"shadowtls_version"`
	SnellVersion      int            `json:"snell_version"`
	CongestionControl string         `json:"congestion_control"`
	NaiveUDP          bool           `json:"naive_udp"`
	Key               string         `json:"key"`
	Extra             map[string]any `json:"extra"`
}

type inboundView struct {
	*Inbound
	Engine   string `json:"engine"`
	NodeName string `json:"node_name"`
	CertName string `json:"cert_name,omitempty"`
}

func viewInbound(st *State, ib *Inbound) inboundView {
	v := inboundView{Inbound: ib, Engine: inboundEngine(ib)}
	for _, n := range st.Nodes {
		if n.ID == ib.NodeID {
			v.NodeName = n.Name
			break
		}
	}
	if ib.CertID != 0 {
		if c := findCert(st, ib.CertID); c != nil {
			v.CertName = c.Name
		}
	}
	return v
}

func (in *inboundInput) toInbound() *Inbound {
	ib := &Inbound{
		Name: in.Name, NodeID: in.NodeID, Protocol: normLower(in.Protocol), Port: in.Port,
		Network: normLower(in.Network), Security: normLower(in.Security),
		SNI: normLower(in.SNI), CertID: in.CertID, Flow: strings.TrimSpace(in.Flow),
		Path: strings.TrimSpace(in.Path), Host: strings.TrimSpace(in.Host),
		ServiceName: strings.TrimSpace(in.ServiceName), Encryption: strings.TrimSpace(in.Encryption),
		UpMbps: in.UpMbps, DownMbps: in.DownMbps, ObfsType: normLower(in.ObfsType),
		ObfsPassword: in.ObfsPassword, HandshakeServer: normLower(in.HandshakeServer),
		HandshakePort: in.HandshakePort, SSMethod: in.SSMethod, ShadowTLSVersion: in.ShadowTLSVersion,
		SnellVersion: in.SnellVersion, CongestionControl: in.CongestionControl, NaiveUDP: in.NaiveUDP,
		Key: in.Key, Extra: in.Extra,
	}
	if in.Enabled == nil {
		ib.Enabled = true
	} else {
		ib.Enabled = *in.Enabled
	}
	return ib
}

func validPort(p int) bool { return p >= 1 && p <= 65535 }

func chooseOne(allowed []string, want, def string) (string, bool) {
	if want == "" {
		want = def
	}
	if want == "" && len(allowed) > 0 {
		want = allowed[0]
	}
	for _, a := range allowed {
		if a == want {
			return want, true
		}
	}
	return want, false
}

// inboundProtoPorts reports which transport protocols an inbound binds.
func inboundProtoPorts(ib *Inbound) (tcp, udp bool) {
	switch ib.Protocol {
	case "hysteria", "hysteria2", "tuic", "wireguard":
		return false, true
	case "mieru":
		switch ib.Network {
		case "udp":
			return false, true
		case "both":
			return true, true
		}
		return true, false
	case "openvpn":
		if ib.Network == "tcp" {
			return true, false
		}
		return false, true
	case "trusttunnel", "openconnect":
		return true, true
	case "tailscale":
		return false, false
	}
	return true, false
}

func checkPortConflict(st *State, ib *Inbound) error {
	if ib.Port == 0 {
		return nil
	}
	tcp, udp := inboundProtoPorts(ib)
	for _, other := range st.Inbounds {
		if other.ID == ib.ID || other.NodeID != ib.NodeID || !other.Enabled || other.Port != ib.Port {
			continue
		}
		ot, ou := inboundProtoPorts(other)
		if (tcp && ot) || (udp && ou) {
			return fmt.Errorf("port %d is already used by inbound %q on this node", ib.Port, other.Name)
		}
	}
	return nil
}

// normalizeInbound validates and completes the protocol-specific fields of ib.
// It may append a generated certificate to st.
func normalizeInbound(st *State, ib *Inbound, now int64) error {
	info := protocolInfo(ib.Protocol)
	if info == nil {
		return errors.New("unsupported protocol")
	}
	var node *Node
	for _, n := range st.Nodes {
		if n.ID == ib.NodeID {
			node = n
			break
		}
	}
	if node == nil {
		return errors.New("node not found")
	}
	ib.Protocol = normLower(ib.Protocol)
	if ib.Port == 0 && info.DefaultPort > 0 {
		ib.Port = info.DefaultPort
	}
	if ib.Protocol == "tailscale" {
		if ib.Port != 0 && !validPort(ib.Port) {
			return errors.New("port must be between 1 and 65535")
		}
	} else if !validPort(ib.Port) {
		return errors.New("port must be between 1 and 65535")
	}

	// network
	networks := info.Networks
	if ib.Network == "" {
		ib.Network = networks[0]
	}
	if !validNetwork(ib.Protocol, ib.Network) {
		return fmt.Errorf("network %q is not supported by %s", ib.Network, info.Name)
	}
	// security
	defSec := ""
	for _, s := range info.Security {
		if s == "none" {
			defSec = "none"
		}
	}
	if len(info.Security) == 1 {
		defSec = info.Security[0]
	}
	sec, ok := chooseOne(info.Security, ib.Security, defSec)
	if !ok {
		return fmt.Errorf("security %q is not supported by %s", ib.Security, info.Name)
	}
	ib.Security = sec

	// snapshot incoming option values, then reset per-protocol fields
	inFlow, inEnc := ib.Flow, ib.Encryption
	inObfsType, inObfsPass := normLower(ib.ObfsType), ib.ObfsPassword
	inCC, inNaiveUDP := ib.CongestionControl, ib.NaiveUDP
	inHS, inHP := normLower(ib.HandshakeServer), ib.HandshakePort
	inSnellVer := ib.SnellVersion
	inSSMethod, inKey := ib.SSMethod, ib.Key
	inUp, inDown := ib.UpMbps, ib.DownMbps
	ib.Flow, ib.Encryption, ib.ObfsType, ib.ObfsPassword = "", "", "", ""
	ib.CongestionControl, ib.NaiveUDP = "", false
	ib.HandshakeServer, ib.HandshakePort, ib.ShadowTLSVersion, ib.SnellVersion = "", 0, 0, 0
	ib.SSMethod, ib.Key, ib.UpMbps, ib.DownMbps = "", "", 0, 0
	ib.SNI = normLower(strings.TrimSpace(ib.SNI))
	if ib.Network == "tcp" && ib.Protocol != "vless" && ib.Protocol != "vmess" && ib.Protocol != "trojan" {
		ib.Path, ib.Host, ib.ServiceName = "", "", ""
	}

	sniDefault := "www.example.com"
	switch ib.Protocol {
	case "vless":
		ib.Flow = strings.TrimSpace(inFlow)
		if ib.Network != "tcp" || (ib.Security != "reality" && ib.Security != "tls") {
			ib.Flow = ""
		}
		if ib.Flow != "" && ib.Flow != "xtls-rprx-vision" {
			return errors.New("flow must be empty or xtls-rprx-vision")
		}
		ib.Encryption = strings.TrimSpace(inEnc)
		if ib.Security == "none" && ib.Network != "xhttp" && ib.Encryption != "" {
			return errors.New("VLESS Encryption requires an XHTTP transport")
		}
		if ib.Security == "reality" {
			sniDefault = "www.yahoo.com"
		}
		if ib.Network == "ws" || ib.Network == "httpupgrade" || ib.Network == "http" || ib.Network == "xhttp" {
			if strings.TrimSpace(ib.Path) == "" {
				ib.Path = "/" + ib.Protocol
			}
		}
		if ib.Network == "grpc" && ib.ServiceName == "" {
			ib.ServiceName = "grpc"
		}

	case "vmess":
		if ib.Network == "ws" || ib.Network == "httpupgrade" || ib.Network == "http" || ib.Network == "xhttp" {
			if strings.TrimSpace(ib.Path) == "" {
				ib.Path = "/" + ib.Protocol
			}
		}
		if ib.Network == "grpc" && ib.ServiceName == "" {
			ib.ServiceName = "grpc"
		}

	case "trojan":
		sniDefault = "www.example.com"
		if ib.Network == "ws" || ib.Network == "httpupgrade" || ib.Network == "xhttp" {
			if strings.TrimSpace(ib.Path) == "" {
				ib.Path = "/" + ib.Protocol
			}
		}
		if ib.Network == "grpc" && ib.ServiceName == "" {
			ib.ServiceName = "grpc"
		}

	case "shadowsocks":
		ib.SSMethod = inSSMethod
		if ib.SSMethod == "" {
			ib.SSMethod = "chacha20-ietf-poly1305"
		}
		if !isSSMethod(ib.SSMethod) {
			return fmt.Errorf("unsupported Shadowsocks method %q", ib.SSMethod)
		}
		if isSS2022(ib.SSMethod) {
			ib.Key = inKey
			if raw, err := base64.StdEncoding.DecodeString(ib.Key); err != nil || len(raw) != ss2022KeyLength(ib.SSMethod) {
				ib.Key = randomSS2022Key(ib.SSMethod)
			}
		}

	case "hysteria":
		sniDefault = "www.example.com"
		ib.UpMbps, ib.DownMbps = inUp, inDown
		if ib.UpMbps <= 0 {
			ib.UpMbps = 100
		}
		if ib.DownMbps <= 0 {
			ib.DownMbps = 100
		}
		if ib.UpMbps > 10000 || ib.DownMbps > 10000 {
			return errors.New("bandwidth must be at most 10000 Mbps")
		}
		ib.ObfsPassword = inObfsPass

	case "hysteria2":
		sniDefault = "www.example.com"
		ib.UpMbps, ib.DownMbps = inUp, inDown
		if ib.UpMbps <= 0 {
			ib.UpMbps = 100
		}
		if ib.DownMbps <= 0 {
			ib.DownMbps = 100
		}
		if ib.UpMbps > 10000 || ib.DownMbps > 10000 {
			return errors.New("bandwidth must be at most 10000 Mbps")
		}
		ib.ObfsType = inObfsType
		ib.ObfsPassword = inObfsPass
		if ib.ObfsType != "" {
			if ib.ObfsType != "salamander" {
				return errors.New("hysteria2 obfuscation type must be salamander or empty")
			}
			if ib.ObfsPassword == "" {
				ib.ObfsPassword = randomSecret(16)
			}
		} else {
			ib.ObfsPassword = ""
		}

	case "tuic":
		sniDefault = "www.example.com"
		ib.CongestionControl = inCC
		if ib.CongestionControl == "" {
			ib.CongestionControl = "bbr"
		}
		switch ib.CongestionControl {
		case "bbr", "cubic", "new_reno":
		default:
			return errors.New("congestion control must be bbr, cubic or new_reno")
		}

	case "naive":
		sniDefault = "www.example.com"
		ib.CongestionControl = inCC
		ib.NaiveUDP = inNaiveUDP
		if ib.CongestionControl == "" {
			ib.CongestionControl = "bbr"
		}
		switch ib.CongestionControl {
		case "bbr", "cubic", "reno":
		default:
			return errors.New("naive congestion control must be bbr, cubic or reno")
		}

	case "shadowtls":
		ib.ShadowTLSVersion = 3
		ib.HandshakeServer = inHS
		ib.HandshakePort = inHP
		if ib.HandshakeServer == "" {
			ib.HandshakeServer = "www.microsoft.com"
		}
		if !validHost(ib.HandshakeServer) {
			return errors.New("handshake server is invalid")
		}
		if ib.HandshakePort == 0 {
			ib.HandshakePort = 443
		}
		if !validPort(ib.HandshakePort) {
			return errors.New("handshake port is invalid")
		}

	case "anytls":
		sniDefault = "www.example.com"

	case "snell":
		ib.SnellVersion = inSnellVer
		if ib.SnellVersion == 0 {
			ib.SnellVersion = 5
		}
		if ib.SnellVersion != 5 && ib.SnellVersion != 6 {
			return errors.New("Snell version must be 5 or 6")
		}
		ib.Key = inKey
		if ib.Key == "" {
			ib.Key = randomSecret(16)
		}
		if ib.SnellVersion == 6 && len(ib.Key) < 12 {
			return errors.New("Snell v6 PSK must be at least 12 bytes")
		}
		ib.ObfsType = inObfsType
		if ib.SnellVersion == 5 {
			if ib.ObfsType != "" && ib.ObfsType != "none" && ib.ObfsType != "http" {
				return errors.New("Snell v5 obfuscation must be none or http")
			}
			if ib.ObfsType == "none" {
				ib.ObfsType = ""
			}
		} else {
			if ib.ObfsType == "" {
				ib.ObfsType = "default"
			}
			switch ib.ObfsType {
			case "default", "unshaped", "unsafe-raw":
			default:
				return errors.New("Snell v6 mode must be default, unshaped or unsafe-raw")
			}
		}

	case "mtproxy":
		ib.Key = inKey
		if ib.Key == "" {
			ib.Key = "dd" + randomSecret(16)
		}

	case "sudoku":
		ib.Key = inKey
		if ib.Key == "" {
			ib.Key = randomSecret(24)
		}

	case "wireguard":
		ib.Key = inKey

	case "tailscale":
		ib.Port = 0
		ib.Key = inKey

	case "openvpn":
		sniDefault = "speedvpn.local"
		if ib.Extra != nil {
			if v, ok := ib.Extra["address"]; ok {
				s, _ := v.(string)
				if s != "" && (!strings.Contains(s, "/") || strings.ContainsAny(s, " \t\n")) {
					return errors.New("OpenVPN address must be in CIDR form (e.g. 10.8.0.1/24)")
				}
			}
		}

	case "openconnect":
		sniDefault = "speedvpn.local"

	case "trusttunnel":
		sniDefault = "www.example.com"

	case "mieru":
		ib.SNI = ""
	}
	if ib.Protocol != "vless" && ib.Protocol != "vmess" && ib.Protocol != "trojan" {
		ib.Path, ib.Host, ib.ServiceName = "", "", ""
	}

	// ---- Reality keys ----
	if ib.Security == "reality" {
		if ib.RealityPrivateKey == "" || ib.RealityPublicKey == "" {
			priv, pub, err := generateRealityKeys()
			if err != nil {
				return errors.New("failed to generate Reality keys")
			}
			ib.RealityPrivateKey, ib.RealityPublicKey = priv, pub
		}
		if ib.RealityShortID == "" {
			ib.RealityShortID = newShortID()
		}
		if ib.SNI == "" {
			ib.SNI = sniDefault
		}
		if !validHost(ib.SNI) {
			return errors.New("SNI domain is invalid")
		}
		if ib.HandshakeServer == "" {
			ib.HandshakeServer = ib.SNI
		}
		if !validHost(ib.HandshakeServer) {
			return errors.New("handshake server is invalid")
		}
		if ib.HandshakePort == 0 {
			ib.HandshakePort = 443
		}
		if !validPort(ib.HandshakePort) {
			return errors.New("handshake port is invalid")
		}
		if len(ib.RealityShortID) > 16 || len(ib.RealityShortID)%2 != 0 {
			return errors.New("Reality short ID must be up to 16 hex characters (even length)")
		}
	} else {
		ib.RealityPrivateKey, ib.RealityPublicKey, ib.RealityShortID = "", "", ""
		if ib.Protocol != "shadowtls" && (ib.Security != "none" || inboundNeedsCert(ib)) {
			if ib.SNI == "" {
				ib.SNI = sniDefault
			}
		}
	}

	// ---- TLS certificates ----
	if inboundNeedsCert(ib) {
		if !validHost(ib.SNI) {
			return errors.New("SNI domain is invalid")
		}
		if ib.CertID != 0 {
			c := findCert(st, ib.CertID)
			if c == nil {
				return errors.New("certificate not found")
			}
			if ib.SNI == "" {
				ib.SNI = c.Domain
			}
		} else {
			certPEM, keyPEM, nb, na, err := generateSelfSignedCert(ib.SNI)
			if err != nil {
				return errors.New("failed to generate a self-signed certificate")
			}
			c := &Certificate{
				ID: st.NextCertID, Name: fmt.Sprintf("%s (%s)", ib.SNI, info.Name), Domain: ib.SNI,
				CertPEM: certPEM, KeyPEM: keyPEM, SelfSigned: true, NotBefore: nb, NotAfter: na, CreatedAt: now,
			}
			st.NextCertID++
			st.Certificates = append(st.Certificates, c)
			ib.CertID = c.ID
		}
	} else {
		ib.CertID = 0
	}

	if ib.Name == "" {
		ib.Name = fmt.Sprintf("%s %d", info.Name, ib.Port)
	}
	ib.Name = cleanName(ib.Name)
	if ib.Enabled {
		if err := checkPortConflict(st, ib); err != nil {
			return err
		}
	}
	return nil
}

func (a *api) handleInboundsList(w http.ResponseWriter, r *http.Request) {
	var nodeFilter int64
	if q := r.URL.Query().Get("node_id"); q != "" {
		nodeFilter, _ = strconv.ParseInt(q, 10, 64)
	}
	out := []inboundView{}
	a.store.Read(func(st *State) {
		for _, ib := range st.Inbounds {
			if nodeFilter != 0 && ib.NodeID != nodeFilter {
				continue
			}
			out = append(out, viewInbound(st, ib))
		}
	})
	sort.Slice(out, func(i, j int) bool {
		if out[i].NodeID != out[j].NodeID {
			return out[i].NodeID < out[j].NodeID
		}
		return out[i].ID < out[j].ID
	})
	writeJSON(w, http.StatusOK, out)
}

func (a *api) handleInboundCreate(w http.ResponseWriter, r *http.Request) {
	var in inboundInput
	if err := readJSON(r, &in); err != nil {
		writeErr(w, http.StatusBadRequest, "invalid request")
		return
	}
	ib := in.toInbound()
	now := time.Now().Unix()
	var view inboundView
	err := a.store.Write(func(st *State) error {
		if err := normalizeInbound(st, ib, now); err != nil {
			return err
		}
		ib.ID = st.NextInboundID
		st.NextInboundID++
		ib.CreatedAt = now
		st.Inbounds = append(st.Inbounds, ib)
		view = viewInbound(st, ib)
		return nil
	})
	if err != nil {
		writeErr(w, http.StatusBadRequest, err.Error())
		return
	}
	a.audit(r, "inbound.create", fmt.Sprintf("%s (%s) on node #%d", view.Name, view.Protocol, view.NodeID))
	writeJSON(w, http.StatusCreated, view)
}

func (a *api) handleInboundUpdate(w http.ResponseWriter, r *http.Request) {
	id, ok := pathID(r)
	if !ok {
		writeErr(w, http.StatusBadRequest, "invalid id")
		return
	}
	var in inboundInput
	if err := readJSON(r, &in); err != nil {
		writeErr(w, http.StatusBadRequest, "invalid request")
		return
	}
	now := time.Now().Unix()
	var view inboundView
	err := a.store.Write(func(st *State) error {
		old := findInbound(st, id)
		if old == nil {
			return errors.New("inbound not found")
		}
		next := in.toInbound()
		next.ID = old.ID
		next.NodeID = old.NodeID
		next.CreatedAt = old.CreatedAt
		// keep generated values when the client left them empty on edit
		if next.CertID == 0 {
			next.CertID = old.CertID
		}
		if next.RealityPrivateKey == "" && next.Protocol == old.Protocol && old.Security == "reality" {
			next.RealityPrivateKey, next.RealityPublicKey = old.RealityPrivateKey, old.RealityPublicKey
		}
		if next.RealityShortID == "" && next.Protocol == old.Protocol {
			next.RealityShortID = old.RealityShortID
		}
		if next.Protocol == old.Protocol {
			if next.SSMethod == "" {
				next.SSMethod = old.SSMethod
			}
			if next.SnellVersion == 0 {
				next.SnellVersion = old.SnellVersion
			}
			if next.Key == "" {
				next.Key = old.Key
			}
			if next.HandshakeServer == "" {
				next.HandshakeServer = old.HandshakeServer
			}
			if next.HandshakePort == 0 {
				next.HandshakePort = old.HandshakePort
			}
			if next.SNI == "" && next.Protocol == old.Protocol && next.Security == old.Security {
				next.SNI = old.SNI
			}
		}
		if err := normalizeInbound(st, next, now); err != nil {
			return err
		}
		idx := -1
		for i, x := range st.Inbounds {
			if x.ID == id {
				idx = i
				break
			}
		}
		st.Inbounds[idx] = next
		view = viewInbound(st, next)
		return nil
	})
	if err != nil {
		writeErr(w, http.StatusBadRequest, err.Error())
		return
	}
	a.audit(r, "inbound.update", fmt.Sprintf("%s (#%d)", view.Name, view.ID))
	writeJSON(w, http.StatusOK, view)
}

func (a *api) handleInboundDelete(w http.ResponseWriter, r *http.Request) {
	id, ok := pathID(r)
	if !ok {
		writeErr(w, http.StatusBadRequest, "invalid id")
		return
	}
	err := a.store.Write(func(st *State) error {
		for i, ib := range st.Inbounds {
			if ib.ID == id {
				st.Inbounds = append(st.Inbounds[:i], st.Inbounds[i+1:]...)
				return nil
			}
		}
		return errors.New("inbound not found")
	})
	if err != nil {
		writeErr(w, http.StatusNotFound, err.Error())
		return
	}
	a.audit(r, "inbound.delete", fmt.Sprintf("#%d", id))
	writeJSON(w, http.StatusOK, map[string]any{"ok": true})
}

func (a *api) handleInboundRotateKeys(w http.ResponseWriter, r *http.Request) {
	id, ok := pathID(r)
	if !ok {
		writeErr(w, http.StatusBadRequest, "invalid id")
		return
	}
	var view inboundView
	err := a.store.Write(func(st *State) error {
		ib := findInbound(st, id)
		if ib == nil {
			return errors.New("inbound not found")
		}
		switch ib.Protocol {
		case "vless", "trojan", "anytls":
			if ib.Security == "reality" {
				priv, pub, err := generateRealityKeys()
				if err != nil {
					return errors.New("failed to generate Reality keys")
				}
				ib.RealityPrivateKey, ib.RealityPublicKey = priv, pub
				ib.RealityShortID = newShortID()
			}
		case "shadowsocks":
			if isSS2022(ib.SSMethod) {
				ib.Key = randomSS2022Key(ib.SSMethod)
			}
		case "wireguard", "mtproxy", "sudoku":
			if ib.Protocol == "mtproxy" {
				ib.Key = "dd" + randomSecret(16)
			} else {
				ib.Key = randomSecret(24)
			}
		case "snell":
			ib.Key = randomSecret(16)
		default:
			return errors.New("this protocol has no server-side keys to rotate")
		}
		view = viewInbound(st, ib)
		return nil
	})
	if err != nil {
		writeErr(w, http.StatusBadRequest, err.Error())
		return
	}
	a.audit(r, "inbound.rotate_keys", fmt.Sprintf("%s (#%d)", view.Name, view.ID))
	writeJSON(w, http.StatusOK, view)
}

// ---------- certificates ----------

type certView struct {
	ID         int64  `json:"id"`
	Name       string `json:"name"`
	Domain     string `json:"domain"`
	SelfSigned bool   `json:"self_signed"`
	NotBefore  int64  `json:"not_before"`
	NotAfter   int64  `json:"not_after"`
	CreatedAt  int64  `json:"created_at"`
	InUse      int    `json:"in_use"`
	Expired    bool   `json:"expired"`
}

func viewCert(st *State, c *Certificate, now int64) certView {
	v := certView{
		ID: c.ID, Name: c.Name, Domain: c.Domain, SelfSigned: c.SelfSigned,
		NotBefore: c.NotBefore, NotAfter: c.NotAfter, CreatedAt: c.CreatedAt,
		Expired: c.NotAfter > 0 && c.NotAfter < now,
	}
	for _, ib := range st.Inbounds {
		if ib.CertID == c.ID {
			v.InUse++
		}
	}
	return v
}

func (a *api) handleCertsList(w http.ResponseWriter, r *http.Request) {
	now := time.Now().Unix()
	out := []certView{}
	a.store.Read(func(st *State) {
		for _, c := range st.Certificates {
			out = append(out, viewCert(st, c, now))
		}
	})
	sort.Slice(out, func(i, j int) bool { return out[i].ID > out[j].ID })
	writeJSON(w, http.StatusOK, out)
}

type certImportInput struct {
	Name    string `json:"name"`
	CertPEM string `json:"cert_pem"`
	KeyPEM  string `json:"key_pem"`
}

func (a *api) handleCertCreate(w http.ResponseWriter, r *http.Request) {
	var in certImportInput
	if err := readJSON(r, &in); err != nil {
		writeErr(w, http.StatusBadRequest, "invalid request")
		return
	}
	if !strings.Contains(in.CertPEM, "BEGIN CERTIFICATE") || !strings.Contains(in.KeyPEM, "PRIVATE KEY") {
		writeErr(w, http.StatusBadRequest, "certificate and private key must be PEM encoded")
		return
	}
	if !certMatchesKey(in.CertPEM, in.KeyPEM) {
		writeErr(w, http.StatusBadRequest, "private key does not match the certificate")
		return
	}
	domain, nb, na, err := parseCertInfo(in.CertPEM, in.KeyPEM)
	if err != nil {
		writeErr(w, http.StatusBadRequest, err.Error())
		return
	}
	in.Name = cleanName(in.Name)
	if in.Name == "" {
		in.Name = domain
	}
	now := time.Now().Unix()
	var view certView
	err = a.store.Write(func(st *State) error {
		c := &Certificate{
			ID: st.NextCertID, Name: in.Name, Domain: domain, CertPEM: in.CertPEM, KeyPEM: in.KeyPEM,
			NotBefore: nb, NotAfter: na, CreatedAt: now,
		}
		st.NextCertID++
		st.Certificates = append(st.Certificates, c)
		view = viewCert(st, c, now)
		return nil
	})
	if err != nil {
		writeErr(w, http.StatusInternalServerError, "failed to save")
		return
	}
	a.audit(r, "cert.import", fmt.Sprintf("%s (%s)", view.Name, view.Domain))
	writeJSON(w, http.StatusCreated, view)
}

type certSelfSignedInput struct {
	Name   string `json:"name"`
	Domain string `json:"domain"`
}

func (a *api) handleCertSelfSigned(w http.ResponseWriter, r *http.Request) {
	var in certSelfSignedInput
	if err := readJSON(r, &in); err != nil {
		writeErr(w, http.StatusBadRequest, "invalid request")
		return
	}
	in.Domain = normLower(in.Domain)
	if !validHost(in.Domain) {
		writeErr(w, http.StatusBadRequest, "domain is invalid")
		return
	}
	certPEM, keyPEM, nb, na, err := generateSelfSignedCert(in.Domain)
	if err != nil {
		writeErr(w, http.StatusInternalServerError, "failed to generate certificate")
		return
	}
	in.Name = cleanName(in.Name)
	if in.Name == "" {
		in.Name = in.Domain
	}
	now := time.Now().Unix()
	var view certView
	err = a.store.Write(func(st *State) error {
		c := &Certificate{
			ID: st.NextCertID, Name: in.Name, Domain: in.Domain, CertPEM: certPEM, KeyPEM: keyPEM,
			SelfSigned: true, NotBefore: nb, NotAfter: na, CreatedAt: now,
		}
		st.NextCertID++
		st.Certificates = append(st.Certificates, c)
		view = viewCert(st, c, now)
		return nil
	})
	if err != nil {
		writeErr(w, http.StatusInternalServerError, "failed to save")
		return
	}
	a.audit(r, "cert.self_signed", fmt.Sprintf("%s (%s)", view.Name, view.Domain))
	writeJSON(w, http.StatusCreated, view)
}

func (a *api) handleCertDelete(w http.ResponseWriter, r *http.Request) {
	id, ok := pathID(r)
	if !ok {
		writeErr(w, http.StatusBadRequest, "invalid id")
		return
	}
	err := a.store.Write(func(st *State) error {
		for _, ib := range st.Inbounds {
			if ib.CertID == id {
				return fmt.Errorf("certificate is in use by inbound %q", ib.Name)
			}
		}
		for i, c := range st.Certificates {
			if c.ID == id {
				st.Certificates = append(st.Certificates[:i], st.Certificates[i+1:]...)
				return nil
			}
		}
		return errors.New("certificate not found")
	})
	if err != nil {
		writeErr(w, http.StatusBadRequest, err.Error())
		return
	}
	a.audit(r, "cert.delete", fmt.Sprintf("#%d", id))
	writeJSON(w, http.StatusOK, map[string]any{"ok": true})
}

// ---------- plans ----------

type planInput struct {
	Name           string `json:"name"`
	DataLimitBytes int64  `json:"data_limit_bytes"`
	DurationDays   int    `json:"duration_days"`
	Price          string `json:"price"`
	Description    string `json:"description"`
	Enabled        *bool  `json:"enabled"`
}

func (in *planInput) validate() error {
	in.Name = cleanName(in.Name)
	if in.Name == "" {
		return errors.New("plan name is required")
	}
	if in.DataLimitBytes < 0 || in.DataLimitBytes > (1<<50) {
		return errors.New("invalid data limit (0 means unlimited)")
	}
	if in.DurationDays < 0 || in.DurationDays > 3650 {
		return errors.New("duration must be between 0 and 3650 days")
	}
	in.Price = cleanName(in.Price)
	in.Description = cleanName(in.Description)
	return nil
}

func (a *api) handlePlansList(w http.ResponseWriter, r *http.Request) {
	out := []*Plan{}
	a.store.Read(func(st *State) {
		out = append(out, st.Plans...)
	})
	sort.Slice(out, func(i, j int) bool { return out[i].ID < out[j].ID })
	writeJSON(w, http.StatusOK, out)
}

func (a *api) handlePlanCreate(w http.ResponseWriter, r *http.Request) {
	var in planInput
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
	var out *Plan
	err := a.store.Write(func(st *State) error {
		p := &Plan{
			ID: st.NextPlanID, Name: in.Name, DataLimitBytes: in.DataLimitBytes, DurationDays: in.DurationDays,
			Price: in.Price, Description: in.Description, Enabled: enabled, CreatedAt: time.Now().Unix(),
		}
		st.NextPlanID++
		st.Plans = append(st.Plans, p)
		cp := *p
		out = &cp
		return nil
	})
	if err != nil {
		writeErr(w, http.StatusInternalServerError, "failed to save")
		return
	}
	a.audit(r, "plan.create", out.Name)
	writeJSON(w, http.StatusCreated, out)
}

func (a *api) handlePlanUpdate(w http.ResponseWriter, r *http.Request) {
	id, ok := pathID(r)
	if !ok {
		writeErr(w, http.StatusBadRequest, "invalid id")
		return
	}
	var in planInput
	if err := readJSON(r, &in); err != nil {
		writeErr(w, http.StatusBadRequest, "invalid request")
		return
	}
	if err := in.validate(); err != nil {
		writeErr(w, http.StatusBadRequest, err.Error())
		return
	}
	var out *Plan
	err := a.store.Write(func(st *State) error {
		p := findPlan(st, id)
		if p == nil {
			return errors.New("plan not found")
		}
		p.Name = in.Name
		p.DataLimitBytes = in.DataLimitBytes
		p.DurationDays = in.DurationDays
		p.Price = in.Price
		p.Description = in.Description
		if in.Enabled != nil {
			p.Enabled = *in.Enabled
		}
		cp := *p
		out = &cp
		return nil
	})
	if err != nil {
		writeErr(w, http.StatusNotFound, err.Error())
		return
	}
	a.audit(r, "plan.update", out.Name)
	writeJSON(w, http.StatusOK, out)
}

func (a *api) handlePlanDelete(w http.ResponseWriter, r *http.Request) {
	id, ok := pathID(r)
	if !ok {
		writeErr(w, http.StatusBadRequest, "invalid id")
		return
	}
	err := a.store.Write(func(st *State) error {
		for i, p := range st.Plans {
			if p.ID == id {
				st.Plans = append(st.Plans[:i], st.Plans[i+1:]...)
				for _, u := range st.Users {
					if u.PlanID == id {
						u.PlanID = 0
					}
				}
				return nil
			}
		}
		return errors.New("plan not found")
	})
	if err != nil {
		writeErr(w, http.StatusNotFound, err.Error())
		return
	}
	a.audit(r, "plan.delete", fmt.Sprintf("#%d", id))
	writeJSON(w, http.StatusOK, map[string]any{"ok": true})
}

// ---------- templates ----------

type templateView struct {
	ID          int64          `json:"id"`
	Key         string         `json:"key,omitempty"`
	Name        string         `json:"name"`
	Description string         `json:"description,omitempty"`
	Protocol    string         `json:"protocol"`
	Fields      map[string]any `json:"fields"`
	Builtin     bool           `json:"builtin"`
	CreatedAt   int64          `json:"created_at,omitempty"`
}

func builtinTemplates() []templateView {
	return []templateView{
		{Key: "vless-reality", Name: "VLESS Reality", Description: "VLESS + TCP + REALITY (recommended)", Protocol: "vless", Builtin: true,
			Fields: map[string]any{"network": "tcp", "security": "reality", "sni": "www.yahoo.com", "flow": "", "handshake_server": "www.yahoo.com", "handshake_port": 443}},
		{Key: "vless-ws-tls", Name: "VLESS WS TLS", Description: "VLESS + WebSocket + TLS", Protocol: "vless", Builtin: true,
			Fields: map[string]any{"network": "ws", "security": "tls", "sni": "www.example.com", "path": "/vless", "port": 443}},
		{Key: "vless-xhttp", Name: "VLESS XHTTP TLS", Description: "VLESS + XHTTP + TLS (served by Xray)", Protocol: "vless", Builtin: true,
			Fields: map[string]any{"network": "xhttp", "security": "tls", "sni": "www.example.com", "path": "/xhttp", "port": 443}},
		{Key: "vmess-ws-tls", Name: "VMess WS TLS", Description: "VMess + WebSocket + TLS", Protocol: "vmess", Builtin: true,
			Fields: map[string]any{"network": "ws", "security": "tls", "sni": "www.example.com", "path": "/vmess", "port": 8443}},
		{Key: "vmess-tcp", Name: "VMess TCP", Description: "VMess over plain TCP", Protocol: "vmess", Builtin: true,
			Fields: map[string]any{"network": "tcp", "security": "none", "port": 10086}},
		{Key: "trojan-tls", Name: "Trojan TLS", Description: "Trojan over TLS", Protocol: "trojan", Builtin: true,
			Fields: map[string]any{"network": "tcp", "security": "tls", "sni": "www.example.com", "port": 8443}},
		{Key: "trojan-reality", Name: "Trojan Reality", Description: "Trojan + TCP + REALITY", Protocol: "trojan", Builtin: true,
			Fields: map[string]any{"network": "tcp", "security": "reality", "sni": "www.yahoo.com", "port": 8443}},
		{Key: "shadowsocks", Name: "Shadowsocks", Description: "Shadowsocks AEAD (chacha20-ietf-poly1305)", Protocol: "shadowsocks", Builtin: true,
			Fields: map[string]any{"ss_method": "chacha20-ietf-poly1305", "port": 8388}},
		{Key: "shadowsocks-2022", Name: "Shadowsocks 2022", Description: "Shadowsocks 2022 (blake3-aes-256-gcm) with per-user keys", Protocol: "shadowsocks", Builtin: true,
			Fields: map[string]any{"ss_method": "2022-blake3-aes-256-gcm", "port": 8388}},
		{Key: "hysteria", Name: "Hysteria", Description: "Hysteria v1 (UDP, TLS)", Protocol: "hysteria", Builtin: true,
			Fields: map[string]any{"network": "udp", "security": "tls", "sni": "www.example.com", "port": 36712}},
		{Key: "hysteria2", Name: "Hysteria2", Description: "Hysteria2 (UDP, TLS)", Protocol: "hysteria2", Builtin: true,
			Fields: map[string]any{"network": "udp", "security": "tls", "sni": "www.example.com", "port": 36713}},
		{Key: "tuic", Name: "TUIC v5", Description: "TUIC v5 (UDP, TLS)", Protocol: "tuic", Builtin: true,
			Fields: map[string]any{"network": "udp", "security": "tls", "sni": "www.example.com", "congestion_control": "bbr", "port": 8444}},
		{Key: "naive", Name: "NaiveProxy", Description: "NaiveProxy (HTTP/2 CONNECT over TLS)", Protocol: "naive", Builtin: true,
			Fields: map[string]any{"network": "tcp", "security": "tls", "sni": "www.example.com", "port": 8445}},
		{Key: "shadowtls", Name: "ShadowTLS v3", Description: "ShadowTLS v3 fronting Shadowsocks", Protocol: "shadowtls", Builtin: true,
			Fields: map[string]any{"handshake_server": "www.microsoft.com", "handshake_port": 443, "port": 8446}},
		{Key: "anytls", Name: "AnyTLS", Description: "AnyTLS over TLS", Protocol: "anytls", Builtin: true,
			Fields: map[string]any{"network": "tcp", "security": "tls", "sni": "www.example.com", "port": 8447}},
		{Key: "mieru", Name: "Mieru", Description: "Mieru (external mita daemon)", Protocol: "mieru", Builtin: true,
			Fields: map[string]any{"network": "tcp", "port": 8964}},
		{Key: "snell", Name: "Snell v5", Description: "Snell v5 multi-user", Protocol: "snell", Builtin: true,
			Fields: map[string]any{"network": "tcp", "snell_version": 5, "port": 8448}},
		{Key: "mtproxy", Name: "MTProxy", Description: "Telegram MTProxy (external mtg daemon)", Protocol: "mtproxy", Builtin: true,
			Fields: map[string]any{"network": "tcp", "port": 3128}},
		{Key: "ssh", Name: "SSH", Description: "SSH proxy (built-in node agent server)", Protocol: "ssh", Builtin: true,
			Fields: map[string]any{"network": "tcp", "port": 2222}},
		{Key: "trusttunnel", Name: "TrustTunnel", Description: "TrustTunnel endpoint (external daemon)", Protocol: "trusttunnel", Builtin: true,
			Fields: map[string]any{"network": "tcp", "security": "tls", "sni": "www.example.com", "port": 8449}},
		{Key: "sudoku", Name: "Sudoku", Description: "Sudoku (shared key, sing-box-extended)", Protocol: "sudoku", Builtin: true,
			Fields: map[string]any{"network": "tcp", "port": 8450}},
		{Key: "socks", Name: "SOCKS5", Description: "SOCKS5 with username/password", Protocol: "socks", Builtin: true,
			Fields: map[string]any{"network": "tcp", "port": 1080}},
		{Key: "http", Name: "HTTP Proxy", Description: "HTTP proxy with username/password", Protocol: "http", Builtin: true,
			Fields: map[string]any{"network": "tcp", "security": "none", "port": 8080}},
		{Key: "http-tls", Name: "HTTP Proxy TLS", Description: "HTTP proxy over TLS", Protocol: "http", Builtin: true,
			Fields: map[string]any{"network": "tcp", "security": "tls", "sni": "www.example.com", "port": 8443}},
		{Key: "wireguard", Name: "WireGuard", Description: "WireGuard (wg-quick on the node)", Protocol: "wireguard", Builtin: true,
			Fields: map[string]any{"network": "udp", "port": 51820}},
		{Key: "tailscale", Name: "Tailscale", Description: "Tailscale endpoint (provide an auth key)", Protocol: "tailscale", Builtin: true,
			Fields: map[string]any{"network": "udp"}},
		{Key: "openvpn", Name: "OpenVPN", Description: "OpenVPN server endpoint (UDP)", Protocol: "openvpn", Builtin: true,
			Fields: map[string]any{"network": "udp", "security": "tls", "port": 1194}},
		{Key: "openconnect", Name: "OpenConnect", Description: "OpenConnect / ocserv (external daemon)", Protocol: "openconnect", Builtin: true,
			Fields: map[string]any{"network": "tcp", "security": "tls", "port": 4443}},
	}
}

func (a *api) handleTemplatesList(w http.ResponseWriter, r *http.Request) {
	out := builtinTemplates()
	a.store.Read(func(st *State) {
		for _, t := range st.Templates {
			out = append(out, templateView{
				ID: t.ID, Name: t.Name, Description: t.Description, Protocol: t.Protocol,
				Fields: t.Fields, CreatedAt: t.CreatedAt,
			})
		}
	})
	writeJSON(w, http.StatusOK, out)
}

type templateInput struct {
	Name        string         `json:"name"`
	Description string         `json:"description"`
	Protocol    string         `json:"protocol"`
	Fields      map[string]any `json:"fields"`
}

func (a *api) handleTemplateCreate(w http.ResponseWriter, r *http.Request) {
	var in templateInput
	if err := readJSON(r, &in); err != nil {
		writeErr(w, http.StatusBadRequest, "invalid request")
		return
	}
	in.Name = cleanName(in.Name)
	in.Description = cleanName(in.Description)
	in.Protocol = normLower(in.Protocol)
	if in.Name == "" {
		writeErr(w, http.StatusBadRequest, "template name is required")
		return
	}
	if !validProtocol(in.Protocol) {
		writeErr(w, http.StatusBadRequest, "unsupported protocol")
		return
	}
	if in.Fields == nil {
		in.Fields = map[string]any{}
	}
	now := time.Now().Unix()
	var view templateView
	err := a.store.Write(func(st *State) error {
		t := &Template{
			ID: st.NextTemplateID, Name: in.Name, Description: in.Description, Protocol: in.Protocol,
			Fields: in.Fields, CreatedAt: now,
		}
		st.NextTemplateID++
		st.Templates = append(st.Templates, t)
		view = templateView{ID: t.ID, Name: t.Name, Description: t.Description, Protocol: t.Protocol, Fields: t.Fields, CreatedAt: t.CreatedAt}
		return nil
	})
	if err != nil {
		writeErr(w, http.StatusInternalServerError, "failed to save")
		return
	}
	a.audit(r, "template.create", view.Name)
	writeJSON(w, http.StatusCreated, view)
}

func (a *api) handleTemplateDelete(w http.ResponseWriter, r *http.Request) {
	id, ok := pathID(r)
	if !ok {
		writeErr(w, http.StatusBadRequest, "invalid id")
		return
	}
	err := a.store.Write(func(st *State) error {
		for i, t := range st.Templates {
			if t.ID == id {
				st.Templates = append(st.Templates[:i], st.Templates[i+1:]...)
				return nil
			}
		}
		return errors.New("template not found")
	})
	if err != nil {
		writeErr(w, http.StatusNotFound, err.Error())
		return
	}
	a.audit(r, "template.delete", fmt.Sprintf("#%d", id))
	writeJSON(w, http.StatusOK, map[string]any{"ok": true})
}

type templateApplyInput struct {
	TemplateID int64          `json:"template_id"`
	Key        string         `json:"key"`
	NodeID     int64          `json:"node_id"`
	Port       int            `json:"port"`
	Name       string         `json:"name"`
	Overrides  map[string]any `json:"overrides"`
}

func (a *api) handleTemplateApply(w http.ResponseWriter, r *http.Request) {
	var in templateApplyInput
	if err := readJSON(r, &in); err != nil {
		writeErr(w, http.StatusBadRequest, "invalid request")
		return
	}
	var tmpl *templateView
	var custom *Template
	a.store.Read(func(st *State) {
		if in.TemplateID > 0 {
			if t := findTemplate(st, in.TemplateID); t != nil {
				custom = t
			}
		} else if in.Key != "" {
			for _, bt := range builtinTemplates() {
				if bt.Key == in.Key {
					c := bt
					tmpl = &c
					break
				}
			}
		}
	})
	if custom != nil {
		tmpl = &templateView{ID: custom.ID, Name: custom.Name, Description: custom.Description, Protocol: custom.Protocol, Fields: custom.Fields}
	}
	if tmpl == nil {
		writeErr(w, http.StatusNotFound, "template not found")
		return
	}
	merged := map[string]any{}
	for k, v := range tmpl.Fields {
		merged[k] = v
	}
	for k, v := range in.Overrides {
		merged[k] = v
	}
	if in.Port > 0 {
		merged["port"] = in.Port
	}
	raw, _ := json.Marshal(merged)
	var inp inboundInput
	_ = json.Unmarshal(raw, &inp)
	inp.NodeID = in.NodeID
	inp.Protocol = tmpl.Protocol
	if in.Name != "" {
		inp.Name = in.Name
	}
	ib := inp.toInbound()
	now := time.Now().Unix()
	var view inboundView
	err := a.store.Write(func(st *State) error {
		if err := normalizeInbound(st, ib, now); err != nil {
			return err
		}
		ib.ID = st.NextInboundID
		st.NextInboundID++
		ib.CreatedAt = now
		st.Inbounds = append(st.Inbounds, ib)
		view = viewInbound(st, ib)
		return nil
	})
	if err != nil {
		writeErr(w, http.StatusBadRequest, err.Error())
		return
	}
	a.audit(r, "template.apply", fmt.Sprintf("%s -> %s (#%d)", tmpl.Name, view.Name, view.ID))
	writeJSON(w, http.StatusCreated, view)
}

// ---------- tunnels ----------

type tunnelInput struct {
	Name        string `json:"name"`
	RelayNodeID int64  `json:"relay_node_id"`
	TargetHost  string `json:"target_host"`
	TargetPort  int    `json:"target_port"`
	Ports       []int  `json:"ports"`
	Network     string `json:"network"`
	Enabled     *bool  `json:"enabled"`
}

func (in *tunnelInput) validate() error {
	in.Name = cleanName(in.Name)
	if in.Name == "" {
		in.Name = "tunnel"
	}
	in.TargetHost = normLower(strings.TrimSpace(in.TargetHost))
	if !validHost(in.TargetHost) {
		return errors.New("target host is invalid")
	}
	if !validPort(in.TargetPort) {
		return errors.New("target port must be between 1 and 65535")
	}
	if len(in.Ports) == 0 {
		return errors.New("at least one relay port is required")
	}
	if len(in.Ports) > 64 {
		return errors.New("too many ports (max 64)")
	}
	seen := map[int]bool{}
	clean := make([]int, 0, len(in.Ports))
	for _, p := range in.Ports {
		if !validPort(p) {
			return fmt.Errorf("invalid port %d", p)
		}
		if seen[p] {
			continue
		}
		seen[p] = true
		clean = append(clean, p)
	}
	in.Ports = clean
	switch in.Network {
	case "", "tcp":
		in.Network = "tcp"
	case "udp":
	case "both":
	default:
		return errors.New("network must be tcp, udp or both")
	}
	return nil
}

func (a *api) handleTunnelsList(w http.ResponseWriter, r *http.Request) {
	out := []*Tunnel{}
	a.store.Read(func(st *State) {
		out = append(out, st.Tunnels...)
	})
	sort.Slice(out, func(i, j int) bool { return out[i].ID < out[j].ID })
	writeJSON(w, http.StatusOK, out)
}

func tunnelConflict(st *State, t *Tunnel) error {
	for _, other := range st.Tunnels {
		if other.ID == t.ID || other.RelayNodeID != t.RelayNodeID || !other.Enabled || !t.Enabled {
			continue
		}
		overlapNet := other.Network == t.Network || other.Network == "both" || t.Network == "both"
		if !overlapNet {
			continue
		}
		for _, p := range t.Ports {
			for _, op := range other.Ports {
				if p == op {
					return fmt.Errorf("port %d is already used by tunnel %q on this node", p, other.Name)
				}
			}
		}
	}
	return nil
}

func (a *api) handleTunnelCreate(w http.ResponseWriter, r *http.Request) {
	var in tunnelInput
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
	var out *Tunnel
	err := a.store.Write(func(st *State) error {
		if a.store.findNode(st, in.RelayNodeID) == nil {
			return errors.New("relay node not found")
		}
		t := &Tunnel{
			ID: st.NextTunnelID, Name: in.Name, RelayNodeID: in.RelayNodeID, TargetHost: in.TargetHost,
			TargetPort: in.TargetPort, Ports: in.Ports, Network: in.Network, Enabled: enabled, CreatedAt: time.Now().Unix(),
		}
		if err := tunnelConflict(st, t); err != nil {
			return err
		}
		st.NextTunnelID++
		st.Tunnels = append(st.Tunnels, t)
		cp := *t
		cp.Ports = append([]int(nil), t.Ports...)
		out = &cp
		return nil
	})
	if err != nil {
		writeErr(w, http.StatusBadRequest, err.Error())
		return
	}
	a.audit(r, "tunnel.create", fmt.Sprintf("%s (#%d) -> %s:%d", out.Name, out.ID, out.TargetHost, out.TargetPort))
	writeJSON(w, http.StatusCreated, out)
}

func (a *api) handleTunnelUpdate(w http.ResponseWriter, r *http.Request) {
	id, ok := pathID(r)
	if !ok {
		writeErr(w, http.StatusBadRequest, "invalid id")
		return
	}
	var in tunnelInput
	if err := readJSON(r, &in); err != nil {
		writeErr(w, http.StatusBadRequest, "invalid request")
		return
	}
	if err := in.validate(); err != nil {
		writeErr(w, http.StatusBadRequest, err.Error())
		return
	}
	var out *Tunnel
	err := a.store.Write(func(st *State) error {
		t := findTunnel(st, id)
		if t == nil {
			return errors.New("tunnel not found")
		}
		if a.store.findNode(st, in.RelayNodeID) == nil {
			return errors.New("relay node not found")
		}
		next := *t
		next.Name = in.Name
		next.RelayNodeID = in.RelayNodeID
		next.TargetHost = in.TargetHost
		next.TargetPort = in.TargetPort
		next.Ports = in.Ports
		next.Network = in.Network
		if in.Enabled != nil {
			next.Enabled = *in.Enabled
		}
		if err := tunnelConflict(st, &next); err != nil {
			return err
		}
		*t = next
		cp := next
		cp.Ports = append([]int(nil), next.Ports...)
		out = &cp
		return nil
	})
	if err != nil {
		writeErr(w, http.StatusBadRequest, err.Error())
		return
	}
	a.audit(r, "tunnel.update", fmt.Sprintf("%s (#%d)", out.Name, out.ID))
	writeJSON(w, http.StatusOK, out)
}

func (a *api) handleTunnelDelete(w http.ResponseWriter, r *http.Request) {
	id, ok := pathID(r)
	if !ok {
		writeErr(w, http.StatusBadRequest, "invalid id")
		return
	}
	err := a.store.Write(func(st *State) error {
		for i, t := range st.Tunnels {
			if t.ID == id {
				st.Tunnels = append(st.Tunnels[:i], st.Tunnels[i+1:]...)
				return nil
			}
		}
		return errors.New("tunnel not found")
	})
	if err != nil {
		writeErr(w, http.StatusNotFound, err.Error())
		return
	}
	a.audit(r, "tunnel.delete", fmt.Sprintf("#%d", id))
	writeJSON(w, http.StatusOK, map[string]any{"ok": true})
}

// ---------- admins ----------

type adminView struct {
	Username    string `json:"username"`
	Role        string `json:"role"`
	TOTPEnabled bool   `json:"totp_enabled"`
	CreatedAt   int64  `json:"created_at"`
}

func (a *api) handleAdminsList(w http.ResponseWriter, r *http.Request) {
	out := []adminView{}
	a.store.Read(func(st *State) {
		for _, ad := range st.Admins {
			out = append(out, adminView{Username: ad.Username, Role: ad.Role, TOTPEnabled: ad.TOTPEnabled, CreatedAt: ad.CreatedAt})
		}
	})
	writeJSON(w, http.StatusOK, out)
}

type adminInput struct {
	Username string `json:"username"`
	Password string `json:"password"`
	Role     string `json:"role"`
}

func validRole(role string) bool { return role == "owner" || role == "admin" || role == "viewer" }

func (a *api) handleAdminCreate(w http.ResponseWriter, r *http.Request) {
	var in adminInput
	if err := readJSON(r, &in); err != nil {
		writeErr(w, http.StatusBadRequest, "invalid request")
		return
	}
	in.Username = strings.TrimSpace(in.Username)
	if !validUsername(in.Username) {
		writeErr(w, http.StatusBadRequest, "username must be 3-32 characters (letters, digits, . _ -)")
		return
	}
	if len(in.Password) < 8 {
		writeErr(w, http.StatusBadRequest, "password must be at least 8 characters")
		return
	}
	if in.Role == "" {
		in.Role = "admin"
	}
	if !validRole(in.Role) {
		writeErr(w, http.StatusBadRequest, "role must be owner, admin or viewer")
		return
	}
	salt, hash := newPasswordRecord(in.Password)
	err := a.store.Write(func(st *State) error {
		for _, ad := range st.Admins {
			if strings.EqualFold(ad.Username, in.Username) {
				return errors.New("username already exists")
			}
		}
		st.Admins = append(st.Admins, &Admin{Username: in.Username, Salt: salt, Hash: hash, Role: in.Role, CreatedAt: time.Now().Unix()})
		return nil
	})
	if err != nil {
		writeErr(w, http.StatusBadRequest, err.Error())
		return
	}
	a.audit(r, "admin.create", in.Username+" ("+in.Role+")")
	writeJSON(w, http.StatusCreated, adminView{Username: in.Username, Role: in.Role, CreatedAt: time.Now().Unix()})
}

func (a *api) handleAdminUpdate(w http.ResponseWriter, r *http.Request) {
	name := r.PathValue("username")
	var in adminInput
	if err := readJSON(r, &in); err != nil {
		writeErr(w, http.StatusBadRequest, "invalid request")
		return
	}
	var resp adminView
	err := a.store.Write(func(st *State) error {
		var target *Admin
		for _, ad := range st.Admins {
			if ad.Username == name {
				target = ad
				break
			}
		}
		if target == nil {
			return errors.New("account not found")
		}
		if in.Role != "" {
			if !validRole(in.Role) {
				return errors.New("role must be owner, admin or viewer")
			}
			if target.Role == "owner" && in.Role != "owner" {
				owners := 0
				for _, ad := range st.Admins {
					if ad.Role == "owner" {
						owners++
					}
				}
				if owners <= 1 {
					return errors.New("cannot remove the last owner")
				}
			}
			target.Role = in.Role
		}
		if in.Password != "" {
			if len(in.Password) < 8 {
				return errors.New("password must be at least 8 characters")
			}
			target.Salt, target.Hash = newPasswordRecord(in.Password)
			for tok, sess := range st.Sessions {
				if sess.Username == target.Username {
					delete(st.Sessions, tok)
				}
			}
		}
		resp = adminView{Username: target.Username, Role: target.Role, TOTPEnabled: target.TOTPEnabled, CreatedAt: target.CreatedAt}
		return nil
	})
	if err != nil {
		writeErr(w, http.StatusBadRequest, err.Error())
		return
	}
	a.audit(r, "admin.update", name)
	writeJSON(w, http.StatusOK, resp)
}

func (a *api) handleAdminDelete(w http.ResponseWriter, r *http.Request) {
	name := r.PathValue("username")
	p := principalOf(r)
	if p.Username == name {
		writeErr(w, http.StatusBadRequest, "you cannot delete your own account")
		return
	}
	err := a.store.Write(func(st *State) error {
		idx := -1
		owners := 0
		for i, ad := range st.Admins {
			if ad.Username == name {
				idx = i
			}
			if ad.Role == "owner" {
				owners++
			}
		}
		if idx < 0 {
			return errors.New("account not found")
		}
		if st.Admins[idx].Role == "owner" && owners <= 1 {
			return errors.New("cannot remove the last owner")
		}
		st.Admins = append(st.Admins[:idx], st.Admins[idx+1:]...)
		for tok, sess := range st.Sessions {
			if sess.Username == name {
				delete(st.Sessions, tok)
			}
		}
		return nil
	})
	if err != nil {
		writeErr(w, http.StatusBadRequest, err.Error())
		return
	}
	a.audit(r, "admin.delete", name)
	writeJSON(w, http.StatusOK, map[string]any{"ok": true})
}

// ---------- API tokens ----------

type tokenInput struct {
	Name   string   `json:"name"`
	Scopes []string `json:"scopes"`
}

type tokenView struct {
	ID        int64    `json:"id"`
	Name      string   `json:"name"`
	Token     string   `json:"token"`
	Scopes    []string `json:"scopes"`
	CreatedAt int64    `json:"created_at"`
	LastUsed  int64    `json:"last_used"`
}

func (a *api) handleTokensList(w http.ResponseWriter, r *http.Request) {
	out := []tokenView{}
	a.store.Read(func(st *State) {
		for _, t := range st.APITokens {
			out = append(out, tokenView{ID: t.ID, Name: t.Name, Token: t.Token, Scopes: t.Scopes, CreatedAt: t.CreatedAt, LastUsed: t.LastUsed})
		}
	})
	writeJSON(w, http.StatusOK, out)
}

func (a *api) handleTokenCreate(w http.ResponseWriter, r *http.Request) {
	var in tokenInput
	if err := readJSON(r, &in); err != nil {
		writeErr(w, http.StatusBadRequest, "invalid request")
		return
	}
	in.Name = cleanName(in.Name)
	if in.Name == "" {
		writeErr(w, http.StatusBadRequest, "token name is required")
		return
	}
	scopes := []string{"read"}
	hasWrite := false
	for _, s := range in.Scopes {
		if s == "write" {
			hasWrite = true
		} else if s != "read" {
			writeErr(w, http.StatusBadRequest, "scopes can only contain read and write")
			return
		}
	}
	if hasWrite {
		scopes = append(scopes, "write")
	}
	now := time.Now().Unix()
	var view tokenView
	err := a.store.Write(func(st *State) error {
		t := &APIToken{ID: st.NextTokenID, Name: in.Name, Token: "svp_" + randHex(24), Scopes: scopes, CreatedAt: now}
		st.NextTokenID++
		st.APITokens = append(st.APITokens, t)
		view = tokenView{ID: t.ID, Name: t.Name, Token: t.Token, Scopes: t.Scopes, CreatedAt: t.CreatedAt}
		return nil
	})
	if err != nil {
		writeErr(w, http.StatusInternalServerError, "failed to save")
		return
	}
	a.audit(r, "token.create", fmt.Sprintf("%s (#%d) scopes=%s", view.Name, view.ID, strings.Join(scopes, ",")))
	writeJSON(w, http.StatusCreated, view)
}

func (a *api) handleTokenDelete(w http.ResponseWriter, r *http.Request) {
	id, ok := pathID(r)
	if !ok {
		writeErr(w, http.StatusBadRequest, "invalid id")
		return
	}
	err := a.store.Write(func(st *State) error {
		for i, t := range st.APITokens {
			if t.ID == id {
				st.APITokens = append(st.APITokens[:i], st.APITokens[i+1:]...)
				return nil
			}
		}
		return errors.New("token not found")
	})
	if err != nil {
		writeErr(w, http.StatusNotFound, err.Error())
		return
	}
	a.audit(r, "token.delete", fmt.Sprintf("#%d", id))
	writeJSON(w, http.StatusOK, map[string]any{"ok": true})
}

// ---------- audit ----------

func (a *api) handleAuditList(w http.ResponseWriter, r *http.Request) {
	limit := 200
	if q := r.URL.Query().Get("limit"); q != "" {
		if n, err := strconv.Atoi(q); err == nil && n > 0 && n <= 1000 {
			limit = n
		}
	}
	out := []*AuditEntry{}
	a.store.Read(func(st *State) {
		for i := len(st.Audit) - 1; i >= 0 && len(out) < limit; i-- {
			out = append(out, st.Audit[i])
		}
	})
	writeJSON(w, http.StatusOK, out)
}

// ---------- services ----------

type serviceNode struct {
	NodeID        int64             `json:"node_id"`
	NodeName      string            `json:"node_name"`
	Address       string            `json:"address"`
	Online        bool              `json:"online"`
	NodeVersion   string            `json:"node_version"`
	CoreVersions  map[string]string `json:"core_versions,omitempty"`
	ServiceStatus map[string]bool   `json:"service_status,omitempty"`
	ServiceErrors map[string]string `json:"service_errors,omitempty"`
	InstalledBins map[string]bool   `json:"installed_bins,omitempty"`
	System        *NodeSystem       `json:"system,omitempty"`
	Inbounds      []inboundView     `json:"inbounds"`
	LastSeen      int64             `json:"last_seen"`
}

func (a *api) handleServicesList(w http.ResponseWriter, r *http.Request) {
	now := time.Now().Unix()
	out := []serviceNode{}
	a.store.Read(func(st *State) {
		nodes := append([]*Node(nil), st.Nodes...)
		sort.Slice(nodes, func(i, j int) bool { return nodes[i].ID < nodes[j].ID })
		for _, n := range nodes {
			sn := serviceNode{
				NodeID: n.ID, NodeName: n.Name, Address: n.Address, Online: n.Online(now),
				NodeVersion: n.NodeVer, CoreVersions: n.CoreVersions, ServiceStatus: n.ServiceStatus,
				ServiceErrors: n.ServiceErrors, InstalledBins: n.InstalledBins, System: n.System,
				Inbounds: []inboundView{}, LastSeen: n.LastSeen,
			}
			for _, ib := range st.Inbounds {
				if ib.NodeID == n.ID {
					sn.Inbounds = append(sn.Inbounds, viewInbound(st, ib))
				}
			}
			out = append(out, sn)
		}
	})
	writeJSON(w, http.StatusOK, out)
}
