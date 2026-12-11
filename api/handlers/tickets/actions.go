package tickets

import (
	"context"
	"strings"
	"time"

	"github.com/google/uuid"
	"go.laravel.com/db"
	"go.laravel.com/web"

	"app/internal/apierr"
	"app/internal/audit"
	tk "app/internal/tickets"
	"app/models"
)

// CreateTicket: POST /api/tickets
func CreateTicket(r *web.Request) *web.Response {
	in, bad := bind(r)
	if bad != nil {
		return bad
	}
	u := me(r)
	var t *tk.Ticket
	var audits []audit.Entry
	err := db.Transaction(r, func(ctx context.Context) error {
		var err error
		t, audits, err = tk.Create(ctx, u, in)
		return err
	})
	if err != nil {
		return tk.Respond(err)
	}
	flush(r, audits)
	return respondTicket(r, t.ID, 201)
}

func UpdateTicket(r *web.Request) *web.Response {
	id, ok := pathID(r, "id")
	if !ok {
		return apierr.NotFound()
	}
	in, bad := bind(r)
	if bad != nil {
		return bad
	}
	if resp := mutate(r, id, func(ctx context.Context, u models.User, t *tk.Ticket) ([]audit.Entry, error) {
		return tk.Update(ctx, u, t, in)
	}); resp != nil {
		return resp
	}
	return respondTicket(r, id, 200)
}

func SetStatus(r *web.Request) *web.Response {
	id, ok := pathID(r, "id")
	if !ok {
		return apierr.NotFound()
	}
	in, bad := bind(r)
	if bad != nil {
		return bad
	}
	status, _, _ := in.String("status")
	reason, _, _ := in.String("pending_reason")
	note, _, _ := in.String("note")
	if resp := mutate(r, id, func(ctx context.Context, u models.User, t *tk.Ticket) ([]audit.Entry, error) {
		return nil, tk.ChangeStatus(ctx, u, t, status, reason, note)
	}); resp != nil {
		return resp
	}
	return respondTicket(r, id, 200)
}

func AssignTicket(r *web.Request) *web.Response {
	id, ok := pathID(r, "id")
	if !ok {
		return apierr.NotFound()
	}
	in, bad := bind(r)
	if bad != nil {
		return bad
	}
	if resp := mutate(r, id, func(ctx context.Context, u models.User, t *tk.Ticket) ([]audit.Entry, error) {
		return nil, tk.Assign(ctx, u, t, in)
	}); resp != nil {
		return resp
	}
	return respondTicket(r, id, 200)
}

func CancelTicket(r *web.Request) *web.Response {
	id, ok := pathID(r, "id")
	if !ok {
		return apierr.NotFound()
	}
	in, _ := bind(r)
	reason, _, _ := in.String("reason")
	if resp := mutate(r, id, func(ctx context.Context, u models.User, t *tk.Ticket) ([]audit.Entry, error) {
		return nil, tk.Cancel(ctx, u, t, reason)
	}); resp != nil {
		return resp
	}
	return respondTicket(r, id, 200)
}

func ReopenTicket(r *web.Request) *web.Response {
	id, ok := pathID(r, "id")
	if !ok {
		return apierr.NotFound()
	}
	if resp := mutate(r, id, func(ctx context.Context, u models.User, t *tk.Ticket) ([]audit.Entry, error) {
		return nil, tk.Reopen(ctx, u, t)
	}); resp != nil {
		return resp
	}
	return respondTicket(r, id, 200)
}

