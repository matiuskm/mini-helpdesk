// Package totp mengimplementasikan TOTP RFC 6238 (HMAC-SHA1, 6 digit, periode 30 detik)
// dengan stdlib saja, agar kompatibel dengan Google Authenticator, Aegis, dan sejenisnya.
package totp

import (
	"crypto/hmac"
	"crypto/rand"
	"crypto/sha1" //nolint:gosec // SHA-1 diwajibkan kompatibilitas aplikasi authenticator (RFC 6238 default)
	"crypto/subtle"
	"encoding/base32"
	"encoding/binary"
	"fmt"
	"net/url"
	"strings"
	"time"
)

const (
	Period = 30
	Digits = 6
	// Skew: toleransi ±1 langkah (±30 dtk) untuk selisih jam perangkat.
	Skew = 1
)

var b32 = base32.StdEncoding.WithPadding(base32.NoPadding)

// NewSecret membuat rahasia acak 160-bit (disarankan RFC 4226) dalam base32.
func NewSecret() (string, error) {
	b := make([]byte, 20)
	if _, err := rand.Read(b); err != nil {
		return "", err
	}
	return b32.EncodeToString(b), nil
}

// Code menghitung kode untuk langkah waktu tertentu.
func Code(secret string, step int64) (string, error) {
	key, err := b32.DecodeString(strings.ToUpper(strings.ReplaceAll(secret, " ", "")))
	if err != nil {
		return "", fmt.Errorf("totp: rahasia bukan base32: %w", err)
	}
	var msg [8]byte
	binary.BigEndian.PutUint64(msg[:], uint64(step))
	mac := hmac.New(sha1.New, key)
	mac.Write(msg[:])
	sum := mac.Sum(nil)
	off := sum[len(sum)-1] & 0x0f
	bin := (uint32(sum[off])&0x7f)<<24 | uint32(sum[off+1])<<16 | uint32(sum[off+2])<<8 | uint32(sum[off+3])
	mod := uint32(1)
	for i := 0; i < Digits; i++ {
		mod *= 10
	}
	return fmt.Sprintf("%0*d", Digits, bin%mod), nil
}

// Verify memeriksa kode pada waktu now. lastStep adalah langkah terakhir yang sudah
// dipakai pengguna (anti-replay: satu kode hanya sekali pakai). Mengembalikan langkah
// yang cocok; ok=false bila salah atau sudah dipakai.
func Verify(secret, code string, now time.Time, lastStep int64) (step int64, ok bool) {
	code = strings.ReplaceAll(strings.TrimSpace(code), " ", "")
	if len(code) != Digits {
		return 0, false
	}
	cur := now.Unix() / Period
	matched := int64(-1)
	for d := int64(-Skew); d <= Skew; d++ {
		want, err := Code(secret, cur+d)
		if err != nil {
			return 0, false
		}
		// Waktu-konstan; jangan berhenti di kecocokan pertama agar durasi tidak bocor.
		if subtle.ConstantTimeCompare([]byte(want), []byte(code)) == 1 && cur+d > lastStep {
			matched = cur + d
		}
	}
	if matched < 0 {
		return 0, false
	}
	return matched, true
}

// URI membuat otpauth:// untuk QR code (dirender di browser, rahasia tidak dikirim ke pihak ketiga).
func URI(issuer, account, secret string) string {
	v := url.Values{}
	v.Set("secret", secret)
	v.Set("issuer", issuer)
	v.Set("algorithm", "SHA1")
	v.Set("digits", fmt.Sprint(Digits))
	v.Set("period", fmt.Sprint(Period))
	return "otpauth://totp/" + url.PathEscape(issuer) + ":" + url.PathEscape(account) + "?" + v.Encode()
}
