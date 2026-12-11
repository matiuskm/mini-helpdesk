package accounts

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"sync"
	"time"

	"github.com/google/uuid"
	"go.laravel.com/db"
	"go.laravel.com/hash"
)

// Tujuan token sekali pakai di tabel password_tokens.
const (
	TokenReset = "reset" // lupa password (FR-05), berlaku 30 menit
	TokenSetup = "setup" // atur password awal akun hasil impor (FR-09), berlaku 72 jam

	ResetTTL = 30 * time.Minute
	SetupTTL = 72 * time.Hour
)

// HashToken mengubah token mentah menjadi nilai yang disimpan (SHA-256 hex). Token berentropi
// 256 bit sehingga hash cepat sudah memadai (tidak perlu bcrypt).
func HashToken(raw string) string {
	sum := sha256.Sum256([]byte(raw))
	return hex.EncodeToString(sum[:])
}

// IssueToken membuat token acak 32 byte (base64url) untuk pengguna, membatalkan token lama
// dengan tujuan yang sama yang belum terpakai, dan mengembalikan token mentah + waktu kedaluwarsa.
// Token mentah TIDAK disimpan; hanya hash-nya.
func IssueToken(ctx context.Context, userID uuid.UUID, purpose string, ttl time.Duration) (string, time.Time, error) {
	b := make([]byte, 32)
	if _, err := rand.Read(b); err != nil {
		return "", time.Time{}, err
	}
	raw := base64.RawURLEncoding.EncodeToString(b)
	if _, err := db.Exec(ctx, `UPDATE password_tokens SET used_at = now() WHERE user_id = ?::uuid AND purpose = ? AND used_at IS NULL`,
		userID.String(), purpose); err != nil {
		return "", time.Time{}, err
	}
	exp, err := db.SelectOne[time.Time](ctx,
		`INSERT INTO password_tokens (user_id, token_hash, purpose, expires_at)
		 VALUES (?::uuid, ?, ?, now() + make_interval(secs => ?)) RETURNING expires_at`,
		userID.String(), HashToken(raw), purpose, ttl.Seconds())
	if err != nil {
		return "", time.Time{}, err
	}
	return raw, exp.UTC(), nil
}

// FindToken mencari pemilik token yang masih berlaku (belum terpakai, belum kedaluwarsa) dan
// penggunanya aktif. Mengembalikan ok=false untuk semua kegagalan (tak dibedakan).
func FindToken(ctx context.Context, raw string) (uuid.UUID, bool) {
	if raw == "" || len(raw) > 200 {
		return uuid.Nil, false
	}
	id, err := db.SelectOne[uuid.UUID](ctx,
		`SELECT t.user_id FROM password_tokens t JOIN users u ON u.id = t.user_id
		 WHERE t.token_hash = ? AND t.used_at IS NULL AND t.expires_at > now() AND u.is_active`, HashToken(raw))
	if err != nil {
		return uuid.Nil, false
	}
	return id, true
}

// ClaimToken menandai token terpakai secara atomik; false bila sudah dipakai/kedaluwarsa
// (mencegah dua permintaan serentak memakai token yang sama).
func ClaimToken(ctx context.Context, raw string) (bool, error) {
	res, err := db.Exec(ctx, `UPDATE password_tokens SET used_at = now() WHERE token_hash = ? AND used_at IS NULL AND expires_at > now()`, HashToken(raw))
	if err != nil {
		return false, err
	}
	n, err := res.RowsAffected()
	return n == 1, err
}

// InvalidateTokens membatalkan semua token yang belum terpakai milik pengguna
// (dipanggil setelah password berubah lewat jalur mana pun).
func InvalidateTokens(ctx context.Context, userID uuid.UUID) error {
	_, err := db.Exec(ctx, `UPDATE password_tokens SET used_at = now() WHERE user_id = ?::uuid AND used_at IS NULL`, userID.String())
	return err
}

var (
	unusableOnce sync.Once
	unusableHash string
	unusableErr  error
)

// UnusableHash mengembalikan hash bcrypt valid dari rahasia acak yang langsung dibuang, sehingga
// tidak ada password yang cocok. Dipakai untuk akun hasil impor sebelum pemiliknya mengatur
// password lewat token. Dihitung SEKALI per proses (bukan per baris) dengan cost BCRYPT_ROUNDS,
// dan tetap berupa bcrypt agar waktu login tidak membedakan akun ini.
func UnusableHash(ctx context.Context) (string, error) {
	unusableOnce.Do(func() {
		b := make([]byte, 32)
		if _, unusableErr = rand.Read(b); unusableErr != nil {
			return
		}
		unusableHash, unusableErr = hash.Make(ctx, hex.EncodeToString(b))
	})
	return unusableHash, unusableErr
}
