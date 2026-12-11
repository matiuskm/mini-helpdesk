// Package guard berisi middleware otorisasi sisi backend (PRD §3: otorisasi dicek di
// backend pada setiap endpoint) dan kebijakan sesi (timeout absolut, paksa ganti password).
package guard

import (
	"slices"
	"time"

	"go.laravel.com/auth"
	"go.laravel.com/date"
	"go.laravel.com/web"

	"app/internal/apierr"
	"app/internal/lazysession"
	"app/models"
)

const (
	SessionLoginAt = "login_at"     // unix detik saat sesi dibuat
	MaxSession     = 12 * time.Hour // FR-06: maksimum 12 jam
)

// Active dipasang SETELAH auth.Authenticate pada semua rute terproteksi.
// Allow berisi path yang tetap boleh diakses saat pengguna wajib mengganti password.
type Active struct{ Allow []string }

func (a Active) Handle(r *web.Request, next web.Next) *web.Response {
	user := auth.User[models.User](r)
	if user == nil {
		return apierr.Unauthorized()
	}
	lazysession.Persist(r) // sesi milik pengguna terautentikasi selalu disimpan
	at, ok := r.Session().Value[int64](SessionLoginAt)
	if !ok || date.Now(r).Sub(time.Unix(at, 0)) > MaxSession {
		_ = auth.Logout(r)
		return apierr.New(401, "auth.session_expired")
	}
	if user.MustChangePassword && !slices.Contains(a.Allow, r.URL.Path) {
		return apierr.New(403, "auth.password_change_required")
	}
	return next(r)
}

// Role mengizinkan hanya role tertentu; selain itu 403 dari backend (TC-F02-02).
type Role struct{ Roles []string }

func (m Role) Handle(r *web.Request, next web.Next) *web.Response {
	user := auth.User[models.User](r)
	if user == nil {
		return apierr.Unauthorized()
	}
	if !slices.Contains(m.Roles, user.Role) {
		return apierr.Forbidden()
	}
	return next(r)
}

func Admin() Role { return Role{Roles: []string{models.RoleAdmin}} }
