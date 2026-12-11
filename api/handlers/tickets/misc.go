package tickets

import (
	"context"
	"encoding/json"
	"math"
	"regexp"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/google/uuid"
	"go.laravel.com/date"
	"go.laravel.com/db"
	"go.laravel.com/web"

	"app/internal/apierr"
	"app/internal/audit"
	tk "app/internal/tickets"
	"app/models"
)

func staffOnly(r *web.Request) (models.User, *web.Response) {
	u := me(r)
	if !tk.IsStaff(u) {
		return u, apierr.Forbidden()
	}
	return u, nil
}

// ---------- Konfigurasi ----------

func TicketConfig(r *web.Request) *web.Response {
	return web.JSON(map[string]any{
		"priority_matrix":      tk.LoadMatrix(r),
		"reopen_days":          tk.SettingInt(r, "ticket.reopen_days", 7),
		"comment_edit_minutes": tk.SettingInt(r, "comment.edit_minutes", 5),
		"bulk_max":             BulkMax,
		"types":                []string{"incident", "request", "question"},
		"statuses":             tk.Statuses,
	})
}

func GetPriorityMatrix(r *web.Request) *web.Response {
	return web.JSON(map[string]any{"matrix": tk.LoadMatrix(r)})
}

func PutPriorityMatrix(r *web.Request) *web.Response {
	in, bad := bind(r)
	if bad != nil {
		return bad
	}
	rows, ok := in["matrix"].([]any)
	var m tk.Matrix
	if !ok || len(rows) != 3 {
		return apierr.Invalid(map[string]string{"matrix": "invalid"})
	}
	for i, row := range rows {
		cells, ok := row.([]any)
		if !ok || len(cells) != 3 {
			return apierr.Invalid(map[string]string{"matrix": "invalid"})
		}
		for j, c := range cells {
			f, ok := c.(float64)
			if !ok || f != math.Trunc(f) || f < 1 || f > 4 {
				return apierr.Invalid(map[string]string{"matrix": "invalid"})
			}
			m[i][j] = int(f)
		}
	}
	old := tk.LoadMatrix(r)
	if err := tk.SaveMatrix(r, m); err != nil {
		return web.Fail(err)
	}
	audit.Log(r, audit.Entry{Action: audit.PriorityMatrixChanged, ObjectType: "setting", ObjectID: "ticket.priority_matrix", Meta: map[string]any{"from": old, "to": m}})
	return web.JSON(map[string]any{"matrix": m})
}

// ---------- Kategori & tag ----------

type catNode struct {
	ID            uuid.UUID  `json:"id" db:"id"`
	ParentID      *uuid.UUID `json:"parent_id" db:"parent_id"`
	NameID        string     `json:"name_id" db:"name_id"`
	NameEN        string     `json:"name_en" db:"name_en"`
	DefaultTeamID *uuid.UUID `json:"default_team_id" db:"default_team_id"`
	IsActive      bool       `json:"is_active" db:"is_active"`
	SortOrder     int        `json:"sort_order" db:"sort_order"`
	Children      []*catNode `json:"children" db:"-"`
}

func ListCategories(r *web.Request) *web.Response {
	u := me(r)
	q := `SELECT id, parent_id, name_id, name_en, default_team_id, is_active, sort_order FROM categories`
	if !(u.Role == models.RoleAdmin && r.URL.Query().Get("all") == "1") {
		q += ` WHERE is_active`
	}
	rows, err := db.Select[catNode](r, q+` ORDER BY sort_order, lower(name_id)`)
	if err != nil {
		return web.Fail(err)
	}
	byID := map[uuid.UUID]*catNode{}
	for i := range rows {
		rows[i].Children = []*catNode{}
		byID[rows[i].ID] = &rows[i]
	}
	roots := []*catNode{}
	for i := range rows {
		n := &rows[i]
		if n.ParentID != nil && byID[*n.ParentID] != nil {
			byID[*n.ParentID].Children = append(byID[*n.ParentID].Children, n)
		} else if n.ParentID == nil {
			roots = append(roots, n)
		}
	}
	if u.Role != models.RoleAdmin { // detail tim default hanya untuk staf
		for i := range rows {
			if !tk.IsStaff(u) {
				rows[i].DefaultTeamID = nil
			}
		}
	}
	return web.JSON(map[string]any{"data": roots})
}

