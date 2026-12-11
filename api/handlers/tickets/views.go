package tickets

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"regexp"
	"strings"
	"time"

	"github.com/google/uuid"
	"go.laravel.com/date"
	"go.laravel.com/db"
	"go.laravel.com/web"

	"app/internal/apierr"
	tk "app/internal/tickets"
	"app/models"
)

type personRef struct {
	ID   uuid.UUID `json:"id"`
	Name string    `json:"name"`
}
type catRef struct {
	ID     uuid.UUID `json:"id"`
	NameID string    `json:"name_id"`
	NameEN string    `json:"name_en"`
}

// row: satu baris tiket + relasi ringkas (dipakai daftar dan detail).
type row struct {
	ID            uuid.UUID  `db:"id"`
	Number        string     `db:"number"`
	Type          string     `db:"type"`
	Title         string     `db:"title"`
	Status        string     `db:"status"`
	PendingReason *string    `db:"pending_reason"`
	Priority      int        `db:"priority"`
	Impact        int        `db:"impact"`
	Urgency       int        `db:"urgency"`
	CategoryID    *uuid.UUID `db:"category_id"`
	CatNameID     *string    `db:"cat_name_id"`
	CatNameEN     *string    `db:"cat_name_en"`
	RequesterID   uuid.UUID  `db:"requester_id"`
	RequesterName string     `db:"requester_name"`
	AssigneeID    *uuid.UUID `db:"assignee_id"`
	AssigneeName  *string    `db:"assignee_name"`
	TeamID        *uuid.UUID `db:"team_id"`
	TeamName      *string    `db:"team_name"`
	CreatedAt     time.Time  `db:"created_at"`
	UpdatedAt     time.Time  `db:"updated_at"`
	ResolutionDue *time.Time `db:"resolution_due_at"`
	// hanya detail:
	Description     string     `db:"description_md"`
	DescriptionHTML string     `db:"description_html"`
	Location        *string    `db:"location"`
	ResolvedAt      *time.Time `db:"resolved_at"`
	ClosedAt        *time.Time `db:"closed_at"`
	FirstRespondAt  *time.Time `db:"first_responded_at"`
	FirstRespondDue *time.Time `db:"first_response_due_at"`
	SLAPolicyID     *uuid.UUID `db:"sla_policy_id"`
	PrioOverride    bool       `db:"priority_overridden"`
	PrioReason      *string    `db:"priority_reason"`
	MergedIntoID    *uuid.UUID `db:"merged_into_id"`
	CreatedByID     uuid.UUID  `db:"created_by_id"`
}

const rowCols = `t.id, t.number, t.type, t.title, t.status, t.pending_reason, t.priority, t.impact, t.urgency, t.category_id,
	c.name_id AS cat_name_id, c.name_en AS cat_name_en, t.requester_id, rq.name AS requester_name, t.assignee_id, asg.name AS assignee_name,
	t.team_id, tm.name AS team_name, t.created_at, t.updated_at, t.resolution_due_at,
	t.description_md, t.description_html, t.location, t.resolved_at, t.closed_at, t.first_responded_at, t.first_response_due_at,
	t.sla_policy_id, t.priority_overridden, t.priority_reason, t.merged_into_id, t.created_by_id`

const rowJoins = ` FROM tickets t JOIN users rq ON rq.id = t.requester_id LEFT JOIN users asg ON asg.id = t.assignee_id
	LEFT JOIN categories c ON c.id = t.category_id LEFT JOIN teams tm ON tm.id = t.team_id`

type summary struct {
	ID            uuid.UUID  `json:"id"`
	Number        string     `json:"number"`
	Type          string     `json:"type"`
	Title         string     `json:"title"`
	Status        string     `json:"status"`
	PendingReason *string    `json:"pending_reason"`
	Priority      int        `json:"priority"`
	Impact        int        `json:"impact"`
	Urgency       int        `json:"urgency"`
	Category      *catRef    `json:"category"`
	Requester     personRef  `json:"requester"`
	Assignee      *personRef `json:"assignee"`
	CreatedAt     time.Time  `json:"created_at"`
	UpdatedAt     time.Time  `json:"updated_at"`
}

