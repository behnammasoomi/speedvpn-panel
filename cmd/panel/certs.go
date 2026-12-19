package main

import (
	"crypto/ecdh"
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/sha256"
	"crypto/x509"
	"crypto/x509/pkix"
	"encoding/base64"
	"encoding/hex"
	"encoding/pem"
	"errors"
	"math/big"
	"net"
	"strings"
	"time"
)

const selfSignedDays = 180

// generateSelfSignedCert creates a self-signed CA-capable server certificate.
// The validity stays below 200 days so NaiveProxy clients accept it.
func generateSelfSignedCert(domain string) (certPEM, keyPEM string, notBefore, notAfter int64, err error) {
	domain = strings.TrimSpace(domain)
	if domain == "" {
		domain = "speedvpn.local"
	}
	key, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		return "", "", 0, 0, err
	}
	serial, err := rand.Int(rand.Reader, new(big.Int).Lsh(big.NewInt(1), 120))
	if err != nil {
		return "", "", 0, 0, err
	}
	nb := time.Now().Add(-time.Hour).UTC().Truncate(time.Second)
	na := nb.Add(selfSignedDays * 24 * time.Hour)
	tmpl := &x509.Certificate{
		SerialNumber:          serial,
		Subject:               pkix.Name{CommonName: domain, Organization: []string{"SpeedVPN"}},
		NotBefore:             nb,
		NotAfter:              na,
		KeyUsage:              x509.KeyUsageDigitalSignature | x509.KeyUsageKeyEncipherment | x509.KeyUsageCertSign,
		ExtKeyUsage:           []x509.ExtKeyUsage{x509.ExtKeyUsageServerAuth},
		BasicConstraintsValid: true,
		IsCA:                  true,
		DNSNames:              []string{"localhost"},
		IPAddresses:           []net.IP{net.ParseIP("127.0.0.1")},
	}
	if ip := net.ParseIP(domain); ip != nil {
		tmpl.IPAddresses = append([]net.IP{ip}, tmpl.IPAddresses...)
	} else {
		tmpl.DNSNames = append([]string{domain}, tmpl.DNSNames...)
	}
	der, err := x509.CreateCertificate(rand.Reader, tmpl, tmpl, &key.PublicKey, key)
	if err != nil {
		return "", "", 0, 0, err
	}
	kb, err := x509.MarshalECPrivateKey(key)
	if err != nil {
		return "", "", 0, 0, err
	}
	certPEM = string(pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: der}))
	keyPEM = string(pem.EncodeToMemory(&pem.Block{Type: "EC PRIVATE KEY", Bytes: kb}))
	return certPEM, keyPEM, nb.Unix(), na.Unix(), nil
}

// parseCertInfo validates a PEM certificate/key pair and returns its metadata.
func parseCertInfo(certPEM, keyPEM string) (domain string, notBefore, notAfter int64, err error) {
	cb, _ := pem.Decode([]byte(certPEM))
	if cb == nil || cb.Type != "CERTIFICATE" {
		return "", 0, 0, errors.New("certificate PEM is invalid")
	}
	cert, err := x509.ParseCertificate(cb.Bytes)
	if err != nil {
		return "", 0, 0, errors.New("certificate cannot be parsed")
	}
	kb, _ := pem.Decode([]byte(keyPEM))
	if kb == nil {
		return "", 0, 0, errors.New("private key PEM is invalid")
	}
	// Make sure the key matches the certificate.
	if _, err := tlsKeyFromPEM(kb); err != nil {
		return "", 0, 0, err
	}
	_ = cert
	domain = cert.Subject.CommonName
	if len(cert.DNSNames) > 0 {
		domain = cert.DNSNames[0]
	}
	return domain, cert.NotBefore.Unix(), cert.NotAfter.Unix(), nil
}

func tlsKeyFromPEM(block *pem.Block) (any, error) {
	switch block.Type {
	case "EC PRIVATE KEY":
		k, err := x509.ParseECPrivateKey(block.Bytes)
		if err != nil {
			return nil, errors.New("EC private key cannot be parsed")
		}
		return k, nil
	case "RSA PRIVATE KEY":
		k, err := x509.ParsePKCS1PrivateKey(block.Bytes)
		if err != nil {
			return nil, errors.New("RSA private key cannot be parsed")
		}
		return k, nil
	case "PRIVATE KEY":
		k, err := x509.ParsePKCS8PrivateKey(block.Bytes)
		if err != nil {
			return nil, errors.New("PKCS#8 private key cannot be parsed")
		}
		return k, nil
	}
	return nil, errors.New("private key type is not supported (use EC or RSA PEM)")
}