func validCatInput(r *web.Request, in tk.In, creating bool) (map[string]string, *uuid.UUID, *uuid.UUID) {
	bad := map[string]string{}
	for _, k := range []string{"name_id", "name_en"} {
		v, present, ok := in.String(k)
		v = strings.TrimSpace(v)
		if (creating || present) && (!ok || v == "") {
			bad[k] = "required"
		} else if utf8.RuneCountInString(v) > 100 {
			bad[k] = "too_long"
		}
	}
	var parent, team *uuid.UUID
	if creating {
		p, present, ok := in.UUID("parent_id")
		if present && (!ok || p == nil) {
			bad["parent_id"] = "invalid"
		} else if p != nil {
			// Hanya dua tingkat: induk harus kategori tingkat atas yang ada.
			n, err := db.SelectOne[int64](r, `SELECT count(*) FROM categories WHERE id = ?::uuid AND parent_id IS NULL`, p.String())
			if err != nil || n == 0 {
				bad["parent_id"] = "invalid"
			}
			parent = p
		}
	}
	if tm, present, ok := in.UUID("default_team_id"); present {
		if !ok {
			bad["default_team_id"] = "invalid"
		} else if tm != nil {
			n, err := db.SelectOne[int64](r, `SELECT count(*) FROM teams WHERE id = ?::uuid`, tm.String())
			if err != nil || n == 0 {
				bad["default_team_id"] = "invalid"
			}
			team = tm
		}
	}
	return bad, parent, team
}

func CreateCategory(r *web.Request) *web.Response {
	in, bad := bind(r)
	if bad != nil {
		return bad
	}
	fields, parent, team := validCatInput(r, in, true)
	if len(fields) > 0 {
		return apierr.Invalid(fields)
	}
	nameID, _, _ := in.String("name_id")
	nameEN, _, _ := in.String("name_en")
	id := uuid.Must(uuid.NewV7())
	if _, err := db.Exec(r, `INSERT INTO categories (id, parent_id, name_id, name_en, default_team_id) VALUES (?::uuid, ?::uuid, ?, ?, ?::uuid)`,
		id.String(), nidp(parent), strings.TrimSpace(nameID), strings.TrimSpace(nameEN), nidp(team)); err != nil {
		return web.Fail(err)
	}
	audit.Log(r, audit.Entry{Action: audit.CategoryChanged, ObjectType: "category", ObjectID: id.String(), Meta: map[string]any{"op": "created"}})
	return web.JSON(map[string]any{"id": id}).WithStatus(201)
}

func UpdateCategory(r *web.Request) *web.Response {
	id, ok := pathID(r, "id")
	if !ok {
		return apierr.NotFound()
	}
	in, bad := bind(r)
	if bad != nil {
		return bad
	}
	if n, err := db.SelectOne[int64](r, `SELECT count(*) FROM categories WHERE id = ?::uuid`, id.String()); err != nil || n == 0 {
		return apierr.NotFound()
	}
	fields, _, team := validCatInput(r, in, false)
	if len(fields) > 0 {
		return apierr.Invalid(fields)
	}
	sets, args := []string{"updated_at = now()"}, []any{}
	for _, k := range []string{"name_id", "name_en"} {
		if v, present, _ := in.String(k); present {
			sets, args = append(sets, k+" = ?"), append(args, strings.TrimSpace(v))
		}
	}
	if in.Has("default_team_id") {
		sets, args = append(sets, "default_team_id = ?::uuid"), append(args, nidp(team))
	}
	if v, ok := in["is_active"].(bool); ok {
		sets, args = append(sets, "is_active = ?"), append(args, v)
	}
	if n, present, ok := in.Int("sort_order"); present && ok {
		sets, args = append(sets, "sort_order = ?"), append(args, n)
	}
	args = append(args, id.String())
	err := db.Transaction(r, func(ctx context.Context) error {
		if _, err := db.Exec(ctx, `UPDATE categories SET `+strings.Join(sets, ", ")+` WHERE id = ?::uuid`, args...); err != nil {
			return err
		}
		if v, ok := in["is_active"].(bool); ok && !v { // menonaktifkan induk menonaktifkan anaknya
			_, err := db.Exec(ctx, `UPDATE categories SET is_active = false, updated_at = now() WHERE parent_id = ?::uuid`, id.String())
			return err
		}
		return nil
	})
	if err != nil {
		return web.Fail(err)
	}
	audit.Log(r, audit.Entry{Action: audit.CategoryChanged, ObjectType: "category", ObjectID: id.String(), Meta: map[string]any{"op": "updated"}})
	return web.JSON(map[string]string{"status": "ok"})
}

func nidp(u *uuid.UUID) any {
	if u == nil {
		return nil
	}
	return u.String()
}

func ListTags(r *web.Request) *web.Response {
	if _, bad := staffOnly(r); bad != nil {
		return bad
	}
	q := strings.ToLower(strings.TrimSpace(r.URL.Query().Get("q")))
	rows, err := db.Select[string](r, `SELECT name FROM tags WHERE name LIKE ? ESCAPE '\' ORDER BY name LIMIT 50`, likeEscape(q)+"%")
	if err != nil {
		return web.Fail(err)
	}
	if rows == nil {
		rows = []string{}
	}
	return web.JSON(map[string]any{"data": rows})
}

// ---------- Time tracking (FR-27) ----------