// MergeTicket: POST /api/tickets/{id}/merge {target_id}. Tiket {id} adalah duplikat; target adalah induk.
func MergeTicket(r *web.Request) *web.Response {
	id, ok := pathID(r, "id")
	if !ok {
		return apierr.NotFound()
	}
	in, bad := bind(r)
	if bad != nil {
		return bad
	}
	targetID, present, ok := in.UUID("target_id")
	u := me(r)
	var audits []audit.Entry
	err := db.Transaction(r, func(ctx context.Context) error {
		child, err := tk.LoadForUpdate(ctx, u, id)
		if err != nil {
			return err
		}
		if !tk.IsStaff(u) {
			return tk.ErrForbidden
		}
		if !present || !ok || targetID == nil {
			return tk.Bad("target_id", "required")
		}
		target, err := tk.LoadForUpdate(ctx, u, *targetID)
		if err != nil {
			if f, isF := tk.AsFail(err); isF && f == tk.ErrNotFound {
				return tk.Bad("target_id", "not_found")
			}
			return err
		}
		audits, err = tk.Merge(ctx, u, child, target)
		return err
	})
	if err != nil {
		return tk.Respond(err)
	}
	flush(r, audits)
	v, p, err := ticketView(r, u, id)
	if err != nil {
		return tk.Respond(err)
	}
	tv, _, err := ticketView(r, u, *targetID)
	if err != nil {
		return tk.Respond(err)
	}
	return web.JSON(map[string]any{"ticket": v, "permissions": p, "target": tv})
}

// ---------- Aksi massal (TC-F03-05) ----------

const BulkMax = 100

type bulkResult struct {
	ID    string `json:"id"`
	OK    bool   `json:"ok"`
	Error string `json:"error,omitempty"`
}

// BulkTickets: POST /api/tickets/bulk. Tiap tiket dikerjakan atomik (savepoint sendiri); kegagalan satu tiket
// tidak membatalkan yang lain dan dilaporkan per tiket.
func BulkTickets(r *web.Request) *web.Response {
	u := me(r)
	if !tk.IsStaff(u) {
		return apierr.Forbidden()
	}
	in, bad := bind(r)
	if bad != nil {
		return bad
	}
	idStrs, _, ok := in.Strings("ticket_ids")
	if !ok {
		return apierr.Invalid(map[string]string{"ticket_ids": "invalid"})
	}
	if len(idStrs) == 0 {
		return apierr.Invalid(map[string]string{"ticket_ids": "required"})
	}
	if len(idStrs) > BulkMax {
		return apierr.New(422, "bulk.too_many").WithStatus(422)
	}
	ids, ok := tk.ParseUUIDs(idStrs)
	if !ok {
		return apierr.Invalid(map[string]string{"ticket_ids": "invalid"})
	}
	action, _, _ := in.String("action")
	var op func(ctx context.Context, u models.User, t *tk.Ticket) ([]audit.Entry, error)
	switch action {
	case "assign":
		a, present, ok := in.UUID("assignee_id")
		if !present || !ok {
			return apierr.Invalid(map[string]string{"assignee_id": "invalid"})
		}
		op = func(ctx context.Context, u models.User, t *tk.Ticket) ([]audit.Entry, error) {
			return nil, tk.Assign(ctx, u, t, tk.In{"assignee_id": idOrNil(a)})
		}
	case "status":
		st, _, _ := in.String("status")
		pr, _, _ := in.String("pending_reason")
		op = func(ctx context.Context, u models.User, t *tk.Ticket) ([]audit.Entry, error) {
			return nil, tk.ChangeStatus(ctx, u, t, st, pr, "")
		}
	case "priority":
		p, present, ok := in.Int("priority")
		reason, _, _ := in.String("reason")
		if !present || !ok {
			return apierr.Invalid(map[string]string{"priority": "invalid"})
		}
		op = func(ctx context.Context, u models.User, t *tk.Ticket) ([]audit.Entry, error) {
			return tk.Update(ctx, u, t, tk.In{"priority": float64(p), "priority_reason": reason})
		}
	case "add_tag":
		tag, _, _ := in.String("tag")
		if _, ok := tk.NormalizeTags([]string{tag}); !ok {
			return apierr.Invalid(map[string]string{"tag": "invalid"})
		}
		op = func(ctx context.Context, u models.User, t *tk.Ticket) ([]audit.Entry, error) {
			return nil, tk.AddTag(ctx, u, t, tag)
		}
	default:
		return apierr.Invalid(map[string]string{"action": "invalid"})
	}
	results := make([]bulkResult, 0, len(ids))
	succeeded := 0
	var audits []audit.Entry
	for _, id := range ids {
		var got []audit.Entry
		err := db.Transaction(r, func(ctx context.Context) error {
			t, err := tk.LoadForUpdate(ctx, u, id)
			if err != nil {
				return err
			}
			got, err = op(ctx, u, t)
			return err
		})
		if err != nil {
			code := "error"
			if f, isF := tk.AsFail(err); isF {
				code = f.Code
				if f.Status == 422 {
					for k, v := range f.Fields {
						code = "validation." + k + "." + v
					}
				}
			}
			results = append(results, bulkResult{ID: id.String(), Error: code})
			continue
		}
		succeeded++
		audits = append(audits, got...)
		results = append(results, bulkResult{ID: id.String(), OK: true})
	}
	flush(r, audits)
	audit.Log(r, audit.Entry{Action: "ticket.bulk", ObjectType: "ticket", Meta: map[string]any{"action": action, "requested": len(ids), "succeeded": succeeded}})
	return web.JSON(map[string]any{"results": results, "succeeded": succeeded, "failed": len(ids) - succeeded})
}

