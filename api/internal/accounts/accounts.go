// Package accounts berisi aturan akun yang dipakai bersama oleh handler login,
// profil, dan administrasi: password sementara, riwayat password, pencabutan sesi,
// kebijakan 2FA, dan kode pemulihan.
package accounts

import (
	"runtime"
	"sync"

	"context"
	"crypto/rand"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/hex"
	"errors"
	"fmt"
	"golang.org/x/crypto/bcrypt"
	"math/big"
	"strings"

	"github.com/google/uuid"
	"go.laravel.com/db"
	"go.laravel.com/hash"
	"go.laravel.com/model"

	"app/internal/passwordpolicy"
	"app/models"
)

const (
	HistoryDepth  = 5 // FR-02: tidak boleh sama dengan 5 password terakhir
	RecoveryCount = 10
)

const tempAlphabet = "ABCDEFGHJKLMNPQRSTUVWXYZabcdefghijkmnopqrstuvwxyz23456789"

// TempPassword membuat password sementara 16 karakter (tanpa karakter yang mudah tertukar)
// yang dijamin lolos kebijakan password.
func TempPassword() (string, error) {
	for {
		b := make([]byte, 16)
		for i := range b {
			n, err := rand.Int(rand.Reader, big.NewInt(int64(len(tempAlphabet))))
			if err != nil {
				return "", err
			}
			b[i] = tempAlphabet[n.Int64()]
		}
		pw := string(b)
		if passwordpolicy.Check(pw, "", "") == "" {
			return pw, nil
		}
	}
}

// RequireTwoFactorForAll membaca pengaturan keamanan "wajibkan 2FA untuk semua".
func RequireTwoFactorForAll(ctx context.Context) bool {
	v, err := db.SelectOne[string](ctx, `SELECT value::text FROM settings WHERE key = 'security.require_2fa_all'`)
	return err == nil && strings.TrimSpace(v) == "true"
}

// RevokeSessions menghapus semua sesi pengguna di server (logout dari semua perangkat).
func RevokeSessions(ctx context.Context, userID uuid.UUID) error {
	_, err := db.Exec(ctx, `DELETE FROM sessions WHERE user_id = ?::uuid`, userID.String())
	return err
}

// PasswordReused memeriksa apakah password baru sama dengan password aktif atau
// salah satu dari HistoryDepth password terakhir.
func PasswordReused(ctx context.Context, u *models.User, newPassword string) (bool, error) {
	if hash.Check(newPassword, u.Password) {
		return true, nil
	}
	old, err := db.Select[string](ctx,
		`SELECT password FROM password_history WHERE user_id = ?::uuid ORDER BY id DESC LIMIT ?`,
		u.ID.String(), HistoryDepth)
	if err != nil {
		return false, err
	}
	for _, h := range old {
		if hash.Check(newPassword, h) {
			return true, nil
		}
	}
	return false, nil
}

// RecordPassword menyimpan hash password lama ke riwayat (dipanggil sebelum diganti).
func RecordPassword(ctx context.Context, userID uuid.UUID, oldHash string) error {
	if oldHash == "" {
		return nil
	}
	_, err := db.Exec(ctx, `INSERT INTO password_history (user_id, password) VALUES (?::uuid, ?)`, userID.String(), oldHash)
	return err
}

// NewUser membuat akun baru dengan password sementara dan kewajiban ganti password.
type NewUser struct {
	Email, Name, Role       string
	DepartmentID, ManagerID *uuid.UUID
	Location, Phone         *string
	Locale, Timezone        string
	// PasswordHash (opsional): hash yang sudah dihitung sebelumnya (impor massal).
	PasswordHash string
}

func Create(ctx context.Context, in NewUser) (*models.User, string, error) {
	temp, hashed := "", in.PasswordHash
	if hashed == "" {
		var err error
		if temp, err = TempPassword(); err != nil {
			return nil, "", err
		}
		if hashed, err = hash.Make(ctx, temp); err != nil {
			return nil, "", err
		}
	}
	locale := in.Locale
	if locale == "" {
		locale = "id"
	}
	tz := in.Timezone
	if tz == "" {
		tz = "Asia/Jakarta"
	}
	u := models.User{
		Email: strings.ToLower(strings.TrimSpace(in.Email)), Name: strings.TrimSpace(in.Name),
		Password: hashed, Role: in.Role,
		DepartmentID: in.DepartmentID, ManagerID: in.ManagerID,
		Location: in.Location, Phone: in.Phone,
		Locale: locale, Theme: "system", Timezone: tz,
		MustChangePassword: true, IsActive: true,
	}
	if err := model.Create(ctx, &u); err != nil {
		return nil, "", err
	}
	return &u, temp, nil
}

// ---- kode pemulihan 2FA ----

