package admin

import (
	"encoding/json"
	"net/netip"
	"strings"
	"time"

	"github.com/google/uuid"
	"go.laravel.com/db"
	"go.laravel.com/web"
)

type auditRow struct {
	ID         int64           `json:"id" db:"id"`
	ActorID    *uuid.UUID      `json:"actor_id" db:"actor_id"`
	ActorEmail *string         `json:"actor_email" db:"actor_email"`
	Action     string          `json:"action" db:"action"`
	ObjectType *string         `json:"object_type" db:"object_type"`
	ObjectID   *string         `json:"object_id" db:"object_id"`
	IP         *string         `json:"ip" db:"ip"`
	UserAgent  *string         `json:"user_agent" db:"user_agent"`
	Meta       json.RawMessage `json:"meta" db:"meta"`
	CreatedAt  time.Time       `json:"created_at" db:"created_at"`
}

// ListAudit (FR-72): hanya baca. Filter: action (awalan), actor_id, object_id, dari/sampai (RFC 3339), ip.
func ListAudit(r *web.Request) *web.Response {
	p := paging(r)
	q := r.URL.Query()
	where := []string{"true"}
	args := []any{}
	if a := strings.TrimSpace(q.Get("action")); a != "" {
		where = append(where, "a.action LIKE ?")
		args = append(args, strings.NewReplacer(`\`, `\\`, `%`, `\%`, `_`, `\_`).Replace(a)+"%")
	}
	if id, err := uuid.Parse(q.Get("actor_id")); err == nil {
		where = append(where, "a.actor_id = ?::uuid")
		args = append(args, id.String())
	}
	if o := strings.TrimSpace(q.Get("object_id")); o != "" && len(o) <= 64 {
		where = append(where, "a.object_id = ?")
		args = append(args, o)
	}
	if ip, err := netip.ParseAddr(q.Get("ip")); err == nil {
		where = append(where, "a.ip = ?::inet")
		args = append(args, ip.String())
	}
	if t, err := time.Parse(time.RFC3339, q.Get("from")); err == nil {
		where = append(where, "a.created_at >= ?")
		args = append(args, t)
	}
	if t, err := time.Parse(time.RFC3339, q.Get("to")); err == nil {
		where = append(where, "a.created_at <= ?")
		args = append(args, t)
	}
	cond := strings.Join(where, " AND ")
	total, err := db.SelectOne[int64](r, `SELECT count(*) FROM audit_logs a WHERE `+cond, args...)
	if err != nil {
		return web.Fail(err)
	}
	rows, err := db.Select[auditRow](r, `
		SELECT a.id, a.actor_id, u.email::text AS actor_email, a.action, a.object_type, a.object_id,
		       host(a.ip) AS ip, a.user_agent, a.meta, a.created_at
		FROM audit_logs a LEFT JOIN users u ON u.id = a.actor_id
		WHERE `+cond+` ORDER BY a.created_at DESC, a.id DESC LIMIT ? OFFSET ?`,
		append(append([]any{}, args...), p.PerPage, p.Offset)...)
	if err != nil {
		return web.Fail(err)
	}
	return listBody(rows, total, p)
}