type timeRow struct {
	ID        uuid.UUID `json:"id" db:"id"`
	TicketID  uuid.UUID `json:"ticket_id" db:"ticket_id"`
	UserID    uuid.UUID `json:"user_id" db:"user_id"`
	UserName  string    `json:"user_name" db:"user_name"`
	Minutes   int       `json:"minutes" db:"minutes"`
	Note      *string   `json:"note" db:"note"`
	SpentOn   string    `json:"spent_on" db:"spent_on"`
	Source    string    `json:"source" db:"source"`
	CreatedAt time.Time `json:"created_at" db:"created_at"`
}

const timeCols = `e.id, e.ticket_id, e.user_id, u.name AS user_name, e.minutes, e.note, to_char(e.spent_on, 'YYYY-MM-DD') AS spent_on, e.source, e.created_at`

func ListTime(r *web.Request) *web.Response {
	u, bad := staffOnly(r)
	if bad != nil {
		return bad
	}
	id, ok := pathID(r, "id")
	if !ok {
		return apierr.NotFound()
	}
	if _, err := tk.Load(r, u, id); err != nil {
		return tk.Respond(err)
	}
	rows, err := db.Select[timeRow](r, `SELECT `+timeCols+` FROM time_entries e JOIN users u ON u.id = e.user_id WHERE e.ticket_id = ?::uuid ORDER BY e.created_at`, id.String())
	if err != nil {
		return web.Fail(err)
	}
	total := 0
	for _, x := range rows {
		total += x.Minutes
	}
	if rows == nil {
		rows = []timeRow{}
	}
	return web.JSON(map[string]any{"data": rows, "total_minutes": total})
}

var dateRe = regexp.MustCompile(`^\d{4}-\d{2}-\d{2}$`)

func parseSpentOn(in tk.In, def time.Time) (string, bool) {
	v, present, ok := in.String("spent_on")
	if !present || v == "" {
		return def.In(time.FixedZone("WIB", 7*3600)).Format("2006-01-02"), true
	}
	if !ok || !dateRe.MatchString(v) {
		return "", false
	}
	d, err := time.Parse("2006-01-02", v)
	if err != nil {
		return "", false
	}
	today, _ := time.Parse("2006-01-02", def.In(time.FixedZone("WIB", 7*3600)).Format("2006-01-02"))
	if d.After(today) || d.Before(today.AddDate(-1, 0, 0)) { // masa depan / lebih dari 1 tahun lalu
		return "", false
	}
	return v, true
}

func AddTime(r *web.Request) *web.Response {
	u, bad := staffOnly(r)
	if bad != nil {
		return bad
	}
	id, ok := pathID(r, "id")
	if !ok {
		return apierr.NotFound()
	}
	in, bad := bind(r)
	if bad != nil {
		return bad
	}
	mins, _, okm := in.Int("minutes")
	note, _, _ := in.String("note")
	spent, oks := parseSpentOn(in, date.Now(r))
	fields := map[string]string{}
	if !okm || mins < 1 || mins > 1440 {
		fields["minutes"] = "invalid"
	}
	if !oks {
		fields["spent_on"] = "invalid"
	}
	if utf8.RuneCountInString(note) > 500 {
		fields["note"] = "too_long"
	}
	var eid uuid.UUID
	if len(fields) == 0 {
		err := db.Transaction(r, func(ctx context.Context) error {
			t, err := tk.Load(ctx, u, id)
			if err != nil {
				return err
			}
			eid, err = insertTime(ctx, u, t.ID, mins, note, spent, "manual")
			return err
		})
		if err != nil {
			return tk.Respond(err)
		}
	} else {
		if _, err := tk.Load(r, u, id); err != nil {
			return tk.Respond(err)
		}
		return apierr.Invalid(fields)
	}
	e, _ := db.SelectOne[timeRow](r, `SELECT `+timeCols+` FROM time_entries e JOIN users u ON u.id = e.user_id WHERE e.id = ?::uuid`, eid.String())
	return web.JSON(map[string]any{"entry": e}).WithStatus(201)
}

func insertTime(ctx context.Context, u models.User, ticketID uuid.UUID, mins int, note, spent, source string) (uuid.UUID, error) {
	id := uuid.Must(uuid.NewV7())
	var n any
	if s := strings.TrimSpace(note); s != "" {
		n = s
	}
	now := date.Now(ctx)
	if _, err := db.Exec(ctx, `INSERT INTO time_entries (id, ticket_id, user_id, minutes, note, spent_on, source, created_at, updated_at) VALUES (?::uuid, ?::uuid, ?::uuid, ?, ?, ?::date, ?, ?, ?)`,
		id.String(), ticketID.String(), u.ID.String(), mins, n, spent, source, now, now); err != nil {
		return uuid.Nil, err
	}
	return id, tk.Event(ctx, ticketID, &u.ID, "time.logged", tk.VisInternal, nil, map[string]any{"minutes": mins}, map[string]any{"entry_id": id.String(), "source": source})
}