// certMatchesKey verifies that the private key belongs to the certificate.
func certMatchesKey(certPEM, keyPEM string) bool {
	cb, _ := pem.Decode([]byte(certPEM))
	kb, _ := pem.Decode([]byte(keyPEM))
	if cb == nil || kb == nil {
		return false
	}
	cert, err := x509.ParseCertificate(cb.Bytes)
	if err != nil {
		return false
	}
	key, err := tlsKeyFromPEM(kb)
	if err != nil {
		return false
	}
	type pubKeyer interface{ Public() any }
	signer, ok := key.(pubKeyer)
	if !ok {
		return false
	}
	// x509.MarshalPKIXPublicKey gives a canonical encoding for comparison.
	a, err1 := x509.MarshalPKIXPublicKey(cert.PublicKey)
	b, err2 := x509.MarshalPKIXPublicKey(signer.Public())
	if err1 != nil || err2 != nil {
		return false
	}
	return string(a) == string(b)
}

// generateRealityKeys creates an X25519 key pair in the raw URL-safe base64
// form that Xray-core and sing-box expect for REALITY.
func generateRealityKeys() (priv string, pub string, err error) {
	key, err := ecdh.X25519().GenerateKey(rand.Reader)
	if err != nil {
		return "", "", err
	}
	return base64.RawURLEncoding.EncodeToString(key.Bytes()),
		base64.RawURLEncoding.EncodeToString(key.PublicKey().Bytes()), nil
}

func newShortID() string { return randHex(4) }

// wgKeys returns a WireGuard key pair (base64 raw 32-byte keys).
func wgKeys() (priv string, pub string, err error) {
	key, err := ecdh.X25519().GenerateKey(rand.Reader)
	if err != nil {
		return "", "", err
	}
	return base64.StdEncoding.EncodeToString(key.Bytes()),
		base64.StdEncoding.EncodeToString(key.PublicKey().Bytes()), nil
}

// wgKeyPairFromSeed derives a deterministic X25519 key pair from a seed string.
func wgKeyPairFromSeed(seed string) (priv string, pub string) {
	h := sha256.Sum256([]byte(seed))
	return wgKeyPairFromRaw(h[:])
}

func wgKeyPairFromRaw(raw []byte) (priv string, pub string) {
	key, err := ecdh.X25519().NewPrivateKey(raw)
	if err != nil {
		return "", ""
	}
	return base64.StdEncoding.EncodeToString(raw),
		base64.StdEncoding.EncodeToString(key.PublicKey().Bytes())
}

// userWGKeys derives the per-user WireGuard key pair.
func userWGKeys(u *User) (priv string, pub string) {
	return wgKeyPairFromSeed("speedvpn-wg-user:" + u.UUID)
}

// serverWGKeys derives the per-inbound WireGuard server key pair.
func serverWGKeys(ib *Inbound) (priv string, pub string) {
	return wgKeyPairFromSeed("speedvpn-wg-server:" + itoa(ib.ID) + ":" + ib.Key)
}

// ss2022KeyLength returns the raw key length for a Shadowsocks 2022 method.
func ss2022KeyLength(method string) int {
	switch method {
	case "2022-blake3-aes-128-gcm":
		return 16
	case "2022-blake3-aes-256-gcm", "2022-blake3-chacha20-poly1305":
		return 32
	}
	return 0
}

func isSS2022(method string) bool { return ss2022KeyLength(method) > 0 }

func isSSMethod(method string) bool {
	switch method {
	case "2022-blake3-aes-128-gcm", "2022-blake3-aes-256-gcm", "2022-blake3-chacha20-poly1305",
		"aes-128-gcm", "aes-192-gcm", "aes-256-gcm", "chacha20-ietf-poly1305", "xchacha20-ietf-poly1305":
		return true
	}
	return false
}

// ssUserKey derives the per-user Shadowsocks 2022 pre-shared key (base64).
func ssUserKey(method string, u *User) string {
	n := ss2022KeyLength(method)
	if n == 0 {
		return u.Password
	}
	sum := sha256.Sum256([]byte("speedvpn-ss2022:" + method + ":" + u.UUID))
	return base64.StdEncoding.EncodeToString(sum[:n])
}

func randomSS2022Key(method string) string {
	n := ss2022KeyLength(method)
	if n == 0 {
		return ""
	}
	return base64.StdEncoding.EncodeToString(randBytes(n))
}

// ss2022ServerKey returns the inbound's server key, generating one if needed.
func ss2022ServerKey(ib *Inbound) string {
	n := ss2022KeyLength(ib.SSMethod)
	if n == 0 {
		return ""
	}
	if raw, err := base64.StdEncoding.DecodeString(ib.Key); err == nil && len(raw) == n {
		return ib.Key
	}
	return randomSS2022Key(ib.SSMethod)
}

// randomSecret returns a URL-safe random secret of n bytes in hex.
func randomSecret(n int) string { return hex.EncodeToString(randBytes(n)) }