func idOrNil(id *uuid.UUID) any {
	if id == nil {
		return nil
	}
	return id.String()
}

// ---------- Komentar ----------

type commentView struct {
	ID            uuid.UUID   `json:"id"`
	TicketID      uuid.UUID   `json:"ticket_id"`
	Kind          string      `json:"kind"`
	Author        eventActor  `json:"author"`
	Body          string      `json:"body"`
	BodyHTML      string      `json:"body_html"`
	CreatedAt     time.Time   `json:"created_at"`
	EditedAt      *time.Time  `json:"edited_at"`
	CanEdit       bool        `json:"can_edit"`
	Retracted     bool        `json:"retracted"`
	RetractReason *string     `json:"retract_reason,omitempty"`
	Mentions      []personRef `json:"mentions,omitempty"`
}

type commentRow struct {
	tk.Comment
	AuthorName string `db:"author_name"`
	AuthorRole string `db:"author_role"`
}

func loadCommentViews(r *web.Request, u models.User, where string, arg string) ([]commentView, error) {
	staff := tk.IsStaff(u)
	q := `SELECT ` + tk.CommentCols + `, a.name AS author_name, a.role AS author_role FROM comments c JOIN users a ON a.id = c.author_id WHERE ` + where
	if !staff {
		q += ` AND c.kind = 'public'`
	}
	rows, err := db.Select[commentRow](r, q+` ORDER BY c.created_at, c.id`, arg)
	if err != nil {
		return nil, err
	}
	now := time.Now()
	if t, ok := dateNow(r); ok {
		now = t
	}
	out := make([]commentView, 0, len(rows))
	for _, c := range rows {
		v := commentView{ID: c.ID, TicketID: c.TicketID, Kind: c.Kind, Author: eventActor{c.AuthorID, c.AuthorName, c.AuthorRole != models.RoleEmployee},
			Body: c.BodyMD, BodyHTML: c.BodyHTML, CreatedAt: c.CreatedAt, EditedAt: c.EditedAt, Retracted: c.RetractedAt != nil,
			CanEdit: c.AuthorID == u.ID && c.RetractedAt == nil && !now.After(c.EditedUntil)}
		if c.RetractedAt != nil {
			v.CanEdit = false
			if staff {
				v.RetractReason = c.RetractReason
			} else {
				v.Body, v.BodyHTML = "", "" // komentar yang ditarik tidak dibuka ke Employee
			}
		}
		if staff && c.Kind == "internal" {
			ms, _ := db.Select[personRef](r, `SELECT u.id, u.name FROM comment_mentions m JOIN users u ON u.id = m.user_id WHERE m.comment_id = ?::uuid ORDER BY u.name`, c.ID.String())
			v.Mentions = ms
		}
		out = append(out, v)
	}
	return out, nil
}

