// Package tickets berisi aturan domain tiket (F-03) dan komunikasi (F-04): akses (IDOR), mesin status,
// prioritas, penomoran, linimasa, komentar, relasi, watcher. Handler HTTP tipis ada di handlers/tickets.
//
// Titik integrasi untuk modul lampiran (agent B): CanViewTicket, CanViewComment, CanAddComment,
// SetAttachmentMover (hook merge), dan konstanta event.
package tickets

import (
	"context"
	"encoding/json"
	"errors"
	"math"
	"net/http"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/google/uuid"
	"go.laravel.com/date"
	"go.laravel.com/db"
	"go.laravel.com/web"

	"app/internal/apierr"
	"app/models"
)

// ---------- Galat domain ----------

// Fail adalah galat domain yang dipetakan ke respons {error:{code,fields}}.
type Fail struct {
	Status int
	Code   string
	Fields map[string]string
}

func (f *Fail) Error() string { return f.Code }

func (f *Fail) Response() *web.Response {
	if f.Status == http.StatusUnprocessableEntity && f.Fields != nil {
		return apierr.Invalid(f.Fields)
	}
	return apierr.New(f.Status, f.Code)
}

var (
	ErrNotFound  = &Fail{Status: 404, Code: "not_found"}
	ErrForbidden = &Fail{Status: 403, Code: "auth.forbidden"}
)

func Conflict(code string) *Fail       { return &Fail{Status: 409, Code: code} }
func Invalid(f map[string]string) *Fail { return &Fail{Status: 422, Code: "validation", Fields: f} }
func Bad(field, code string) *Fail     { return Invalid(map[string]string{field: code}) }

// AsFail mengambil *Fail dari rantai galat.
func AsFail(err error) (*Fail, bool) {
	var f *Fail
	if errors.As(err, &f) {
		return f, true
	}
	return nil, false
}

// Respond mengubah galat service menjadi respons HTTP.
func Respond(err error) *web.Response {
	if f, ok := AsFail(err); ok {
		return f.Response()
	}
	var nf *db.NotFoundError
	if errors.As(err, &nf) {
		return apierr.NotFound()
	}
	return web.Fail(err)
}

// ---------- Input JSON longgar (membedakan "tidak ada" dari null) ----------

type In map[string]any

func (m In) Has(k string) bool { _, ok := m[k]; return ok }

// String: present=true bila kunci ada; null dianggap string kosong dengan isNull=true.
func (m In) String(k string) (v string, present, ok bool) {
	x, present := m[k]
	if !present || x == nil {
		return "", present, true
	}
	s, isStr := x.(string)
	return s, true, isStr
}

func (m In) Int(k string) (v int, present, ok bool) {
	x, present := m[k]
	if !present || x == nil {
		return 0, present, true
	}
	f, isNum := x.(float64)
	if !isNum || f != math.Trunc(f) || math.Abs(f) > 1e9 {
		return 0, true, false
	}
	return int(f), true, true
}

func (m In) IsNull(k string) bool { x, p := m[k]; return p && x == nil }

// UUID: nil + present=true berarti null eksplisit.
func (m In) UUID(k string) (v *uuid.UUID, present, ok bool) {
	s, present, ok := m.String(k)
	if !ok || !present || m.IsNull(k) || strings.TrimSpace(s) == "" {
		return nil, present, ok
	}
	id, err := uuid.Parse(strings.TrimSpace(s))
	if err != nil {
		return nil, true, false
	}
	return &id, true, true
}

func (m In) Strings(k string) (v []string, present, ok bool) {
	x, present := m[k]
	if !present || x == nil {
		return nil, present, true
	}
	arr, isArr := x.([]any)
	if !isArr {
		return nil, true, false
	}
	for _, e := range arr {
		s, isStr := e.(string)
		if !isStr {
			return nil, true, false
		}
		v = append(v, s)
	}
	return v, true, true
}

// ---------- Peran & akses ----------

func IsStaff(u models.User) bool { return u.Role != models.RoleEmployee }
func IsLead(u models.User) bool  { return u.Role == models.RoleTeamLead || u.Role == models.RoleAdmin }

func nid(u *uuid.UUID) any {
	if u == nil {
		return nil
	}
	return u.String()
}