// NewRecoveryCodes membuat ulang RecoveryCount kode (80 bit, format xxxx-xxxx-xxxx-xxxx),
// menyimpan hash-nya, dan mengembalikan kode polos untuk ditampilkan SEKALI.
func NewRecoveryCodes(ctx context.Context, userID uuid.UUID) ([]string, error) {
	if _, err := db.Exec(ctx, `DELETE FROM recovery_codes WHERE user_id = ?::uuid`, userID.String()); err != nil {
		return nil, err
	}
	codes := make([]string, 0, RecoveryCount)
	for i := 0; i < RecoveryCount; i++ {
		raw := make([]byte, 10)
		if _, err := rand.Read(raw); err != nil {
			return nil, err
		}
		h := hex.EncodeToString(raw) // 20 hex = 80 bit
		code := fmt.Sprintf("%s-%s-%s-%s", h[0:5], h[5:10], h[10:15], h[15:20])
		if _, err := db.Exec(ctx, `INSERT INTO recovery_codes (user_id, code_hash) VALUES (?::uuid, ?)`,
			userID.String(), HashRecovery(code)); err != nil {
			return nil, err
		}
		codes = append(codes, code)
	}
	return codes, nil
}

func normalizeRecovery(code string) string {
	return strings.ToLower(strings.ReplaceAll(strings.ReplaceAll(strings.TrimSpace(code), "-", ""), " ", ""))
}

func HashRecovery(code string) string {
	sum := sha256.Sum256([]byte(normalizeRecovery(code)))
	return hex.EncodeToString(sum[:])
}

// UseRecoveryCode menandai satu kode sebagai terpakai bila cocok dan belum dipakai.
// UPDATE ... WHERE used_at IS NULL bersifat atomik sehingga kode tidak bisa dipakai dua kali.
func UseRecoveryCode(ctx context.Context, userID uuid.UUID, code string) (bool, error) {
	if len(normalizeRecovery(code)) != 20 {
		return false, nil
	}
	want := HashRecovery(code)
	rows, err := db.Select[struct {
		ID       int64  `db:"id"`
		CodeHash string `db:"code_hash"`
	}](ctx, `SELECT id, code_hash FROM recovery_codes WHERE user_id = ?::uuid AND used_at IS NULL`, userID.String())
	if err != nil {
		return false, err
	}
	matched := int64(-1)
	for _, r := range rows { // tanpa early-exit
		if subtle.ConstantTimeCompare([]byte(r.CodeHash), []byte(want)) == 1 {
			matched = r.ID
		}
	}
	if matched < 0 {
		return false, nil
	}
	res, err := db.Exec(ctx, `UPDATE recovery_codes SET used_at = now() WHERE id = ? AND used_at IS NULL`, matched)
	if err != nil {
		return false, err
	}
	n, err := res.RowsAffected()
	if err != nil {
		return false, err
	}
	return n == 1, nil
}

func RecoveryRemaining(ctx context.Context, userID uuid.UUID) (int64, error) {
	return db.SelectOne[int64](ctx, `SELECT count(*) FROM recovery_codes WHERE user_id = ?::uuid AND used_at IS NULL`, userID.String())
}

// ErrLastAdmin dikembalikan bila sebuah perubahan akan membuat sistem tanpa Admin aktif.
var ErrLastAdmin = errors.New("accounts: harus tersisa minimal satu admin aktif")

// ActiveAdminsExcept menghitung admin aktif selain userID (untuk mencegah kunci-diri).
func ActiveAdminsExcept(ctx context.Context, userID uuid.UUID) (int64, error) {
	return db.SelectOne[int64](ctx, `SELECT count(*) FROM users WHERE role = 'admin' AND is_active AND id <> ?::uuid`, userID.String())
}

// BulkTempCost adalah biaya bcrypt untuk password sementara hasil impor massal.
// Password sementara berentropi ~93 bit dan wajib diganti pada login pertama, jadi cost 10
// tetap aman terhadap tebakan, sementara cost 12 membuat impor 500 baris memakan >2 menit
// di server kecil. Setelah pengguna mengganti password, hash disimpan dengan BCRYPT_ROUNDS (12).
const BulkTempCost = 10

type TempCred struct{ Password, Hash string }

// PrepareTempCredentials membuat n password sementara + hash-nya secara paralel (di luar transaksi DB).
func PrepareTempCredentials(n int) ([]TempCred, error) {
	out := make([]TempCred, n)
	workers := runtime.NumCPU()
	if workers < 1 {
		workers = 1
	}
	var wg sync.WaitGroup
	var firstErr error
	var mu sync.Mutex
	jobs := make(chan int)
	for w := 0; w < workers; w++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for i := range jobs {
				pw, err := TempPassword()
				var h []byte
				if err == nil {
					h, err = bcrypt.GenerateFromPassword([]byte(pw), BulkTempCost)
				}
				if err != nil {
					mu.Lock()
					if firstErr == nil {
						firstErr = err
					}
					mu.Unlock()
					continue
				}
				out[i] = TempCred{Password: pw, Hash: string(h)}
			}
		}()
	}
	for i := 0; i < n; i++ {
		jobs <- i
	}
	close(jobs)
	wg.Wait()
	return out, firstErr
}
