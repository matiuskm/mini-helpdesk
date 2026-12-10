package authh

import (
	"strings"

	"go.laravel.com/auth"
	"go.laravel.com/crypt"
	"go.laravel.com/date"
	"go.laravel.com/db"
	"go.laravel.com/hash"
	"go.laravel.com/model"
	"go.laravel.com/rate"
	"go.laravel.com/web"

	"app/internal/accounts"
	"app/internal/apierr"
	"app/internal/audit"
	"app/internal/totp"
	"app/models"
)

const issuer = "Helpdesk"

type verifyForm struct {
	Code         string `json:"code"`
	RecoveryCode string `json:"recovery_code"`
}

func twoFAFail(r *web.Request, key string, u *models.User, via string) *web.Response {
	_ = rate.Hit(r, key, rate.Per(lockMax, lockWindow))
	id := u.ID
	audit.Log(r, audit.Entry{Actor: &id, Action: audit.TwoFactorFailed, ObjectType: "user", ObjectID: id.String(), Meta: map[string]any{"via": via}})
	if resp := blocked(r, key); resp != nil {
		return resp
	}
	return apierr.New(401, "auth.invalid_2fa_code")
}

// Verify2FA menyelesaikan login untuk akun yang sudah memakai 2FA (kode TOTP atau kode pemulihan).
func Verify2FA(r *web.Request) *web.Response {
	form, err := r.Bind[verifyForm]()
	if err != nil {
		return apierr.New(400, "bad_request")
	}
	u, mode := preUser(r)
	if u == nil || mode != "verify" || !u.TOTPEnabled() {
		return apierr.New(401, "auth.session_expired")
	}
	key := "2fa-fail:" + u.ID.String()
	if resp := blocked(r, key); resp != nil {
		return resp
	}

	if rc := strings.TrimSpace(form.RecoveryCode); rc != "" {
		ok, err := accounts.UseRecoveryCode(r, u.ID, rc)
		if err != nil {
			return web.Fail(err)
		}
		if !ok {
			return twoFAFail(r, key, u, "recovery")
		}
		left, _ := accounts.RecoveryRemaining(r, u.ID)
		id := u.ID
		audit.Log(r, audit.Entry{Actor: &id, Action: audit.RecoveryUsed, ObjectType: "user", ObjectID: id.String(), Meta: map[string]any{"remaining": left}})
		_ = rate.Clear(r, key)
		return finalizeLogin(r, u)
	}

	secret, err := crypt.DecryptString(r, *u.TOTPSecretEnc)
	if err != nil {
		return web.Fail(err)
	}
	step, ok := totp.Verify(secret, form.Code, date.Now(r), u.TOTPLastStep)
	if !ok {
		return twoFAFail(r, key, u, "totp")
	}
	if _, err := db.Exec(r, `UPDATE users SET totp_last_step = ? WHERE id = ?::uuid`, step, u.ID.String()); err != nil {
		return web.Fail(err)
	}
	_ = rate.Clear(r, key)
	return finalizeLogin(r, u)
}

// twoFAActor menentukan pemilik permintaan setup/enable: sesi pra-autentikasi
// (mode enroll) atau pengguna yang sudah login penuh tanpa 2FA.
func twoFAActor(r *web.Request) (u *models.User, pre bool) {
	if cu := auth.User[models.User](r); cu != nil {
		return cu, false
	}
	if pu, mode := preUser(r); pu != nil && mode == "enroll" {
		return pu, true
	}
	return nil, false
}

// Setup2FA membuat rahasia TOTP baru (belum aktif sampai dikonfirmasi lewat Enable2FA).
func Setup2FA(r *web.Request) *web.Response {
	u, _ := twoFAActor(r)
	if u == nil {
		return apierr.Unauthorized()
	}
	if u.TOTPEnabled() {
		return apierr.New(409, "auth.2fa_already_enabled")
	}
	secret, err := totp.NewSecret()
	if err != nil {
		return web.Fail(err)
	}
	enc, err := crypt.EncryptString(r, secret)
	if err != nil {
		return web.Fail(err)
	}
	r.Session().Put(totpPending, enc)
	return web.JSON(map[string]string{
		"secret":      secret,
		"otpauth_uri": totp.URI(issuer, u.Email, secret),
	})
}

type enableForm struct {
	Code string `json:"code"`
}