func ListComments(r *web.Request) *web.Response {
	id, ok := pathID(r, "id")
	if !ok {
		return apierr.NotFound()
	}
	u := me(r)
	if _, err := tk.Load(r, u, id); err != nil {
		return tk.Respond(err)
	}
	v, err := loadCommentViews(r, u, `c.ticket_id = ?::uuid`, id.String())
	if err != nil {
		return web.Fail(err)
	}
	return web.JSON(map[string]any{"data": v})
}

func oneComment(r *web.Request, u models.User, id uuid.UUID) (commentView, error) {
	v, err := loadCommentViews(r, u, `c.id = ?::uuid`, id.String())
	if err != nil || len(v) == 0 {
		return commentView{}, err
	}
	return v[0], nil
}

func AddComment(r *web.Request) *web.Response {
	id, ok := pathID(r, "id")
	if !ok {
		return apierr.NotFound()
	}
	in, bad := bind(r)
	if bad != nil {
		return bad
	}
	kind, _, ok := in.String("kind")
	if !ok || kind == "" {
		kind = "public"
	}
	body, _, ok := in.String("body")
	if !ok {
		return apierr.Invalid(map[string]string{"body": "invalid"})
	}
	mentionStrs, _, ok := in.Strings("mentions")
	if !ok {
		return apierr.Invalid(map[string]string{"mentions": "invalid"})
	}
	mentions, ok := tk.ParseUUIDs(mentionStrs)
	if !ok {
		return apierr.Invalid(map[string]string{"mentions": "invalid"})
	}
	u := me(r)
	var cid uuid.UUID
	if resp := mutate(r, id, func(ctx context.Context, u models.User, t *tk.Ticket) ([]audit.Entry, error) {
		var err error
		cid, err = tk.AddComment(ctx, u, t, kind, body, mentions)
		return nil, err
	}); resp != nil {
		return resp
	}
	v, err := oneComment(r, u, cid)
	if err != nil {
		return web.Fail(err)
	}
	return web.JSON(map[string]any{"comment": v}).WithStatus(201)
}

func EditComment(r *web.Request) *web.Response {
	id, ok := pathID(r, "id")
	if !ok {
		return apierr.NotFound()
	}
	in, bad := bind(r)
	if bad != nil {
		return bad
	}
	body, _, ok := in.String("body")
	if !ok {
		return apierr.Invalid(map[string]string{"body": "invalid"})
	}
	u := me(r)
	err := db.Transaction(r, func(ctx context.Context) error {
		c, err := tk.LoadComment(ctx, u, id)
		if err != nil {
			return err
		}
		return tk.EditComment(ctx, u, c, body)
	})
	if err != nil {
		return tk.Respond(err)
	}
	v, err := oneComment(r, u, id)
	if err != nil {
		return web.Fail(err)
	}
	return web.JSON(map[string]any{"comment": v})
}

func RetractComment(r *web.Request) *web.Response {
	id, ok := pathID(r, "id")
	if !ok {
		return apierr.NotFound()
	}
	in, bad := bind(r)
	if bad != nil {
		return bad
	}
	reason, _, _ := in.String("reason")
	u := me(r)
	var audits []audit.Entry
	err := db.Transaction(r, func(ctx context.Context) error {
		c, err := tk.LoadComment(ctx, u, id)
		if err != nil {
			return err
		}
		audits, err = tk.Retract(ctx, u, c, reason)
		return err
	})
	if err != nil {
		return tk.Respond(err)
	}
	flush(r, audits)
	v, err := oneComment(r, u, id)
	if err != nil {
		return web.Fail(err)
	}
	return web.JSON(map[string]any{"comment": v})
}

type revisionRow struct {
	Revision  int       `json:"revision" db:"revision"`
	Body      string    `json:"body" db:"body_md"`
	BodyHTML  string    `json:"body_html" db:"body_html"`
	EditedBy  uuid.UUID `json:"edited_by" db:"edited_by"`
	CreatedAt time.Time `json:"created_at" db:"created_at"`
}