// loadEntry: entri waktu yang tiketnya terlihat oleh staf pemanggil, selain itu 404.
func loadEntry(r *web.Request, u models.User, id uuid.UUID) (*timeRow, error) {
	cond, args := tk.VisibleSQL(u, "t")
	e, err := db.SelectOne[timeRow](r, `SELECT `+timeCols+` FROM time_entries e JOIN users u ON u.id = e.user_id JOIN tickets t ON t.id = e.ticket_id WHERE e.id = ?::uuid AND `+cond,
		append([]any{id.String()}, args...)...)
	if err != nil {
		if isNotFound(err) {
			return nil, tk.ErrNotFound
		}
		return nil, err
	}
	if e.UserID != u.ID && !tk.IsLead(u) {
		return nil, tk.ErrForbidden
	}
	return &e, nil
}

func UpdateTime(r *web.Request) *web.Response {
	u, bad := staffOnly(r)
	if bad != nil {
		return bad
	}
	id, ok := pathID(r, "id")
	if !ok {
		return apierr.NotFound()
	}
	in, bad := bind(r)
	if bad != nil {
		return bad
	}
	e, err := loadEntry(r, u, id)
	if err != nil {
		return tk.Respond(err)
	}
	mins := e.Minutes
	if v, present, ok := in.Int("minutes"); present {
		if !ok || v < 1 || v > 1440 {
			return apierr.Invalid(map[string]string{"minutes": "invalid"})
		}
		mins = v
	}
	note := ""
	if e.Note != nil {
		note = *e.Note
	}
	if v, present, ok := in.String("note"); present {
		if !ok || utf8.RuneCountInString(v) > 500 {
			return apierr.Invalid(map[string]string{"note": "invalid"})
		}
		note = strings.TrimSpace(v)
	}
	var n any
	if note != "" {
		n = note
	}
	if _, err := db.Exec(r, `UPDATE time_entries SET minutes = ?, note = ?, updated_at = ? WHERE id = ?::uuid`, mins, n, date.Now(r), id.String()); err != nil {
		return web.Fail(err)
	}
	return web.JSON(map[string]string{"status": "ok"})
}

func DeleteTime(r *web.Request) *web.Response {
	u, bad := staffOnly(r)
	if bad != nil {
		return bad
	}
	id, ok := pathID(r, "id")
	if !ok {
		return apierr.NotFound()
	}
	e, err := loadEntry(r, u, id)
	if err != nil {
		return tk.Respond(err)
	}
	err = db.Transaction(r, func(ctx context.Context) error {
		if _, err := db.Exec(ctx, `DELETE FROM time_entries WHERE id = ?::uuid`, id.String()); err != nil {
			return err
		}
		return tk.Event(ctx, e.TicketID, &u.ID, "time.deleted", tk.VisInternal, map[string]any{"minutes": e.Minutes}, nil, map[string]any{"entry_id": id.String()})
	})
	if err != nil {
		return web.Fail(err)
	}
	return web.JSON(map[string]string{"status": "ok"})
}

type timerRow struct {
	TicketID  uuid.UUID `json:"ticket_id" db:"ticket_id"`
	Number    string    `json:"number" db:"number"`
	StartedAt time.Time `json:"started_at" db:"started_at"`
}

func currentTimer(r *web.Request, u models.User) *timerRow {
	t, err := db.SelectOne[timerRow](r, `SELECT m.ticket_id, t.number, m.started_at FROM time_timers m JOIN tickets t ON t.id = m.ticket_id WHERE m.user_id = ?::uuid`, u.ID.String())
	if err != nil {
		return nil
	}
	return &t
}

func GetTimer(r *web.Request) *web.Response {
	u, bad := staffOnly(r)
	if bad != nil {
		return bad
	}
	return web.JSON(map[string]any{"timer": currentTimer(r, u)})
}

func StartTimer(r *web.Request) *web.Response {
	u, bad := staffOnly(r)
	if bad != nil {
		return bad
	}
	id, ok := pathID(r, "id")
	if !ok {
		return apierr.NotFound()
	}
	err := db.Transaction(r, func(ctx context.Context) error {
		t, err := tk.Load(ctx, u, id)
		if err != nil {
			return err
		}
		res, err := db.Exec(ctx, `INSERT INTO time_timers (user_id, ticket_id, started_at) VALUES (?::uuid, ?::uuid, ?) ON CONFLICT DO NOTHING`, u.ID.String(), t.ID.String(), date.Now(ctx))
		if err != nil {
			return err
		}
		if n, _ := res.RowsAffected(); n == 0 {
			return tk.Conflict("timer.already_running")
		}
		return nil
	})
	if err != nil {
		return tk.Respond(err)
	}
	return web.JSON(map[string]any{"timer": currentTimer(r, u)})
}

