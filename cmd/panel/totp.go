package main

import (
	"crypto/hmac"
	"crypto/sha1"
	"encoding/base32"
	"encoding/binary"
	"fmt"
	"net/url"
	"strings"
	"time"
)

// TOTP (RFC 6238) with SHA-1, 6 digits, 30 second steps.

func newTOTPSecret() string {
	return strings.TrimRight(base32.StdEncoding.WithPadding(base32.NoPadding).EncodeToString(randBytes(20)), "=")
}

func totpCode(secret string, counter uint64) string {
	norm := strings.ToUpper(strings.TrimSpace(secret))
	norm = strings.TrimRight(norm, "=")
	key, err := base32.StdEncoding.WithPadding(base32.NoPadding).DecodeString(norm)
	if err != nil {
		return ""
	}
	var buf [8]byte
	binary.BigEndian.PutUint64(buf[:], counter)
	mac := hmac.New(sha1.New, key)
	mac.Write(buf[:])
	sum := mac.Sum(nil)
	off := sum[len(sum)-1] & 0x0f
	code := (uint32(sum[off]&0x7f) << 24) | (uint32(sum[off+1]) << 16) | (uint32(sum[off+2]) << 8) | uint32(sum[off+3])
	return fmt.Sprintf("%06d", code%1000000)
}

// verifyTOTP accepts the current step and one step of clock drift either way.
func verifyTOTP(secret, code string) bool {
	code = strings.TrimSpace(code)
	if len(code) != 6 || secret == "" {
		return false
	}
	now := uint64(time.Now().Unix() / 30)
	for _, d := range []int64{-1, 0, 1} {
		want := totpCode(secret, uint64(int64(now)+d))
		if want != "" && constantTimeEqual(want, code) {
			return true
		}
	}
	return false
}

func totpURL(issuer, account, secret string) string {
	return fmt.Sprintf("otpauth://totp/%s:%s?secret=%s&issuer=%s&algorithm=SHA1&digits=6&period=30",
		url.PathEscape(issuer), url.PathEscape(account), secret, url.QueryEscape(issuer))
}