// ListRevisions: staf melihat semua; Employee hanya revisi komentar publik miliknya sendiri.
func ListRevisions(r *web.Request) *web.Response {
	id, ok := pathID(r, "id")
	if !ok {
		return apierr.NotFound()
	}
	u := me(r)
	c, err := tk.LoadComment(r, u, id)
	if err != nil {
		return tk.Respond(err)
	}
	if !tk.IsStaff(u) && c.AuthorID != u.ID {
		return apierr.NotFound()
	}
	rows, err := db.Select[revisionRow](r, `SELECT revision, body_md, body_html, edited_by, created_at FROM comment_revisions WHERE comment_id = ?::uuid ORDER BY revision`, id.String())
	if err != nil {
		return web.Fail(err)
	}
	if rows == nil {
		rows = []revisionRow{}
	}
	return web.JSON(map[string]any{"data": rows})
}

// ---------- Watcher ----------

func ListWatchers(r *web.Request) *web.Response {
	id, ok := pathID(r, "id")
	if !ok {
		return apierr.NotFound()
	}
	u := me(r)
	if _, err := tk.Load(r, u, id); err != nil {
		return tk.Respond(err)
	}
	return web.JSON(map[string]any{"data": watchersOf(r, id, tk.IsStaff(u))})
}

func AddWatcher(r *web.Request) *web.Response {
	id, ok := pathID(r, "id")
	if !ok {
		return apierr.NotFound()
	}
	in, bad := bind(r)
	if bad != nil {
		return bad
	}
	u := me(r)
	resolve := func() *uuid.UUID {
		if t, present, ok := in.UUID("user_id"); present {
			if ok {
				return t
			}
			return nil
		}
		if email, p, ok := in.String("email"); p && ok {
			email = strings.ToLower(strings.TrimSpace(email))
			if s, err := db.SelectOne[string](r, `SELECT id::text FROM users WHERE email = ? AND is_active`, email); err == nil {
				if x, err := uuid.Parse(s); err == nil {
					return &x
				}
			}
		}
		return nil
	}
	target := resolve()
	if !tk.IsStaff(u) {
		// Employee: respons identik untuk akun ada/tidak/staf (tanpa oracle keberadaan email) + batas laju.
		if !rateAllow(watcherHits, u.ID, 20) {
			return apierr.Locked("auth.too_many_attempts", 60)
		}
		if resp := mutate(r, id, func(ctx context.Context, u models.User, t *tk.Ticket) ([]audit.Entry, error) {
			if !t.IsRequester(u) {
				return nil, tk.ErrForbidden
			}
			if target != nil {
				if err := tk.AddWatcher(ctx, u, t, *target); err != nil {
					if f, isF := tk.AsFail(err); !isF || f.Status != 422 {
						return nil, err
					}
				}
			}
			return nil, nil
		}); resp != nil {
			return resp
		}
		return web.JSON(map[string]string{"status": "ok"}).WithStatus(202)
	}
	if target == nil {
		return apierr.Invalid(map[string]string{"user": "invalid"})
	}
	if resp := mutate(r, id, func(ctx context.Context, u models.User, t *tk.Ticket) ([]audit.Entry, error) {
		return nil, tk.AddWatcher(ctx, u, t, *target)
	}); resp != nil {
		return resp
	}
	return web.JSON(map[string]any{"data": watchersOf(r, id, true)}).WithStatus(201)
}

func RemoveWatcher(r *web.Request) *web.Response {
	id, ok := pathID(r, "id")
	uid, ok2 := pathID(r, "user_id")
	if !ok || !ok2 {
		return apierr.NotFound()
	}
	if resp := mutate(r, id, func(ctx context.Context, u models.User, t *tk.Ticket) ([]audit.Entry, error) {
		return nil, tk.RemoveWatcher(ctx, u, t, uid)
	}); resp != nil {
		return resp
	}
	return web.JSON(map[string]any{"data": watchersOf(r, id, tk.IsStaff(me(r)))})
}