// summaryStaff menambah data yang tidak boleh sampai ke Employee (tim, tag, jatuh tempo SLA).
type summaryStaff struct {
	summary
	Team          *personRef `json:"team"`
	Tags          []string   `json:"tags"`
	ResolutionDue *time.Time `json:"resolution_due_at"`
}

func baseSummary(x row) summary {
	s := summary{ID: x.ID, Number: x.Number, Type: x.Type, Title: x.Title, Status: x.Status, PendingReason: x.PendingReason,
		Priority: x.Priority, Impact: x.Impact, Urgency: x.Urgency, Requester: personRef{x.RequesterID, x.RequesterName},
		CreatedAt: x.CreatedAt, UpdatedAt: x.UpdatedAt}
	if x.CategoryID != nil && x.CatNameID != nil && x.CatNameEN != nil {
		s.Category = &catRef{*x.CategoryID, *x.CatNameID, *x.CatNameEN}
	}
	if x.AssigneeID != nil && x.AssigneeName != nil {
		s.Assignee = &personRef{*x.AssigneeID, *x.AssigneeName}
	}
	return s
}

func staffExtras(x row, tags []string) (*personRef, []string, *time.Time) {
	var team *personRef
	if x.TeamID != nil && x.TeamName != nil {
		team = &personRef{*x.TeamID, *x.TeamName}
	}
	if tags == nil {
		tags = []string{}
	}
	return team, tags, x.ResolutionDue
}

func tagsFor(ctx context.Context, ids []uuid.UUID) map[uuid.UUID][]string {
	out := map[uuid.UUID][]string{}
	if len(ids) == 0 {
		return out
	}
	type tr struct {
		TicketID uuid.UUID `db:"ticket_id"`
		Name     string    `db:"name"`
	}
	rows, err := db.Select[tr](ctx, `SELECT tt.ticket_id, g.name FROM ticket_tags tt JOIN tags g ON g.id = tt.tag_id WHERE tt.ticket_id = ANY(?::uuid[]) ORDER BY g.name`, uuidArray(ids))
	if err == nil {
		for _, x := range rows {
			out[x.TicketID] = append(out[x.TicketID], x.Name)
		}
	}
	return out
}

// ---------- Detail ----------

type watcherView struct {
	UserID uuid.UUID `json:"user_id" db:"user_id"`
	Name   string    `json:"name" db:"name"`
	Email  string    `json:"email,omitempty" db:"email"`
	Staff  bool      `json:"is_staff" db:"is_staff"`
}

type detailEmployee struct {
	summary
	Description     string        `json:"description"`
	DescriptionHTML string        `json:"description_html"`
	Location        *string       `json:"location"`
	Watchers        []watcherView `json:"watchers"`
	ResolvedAt      *time.Time    `json:"resolved_at"`
	ClosedAt        *time.Time    `json:"closed_at"`
	CanReopenUntil  *time.Time    `json:"can_reopen_until"`
	MergedIntoID    *uuid.UUID    `json:"merged_into_id"`
}

type detailStaff struct {
	detailEmployee
	Team             *personRef    `json:"team"`
	Tags             []string      `json:"tags"`
	SLAPolicyID      *uuid.UUID    `json:"sla_policy_id"`
	FirstRespondDue  *time.Time    `json:"first_response_due_at"`
	ResolutionDue    *time.Time    `json:"resolution_due_at"`
	FirstRespondedAt *time.Time    `json:"first_responded_at"`
	PrioOverridden   bool          `json:"priority_overridden"`
	PriorityReason   *string       `json:"priority_reason"`
	TotalMinutes     int64         `json:"total_minutes"`
	LinksCount       int64         `json:"links_count"`
	CreatedByID      uuid.UUID     `json:"created_by_id"`
}

type permissions struct {
	CanCommentPublic   bool `json:"can_comment_public"`
	CanCommentInternal bool `json:"can_comment_internal"`
	CanChangeStatus    bool `json:"can_change_status"`
	CanAssign          bool `json:"can_assign"`
	CanChangeTeam      bool `json:"can_change_team"`
	CanCancel          bool `json:"can_cancel"`
	CanReopen          bool `json:"can_reopen"`
	CanEdit            bool `json:"can_edit"`
	CanManageWatchers  bool `json:"can_manage_watchers"`
	CanMerge           bool `json:"can_merge"`
}