func StopTimer(r *web.Request) *web.Response {
	u, bad := staffOnly(r)
	if bad != nil {
		return bad
	}
	var eid uuid.UUID
	err := db.Transaction(r, func(ctx context.Context) error {
		t, err := db.SelectOne[timerRow](ctx, `SELECT ticket_id, ''::text AS number, started_at FROM time_timers WHERE user_id = ?::uuid FOR UPDATE`, u.ID.String())
		if err != nil {
			if isNotFound(err) {
				return &tk.Fail{Status: 404, Code: "timer.not_running"}
			}
			return err
		}
		now := date.Now(ctx)
		mins := int(math.Ceil(now.Sub(t.StartedAt).Minutes()))
		if mins < 1 {
			mins = 1
		}
		if mins > 1440 {
			mins = 1440
		}
		if _, err := db.Exec(ctx, `DELETE FROM time_timers WHERE user_id = ?::uuid`, u.ID.String()); err != nil {
			return err
		}
		spent, _ := parseSpentOn(tk.In{}, now)
		eid, err = insertTime(ctx, u, t.TicketID, mins, "", spent, "timer")
		return err
	})
	if err != nil {
		return tk.Respond(err)
	}
	e, _ := db.SelectOne[timeRow](r, `SELECT `+timeCols+` FROM time_entries e JOIN users u ON u.id = e.user_id WHERE e.id = ?::uuid`, eid.String())
	return web.JSON(map[string]any{"entry": e})
}

// TimeReport: GET /api/reports/time?from=&to= . Agent hanya waktunya sendiri; Team Lead/Admin sesuai tiket yang terlihat.
func TimeReport(r *web.Request) *web.Response {
	u, bad := staffOnly(r)
	if bad != nil {
		return bad
	}
	q := r.URL.Query()
	cond, args := tk.VisibleSQL(u, "t")
	where := []string{cond}
	if u.Role == models.RoleAgent {
		where = append(where, `e.user_id = ?::uuid`)
		args = append(args, u.ID.String())
	}
	for _, p := range [][2]string{{"from", "e.spent_on >= ?::date"}, {"to", "e.spent_on <= ?::date"}} {
		if v := q.Get(p[0]); v != "" {
			if !dateRe.MatchString(v) {
				return apierr.Invalid(map[string]string{p[0]: "invalid"})
			}
			where = append(where, p[1])
			args = append(args, v)
		}
	}
	w := strings.Join(where, " AND ")
	type agentRow struct {
		UserID  uuid.UUID `json:"user_id" db:"user_id"`
		Name    string    `json:"name" db:"name"`
		Minutes int64     `json:"minutes" db:"minutes"`
		Entries int64     `json:"entries" db:"entries"`
	}
	type catRow struct {
		CategoryID *uuid.UUID `json:"category_id" db:"category_id"`
		NameID     *string    `json:"name_id" db:"name_id"`
		NameEN     *string    `json:"name_en" db:"name_en"`
		Minutes    int64      `json:"minutes" db:"minutes"`
	}
	by, err := db.Select[agentRow](r, `SELECT e.user_id, u.name, sum(e.minutes) AS minutes, count(*) AS entries FROM time_entries e
		JOIN tickets t ON t.id = e.ticket_id JOIN users u ON u.id = e.user_id WHERE `+w+` GROUP BY e.user_id, u.name ORDER BY minutes DESC`, args...)
	if err != nil {
		return web.Fail(err)
	}
	cats, err := db.Select[catRow](r, `SELECT t.category_id, c.name_id, c.name_en, sum(e.minutes) AS minutes FROM time_entries e
		JOIN tickets t ON t.id = e.ticket_id LEFT JOIN categories c ON c.id = t.category_id WHERE `+w+` GROUP BY t.category_id, c.name_id, c.name_en ORDER BY minutes DESC`, args...)
	if err != nil {
		return web.Fail(err)
	}
	var total int64
	for _, a := range by {
		total += a.Minutes
	}
	if by == nil {
		by = []agentRow{}
	}
	if cats == nil {
		cats = []catRow{}
	}
	return web.JSON(map[string]any{"by_agent": by, "by_category": cats, "total_minutes": total})
}

// ---------- Canned response (FR-26) ----------

type cannedRow struct {
	ID        uuid.UUID  `json:"id" db:"id"`
	OwnerID   *uuid.UUID `json:"owner_id" db:"owner_id"`
	TeamID    *uuid.UUID `json:"team_id" db:"team_id"`
	Title     string     `json:"title" db:"title"`
	BodyID    string     `json:"body_id" db:"body_id"`
	BodyEN    string     `json:"body_en" db:"body_en"`
	CreatedAt time.Time  `json:"created_at" db:"created_at"`
}

const cannedCols = `id, owner_id, team_id, title, body_id, body_en, created_at`