// VisibleSQL menghasilkan predikat SQL (placeholder ?) yang benar hanya untuk tiket yang boleh dilihat
// pengguna pada alias tabel tiket `t`. Sumber tunggal aturan akses (least privilege, PRD §3):
//   - Admin: semua.
//   - Employee: pemohon atau watcher.
//   - Agent/Team Lead: tiket tim yang ia anggotai/pimpin, ditugaskan ke dirinya, tanpa tim, miliknya sendiri, atau yang ia pantau.
func VisibleSQL(u models.User, t string) (string, []any) {
	id := u.ID.String()
	watcher := `EXISTS (SELECT 1 FROM ticket_watchers w WHERE w.ticket_id = ` + t + `.id AND w.user_id = ?::uuid)`
	switch {
	case u.Role == models.RoleAdmin:
		return "true", nil
	case u.Role == models.RoleEmployee:
		return "(" + t + ".requester_id = ?::uuid OR " + watcher + ")", []any{id, id}
	}
	return "(" + t + ".team_id IS NULL OR " + t + ".assignee_id = ?::uuid OR " + t + ".requester_id = ?::uuid" +
		" OR EXISTS (SELECT 1 FROM team_members tm WHERE tm.team_id = " + t + ".team_id AND tm.user_id = ?::uuid)" +
		" OR EXISTS (SELECT 1 FROM teams tl WHERE tl.id = " + t + ".team_id AND tl.lead_id = ?::uuid)" +
		" OR " + watcher + ")", []any{id, id, id, id, id}
}

// CanViewTicket: titik integrasi untuk unduhan lampiran dsb. Aman dipanggil dengan ID sembarang.
func CanViewTicket(ctx context.Context, u models.User, ticketID uuid.UUID) bool {
	cond, args := VisibleSQL(u, "t")
	n, err := db.SelectOne[int64](ctx, `SELECT count(*) FROM tickets t WHERE t.id = ?::uuid AND `+cond, append([]any{ticketID.String()}, args...)...)
	return err == nil && n > 0
}

// CanViewComment: tiket terlihat DAN (komentar publik, atau pemanggil adalah staf). Komentar yang ditarik
// hanya terlihat staf (termasuk lampirannya).
func CanViewComment(ctx context.Context, u models.User, commentID uuid.UUID) bool {
	cond, args := VisibleSQL(u, "t")
	extra := ` AND c.kind = 'public' AND c.retracted_at IS NULL`
	if IsStaff(u) {
		extra = ""
	}
	n, err := db.SelectOne[int64](ctx, `SELECT count(*) FROM comments c JOIN tickets t ON t.id = c.ticket_id WHERE c.id = ?::uuid AND `+cond+extra,
		append([]any{commentID.String()}, args...)...)
	return err == nil && n > 0
}

// CanAddComment: apakah pengguna boleh menambah komentar `kind` di tiket (untuk unggahan lampiran pada balasan).
func CanAddComment(ctx context.Context, u models.User, ticketID uuid.UUID, kind string) bool {
	t, err := loadTicket(ctx, u, ticketID, false)
	if err != nil {
		return false
	}
	return commentAllowed(u, t, kind) == nil
}

// ---------- Tiket ----------

type Ticket struct {
	ID                uuid.UUID  `db:"id"`
	Number            string     `db:"number"`
	Type              string     `db:"type"`
	Title             string     `db:"title"`
	DescriptionMD     string     `db:"description_md"`
	DescriptionHTML   string     `db:"description_html"`
	CategoryID        *uuid.UUID `db:"category_id"`
	Impact            int        `db:"impact"`
	Urgency           int        `db:"urgency"`
	Priority          int        `db:"priority"`
	PriorityOverride  bool       `db:"priority_overridden"`
	PriorityReason    *string    `db:"priority_reason"`
	Status            string     `db:"status"`
	PendingReason     *string    `db:"pending_reason"`
	RequesterID       uuid.UUID  `db:"requester_id"`
	CreatedByID       uuid.UUID  `db:"created_by_id"`
	AssigneeID        *uuid.UUID `db:"assignee_id"`
	TeamID            *uuid.UUID `db:"team_id"`
	Location          *string    `db:"location"`
	SLAPolicyID       *uuid.UUID `db:"sla_policy_id"`
	FirstResponseDue  *time.Time `db:"first_response_due_at"`
	ResolutionDue     *time.Time `db:"resolution_due_at"`
	FirstRespondedAt  *time.Time `db:"first_responded_at"`
	ResolvedAt        *time.Time `db:"resolved_at"`
	ClosedAt          *time.Time `db:"closed_at"`
	MergedIntoID      *uuid.UUID `db:"merged_into_id"`
	CreatedAt         time.Time  `db:"created_at"`
	UpdatedAt         time.Time  `db:"updated_at"`
}

