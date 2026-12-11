package authh

import (
	"errors"
	"log/slog"

	"go.laravel.com/auth"
	"go.laravel.com/hash"
	"go.laravel.com/model"
	"go.laravel.com/rate"
	"go.laravel.com/web"

	"app/internal/accounts"
	"app/internal/apierr"
	"app/internal/audit"
	"app/internal/lockout"
	"app/models"
)

type loginForm struct {
	Email    string `json:"email"`
	Password string `json:"password"`
}

// blocked mengembalikan 429 bila kunci masih berlaku (retry_after = sisa detik sebenarnya).
func blocked(r *web.Request, key string) *web.Response {
	left, err := lockout.Check(r, key)
	if err != nil {
		return web.Fail(err)
	}
	if left > 0 {
		return apierr.Locked("auth.too_many_attempts", left)
	}
	return nil
}

// hit mencatat satu kegagalan untuk key (kebijakan akun: 5 gagal -> kunci tetap 15 menit).
func hit(r *web.Request, key string) {
	if _, err := lockout.Fail(r, key, lockout.Account); err != nil {
		slog.ErrorContext(r, "lockout gagal dicatat", "error", err)
	}
}

// Login memeriksa email+password (FR-01, FR-03). Hasilnya salah satu dari:
// ok (sesi dibuat), needs_2fa, atau needs_2fa_setup. Respons gagal selalu sama
// (kredensial salah / terlalu banyak percobaan) agar keberadaan akun tidak bocor.
func Login(r *web.Request) *web.Response {
	form, err := r.Bind[loginForm]()
	if err != nil {
		return apierr.New(400, "bad_request")
	}
	email := normEmail(form.Email)
	if email == "" || len(email) > 254 || form.Password == "" || len(form.Password) > 1024 {
		return apierr.Invalid(map[string]string{"email": "required", "password": "required"})
	}

	// Batas per IP: semua percobaan dihitung (menahan password-spraying).
	if _, err := rate.Attempt(r, "login-ip:"+r.IP(), rate.PerMinute(30)); err != nil {
		if tooMany, ok := errors.AsType[*rate.TooManyAttemptsError](err); ok {
			return apierr.Locked("auth.too_many_attempts", int(tooMany.RetryAfter.Seconds())+1)
		}
		return web.Fail(err)
	}

	// Batas per akun: 5 gagal -> 15 menit, berlaku sama untuk email terdaftar maupun tidak.
	failKey := lockout.LoginKey(email)
	ipKey := lockout.IPKey(r.IP())
	if resp := blocked(r, ipKey); resp != nil {
		return resp
	}
	if resp := blocked(r, failKey); resp != nil {
		return resp
	}

	user, err := model.Query[models.User]().Where("is_active", "=", true).Where("email", "=", email).First(r)
	if err != nil {
		user = models.User{}
	}
	valid := false
	if err == nil {
		valid = hash.Check(form.Password, user.Password)
	} else {
		burnPassword(r, form.Password)
	}

	if !valid {
		left, err := lockout.Fail(r, failKey, lockout.Account)
		if err != nil {
			return web.Fail(err)
		}
		_, _ = lockout.Fail(r, ipKey, lockout.PerIP) // batas per IP lebih longgar
		meta := map[string]any{"email": truncate(email, 120)}
		audit.Log(r, audit.Entry{Action: audit.LoginFailed, Meta: meta})
		if left > 0 { // baru saja mencapai batas
			audit.Log(r, audit.Entry{Action: audit.LoginLocked, Meta: meta})
			return apierr.Locked("auth.too_many_attempts", left)
		}
		return apierr.New(401, "auth.invalid_credentials")
	}

	lockout.Clear(r, failKey)
	requireAll := accounts.RequireTwoFactorForAll(r)

	switch {
	case user.TOTPEnabled():
		setPre(r, &user, "verify")
		return web.JSON(meResponse{Status: "needs_2fa"})
	case user.RequiresTwoFactor(requireAll):
		setPre(r, &user, "enroll")
		return web.JSON(meResponse{Status: "needs_2fa_setup"})
	}
	return finalizeLogin(r, &user)
}

func truncate(s string, n int) string {
	if len(s) > n {
		return s[:n]
	}
	return s
}

// Logout mengakhiri sesi saat ini (idempotent: tetap 200 bila sudah keluar).
func Logout(r *web.Request) *web.Response {
	if u := auth.User[models.User](r); u != nil {
		audit.Log(r, audit.Entry{Action: audit.Logout, ObjectType: "user", ObjectID: u.ID.String()})
	}
	if err := auth.Logout(r); err != nil {
		return web.Fail(err)
	}
	return web.JSON(map[string]string{"status": "ok"})
}

// Me mengembalikan pengguna yang sedang login beserta kebijakan 2FA-nya.
func Me(r *web.Request) *web.Response {
	return okWithUser(r, models.CurrentUser(r))
}