func watchersOf(ctx context.Context, ticketID uuid.UUID, staffView bool) []watcherView {
	q := `SELECT w.user_id, u.name, u.email, (u.role <> 'employee') AS is_staff FROM ticket_watchers w JOIN users u ON u.id = w.user_id WHERE w.ticket_id = ?::uuid`
	if !staffView {
		q += ` AND u.role = 'employee'` // watcher internal (staf) tidak pernah sampai ke Employee
	}
	ws, err := db.Select[watcherView](ctx, q+` ORDER BY lower(u.name)`, ticketID.String())
	if err != nil || ws == nil {
		return []watcherView{}
	}
	if !staffView {
		for i := range ws {
			ws[i].Email = ""
		}
	}
	return ws
}

func perms(ctx context.Context, u models.User, x row) permissions {
	staff := tk.IsStaff(u)
	isReq := x.RequesterID == u.ID
	active := tk.IsActive(x.Status)
	p := permissions{
		CanCommentInternal: staff,
		CanCommentPublic:   staff || (isReq && x.Status != "closed" && x.Status != "cancelled"),
		CanChangeStatus:    staff && x.MergedIntoID == nil && tk.IsActive(x.Status) || (staff && x.Status == "resolved") || (!staff && isReq && x.Status == "resolved"),
		CanAssign:          staff && active,
		CanChangeTeam:      tk.IsLead(u) && active,
		CanCancel:          isReq && x.Status == "new",
		CanEdit:            staff || (isReq && x.Status == "new"),
		CanManageWatchers:  staff || isReq,
		CanMerge:           staff && active && x.MergedIntoID == nil,
	}
	if (isReq || staff) && (x.Status == "resolved" || x.Status == "closed") && x.MergedIntoID == nil {
		ref := x.ResolvedAt
		if x.Status == "closed" {
			ref = x.ClosedAt
		}
		if ref != nil && date.Now(ctx).Sub(*ref) <= time.Duration(tk.SettingInt(ctx, "ticket.reopen_days", 7))*24*time.Hour {
			p.CanReopen = true
		}
	}
	return p
}

// ticketView menyerialisasi detail sesuai peran (struktur berbeda untuk Employee vs staf, bukan filter di UI).
func ticketView(r *web.Request, u models.User, id uuid.UUID) (any, permissions, error) {
	cond, args := tk.VisibleSQL(u, "t")
	x, err := db.SelectOne[row](r, `SELECT `+rowCols+rowJoins+` WHERE t.id = ?::uuid AND `+cond, append([]any{id.String()}, args...)...)
	if err != nil {
		if isNotFound(err) {
			return nil, permissions{}, tk.ErrNotFound
		}
		return nil, permissions{}, err
	}
	staff := tk.IsStaff(u)
	emp := detailEmployee{summary: baseSummary(x), Description: x.Description, DescriptionHTML: x.DescriptionHTML, Location: x.Location,
		Watchers: watchersOf(r, x.ID, staff), ResolvedAt: x.ResolvedAt, ClosedAt: x.ClosedAt, MergedIntoID: x.MergedIntoID}
	ref := x.ResolvedAt
	if x.Status == "closed" {
		ref = x.ClosedAt
	}
	if ref != nil && (x.Status == "resolved" || x.Status == "closed") {
		until := ref.Add(time.Duration(tk.SettingInt(r, "ticket.reopen_days", 7)) * 24 * time.Hour)
		emp.CanReopenUntil = &until
	}
	p := perms(r, u, x)
	if !staff {
		return emp, p, nil
	}
	team, tags, due := staffExtras(x, tagsFor(r, []uuid.UUID{x.ID})[x.ID])
	mins, _ := db.SelectOne[int64](r, `SELECT COALESCE(sum(minutes), 0) FROM time_entries WHERE ticket_id = ?::uuid`, x.ID.String())
	links, _ := db.SelectOne[int64](r, `SELECT count(*) FROM ticket_links WHERE ticket_id = ?::uuid OR linked_id = ?::uuid`, x.ID.String(), x.ID.String())
	st := detailStaff{detailEmployee: emp, Team: team, Tags: tags, SLAPolicyID: x.SLAPolicyID, FirstRespondDue: x.FirstRespondDue,
		ResolutionDue: due, FirstRespondedAt: x.FirstRespondAt, PrioOverridden: x.PrioOverride, PriorityReason: x.PrioReason,
		TotalMinutes: mins, LinksCount: links, CreatedByID: x.CreatedByID}
	return st, p, nil
}