// myTeams: tim yang diikuti/dipimpin (Admin: semua).
func canUseTeam(ctx context.Context, u models.User, team uuid.UUID, manage bool) bool {
	if u.Role == models.RoleAdmin {
		return true
	}
	q := `(SELECT count(*) FROM teams WHERE id = ?::uuid AND lead_id = ?::uuid)`
	if !manage {
		q += ` + (SELECT count(*) FROM team_members WHERE team_id = ?::uuid AND user_id = ?::uuid)`
	}
	args := []any{team.String(), u.ID.String()}
	if !manage {
		args = append(args, team.String(), u.ID.String())
	}
	n, err := db.SelectOne[int64](ctx, `SELECT `+q, args...)
	return err == nil && n > 0 && (!manage || u.Role == models.RoleTeamLead)
}

func ListCanned(r *web.Request) *web.Response {
	u, bad := staffOnly(r)
	if bad != nil {
		return bad
	}
	q := `SELECT ` + cannedCols + ` FROM canned_responses WHERE owner_id = ?::uuid OR team_id IN (SELECT team_id FROM team_members WHERE user_id = ?::uuid UNION SELECT id FROM teams WHERE lead_id = ?::uuid)`
	args := []any{u.ID.String(), u.ID.String(), u.ID.String()}
	if u.Role == models.RoleAdmin {
		q = `SELECT ` + cannedCols + ` FROM canned_responses WHERE owner_id = ?::uuid OR team_id IS NOT NULL`
		args = args[:1]
	}
	rows, err := db.Select[cannedRow](r, q+` ORDER BY lower(title)`, args...)
	if err != nil {
		return web.Fail(err)
	}
	if rows == nil {
		rows = []cannedRow{}
	}
	return web.JSON(map[string]any{"data": rows})
}

func cannedFields(in tk.In, creating bool) (map[string]string, string, string, string) {
	bad := map[string]string{}
	title, tp, ok := in.String("title")
	title = strings.TrimSpace(title)
	if (creating || tp) && (!ok || title == "" || utf8.RuneCountInString(title) > 120) {
		bad["title"] = "invalid"
	}
	bi, _, ok1 := in.String("body_id")
	be, _, ok2 := in.String("body_en")
	if !ok1 || !ok2 || len(bi) > 5000 || len(be) > 5000 {
		bad["body_id"] = "invalid"
	}
	return bad, title, strings.TrimSpace(bi), strings.TrimSpace(be)
}

func CreateCanned(r *web.Request) *web.Response {
	u, bad := staffOnly(r)
	if bad != nil {
		return bad
	}
	in, bad := bind(r)
	if bad != nil {
		return bad
	}
	fields, title, bi, be := cannedFields(in, true)
	if bi == "" && be == "" {
		fields["body_id"] = "required"
	}
	team, present, ok := in.UUID("team_id")
	if present && (!ok || team == nil) {
		fields["team_id"] = "invalid"
	}
	if len(fields) > 0 {
		return apierr.Invalid(fields)
	}
	var owner any = u.ID.String()
	if team != nil {
		if !canUseTeam(r, u, *team, true) {
			return apierr.Forbidden()
		}
		owner = nil
	}
	id := uuid.Must(uuid.NewV7())
	if _, err := db.Exec(r, `INSERT INTO canned_responses (id, owner_id, team_id, title, body_id, body_en) VALUES (?::uuid, ?::uuid, ?::uuid, ?, ?, ?)`,
		id.String(), owner, nidp(team), title, bi, be); err != nil {
		if pgIsFK(err) {
			return apierr.Invalid(map[string]string{"team_id": "invalid"})
		}
		return web.Fail(err)
	}
	return web.JSON(map[string]any{"id": id}).WithStatus(201)
}

func pgIsFK(err error) bool { return strings.Contains(err.Error(), "23503") }

// loadCanned: milik sendiri (pribadi) atau tim yang boleh dipakai; selain itu 404. manage=true: boleh ubah/hapus.
func loadCanned(r *web.Request, u models.User, id uuid.UUID, manage bool) (*cannedRow, error) {
	c, err := db.SelectOne[cannedRow](r, `SELECT `+cannedCols+` FROM canned_responses WHERE id = ?::uuid`, id.String())
	if err != nil {
		if isNotFound(err) {
			return nil, tk.ErrNotFound
		}
		return nil, err
	}
	switch {
	case c.OwnerID != nil && *c.OwnerID == u.ID:
	case c.TeamID != nil && canUseTeam(r, u, *c.TeamID, manage):
	case c.TeamID != nil && manage && canUseTeam(r, u, *c.TeamID, false):
		return nil, tk.ErrForbidden
	default:
		return nil, tk.ErrNotFound
	}
	return &c, nil
}

