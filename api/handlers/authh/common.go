// Package authh berisi handler autentikasi: login, 2FA, sesi, password, profil.
package authh

import (
	"strings"
	"sync"
	"time"

	"github.com/google/uuid"
	"go.laravel.com/auth"
	"go.laravel.com/date"
	"go.laravel.com/db"
	"go.laravel.com/hash"
	"go.laravel.com/model"
	"go.laravel.com/web"

	"app/internal/accounts"
	"app/internal/audit"
	"app/internal/guard"
	"app/internal/lazysession"
	"app/models"
)

// Kunci sesi untuk keadaan "password benar, belum lolos 2FA" (pra-autentikasi).
const (
	preUID  = "pre.uid"
	preExp  = "pre.exp"
	preMode = "pre.mode" // "verify" (sudah punya 2FA) | "enroll" (wajib menyiapkan 2FA)
	preTTL  = 10 * time.Minute

	totpPending = "totp.pending"
)

const (
	lockMax    = 5
	lockWindow = 15 * time.Minute
)

type meResponse struct {
	Status string           `json:"status"`
	User   *models.UserView `json:"user,omitempty"`
}

func viewOf(r *web.Request, u *models.User) *models.UserView {
	v := u.PublicView(accounts.RequireTwoFactorForAll(r))
	return &v
}

func okWithUser(r *web.Request, u *models.User) *web.Response {
	return web.JSON(meResponse{Status: "ok", User: viewOf(r, u)})
}

var (
	dummyOnce sync.Once
	dummyHash string
)

// burnPassword menyamakan waktu respons untuk email yang tidak terdaftar.
func burnPassword(r *web.Request, password string) {
	dummyOnce.Do(func() { dummyHash, _ = hash.Make(r, "dummy-password-for-timing") })
	hash.Check(password, dummyHash)
}

func setPre(r *web.Request, u *models.User, mode string) {
	lazysession.Persist(r) // tahap pra-auth wajib tersimpan walau belum login penuh
	s := r.Session()
	s.Put(preUID, u.ID.String())
	s.Put(preExp, date.Now(r).Add(preTTL).Unix())
	s.Put(preMode, mode)
}

func clearPre(r *web.Request) { r.Session().Forget(preUID, preExp, preMode, totpPending) }

// preUser memuat pengguna dari keadaan pra-autentikasi yang masih berlaku.
func preUser(r *web.Request) (*models.User, string) {
	s := r.Session()
	id, ok1 := s.Value[string](preUID)
	exp, ok2 := s.Value[int64](preExp)
	mode, _ := s.Value[string](preMode)
	if !ok1 || !ok2 || date.Now(r).Unix() > exp {
		clearPre(r)
		return nil, ""
	}
	uid, err := uuid.Parse(id)
	if err != nil {
		return nil, ""
	}
	u, err := model.Query[models.User]().Where("is_active", "=", true).Find(r, uid.String())
	if err != nil {
		return nil, ""
	}
	return &u, mode
}

// finalizeLogin menyelesaikan login: membuat sesi terautentikasi (ID sesi baru),
// mencatat waktu login untuk batas 12 jam, dan menulis audit.
func finalizeLogin(r *web.Request, u *models.User) *web.Response {
	clearPre(r)
	if err := auth.Login(r, u, false); err != nil {
		return web.Fail(err)
	}
	r.Session().Put(guard.SessionLoginAt, date.Now(r).Unix())
	_, _ = db.Exec(r, `UPDATE users SET last_login_at = now() WHERE id = ?::uuid`, u.ID.String())
	id := u.ID
	audit.Log(r, audit.Entry{Actor: &id, Action: audit.LoginSuccess, ObjectType: "user", ObjectID: id.String()})
	return okWithUser(r, u)
}

func normEmail(s string) string { return strings.ToLower(strings.TrimSpace(s)) }
