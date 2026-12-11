// Package lockout menerapkan kunci TETAP untuk percobaan gagal berturut-turut (FR-03):
// setelah Max kegagalan dalam Window, kunci berlaku Lock penuh sejak kegagalan ke-Max
// (retry_after = sisa waktu sebenarnya). Kegagalan saat terkunci tidak memperpanjang kunci.
// Sukses menghapus penghitung. Penghitung disimpan di tabel auth_lockouts dengan kunci
// buram (hash email / id pengguna / IP), terpisah dari tabel users, sehingga email yang
// tidak terdaftar diperlakukan persis sama dengan yang terdaftar.
package lockout

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"math/rand/v2"
	"strings"
	"time"

	"go.laravel.com/date"
	"go.laravel.com/db"
)

type Policy struct {
	Max    int
	Window time.Duration // jeda maksimum antar kegagalan agar tetap dihitung berturut-turut
	Lock   time.Duration
}

var (
	Account = Policy{Max: 5, Window: 15 * time.Minute, Lock: 15 * time.Minute}
	PerIP   = Policy{Max: 30, Window: 15 * time.Minute, Lock: 15 * time.Minute}
)

func hashKey(s string) string {
	sum := sha256.Sum256([]byte(s))
	return hex.EncodeToString(sum[:])
}

// LoginKey: kunci per email (dinormalisasi), sama untuk email ada maupun tidak.
func LoginKey(email string) string { return "login:" + hashKey(strings.ToLower(strings.TrimSpace(email))) }
func IPKey(ip string) string       { return "ip:" + hashKey(ip) }
func UserKey(purpose, userID string) string { return purpose + ":" + userID }

type row struct {
	Failures     int        `db:"failures"`
	LastFailedAt time.Time  `db:"last_failed_at"`
	LockedUntil  *time.Time `db:"locked_until"`
}

func load(ctx context.Context, key string) (*row, error) {
	rows, err := db.Select[row](ctx, `SELECT failures, last_failed_at, locked_until FROM auth_lockouts WHERE key = ?`, key)
	if err != nil || len(rows) == 0 {
		return nil, err
	}
	return &rows[0], nil
}

func remaining(until *time.Time, now time.Time) int {
	if until == nil || !until.After(now) {
		return 0
	}
	return int((until.Sub(now) + time.Second - 1) / time.Second)
}

// Check mengembalikan sisa detik kunci (0 = tidak terkunci).
func Check(ctx context.Context, key string) (int, error) {
	r, err := load(ctx, key)
	if err != nil || r == nil {
		return 0, err
	}
	return remaining(r.LockedUntil, date.Now(ctx)), nil
}

// Fail mencatat satu kegagalan dan mengembalikan sisa detik kunci bila (kini) terkunci.
func Fail(ctx context.Context, key string, p Policy) (int, error) {
	now := date.Now(ctx)
	r, err := load(ctx, key)
	if err != nil {
		return 0, err
	}
	failures := 1
	var until *time.Time
	if r != nil {
		if left := remaining(r.LockedUntil, now); left > 0 {
			return left, nil // sudah terkunci: tidak diperpanjang
		}
		if r.LockedUntil == nil && now.Sub(r.LastFailedAt) <= p.Window {
			failures = r.Failures + 1
		}
	}
	if failures >= p.Max {
		u := now.Add(p.Lock)
		until = &u
	}
	if _, err := db.Exec(ctx, `INSERT INTO auth_lockouts (key, failures, last_failed_at, locked_until) VALUES (?, ?, ?, ?)
		ON CONFLICT (key) DO UPDATE SET failures = EXCLUDED.failures, last_failed_at = EXCLUDED.last_failed_at, locked_until = EXCLUDED.locked_until`,
		key, failures, now, until); err != nil {
		return 0, err
	}
	if rand.IntN(100) == 0 { // bersih-bersih berkala baris lama
		_, _ = db.Exec(ctx, `DELETE FROM auth_lockouts WHERE last_failed_at < ? AND (locked_until IS NULL OR locked_until < ?)`, now.Add(-24*time.Hour), now)
	}
	return remaining(until, now), nil
}

func Clear(ctx context.Context, key string) {
	_, _ = db.Exec(ctx, `DELETE FROM auth_lockouts WHERE key = ?`, key)
}