func UpdateCanned(r *web.Request) *web.Response {
	u, bad := staffOnly(r)
	if bad != nil {
		return bad
	}
	id, ok := pathID(r, "id")
	if !ok {
		return apierr.NotFound()
	}
	in, bad := bind(r)
	if bad != nil {
		return bad
	}
	c, err := loadCanned(r, u, id, true)
	if err != nil {
		return tk.Respond(err)
	}
	fields, title, bi, be := cannedFields(in, false)
	if len(fields) > 0 {
		return apierr.Invalid(fields)
	}
	if !in.Has("title") {
		title = c.Title
	}
	if !in.Has("body_id") {
		bi = c.BodyID
	}
	if !in.Has("body_en") {
		be = c.BodyEN
	}
	if bi == "" && be == "" {
		return apierr.Invalid(map[string]string{"body_id": "required"})
	}
	if _, err := db.Exec(r, `UPDATE canned_responses SET title = ?, body_id = ?, body_en = ?, updated_at = now() WHERE id = ?::uuid`, title, bi, be, id.String()); err != nil {
		return web.Fail(err)
	}
	return web.JSON(map[string]string{"status": "ok"})
}

func DeleteCanned(r *web.Request) *web.Response {
	u, bad := staffOnly(r)
	if bad != nil {
		return bad
	}
	id, ok := pathID(r, "id")
	if !ok {
		return apierr.NotFound()
	}
	if _, err := loadCanned(r, u, id, true); err != nil {
		return tk.Respond(err)
	}
	if _, err := db.Exec(r, `DELETE FROM canned_responses WHERE id = ?::uuid`, id.String()); err != nil {
		return web.Fail(err)
	}
	return web.JSON(map[string]string{"status": "ok"})
}

var varRe = regexp.MustCompile(`\{\{\s*([a-z_]+\.[a-z_]+)\s*\}\}`)

// RenderCanned: POST /api/canned-responses/{id}/render {ticket_id, locale?}
func RenderCanned(r *web.Request) *web.Response {
	u, bad := staffOnly(r)
	if bad != nil {
		return bad
	}
	id, ok := pathID(r, "id")
	if !ok {
		return apierr.NotFound()
	}
	in, bad := bind(r)
	if bad != nil {
		return bad
	}
	c, err := loadCanned(r, u, id, false)
	if err != nil {
		return tk.Respond(err)
	}
	tid, _, ok := in.UUID("ticket_id")
	if !ok || tid == nil {
		return apierr.Invalid(map[string]string{"ticket_id": "required"})
	}
	t, err := tk.Load(r, u, *tid)
	if err != nil {
		return tk.Respond(err)
	}
	type who struct {
		Name   string `db:"name"`
		Email  string `db:"email"`
		Locale string `db:"locale"`
	}
	rq, _ := db.SelectOne[who](r, `SELECT name, email, locale FROM users WHERE id = ?::uuid`, t.RequesterID.String())
	locale, _, _ := in.String("locale")
	if locale != "id" && locale != "en" {
		locale = rq.Locale
	}
	body := c.BodyID
	if locale == "en" {
		body = c.BodyEN
	}
	if strings.TrimSpace(body) == "" { // fallback ke bahasa lain bila terjemahan belum ada
		body = c.BodyID + c.BodyEN
	}
	vals := map[string]string{
		"requester.name": rq.Name, "requester.email": rq.Email,
		"ticket.number": t.Number, "ticket.title": t.Title, "ticket.status": t.Status,
		"ticket.priority": "P" + string(rune('0'+t.Priority)), "agent.name": u.Name,
	}
	out := varRe.ReplaceAllStringFunc(body, func(m string) string {
		key := varRe.FindStringSubmatch(m)[1]
		if v, ok := vals[key]; ok {
			return v
		}
		return m
	})
	return web.JSON(map[string]any{"body": out, "locale": locale})
}

// ---------- Saved view (FR-19) ----------

type viewRow struct {
	ID      uuid.UUID       `json:"id" db:"id"`
	OwnerID uuid.UUID       `json:"owner_id" db:"owner_id"`
	Name    string          `json:"name" db:"name"`
	Filters json.RawMessage `json:"filters" db:"filters"`
	Sort    string          `json:"sort" db:"sort"`
	Dir     string          `json:"dir" db:"dir"`
	Shared  bool            `json:"shared" db:"shared"`
	IsMine  bool            `json:"is_mine" db:"-"`
}

const viewCols = `id, owner_id, name, filters, sort, dir, shared`

func ListViews(r *web.Request) *web.Response {
	u := me(r)
	q := `SELECT ` + viewCols + ` FROM saved_views WHERE owner_id = ?::uuid`
	if tk.IsStaff(u) {
		q += ` OR shared`
	}
	rows, err := db.Select[viewRow](r, q+` ORDER BY lower(name)`, u.ID.String())
	if err != nil {
		return web.Fail(err)
	}
	for i := range rows {
		rows[i].IsMine = rows[i].OwnerID == u.ID
	}
	if rows == nil {
		rows = []viewRow{}
	}
	return web.JSON(map[string]any{"data": rows})
}