// GetTicket: GET /api/tickets/{id}
func GetTicket(r *web.Request) *web.Response {
	id, ok := pathID(r, "id")
	if !ok {
		return apierr.NotFound()
	}
	u := me(r)
	v, p, err := ticketView(r, u, id)
	if err != nil {
		return tk.Respond(err)
	}
	return web.JSON(map[string]any{"ticket": v, "permissions": p})
}

// ---------- Daftar & pencarian ----------

var (
	wordRe   = regexp.MustCompile(`[\p{L}\p{N}]+`)
	sortCols = map[string]string{"created_at": "t.created_at", "updated_at": "t.updated_at", "priority": "t.priority", "number": "t.number", "status": "t.status"}
)

// tsQuery: tiap kata menjadi prefix (`kata:*`) digabung AND; hanya huruf/angka sehingga tidak ada injeksi operator tsquery.
func tsQuery(q string) string {
	ws := wordRe.FindAllString(strings.ToLower(q), 12)
	for i, w := range ws {
		ws[i] = w + ":*"
	}
	return strings.Join(ws, " & ")
}

type listFilter struct {
	where []string
	args  []any
}

func (f *listFilter) add(cond string, args ...any) {
	f.where = append(f.where, cond)
	f.args = append(f.args, args...)
}

func csv(s string) []string {
	var out []string
	for _, p := range strings.Split(s, ",") {
		if p = strings.TrimSpace(p); p != "" {
			out = append(out, p)
		}
	}
	return out
}

// BuildFilter mengubah query string (atau filter saved view) menjadi kondisi SQL. Dipakai bersama oleh daftar.
func buildFilter(ctx context.Context, u models.User, get func(string) string) (*listFilter, *web.Response) {
	f := &listFilter{}
	staff := tk.IsStaff(u)
	vis, vargs := tk.VisibleSQL(u, "t")
	f.add(vis, vargs...)
	if q := strings.TrimSpace(get("q")); q != "" {
		cond := `t.search_vector @@ to_tsquery('simple', ?)`
		if staff {
			cond = `(t.search_vector @@ to_tsquery('simple', ?) OR t.search_internal @@ to_tsquery('simple', ?))`
		}
		ts := tsQuery(q)
		like := `t.number ILIKE ? ESCAPE '\'`
		likeArg := likeEscape(q) + "%"
		switch {
		case ts == "":
			f.add(like, likeArg)
		case staff:
			f.add("("+cond+" OR "+like+")", ts, ts, likeArg)
		default:
			f.add("("+cond+" OR "+like+")", ts, likeArg)
		}
	}
	if s := csv(get("status")); len(s) > 0 {
		for i := range s {
			s[i] = tk.NormalizeStatus(s[i])
			if !tk.ValidStatus(s[i]) {
				return nil, apierr.Invalid(map[string]string{"status": "invalid"})
			}
		}
		f.add(`t.status = ANY(?::text[])`, "{"+strings.Join(s, ",")+"}")
	}
	if s := csv(get("priority")); len(s) > 0 {
		for _, p := range s {
			if p < "1" || p > "4" || len(p) != 1 {
				return nil, apierr.Invalid(map[string]string{"priority": "invalid"})
			}
		}
		f.add(`t.priority = ANY(?::int[])`, "{"+strings.Join(s, ",")+"}")
	}
	if v := get("type"); v != "" {
		f.add(`t.type = ?`, v)
	}
	for _, k := range []string{"team_id", "category_id", "requester_id"} {
		v := get(k)
		if v == "" || (k == "requester_id" && !staff) {
			continue
		}
		id, err := uuid.Parse(v)
		if err != nil {
			return nil, apierr.Invalid(map[string]string{k: "invalid"})
		}
		switch k {
		case "category_id":
			f.add(`(t.category_id = ?::uuid OR t.category_id IN (SELECT id FROM categories WHERE parent_id = ?::uuid))`, id.String(), id.String())
		default:
			f.add(`t.`+k+` = ?::uuid`, id.String())
		}
	}
	switch v := get("assignee_id"); v {
	case "":
	case "none":
		f.add(`t.assignee_id IS NULL`)
	case "me":
		f.add(`t.assignee_id = ?::uuid`, u.ID.String())
	default:
		id, err := uuid.Parse(v)
		if err != nil {
			return nil, apierr.Invalid(map[string]string{"assignee_id": "invalid"})
		}
		f.add(`t.assignee_id = ?::uuid`, id.String())
	}
	if staff {
		if tag := strings.ToLower(strings.TrimSpace(get("tag"))); tag != "" {
			f.add(`EXISTS (SELECT 1 FROM ticket_tags tt JOIN tags g ON g.id = tt.tag_id WHERE tt.ticket_id = t.id AND g.name = ?)`, tag)
		}
		now := date.Now(ctx)
		switch get("sla") { // jatuh tempo diisi di P-03; sampai itu filter ini tidak menemukan apa pun
		case "breached":
			f.add(`t.status IN ('new','open','pending') AND t.resolution_due_at < ?`, now)
		case "at_risk":
			f.add(`t.status IN ('new','open','pending') AND t.resolution_due_at >= ? AND t.resolution_due_at < ?`, now, now.Add(time.Hour))
		case "ok":
			f.add(`(t.resolution_due_at IS NULL OR t.resolution_due_at >= ?)`, now)
		}
	}
	for _, p := range [][2]string{{"created_from", "t.created_at >= ?"}, {"created_to", "t.created_at <= ?"}, {"updated_from", "t.updated_at >= ?"}, {"updated_to", "t.updated_at <= ?"}} {
		if v := get(p[0]); v != "" {
			ts, err := time.Parse(time.RFC3339, v)
			if err != nil {
				return nil, apierr.Invalid(map[string]string{p[0]: "invalid"})
			}
			f.add(p[1], ts)
		}
	}
	if get("mine") == "1" {
		f.add(`t.requester_id = ?::uuid`, u.ID.String())
	}
	if get("watching") == "1" {
		f.add(`EXISTS (SELECT 1 FROM ticket_watchers w2 WHERE w2.ticket_id = t.id AND w2.user_id = ?::uuid)`, u.ID.String())
	}
	return f, nil
}

