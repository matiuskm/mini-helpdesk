package authh

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"net/url"
	"os"
	"strings"
	"time"

	"go.laravel.com/db"
	"go.laravel.com/hash"
	"go.laravel.com/model"
	"go.laravel.com/rate"
	"go.laravel.com/web"

	"app/internal/accounts"
	"app/internal/apierr"
	"app/internal/audit"
	"app/internal/lockout"
	"app/internal/mailer"
	"app/internal/passwordpolicy"
	"app/models"
)

// ForgotMinDuration adalah waktu minimum respons forgot-password. Menyamakan waktu untuk email
// terdaftar dan tidak (anti user-enumeration lewat timing). Tes boleh menurunkannya.
var ForgotMinDuration = 400 * time.Millisecond

// Batas laju (FR-05): per IP dan per email, dihitung untuk semua permintaan.
const (
	forgotIPMax    = 10
	forgotEmailMax = 3
	forgotWindow   = 15 * time.Minute
	resetIPMax     = 20
)

type forgotForm struct {
	Email string `json:"email"`
}

func accepted() *web.Response {
	return web.JSON(map[string]string{"status": "ok"}).WithStatus(202)
}

// ForgotPassword (FR-05): SELALU 202 {"status":"ok"} dengan isi dan waktu yang sama, baik email
// terdaftar maupun tidak, aktif maupun tidak. Batas per IP menghasilkan 429 (tidak bergantung pada
// keberadaan akun); batas per email diam-diam tidak mengirim apa pun tetapi tetap membalas 202.
func ForgotPassword(r *web.Request) *web.Response {
	start := time.Now()
	finish := func() *web.Response {
		if d := ForgotMinDuration - time.Since(start); d > 0 {
			time.Sleep(d)
		}
		return accepted()
	}

	form, err := r.Bind[forgotForm]()
	if err != nil {
		return apierr.New(400, "bad_request")
	}
	if _, err := rate.Attempt(r, "forgot-ip:"+r.IP(), rate.Per(forgotIPMax, forgotWindow)); err != nil {
		if tooMany, ok := errors.AsType[*rate.TooManyAttemptsError](err); ok {
			return apierr.Locked("auth.too_many_attempts", int(tooMany.RetryAfter.Seconds())+1)
		}
		return web.Fail(err)
	}
	email := normEmail(form.Email)
	if email == "" || len(email) > 254 || !strings.Contains(email, "@") {
		return finish() // bentuk tak valid pun dibalas sama
	}
	sum := sha256.Sum256([]byte(email)) // kunci berukuran tetap
	if _, err := rate.Attempt(r, "forgot-email:"+hex.EncodeToString(sum[:]), rate.Per(forgotEmailMax, forgotWindow)); err != nil {
		if _, ok := errors.AsType[*rate.TooManyAttemptsError](err); ok {
			return finish()
		}
		return web.Fail(err)
	}

	u, err := model.Query[models.User]().Where("is_active", "=", true).Where("email", "=", email).First(r)
	if err != nil {
		return finish()
	}
	raw, _, err := accounts.IssueToken(r, u.ID, accounts.TokenReset, accounts.ResetTTL)
	if err != nil {
		return web.Fail(err)
	}
	id := u.ID
	audit.Log(r, audit.Entry{Actor: &id, Action: audit.PasswordResetRequested, ObjectType: "user", ObjectID: id.String()})
	mailer.SendAsync(mailer.Message{
		To:      u.Email,
		Subject: resetSubject(u.Locale),
		Text:    resetBody(u.Locale, u.Name, resetLink(u.Locale, raw)),
	})
	return finish()
}

// resetLink memakai fragment (#token=...) agar token tidak ikut terkirim ke server/log proxy/Referer.
func resetLink(locale, token string) string {
	base := strings.TrimRight(os.Getenv("APP_URL"), "/")
	if locale != "en" {
		locale = "id"
	}
	return fmt.Sprintf("%s/%s/reset-password#token=%s", base, locale, url.QueryEscape(token))
}