func viewFields(in tk.In, creating bool) (map[string]string, string, string, string, string, bool) {
	bad := map[string]string{}
	name, np, ok := in.String("name")
	name = strings.TrimSpace(name)
	if (creating || np) && (!ok || name == "" || utf8.RuneCountInString(name) > 80) {
		bad["name"] = "invalid"
	}
	filters := "{}"
	if f, present := in["filters"]; present {
		m, ok := f.(map[string]any)
		if !ok {
			bad["filters"] = "invalid"
		} else {
			for k, v := range m { // hanya nilai skalar string/angka/bool; ukuran dibatasi
				switch v.(type) {
				case string, float64, bool, nil:
				default:
					bad["filters"] = "invalid:" + k
				}
			}
			b, _ := json.Marshal(m)
			if len(b) > 4000 {
				bad["filters"] = "too_long"
			}
			filters = string(b)
		}
	}
	sortKey, _, _ := in.String("sort")
	if sortKey == "" {
		sortKey = "created_at"
	}
	if _, ok := sortCols[sortKey]; !ok {
		bad["sort"] = "invalid"
	}
	dir, _, _ := in.String("dir")
	if dir == "" {
		dir = "desc"
	}
	if dir != "asc" && dir != "desc" {
		bad["dir"] = "invalid"
	}
	shared, _ := in["shared"].(bool)
	return bad, name, filters, sortKey, dir, shared
}

func CreateView(r *web.Request) *web.Response {
	u := me(r)
	in, bad := bind(r)
	if bad != nil {
		return bad
	}
	fields, name, filters, sortKey, dir, shared := viewFields(in, true)
	if shared && !tk.IsStaff(u) {
		fields["shared"] = "forbidden"
	}
	if len(fields) > 0 {
		return apierr.Invalid(fields)
	}
	id := uuid.Must(uuid.NewV7())
	if _, err := db.Exec(r, `INSERT INTO saved_views (id, owner_id, name, filters, sort, dir, shared) VALUES (?::uuid, ?::uuid, ?, ?::jsonb, ?, ?, ?)`,
		id.String(), u.ID.String(), name, filters, sortKey, dir, shared); err != nil {
		return web.Fail(err)
	}
	return web.JSON(map[string]any{"id": id}).WithStatus(201)
}

// loadView: milik sendiri; view bersama terlihat staf tetapi hanya pemilik/Admin yang boleh mengubah.
func loadView(r *web.Request, u models.User, id uuid.UUID, write bool) (*viewRow, error) {
	v, err := db.SelectOne[viewRow](r, `SELECT `+viewCols+` FROM saved_views WHERE id = ?::uuid`, id.String())
	if err != nil {
		if isNotFound(err) {
			return nil, tk.ErrNotFound
		}
		return nil, err
	}
	if v.OwnerID == u.ID {
		return &v, nil
	}
	if !v.Shared || !tk.IsStaff(u) {
		return nil, tk.ErrNotFound
	}
	if write && u.Role != models.RoleAdmin {
		return nil, tk.ErrForbidden
	}
	return &v, nil
}

func UpdateView(r *web.Request) *web.Response {
	u := me(r)
	id, ok := pathID(r, "id")
	if !ok {
		return apierr.NotFound()
	}
	in, bad := bind(r)
	if bad != nil {
		return bad
	}
	v, err := loadView(r, u, id, true)
	if err != nil {
		return tk.Respond(err)
	}
	fields, name, filters, sortKey, dir, shared := viewFields(in, false)
	if !in.Has("name") {
		name = v.Name
	}
	if !in.Has("filters") {
		filters = string(v.Filters)
	}
	if !in.Has("sort") {
		sortKey = v.Sort
	}
	if !in.Has("dir") {
		dir = v.Dir
	}
	if !in.Has("shared") {
		shared = v.Shared
	}
	if shared && !tk.IsStaff(u) {
		fields["shared"] = "forbidden"
	}
	if len(fields) > 0 {
		return apierr.Invalid(fields)
	}
	if _, err := db.Exec(r, `UPDATE saved_views SET name = ?, filters = ?::jsonb, sort = ?, dir = ?, shared = ?, updated_at = now() WHERE id = ?::uuid`,
		name, filters, sortKey, dir, shared, id.String()); err != nil {
		return web.Fail(err)
	}
	return web.JSON(map[string]string{"status": "ok"})
}

func DeleteView(r *web.Request) *web.Response {
	u := me(r)
	id, ok := pathID(r, "id")
	if !ok {
		return apierr.NotFound()
	}
	if _, err := loadView(r, u, id, true); err != nil {
		return tk.Respond(err)
	}
	if _, err := db.Exec(r, `DELETE FROM saved_views WHERE id = ?::uuid`, id.String()); err != nil {
		return web.Fail(err)
	}
	return web.JSON(map[string]string{"status": "ok"})
}
