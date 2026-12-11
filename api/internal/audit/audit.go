// Package audit menulis audit log append-only (FR-72). Tabel dilindungi trigger dan
// hak role aplikasi; paket ini hanya melakukan INSERT.
package audit

import (
	"encoding/json"
	"log/slog"
	"net/netip"

	"github.com/google/uuid"
	"go.laravel.com/auth"
	"go.laravel.com/db"
	"go.laravel.com/web"

	"app/models"
)

// Aksi yang dicatat (daftar tertutup agar mudah difilter dan diuji).
const (
	LoginSuccess      = "auth.login.success"
	LoginFailed       = "auth.login.failed"
	LoginLocked       = "auth.login.locked"
	TwoFactorFailed   = "auth.2fa.failed"
	TwoFactorEnabled  = "auth.2fa.enabled"
	TwoFactorDisabled = "auth.2fa.disabled"
	RecoveryUsed      = "auth.2fa.recovery_used"
	Logout            = "auth.logout"
	LogoutAll         = "auth.logout_all"
	SessionRevoked    = "auth.session.revoked"
	PasswordChanged   = "auth.password.changed"

	PasswordResetRequested = "auth.password_reset_requested"
	PasswordResetCompleted = "auth.password_reset_completed"

	UserCreated       = "user.created"
	UserUpdated       = "user.updated"
	UserRoleChanged   = "user.role_changed"
	UserDeactivated   = "user.deactivated"
	UserActivated     = "user.activated"
	UserPasswordReset = "user.password_reset"
	UserTwoFAReset    = "user.2fa_reset"
	UserImported      = "user.imported"
	UserExported      = "user.exported"

	TeamCreated = "team.created"
	TeamUpdated = "team.updated"
	TeamDeleted = "team.deleted"
	TeamMember  = "team.member_changed"

	DepartmentChanged = "department.changed"
	SettingChanged    = "setting.changed"

	// P-02: tiket & komunikasi.
	TicketPriorityOverridden = "ticket.priority_overridden"
	TicketMerged             = "ticket.merged"
	CommentRetracted         = "comment.retracted"
	CategoryChanged          = "category.changed"
	PriorityMatrixChanged    = "setting.priority_matrix_changed"
)

type Entry struct {
	Actor      *uuid.UUID // nil: ambil dari sesi bila ada
	Action     string
	ObjectType string
	ObjectID   string
	Meta       map[string]any
}

// Log mencatat satu kejadian. Kegagalan menulis audit tidak boleh membatalkan request
// pengguna yang sah, tetapi harus terlihat di log aplikasi.
func Log(r *web.Request, e Entry) {
	actor := e.Actor
	if actor == nil {
		if u := auth.User[models.User](r); u != nil {
			id := u.ID
			actor = &id
		}
	}
	var actorArg any
	if actor != nil {
		actorArg = actor.String()
	}
	var ip any
	if a, err := netip.ParseAddr(r.IP()); err == nil {
		ip = a.String()
	}
	meta := []byte("{}")
	if len(e.Meta) > 0 {
		if b, err := json.Marshal(e.Meta); err == nil {
			meta = b
		}
	}
	ua := r.Header.Get("User-Agent")
	if len(ua) > 300 {
		ua = ua[:300]
	}
	_, err := db.Exec(r,
		`INSERT INTO audit_logs (actor_id, action, object_type, object_id, ip, user_agent, meta)
		 VALUES (?::uuid, ?, NULLIF(?, ''), NULLIF(?, ''), ?::inet, NULLIF(?, ''), ?::jsonb)`,
		actorArg, e.Action, e.ObjectType, e.ObjectID, ip, ua, string(meta))
	if err != nil {
		slog.ErrorContext(r, "audit log gagal ditulis", "action", e.Action, "error", err)
	}
}
