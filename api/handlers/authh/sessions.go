package authh

import (
	"crypto/sha256"
	"crypto/subtle"
	"encoding/hex"
	"time"

	"go.laravel.com/auth"
	"go.laravel.com/db"
	"go.laravel.com/web"

	"app/internal/accounts"
	"app/internal/apierr"
	"app/internal/audit"
	"app/models"
)

// handle adalah pengenal sesi yang aman ditampilkan: ID sesi asli tidak pernah dikirim ke browser.
func handle(sessionID string) string {
	sum := sha256.Sum256([]byte("session-handle:" + sessionID))
	return hex.EncodeToString(sum[:8])
}

type sessionRow struct {
	ID           string    `db:"id"`
	IPAddress    *string   `db:"ip_address"`
	UserAgent    *string   `db:"user_agent"`
	LastActivity time.Time `db:"last_activity"`
}

type sessionView struct {
	Handle       string    `json:"handle"`
	IP           string    `json:"ip"`
	UserAgent    string    `json:"user_agent"`
	LastActivity time.Time `json:"last_activity"`
	Current      bool      `json:"current"`
}

func str(p *string) string {
	if p == nil {
		return ""
	}
	return *p
}

// ListSessions menampilkan sesi aktif milik pengguna (FR-06).
func ListSessions(r *web.Request) *web.Response {
	u := models.CurrentUser(r)
	rows, err := db.Select[sessionRow](r,
		`SELECT id, ip_address, user_agent, last_activity FROM sessions WHERE user_id = ?::uuid ORDER BY last_activity DESC`, u.ID.String())
	if err != nil {
		return web.Fail(err)
	}
	cur := r.Session().ID()
	out := make([]sessionView, 0, len(rows))
	for _, s := range rows {
		out = append(out, sessionView{
			Handle: handle(s.ID), IP: str(s.IPAddress), UserAgent: str(s.UserAgent),
			LastActivity: s.LastActivity, Current: s.ID == cur,
		})
	}
	return web.JSON(map[string]any{"sessions": out})
}

type revokeForm struct {
	Handle string `json:"handle"`
}

// RevokeSession mencabut satu sesi lain milik pengguna sendiri.
func RevokeSession(r *web.Request) *web.Response {
	form, err := r.Bind[revokeForm]()
	if err != nil || len(form.Handle) != 16 {
		return apierr.New(400, "bad_request")
	}
	u := models.CurrentUser(r)
	rows, err := db.Select[sessionRow](r, `SELECT id, ip_address, user_agent, last_activity FROM sessions WHERE user_id = ?::uuid`, u.ID.String())
	if err != nil {
		return web.Fail(err)
	}
	cur := r.Session().ID()
	for _, s := range rows {
		if subtle.ConstantTimeCompare([]byte(handle(s.ID)), []byte(form.Handle)) == 1 && s.ID != cur {
			if _, err := db.Exec(r, `DELETE FROM sessions WHERE id = ? AND user_id = ?::uuid`, s.ID, u.ID.String()); err != nil {
				return web.Fail(err)
			}
			id := u.ID
			audit.Log(r, audit.Entry{Actor: &id, Action: audit.SessionRevoked, ObjectType: "user", ObjectID: id.String()})
			return web.JSON(map[string]string{"status": "ok"})
		}
	}
	return apierr.NotFound()
}

// LogoutAll: "keluar dari semua perangkat", termasuk perangkat ini.
func LogoutAll(r *web.Request) *web.Response {
	u := models.CurrentUser(r)
	if err := accounts.RevokeSessions(r, u.ID); err != nil {
		return web.Fail(err)
	}
	id := u.ID
	audit.Log(r, audit.Entry{Actor: &id, Action: audit.LogoutAll, ObjectType: "user", ObjectID: id.String()})
	_ = auth.Logout(r)
	return web.JSON(map[string]string{"status": "ok"})
}