type cursorToken struct {
	V  time.Time `json:"v"`
	ID string    `json:"id"`
}

// ListTickets: GET /api/tickets
func ListTickets(r *web.Request) *web.Response {
	u := me(r)
	q := r.URL.Query()
	f, bad := buildFilter(r, u, q.Get)
	if bad != nil {
		return bad
	}
	sortKey := q.Get("sort")
	if sortKey == "" {
		sortKey = "created_at"
	}
	col, ok := sortCols[sortKey]
	if !ok {
		return apierr.New(400, "bad_request")
	}
	dir := strings.ToLower(q.Get("dir"))
	if dir == "" {
		dir = "desc"
	}
	if dir != "asc" && dir != "desc" {
		return apierr.New(400, "bad_request")
	}
	page, per := paging(r)
	_, cursorMode := q["cursor"]
	where := append([]string{}, f.where...)
	args := append([]any{}, f.args...)
	if cursorMode {
		if sortKey != "created_at" && sortKey != "updated_at" {
			return apierr.New(400, "cursor.unsupported_sort")
		}
		if c := q.Get("cursor"); c != "" {
			raw, err := base64.RawURLEncoding.DecodeString(c)
			var tok cursorToken
			if err != nil || json.Unmarshal(raw, &tok) != nil {
				return apierr.New(400, "cursor.invalid")
			}
			if _, err := uuid.Parse(tok.ID); err != nil {
				return apierr.New(400, "cursor.invalid")
			}
			op := "<"
			if dir == "asc" {
				op = ">"
			}
			where = append(where, `(`+col+`, t.id) `+op+` (?::timestamptz, ?::uuid)`)
			args = append(args, tok.V, tok.ID)
		}
	}
	cond := strings.Join(wrap(where), " AND ")
	order := ` ORDER BY ` + col + ` ` + dir + `, t.id ` + dir
	var total int64
	var rows []row
	var err error
	if cursorMode {
		rows, err = db.Select[row](r, `SELECT `+rowCols+rowJoins+` WHERE `+cond+order+` LIMIT ?`, append(args, per+1)...)
	} else {
		if total, err = db.SelectOne[int64](r, `SELECT count(*) FROM tickets t WHERE `+cond, args...); err != nil {
			return web.Fail(err)
		}
		rows, err = db.Select[row](r, `SELECT `+rowCols+rowJoins+` WHERE `+cond+order+` LIMIT ? OFFSET ?`, append(args, per, (page-1)*per)...)
	}
	if err != nil {
		return web.Fail(err)
	}
	meta := map[string]any{"per_page": per}
	if cursorMode {
		if len(rows) > per {
			rows = rows[:per]
			last := rows[len(rows)-1]
			ts := last.CreatedAt
			if sortKey == "updated_at" {
				ts = last.UpdatedAt
			}
			b, _ := json.Marshal(cursorToken{ts, last.ID.String()})
			meta["next_cursor"] = base64.RawURLEncoding.EncodeToString(b)
		} else {
			meta["next_cursor"] = nil
		}
	} else {
		meta["page"], meta["total"] = page, total
	}
	out := make([]any, 0, len(rows))
	if tk.IsStaff(u) {
		ids := make([]uuid.UUID, len(rows))
		for i, x := range rows {
			ids[i] = x.ID
		}
		tags := tagsFor(r, ids)
		for _, x := range rows {
			team, tg, due := staffExtras(x, tags[x.ID])
			out = append(out, summaryStaff{baseSummary(x), team, tg, due})
		}
	} else {
		for _, x := range rows {
			out = append(out, baseSummary(x))
		}
	}
	return web.JSON(map[string]any{"data": out, "meta": meta})
}