const TicketCols = `t.id, t.number, t.type, t.title, t.description_md, t.description_html, t.category_id, t.impact, t.urgency, t.priority,
	t.priority_overridden, t.priority_reason, t.status, t.pending_reason, t.requester_id, t.created_by_id, t.assignee_id, t.team_id, t.location,
	t.sla_policy_id, t.first_response_due_at, t.resolution_due_at, t.first_responded_at, t.resolved_at, t.closed_at, t.merged_into_id, t.created_at, t.updated_at`

func loadTicket(ctx context.Context, u models.User, id uuid.UUID, lock bool) (*Ticket, error) {
	cond, args := VisibleSQL(u, "t")
	q := `SELECT ` + TicketCols + ` FROM tickets t WHERE t.id = ?::uuid AND ` + cond
	if lock {
		q += ` FOR UPDATE OF t`
	}
	t, err := db.SelectOne[Ticket](ctx, q, append([]any{id.String()}, args...)...)
	if err != nil {
		var nf *db.NotFoundError
		if errors.As(err, &nf) {
			return nil, ErrNotFound
		}
		return nil, err
	}
	return &t, nil
}

// Load memuat tiket bila boleh dilihat; selain itu ErrNotFound (404, tidak membocorkan keberadaan).
func Load(ctx context.Context, u models.User, id uuid.UUID) (*Ticket, error) { return loadTicket(ctx, u, id, false) }

// LoadForUpdate sama dengan Load tetapi mengunci baris (dalam transaksi) untuk mutasi.
func LoadForUpdate(ctx context.Context, u models.User, id uuid.UUID) (*Ticket, error) {
	return loadTicket(ctx, u, id, true)
}

func (t *Ticket) IsRequester(u models.User) bool { return t.RequesterID == u.ID }

func IsWatcher(ctx context.Context, ticketID, userID uuid.UUID) bool {
	n, err := db.SelectOne[int64](ctx, `SELECT count(*) FROM ticket_watchers WHERE ticket_id = ?::uuid AND user_id = ?::uuid`, ticketID.String(), userID.String())
	return err == nil && n > 0
}

// ---------- Pengaturan ----------

func SettingJSON(ctx context.Context, key string, dst any) bool {
	v, err := db.SelectOne[string](ctx, `SELECT value::text FROM settings WHERE key = ?`, key)
	return err == nil && json.Unmarshal([]byte(v), dst) == nil
}

func SettingInt(ctx context.Context, key string, def int) int {
	var n int
	if SettingJSON(ctx, key, &n) && n > 0 {
		return n
	}
	return def
}

// ---------- Linimasa ----------

const (
	VisPublic   = "public"
	VisInternal = "internal"
)

func jsonOrNil(v any) any {
	if v == nil {
		return nil
	}
	b, err := json.Marshal(v)
	if err != nil {
		return nil
	}
	return string(b)
}

// Event menambah baris linimasa (append-only). actor boleh nil (sistem).
func Event(ctx context.Context, ticketID uuid.UUID, actor *uuid.UUID, typ, visibility string, oldV, newV any, meta map[string]any) error {
	var m any
	if len(meta) > 0 {
		m = jsonOrNil(meta)
	}
	_, err := db.Exec(ctx, `INSERT INTO ticket_events (ticket_id, actor_id, type, visibility, old_value, new_value, meta, created_at)
		VALUES (?::uuid, ?::uuid, ?, ?, ?::jsonb, ?::jsonb, ?::jsonb, ?)`,
		ticketID.String(), nid(actor), typ, visibility, jsonOrNil(oldV), jsonOrNil(newV), m, date.Now(ctx))
	return err
}

func Trunc(s string, n int) string {
	if utf8.RuneCountInString(s) <= n {
		return s
	}
	return string([]rune(s)[:n])
}