func resetSubject(locale string) string {
	if locale == "en" {
		return "Reset your password"
	}
	return "Atur ulang password Anda"
}

func resetBody(locale, name, link string) string {
	if locale == "en" {
		return fmt.Sprintf("Hello %s,\n\nWe received a request to reset your helpdesk password. Open this link within 30 minutes:\n\n%s\n\nIf you did not request this, ignore this email; your password stays unchanged.\n", name, link)
	}
	return fmt.Sprintf("Halo %s,\n\nKami menerima permintaan atur ulang password helpdesk Anda. Buka tautan berikut dalam 30 menit:\n\n%s\n\nJika Anda tidak merasa memintanya, abaikan email ini; password Anda tidak berubah.\n", name, link)
}

type resetForm struct {
	Token    string `json:"token"`
	Password string `json:"password"`
}

// ResetPassword (FR-05, FR-09): menukar token sekali pakai (purpose reset atau setup) dengan password baru.
// Token tidak valid/kedaluwarsa/terpakai/akun nonaktif -> 400 auth.invalid_reset_token (satu bentuk
// untuk semua sebab). Berhasil: password diganti (kebijakan + 5 terakhir), wajib-ganti dihapus,
// SEMUA sesi dicabut, kunci login dibuka, token lain dibatalkan.
func ResetPassword(r *web.Request) *web.Response {
	form, err := r.Bind[resetForm]()
	if err != nil {
		return apierr.New(400, "bad_request")
	}
	if _, err := rate.Attempt(r, "reset-ip:"+r.IP(), rate.Per(resetIPMax, forgotWindow)); err != nil {
		if tooMany, ok := errors.AsType[*rate.TooManyAttemptsError](err); ok {
			return apierr.Locked("auth.too_many_attempts", int(tooMany.RetryAfter.Seconds())+1)
		}
		return web.Fail(err)
	}
	invalid := apierr.New(400, "auth.invalid_reset_token")

	uid, ok := accounts.FindToken(r, form.Token)
	if !ok {
		return invalid
	}
	u, err := model.Query[models.User]().Where("is_active", "=", true).Find(r, uid.String())
	if err != nil {
		return invalid
	}
	if len(form.Password) > 1024 {
		return apierr.Invalid(map[string]string{"password": "password.too_long"})
	}
	if code := passwordpolicy.Check(form.Password, u.Email, u.Name); code != "" {
		return apierr.Invalid(map[string]string{"password": code})
	}
	reused, err := accounts.PasswordReused(r, &u, form.Password)
	if err != nil {
		return web.Fail(err)
	}
	if reused {
		return apierr.Invalid(map[string]string{"password": "password.reused"})
	}
	hashed, err := hash.Make(r, form.Password)
	if err != nil {
		return web.Fail(err)
	}

	claimed := false
	err = db.Transaction(r, func(ctx context.Context) error {
		var err error
		if claimed, err = accounts.ClaimToken(ctx, form.Token); err != nil || !claimed {
			return err
		}
		if err := accounts.RecordPassword(ctx, u.ID, u.Password); err != nil {
			return err
		}
		if _, err := db.Exec(ctx, `UPDATE users SET password = ?, must_change_password = false, password_changed_at = now(), remember_token = NULL, updated_at = now() WHERE id = ?::uuid`,
			hashed, u.ID.String()); err != nil {
			return err
		}
		if err := accounts.InvalidateTokens(ctx, u.ID); err != nil {
			return err
		}
		return accounts.RevokeSessions(ctx, u.ID)
	})
	if err != nil {
		return web.Fail(err)
	}
	if !claimed {
		return invalid
	}
	lockout.Clear(r, lockout.LoginKey(u.Email))
	id := u.ID
	audit.Log(r, audit.Entry{Actor: &id, Action: audit.PasswordResetCompleted, ObjectType: "user", ObjectID: id.String()})
	return web.JSON(map[string]string{"status": "ok"})
}
