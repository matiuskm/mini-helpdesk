package authh

import (
	"strings"
	"time"
	"unicode/utf8"

	"go.laravel.com/auth"
	"go.laravel.com/date"
	"go.laravel.com/db"
	"go.laravel.com/hash"
	"go.laravel.com/model"
	"go.laravel.com/rate"
	"go.laravel.com/web"

	"app/internal/accounts"
	"app/internal/apierr"
	"app/internal/audit"
	"app/internal/passwordpolicy"
	"app/models"
)

type changePasswordForm struct {
	CurrentPassword string `json:"current_password"`
	NewPassword     string `json:"new_password"`
}

// ChangePassword (FR-02, FR-05): butuh password saat ini, menegakkan kebijakan dan riwayat,
// mencabut sesi di perangkat lain, dan menghapus kewajiban ganti password.
func ChangePassword(r *web.Request) *web.Response {
	form, err := r.Bind[changePasswordForm]()
	if err != nil {
		return apierr.New(400, "bad_request")
	}
	u := models.CurrentUser(r)
	key := "pw-check:" + u.ID.String()
	if resp := blocked(r, key); resp != nil {
		return resp
	}
	if !hash.Check(form.CurrentPassword, u.Password) {
		_ = rate.Hit(r, key, rate.Per(lockMax, lockWindow))
		return apierr.New(401, "auth.invalid_credentials")
	}
	_ = rate.Clear(r, key)

	if code := passwordpolicy.Check(form.NewPassword, u.Email, u.Name); code != "" {
		return apierr.Invalid(map[string]string{"new_password": code})
	}
	reused, err := accounts.PasswordReused(r, u, form.NewPassword)
	if err != nil {
		return web.Fail(err)
	}
	if reused {
		return apierr.Invalid(map[string]string{"new_password": "password.reused"})
	}
	if err := accounts.RecordPassword(r, u.ID, u.Password); err != nil {
		return web.Fail(err)
	}
	if err := auth.UpdatePassword(r, form.NewPassword); err != nil {
		return web.Fail(err)
	}
	if _, err := db.Exec(r, `UPDATE users SET must_change_password = false, password_changed_at = now(), updated_at = now() WHERE id = ?::uuid`, u.ID.String()); err != nil {
		return web.Fail(err)
	}
	_ = accounts.InvalidateTokens(r, u.ID)
	id := u.ID
	audit.Log(r, audit.Entry{Actor: &id, Action: audit.PasswordChanged, ObjectType: "user", ObjectID: id.String()})
	fresh, err := model.Find[models.User](r, id.String())
	if err != nil {
		return web.Fail(err)
	}
	return okWithUser(r, &fresh)
}

// UpdateProfile (FR-13): pengguna mengubah preferensi dan kontak sendiri. Nama, email, dan role
// hanya bisa diubah Admin.
type profileForm struct {
	Phone    *string `json:"phone"`
	Locale   *string `json:"locale"`
	Theme    *string `json:"theme"`
	Timezone *string `json:"timezone"`
}

func UpdateProfile(r *web.Request) *web.Response {
	form, err := r.Bind[profileForm]()
	if err != nil {
		return apierr.New(400, "bad_request")
	}
	u := models.CurrentUser(r)
	values := db.Values{}
	bad := map[string]string{}
	if form.Locale != nil {
		if *form.Locale != "id" && *form.Locale != "en" {
			bad["locale"] = "invalid"
		}
		values["locale"] = *form.Locale
	}
	if form.Theme != nil {
		if t := *form.Theme; t != "light" && t != "dark" && t != "system" {
			bad["theme"] = "invalid"
		}
		values["theme"] = *form.Theme
	}
	if form.Timezone != nil {
		if _, err := time.LoadLocation(*form.Timezone); err != nil || *form.Timezone == "" || len(*form.Timezone) > 64 {
			bad["timezone"] = "invalid"
		}
		values["timezone"] = *form.Timezone
	}
	if form.Phone != nil {
		p := strings.TrimSpace(*form.Phone)
		if utf8.RuneCountInString(p) > 40 {
			bad["phone"] = "too_long"
		}
		if p == "" {
			values["phone"] = nil
		} else {
			values["phone"] = p
		}
	}
	if len(bad) > 0 {
		return apierr.Invalid(bad)
	}
	if len(values) > 0 {
		values["updated_at"] = date.Now(r)
		if err := model.Update(r, u, values); err != nil {
			return web.Fail(err)
		}
	}
	fresh, err := model.Find[models.User](r, u.ID.String())
	if err != nil {
		return web.Fail(err)
	}
	return okWithUser(r, &fresh)
}