// Enable2FA mengonfirmasi kode pertama, mengaktifkan 2FA, dan menerbitkan kode pemulihan (sekali tampil).
func Enable2FA(r *web.Request) *web.Response {
	form, err := r.Bind[enableForm]()
	if err != nil {
		return apierr.New(400, "bad_request")
	}
	u, pre := twoFAActor(r)
	if u == nil {
		return apierr.Unauthorized()
	}
	encPending, ok := r.Session().Value[string](totpPending)
	if !ok {
		return apierr.New(409, "auth.2fa_setup_required")
	}
	key := "2fa-enable:" + u.ID.String()
	if resp := blocked(r, key); resp != nil {
		return resp
	}
	secret, err := crypt.DecryptString(r, encPending)
	if err != nil {
		return web.Fail(err)
	}
	step, valid := totp.Verify(secret, form.Code, date.Now(r), 0)
	if !valid {
		_ = rate.Hit(r, key, rate.Per(lockMax, lockWindow))
		return apierr.New(401, "auth.invalid_2fa_code")
	}
	_ = rate.Clear(r, key)

	if _, err := db.Exec(r,
		`UPDATE users SET totp_secret_enc = ?, totp_enabled_at = now(), totp_last_step = ?, updated_at = now() WHERE id = ?::uuid`,
		encPending, step, u.ID.String()); err != nil {
		return web.Fail(err)
	}
	codes, err := accounts.NewRecoveryCodes(r, u.ID)
	if err != nil {
		return web.Fail(err)
	}
	r.Session().Forget(totpPending)
	id := u.ID
	audit.Log(r, audit.Entry{Actor: &id, Action: audit.TwoFactorEnabled, ObjectType: "user", ObjectID: id.String()})

	if pre {
		fresh, err := model.Find[models.User](r, id.String())
		if err != nil {
			return web.Fail(err)
		}
		resp := finalizeLogin(r, &fresh)
		return withRecovery(resp, r, &fresh, codes)
	}
	fresh, err := model.Find[models.User](r, id.String())
	if err != nil {
		return web.Fail(err)
	}
	return web.JSON(map[string]any{"status": "ok", "user": viewOf(r, &fresh), "recovery_codes": codes})
}

// withRecovery menyisipkan kode pemulihan ke respons finalizeLogin (sekali tampil).
func withRecovery(_ *web.Response, r *web.Request, u *models.User, codes []string) *web.Response {
	return web.JSON(map[string]any{"status": "ok", "user": viewOf(r, u), "recovery_codes": codes})
}

type passwordForm struct {
	Password string `json:"password"`
}

// Disable2FA hanya untuk akun yang 2FA-nya tidak diwajibkan (FR-04).
func Disable2FA(r *web.Request) *web.Response {
	form, err := r.Bind[passwordForm]()
	if err != nil {
		return apierr.New(400, "bad_request")
	}
	u := models.CurrentUser(r)
	if u.RequiresTwoFactor(accounts.RequireTwoFactorForAll(r)) {
		return apierr.New(403, "auth.2fa_required")
	}
	if !u.TOTPEnabled() {
		return apierr.New(409, "auth.2fa_not_enabled")
	}
	key := "pw-check:" + u.ID.String()
	if resp := blocked(r, key); resp != nil {
		return resp
	}
	if !hash.Check(form.Password, u.Password) {
		_ = rate.Hit(r, key, rate.Per(lockMax, lockWindow))
		return apierr.New(401, "auth.invalid_credentials")
	}
	_ = rate.Clear(r, key)
	if _, err := db.Exec(r, `UPDATE users SET totp_secret_enc = NULL, totp_enabled_at = NULL, totp_last_step = 0, updated_at = now() WHERE id = ?::uuid`, u.ID.String()); err != nil {
		return web.Fail(err)
	}
	if _, err := db.Exec(r, `DELETE FROM recovery_codes WHERE user_id = ?::uuid`, u.ID.String()); err != nil {
		return web.Fail(err)
	}
	id := u.ID
	audit.Log(r, audit.Entry{Actor: &id, Action: audit.TwoFactorDisabled, ObjectType: "user", ObjectID: id.String()})
	return web.JSON(map[string]string{"status": "ok"})
}

// RegenerateRecoveryCodes menerbitkan ulang kode pemulihan (mencabut yang lama); butuh password.
func RegenerateRecoveryCodes(r *web.Request) *web.Response {
	form, err := r.Bind[passwordForm]()
	if err != nil {
		return apierr.New(400, "bad_request")
	}
	u := models.CurrentUser(r)
	if !u.TOTPEnabled() {
		return apierr.New(409, "auth.2fa_not_enabled")
	}
	key := "pw-check:" + u.ID.String()
	if resp := blocked(r, key); resp != nil {
		return resp
	}
	if !hash.Check(form.Password, u.Password) {
		_ = rate.Hit(r, key, rate.Per(lockMax, lockWindow))
		return apierr.New(401, "auth.invalid_credentials")
	}
	_ = rate.Clear(r, key)
	codes, err := accounts.NewRecoveryCodes(r, u.ID)
	if err != nil {
		return web.Fail(err)
	}
	return web.JSON(map[string]any{"recovery_codes": codes})
}