func wrap(conds []string) []string {
	out := make([]string, len(conds))
	for i, c := range conds {
		out[i] = "(" + c + ")"
	}
	return out
}

// ---------- Linimasa ----------

type eventActor struct {
	ID      uuid.UUID `json:"id"`
	Name    string    `json:"name"`
	IsStaff bool      `json:"is_staff"`
}

type eventRow struct {
	ID        int64           `db:"id"`
	Type      string          `db:"type"`
	ActorID   *uuid.UUID      `db:"actor_id"`
	ActorName *string         `db:"actor_name"`
	ActorRole *string         `db:"actor_role"`
	Old       *string         `db:"old_value"`
	New       *string         `db:"new_value"`
	Meta      *string         `db:"meta"`
	CreatedAt time.Time       `db:"created_at"`
}

// Timeline: GET /api/tickets/{id}/timeline. Employee hanya event publik, tanpa meta (alasan/catatan internal).
func Timeline(r *web.Request) *web.Response {
	id, ok := pathID(r, "id")
	if !ok {
		return apierr.NotFound()
	}
	u := me(r)
	if _, err := tk.Load(r, u, id); err != nil {
		return tk.Respond(err)
	}
	staff := tk.IsStaff(u)
	q := `SELECT e.id, e.type, e.actor_id, a.name AS actor_name, a.role AS actor_role, e.old_value::text AS old_value, e.new_value::text AS new_value, e.meta::text AS meta, e.created_at
		FROM ticket_events e LEFT JOIN users a ON a.id = e.actor_id WHERE e.ticket_id = ?::uuid`
	if !staff {
		q += ` AND e.visibility = 'public'`
	}
	rows, err := db.Select[eventRow](r, q+` ORDER BY e.id`, id.String())
	if err != nil {
		return web.Fail(err)
	}
	out := make([]map[string]any, 0, len(rows))
	for _, e := range rows {
		m := map[string]any{"id": e.ID, "type": e.Type, "old_value": raw(e.Old), "new_value": raw(e.New), "created_at": e.CreatedAt, "actor": nil}
		if e.ActorID != nil && e.ActorName != nil {
			m["actor"] = eventActor{*e.ActorID, *e.ActorName, e.ActorRole != nil && *e.ActorRole != models.RoleEmployee}
		}
		if staff {
			m["meta"] = raw(e.Meta)
		}
		out = append(out, m)
	}
	return web.JSON(map[string]any{"data": out})
}

func raw(s *string) any {
	if s == nil || *s == "null" {
		return nil
	}
	return json.RawMessage(*s)
}