// ---------- Relasi ----------

type linkView struct {
	ID     uuid.UUID `json:"id"`
	Type   string    `json:"type"`
	Ticket struct {
		ID     uuid.UUID `json:"id"`
		Number string    `json:"number"`
		Title  string    `json:"title"`
		Status string    `json:"status"`
	} `json:"ticket"`
}

type linkRow struct {
	ID       uuid.UUID `db:"id"`
	TicketID uuid.UUID `db:"ticket_id"`
	Type     string    `db:"type"`
	OID      uuid.UUID `db:"oid"`
	ONumber  string    `db:"onumber"`
	OTitle   string    `db:"otitle"`
	OStatus  string    `db:"ostatus"`
}

func ListLinks(r *web.Request) *web.Response {
	id, ok := pathID(r, "id")
	if !ok {
		return apierr.NotFound()
	}
	u := me(r)
	if _, err := tk.Load(r, u, id); err != nil {
		return tk.Respond(err)
	}
	// Hanya tiket tertaut yang boleh dilihat pemanggil (tidak membocorkan tiket orang lain).
	cond, args := tk.VisibleSQL(u, "o")
	rows, err := db.Select[linkRow](r, `SELECT l.id, l.ticket_id, l.type, o.id AS oid, o.number AS onumber, o.title AS otitle, o.status AS ostatus
		FROM ticket_links l JOIN tickets o ON o.id = CASE WHEN l.ticket_id = ?::uuid THEN l.linked_id ELSE l.ticket_id END
		WHERE (l.ticket_id = ?::uuid OR l.linked_id = ?::uuid) AND `+cond+` ORDER BY l.created_at`,
		append([]any{id.String(), id.String(), id.String()}, args...)...)
	if err != nil {
		return web.Fail(err)
	}
	out := make([]linkView, 0, len(rows))
	for _, l := range rows {
		v := linkView{ID: l.ID}
		self := l.TicketID == id
		switch l.Type {
		case "related":
			v.Type = "related"
		case "parent_of":
			v.Type = map[bool]string{true: "child", false: "parent"}[self]
		case "duplicate_of":
			v.Type = map[bool]string{true: "duplicate_of", false: "duplicated_by"}[self]
		}
		v.Ticket.ID, v.Ticket.Number, v.Ticket.Title, v.Ticket.Status = l.OID, l.ONumber, l.OTitle, l.OStatus
		out = append(out, v)
	}
	return web.JSON(map[string]any{"data": out})
}

func AddLink(r *web.Request) *web.Response {
	id, ok := pathID(r, "id")
	if !ok {
		return apierr.NotFound()
	}
	in, bad := bind(r)
	if bad != nil {
		return bad
	}
	kind, _, _ := in.String("type")
	target, _, ok := in.UUID("target_id")
	if !ok || target == nil {
		return apierr.Invalid(map[string]string{"target_id": "invalid"})
	}
	var lid uuid.UUID
	if resp := mutate(r, id, func(ctx context.Context, u models.User, t *tk.Ticket) ([]audit.Entry, error) {
		var err error
		lid, err = tk.AddLink(ctx, u, t, kind, *target)
		return nil, err
	}); resp != nil {
		return resp
	}
	return web.JSON(map[string]any{"id": lid}).WithStatus(201)
}

func RemoveLink(r *web.Request) *web.Response {
	id, ok := pathID(r, "id")
	lid, ok2 := pathID(r, "link_id")
	if !ok || !ok2 {
		return apierr.NotFound()
	}
	if resp := mutate(r, id, func(ctx context.Context, u models.User, t *tk.Ticket) ([]audit.Entry, error) {
		return nil, tk.RemoveLink(ctx, u, t, lid)
	}); resp != nil {
		return resp
	}
	return web.JSON(map[string]string{"status": "ok"})
}
