package tickets

import (
	"context"
	"regexp"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/google/uuid"
	"go.laravel.com/date"
	"go.laravel.com/db"

	"app/internal/audit"
	"app/internal/richtext"
	"app/models"
)

var types = []string{"incident", "request", "question"}

func validType(s string) bool {
	for _, t := range types {
		if t == s {
			return true
		}
	}
	return false
}

var tagRe = regexp.MustCompile(`^[\p{L}\p{N}_-]{1,30}$`)

// NormalizeTags: huruf kecil, unik, valid; mengembalikan nama tag atau ok=false.
func NormalizeTags(in []string) ([]string, bool) {
	seen := map[string]bool{}
	var out []string
	for _, s := range in {
		s = strings.ToLower(strings.TrimSpace(s))
		if !tagRe.MatchString(s) {
			return nil, false
		}
		if !seen[s] {
			seen[s] = true
			out = append(out, s)
		}
	}
	if len(out) > 20 {
		return nil, false
	}
	return out, true
}

func userName(ctx context.Context, id uuid.UUID) string {
	n, _ := db.SelectOne[string](ctx, `SELECT name FROM users WHERE id = ?::uuid`, id.String())
	return n
}

type miniUser struct {
	ID       uuid.UUID `db:"id"`
	Location *string   `db:"location"`
}

type userRef struct {
	ID   uuid.UUID `json:"id"`
	Name string    `json:"name"`
}

func refOf(ctx context.Context, id *uuid.UUID) any {
	if id == nil {
		return nil
	}
	return userRef{*id, userName(ctx, *id)}
}

func activeRole(ctx context.Context, id uuid.UUID) (string, bool) {
	r, err := db.SelectOne[string](ctx, `SELECT role FROM users WHERE id = ?::uuid AND is_active`, id.String())
	return r, err == nil
}

func categoryActive(ctx context.Context, id uuid.UUID) bool {
	n, err := db.SelectOne[int64](ctx, `SELECT count(*) FROM categories WHERE id = ?::uuid AND is_active`, id.String())
	return err == nil && n > 0
}

func teamExists(ctx context.Context, id uuid.UUID) bool {
	n, err := db.SelectOne[int64](ctx, `SELECT count(*) FROM teams WHERE id = ?::uuid`, id.String())
	return err == nil && n > 0
}

// assigneeOK: pengguna aktif ber-role staf; bila tiket punya tim, harus anggota/lead tim itu (Admin dikecualikan).
func assigneeOK(ctx context.Context, assignee uuid.UUID, team *uuid.UUID) bool {
	role, ok := activeRole(ctx, assignee)
	if !ok || role == models.RoleEmployee {
		return false
	}
	if team == nil || role == models.RoleAdmin {
		return true
	}
	n, err := db.SelectOne[int64](ctx, `SELECT (SELECT count(*) FROM team_members WHERE team_id = ?::uuid AND user_id = ?::uuid)
		+ (SELECT count(*) FROM teams WHERE id = ?::uuid AND lead_id = ?::uuid)`, team.String(), assignee.String(), team.String(), assignee.String())
	return err == nil && n > 0
}

// RefreshSearch menghitung ulang vektor pencarian ('simple'): judul/nomor/deskripsi/komentar PUBLIK di
// search_vector; catatan internal terpisah di search_internal (hanya dipakai pencarian staf).
func RefreshSearch(ctx context.Context, ticketID uuid.UUID) error {
	_, err := db.Exec(ctx, `UPDATE tickets t SET
		search_vector = setweight(to_tsvector('simple', t.number || ' ' || replace(t.number, '-', ' ') || ' ' || t.title), 'A') || setweight(to_tsvector('simple', t.description_md), 'B')
			|| setweight(to_tsvector('simple', coalesce((SELECT string_agg(c.body_md, ' ') FROM comments c
				WHERE c.ticket_id = t.id AND c.kind = 'public' AND c.retracted_at IS NULL), '')), 'C'),
		search_internal = to_tsvector('simple', coalesce((SELECT string_agg(c.body_md, ' ') FROM comments c
				WHERE c.ticket_id = t.id AND c.kind = 'internal' AND c.retracted_at IS NULL), ''))
		WHERE t.id = ?::uuid`, ticketID.String())
	return err
}

func setTags(ctx context.Context, ticketID uuid.UUID, names []string) (added, removed []string, err error) {
	cur, err := db.Select[string](ctx, `SELECT g.name FROM ticket_tags tt JOIN tags g ON g.id = tt.tag_id WHERE tt.ticket_id = ?::uuid ORDER BY g.name`, ticketID.String())
	if err != nil {
		return nil, nil, err
	}
	have := map[string]bool{}
	for _, c := range cur {
		have[c] = true
	}
	want := map[string]bool{}
	for _, n := range names {
		want[n] = true
		if !have[n] {
			if _, err = db.Exec(ctx, `INSERT INTO tags (name) VALUES (?) ON CONFLICT (name) DO NOTHING`, n); err != nil {
				return
			}
			if _, err = db.Exec(ctx, `INSERT INTO ticket_tags (ticket_id, tag_id) SELECT ?::uuid, id FROM tags WHERE name = ? ON CONFLICT DO NOTHING`, ticketID.String(), n); err != nil {
				return
			}
			added = append(added, n)
		}
	}
	for _, c := range cur {
		if !want[c] {
			if _, err = db.Exec(ctx, `DELETE FROM ticket_tags WHERE ticket_id = ?::uuid AND tag_id = (SELECT id FROM tags WHERE name = ?)`, ticketID.String(), c); err != nil {
				return
			}
			removed = append(removed, c)
		}
	}
	return
}

// AddTag menambah satu tag (aksi massal); hanya staf.
func AddTag(ctx context.Context, actor models.User, t *Ticket, tag string) error {
	if !IsStaff(actor) {
		return ErrForbidden
	}
	names, ok := NormalizeTags([]string{tag})
	if !ok || len(names) != 1 {
		return Bad("tag", "invalid")
	}
	cur, err := db.Select[string](ctx, `SELECT g.name FROM ticket_tags tt JOIN tags g ON g.id = tt.tag_id WHERE tt.ticket_id = ?::uuid`, t.ID.String())
	if err != nil {
		return err
	}
	added, _, err := setTags(ctx, t.ID, append(cur, names...))
	if err != nil || len(added) == 0 {
		return err
	}
	return Event(ctx, t.ID, &actor.ID, "ticket.tags_changed", VisInternal, nil, map[string]any{"added": added}, nil)
}

// ---------- Buat tiket ----------

var staffOnlyCreate = []string{"requester_id", "priority", "priority_reason", "team_id", "assignee_id", "tags"}

// Create membuat tiket (FR-14..16, FR-46). Mengembalikan tiket dan entri audit yang harus ditulis setelah commit.
// Wajib dipanggil di dalam transaksi agar nomor tanpa celah.
func Create(ctx context.Context, actor models.User, in In) (*Ticket, []audit.Entry, error) {
	bad := map[string]string{}
	staff := IsStaff(actor)
	if !staff {
		for _, k := range staffOnlyCreate {
			if in.Has(k) {
				bad[k] = "forbidden"
			}
		}
	}
	typ, _, ok := in.String("type")
	if !ok || !validType(typ) {
		bad["type"] = "invalid"
	}
	title, _, ok := in.String("title")
	title = strings.TrimSpace(title)
	if !ok || title == "" {
		bad["title"] = "required"
	} else if utf8.RuneCountInString(title) > 150 {
		bad["title"] = "too_long"
	}
	desc, _, ok := in.String("description")
	desc = strings.TrimSpace(desc)
	if !ok || desc == "" {
		bad["description"] = "required"
	} else if len(desc) > richtext.MaxLen {
		bad["description"] = "too_long"
	}
	impact, _, ok1 := in.Int("impact")
	urgency, _, ok2 := in.Int("urgency")
	if !ok1 || impact < 1 || impact > 3 {
		bad["impact"] = "invalid"
	}
	if !ok2 || urgency < 1 || urgency > 3 {
		bad["urgency"] = "invalid"
	}
	cat, _, ok := in.UUID("category_id")
	if !ok || (cat != nil && !categoryActive(ctx, *cat)) {
		bad["category_id"] = "invalid"
	}
	loc, _, _ := in.String("location")
	loc = strings.TrimSpace(loc)
	if utf8.RuneCountInString(loc) > 120 {
		bad["location"] = "too_long"
	}

	requester := actor
	if rid, present, ok := in.UUID("requester_id"); present && staff {
		if !ok || rid == nil {
			bad["requester_id"] = "invalid"
		} else if rid.String() != actor.ID.String() {
			u, err := db.SelectOne[miniUser](ctx, `SELECT id, location FROM users WHERE id = ?::uuid AND is_active`, rid.String())
			if err != nil {
				bad["requester_id"] = "invalid"
			} else {
				requester = models.User{ID: u.ID, Location: u.Location}
			}
		}
	}
	team, teamPresent, ok := in.UUID("team_id")
	if staff && teamPresent && (!ok || (team != nil && !teamExists(ctx, *team))) {
		bad["team_id"] = "invalid"
	}
	assignee, _, ok := in.UUID("assignee_id")
	if staff && in.Has("assignee_id") && !in.IsNull("assignee_id") {
		if !ok || assignee == nil {
			bad["assignee_id"] = "invalid"
		} else if actor.Role == models.RoleAgent && *assignee != actor.ID {
			bad["assignee_id"] = "forbidden"
		}
	}
	var tags []string
	if names, present, ok := in.Strings("tags"); staff && present {
		if tags, ok = NormalizeTags(names); !ok {
			bad["tags"] = "invalid"
		}
	}
	if team == nil && !teamPresent && len(bad) == 0 && cat != nil { // FR-46: tim default dari kategori
		if s, err := db.SelectOne[*string](ctx, `SELECT default_team_id::text FROM categories WHERE id = ?::uuid`, cat.String()); err == nil && s != nil {
			if id, err := uuid.Parse(*s); err == nil {
				team = &id
			}
		}
	}
	if assignee != nil && len(bad) == 0 && !assigneeOK(ctx, *assignee, team) {
		bad["assignee_id"] = "invalid"
	}

	prio := 0
	override := false
	var reason *string
	if len(bad) == 0 {
		prio = PriorityFor(ctx, impact, urgency)
		if p, present, ok := in.Int("priority"); staff && present && !in.IsNull("priority") {
			rs, _, _ := in.String("priority_reason")
			rs = strings.TrimSpace(rs)
			switch {
			case !ok || p < 1 || p > 4:
				bad["priority"] = "invalid"
			case p != prio && rs == "":
				bad["priority_reason"] = "reason_required"
			case p != prio:
				prio, override, reason = p, true, &rs
			}
		}
	}
	if len(bad) > 0 {
		return nil, nil, Invalid(bad)
	}

	now := date.Now(ctx)
	number, err := NextNumber(ctx, now)
	if err != nil {
		return nil, nil, err
	}
	if loc == "" && requester.Location != nil {
		loc = *requester.Location
	}
	var locArg any
	if loc != "" {
		locArg = loc
	}
	status := "new"
	if assignee != nil {
		status = "open"
	}
	id := uuid.Must(uuid.NewV7())
	html := richtext.Render(desc)
	_, err = db.Exec(ctx, `INSERT INTO tickets (id, number, type, title, description_md, description_html, category_id, impact, urgency, priority,
		priority_overridden, priority_reason, status, requester_id, created_by_id, assignee_id, team_id, location, sla_policy_id, created_at, updated_at)
		VALUES (?::uuid, ?, ?, ?, ?, ?, ?::uuid, ?, ?, ?, ?, ?, ?, ?::uuid, ?::uuid, ?::uuid, ?::uuid, ?, ?::uuid, ?, ?)`,
		id.String(), number, typ, title, desc, html, nid(cat), impact, urgency, prio, override, reason, status,
		requester.ID.String(), actor.ID.String(), nid(assignee), nid(team), locArg, nid(SLAPolicyFor(ctx, prio)), now, now)
	if err != nil {
		return nil, nil, err
	}
	if len(tags) > 0 {
		if _, _, err = setTags(ctx, id, tags); err != nil {
			return nil, nil, err
		}
	}
	if err = RefreshSearch(ctx, id); err != nil {
		return nil, nil, err
	}
	meta := map[string]any{"number": number, "on_behalf_of": requester.ID != actor.ID}
	if err = Event(ctx, id, &actor.ID, "ticket.created", VisPublic, nil, map[string]any{"status": status, "priority": prio}, meta); err != nil {
		return nil, nil, err
	}
	var audits []audit.Entry
	if override {
		audits = append(audits, audit.Entry{Action: audit.TicketPriorityOverridden, ObjectType: "ticket", ObjectID: id.String(),
			Meta: map[string]any{"number": number, "from": PriorityFor(ctx, impact, urgency), "to": prio, "reason": *reason}})
	}
	t, err := Load(ctx, actor, id)
	return t, audits, err
}

// ---------- Ubah tiket ----------

func Update(ctx context.Context, actor models.User, t *Ticket, in In) ([]audit.Entry, error) {
	staff := IsStaff(actor)
	bad := map[string]string{}
	if !staff {
		if !t.IsRequester(actor) {
			return nil, ErrForbidden
		}
		for k := range in {
			if k != "title" && k != "description" {
				bad[k] = "forbidden"
			}
		}
		if len(bad) > 0 {
			return nil, Invalid(bad)
		}
		if t.Status != "new" {
			return nil, Conflict("ticket.not_new")
		}
	}
	now := date.Now(ctx)
	sets := []string{"updated_at = ?"}
	args := []any{now}
	oldV, newV := map[string]any{}, map[string]any{}
	add := func(col string, v any, field string, o, n any) {
		sets = append(sets, col+" = ?")
		args = append(args, v)
		oldV[field], newV[field] = o, n
	}
	if v, present, ok := in.String("title"); present {
		v = strings.TrimSpace(v)
		switch {
		case !ok || v == "":
			bad["title"] = "required"
		case utf8.RuneCountInString(v) > 150:
			bad["title"] = "too_long"
		case v != t.Title:
			add("title", v, "title", t.Title, v)
		}
	}
	newHTML := ""
	if v, present, ok := in.String("description"); present {
		v = strings.TrimSpace(v)
		switch {
		case !ok || v == "":
			bad["description"] = "required"
		case len(v) > richtext.MaxLen:
			bad["description"] = "too_long"
		case v != t.DescriptionMD:
			newHTML = richtext.Render(v)
			sets = append(sets, "description_md = ?", "description_html = ?")
			args = append(args, v, newHTML)
			oldV["description"], newV["description"] = "changed", "changed"
		}
	}
	if v, present, ok := in.String("type"); present {
		if !ok || !validType(v) {
			bad["type"] = "invalid"
		} else if v != t.Type {
			add("type", v, "type", t.Type, v)
		}
	}
	if v, present, ok := in.UUID("category_id"); present {
		if !ok || (v != nil && !categoryActive(ctx, *v)) {
			bad["category_id"] = "invalid"
		} else if (v == nil) != (t.CategoryID == nil) || (v != nil && *v != *t.CategoryID) {
			sets = append(sets, "category_id = ?::uuid")
			args = append(args, nid(v))
			oldV["category_id"], newV["category_id"] = nid(t.CategoryID), nid(v)
		}
	}
	if v, present, ok := in.String("location"); present {
		v = strings.TrimSpace(v)
		if !ok || utf8.RuneCountInString(v) > 120 {
			bad["location"] = "invalid"
		} else {
			var arg any
			if v != "" {
				arg = v
			}
			old := ""
			if t.Location != nil {
				old = *t.Location
			}
			if v != old {
				add("location", arg, "location", old, v)
			}
		}
	}
	impact, urgency := t.Impact, t.Urgency
	if v, present, ok := in.Int("impact"); present {
		if !ok || v < 1 || v > 3 {
			bad["impact"] = "invalid"
		} else if v != impact {
			add("impact", v, "impact", impact, v)
			impact = v
		}
	}
	if v, present, ok := in.Int("urgency"); present {
		if !ok || v < 1 || v > 3 {
			bad["urgency"] = "invalid"
		} else if v != urgency {
			add("urgency", v, "urgency", urgency, v)
			urgency = v
		}
	}
	// Prioritas: override eksplisit (alasan wajib), `priority:null` mengembalikan ke hitungan matriks.
	newPrio, override, reason := t.Priority, t.PriorityOverride, t.PriorityReason
	var overrideReasonLog string
	computed := PriorityFor(ctx, impact, urgency)
	if in.Has("priority") {
		p, _, ok := in.Int("priority")
		rs, _, _ := in.String("priority_reason")
		rs = strings.TrimSpace(rs)
		switch {
		case in.IsNull("priority"):
			newPrio, override, reason = computed, false, nil
		case !ok || p < 1 || p > 4:
			bad["priority"] = "invalid"
		case p == newPrio && p == computed && !override:
		case rs == "" || utf8.RuneCountInString(rs) > 500:
			bad["priority_reason"] = "reason_required"
		case p == computed:
			newPrio, override, reason = p, false, nil
		default:
			newPrio, override, reason, overrideReasonLog = p, true, &rs, rs
		}
	} else if !override && computed != newPrio && (impact != t.Impact || urgency != t.Urgency) {
		newPrio = computed
	}
	if _, ok := bad["priority"]; !ok && !hasKey(bad, "priority_reason") && staff {
		if newPrio != t.Priority || override != t.PriorityOverride {
			sets = append(sets, "priority = ?", "priority_overridden = ?", "priority_reason = ?", "sla_policy_id = ?::uuid")
			args = append(args, newPrio, override, reason, nid(SLAPolicyFor(ctx, newPrio)))
		}
	}
	var tags []string
	tagsPresent := false
	if names, present, ok := in.Strings("tags"); present {
		tagsPresent = true
		if tags, ok = NormalizeTags(names); !ok {
			bad["tags"] = "invalid"
		}
	}
	if len(bad) > 0 {
		return nil, Invalid(bad)
	}
	args = append(args, t.ID.String())
	if _, err := db.Exec(ctx, `UPDATE tickets SET `+strings.Join(sets, ", ")+` WHERE id = ?::uuid`, args...); err != nil {
		return nil, err
	}
	var audits []audit.Entry
	if len(oldV) > 0 {
		if err := Event(ctx, t.ID, &actor.ID, "ticket.updated", VisPublic, oldV, newV, nil); err != nil {
			return nil, err
		}
	}
	if newPrio != t.Priority || override != t.PriorityOverride {
		meta := map[string]any{"overridden": override}
		if reason != nil {
			meta["reason"] = *reason
		}
		if err := Event(ctx, t.ID, &actor.ID, "ticket.priority_changed", VisPublic, t.Priority, newPrio, meta); err != nil {
			return nil, err
		}
		if overrideReasonLog != "" {
			audits = append(audits, audit.Entry{Action: audit.TicketPriorityOverridden, ObjectType: "ticket", ObjectID: t.ID.String(),
				Meta: map[string]any{"number": t.Number, "from": t.Priority, "to": newPrio, "reason": overrideReasonLog}})
		}
	}
	if tagsPresent {
		added, removed, err := setTags(ctx, t.ID, tags)
		if err != nil {
			return nil, err
		}
		if len(added)+len(removed) > 0 {
			if err := Event(ctx, t.ID, &actor.ID, "ticket.tags_changed", VisInternal, nil, map[string]any{"added": added, "removed": removed}, nil); err != nil {
				return nil, err
			}
		}
	}
	return audits, RefreshSearch(ctx, t.ID)
}

func hasKey(m map[string]string, k string) bool { _, ok := m[k]; return ok }

// ---------- Status ----------

func reopenWindow(ctx context.Context) time.Duration {
	return time.Duration(SettingInt(ctx, "ticket.reopen_days", 7)) * 24 * time.Hour
}

// Reopen membuka kembali tiket Resolved/Closed (FR-21): hanya dalam jendela 7 hari (dapat diatur).
func Reopen(ctx context.Context, actor models.User, t *Ticket) error {
	if !IsStaff(actor) && !t.IsRequester(actor) {
		return ErrForbidden
	}
	if (t.Status != "resolved" && t.Status != "closed") || t.MergedIntoID != nil {
		return Conflict("ticket.invalid_transition")
	}
	ref := t.ResolvedAt
	if t.Status == "closed" && t.ClosedAt != nil {
		ref = t.ClosedAt
	}
	now := date.Now(ctx)
	if ref == nil || now.Sub(*ref) > reopenWindow(ctx) {
		return Conflict("ticket.reopen_window_expired")
	}
	if _, err := db.Exec(ctx, `UPDATE tickets SET status = 'open', pending_reason = NULL, resolved_at = NULL, closed_at = NULL, updated_at = ? WHERE id = ?::uuid`, now, t.ID.String()); err != nil {
		return err
	}
	return Event(ctx, t.ID, &actor.ID, "ticket.reopened", VisPublic, t.Status, "open", nil)
}

// ChangeStatus mengubah status sesuai diagram PRD. Pemohon hanya boleh Resolved -> Closed (konfirmasi).
func ChangeStatus(ctx context.Context, actor models.User, t *Ticket, to, pendingReason, note string) error {
	to = NormalizeStatus(to)
	if !ValidStatus(to) {
		return Bad("status", "invalid")
	}
	if !IsStaff(actor) {
		if !t.IsRequester(actor) || t.Status != "resolved" || to != "closed" {
			return ErrForbidden
		}
	}
	if to == "open" && (t.Status == "resolved" || t.Status == "closed") {
		return Reopen(ctx, actor, t)
	}
	if !CanTransition(t.Status, to) {
		return Conflict("ticket.invalid_transition")
	}
	var pr any
	if to == "pending" {
		if pendingReason == "" {
			return Bad("pending_reason", "required")
		}
		if !ValidPendingReason(pendingReason) {
			return Bad("pending_reason", "invalid")
		}
		pr = pendingReason
	}
	now := date.Now(ctx)
	sets := `status = ?, pending_reason = ?, updated_at = ?`
	args := []any{to, pr, now}
	switch to {
	case "pending":
		sets += `, sla_paused_at = ?`
		args = append(args, now)
	default:
		sets += `, sla_paused_at = NULL`
	}
	if to == "resolved" {
		sets += `, resolved_at = ?`
		args = append(args, now)
	}
	if to == "closed" {
		sets += `, closed_at = ?`
		args = append(args, now)
	}
	args = append(args, t.ID.String())
	if _, err := db.Exec(ctx, `UPDATE tickets SET `+sets+` WHERE id = ?::uuid`, args...); err != nil {
		return err
	}
	meta := map[string]any{}
	if pendingReason != "" && to == "pending" {
		meta["pending_reason"] = pendingReason
	}
	if note = strings.TrimSpace(note); note != "" {
		meta["note"] = Trunc(note, 500)
	}
	return Event(ctx, t.ID, &actor.ID, "ticket.status_changed", VisPublic, t.Status, to, meta)
}

// Cancel: pemohon membatalkan tiket yang masih New (FR-21).
func Cancel(ctx context.Context, actor models.User, t *Ticket, reason string) error {
	if !t.IsRequester(actor) {
		return ErrForbidden
	}
	if t.Status != "new" {
		return Conflict("ticket.not_new")
	}
	now := date.Now(ctx)
	if _, err := db.Exec(ctx, `UPDATE tickets SET status = 'cancelled', updated_at = ? WHERE id = ?::uuid`, now, t.ID.String()); err != nil {
		return err
	}
	meta := map[string]any{}
	if reason = strings.TrimSpace(reason); reason != "" {
		meta["reason"] = Trunc(reason, 500)
	}
	return Event(ctx, t.ID, &actor.ID, "ticket.cancelled", VisPublic, "new", "cancelled", meta)
}

// ---------- Penugasan ----------

// Assign: assignee/tim. Agent hanya boleh mengambil untuk dirinya atau melepas dirinya; Team Lead/Admin bebas
// (reassign/ubah tim). Tiket New yang mendapat assignee otomatis Open.
func Assign(ctx context.Context, actor models.User, t *Ticket, in In) error {
	if !IsStaff(actor) {
		return ErrForbidden
	}
	bad := map[string]string{}
	assignee, aPresent, ok := in.UUID("assignee_id")
	if aPresent && !ok {
		bad["assignee_id"] = "invalid"
	}
	team, tPresent, ok := in.UUID("team_id")
	if tPresent && (!ok || (team != nil && !teamExists(ctx, *team))) {
		bad["team_id"] = "invalid"
	}
	if !aPresent && !tPresent {
		bad["assignee_id"] = "required"
	}
	if len(bad) > 0 {
		return Invalid(bad)
	}
	if !IsLead(actor) {
		if tPresent {
			return ErrForbidden
		}
		self := assignee != nil && *assignee == actor.ID
		releasing := assignee == nil && t.AssigneeID != nil && *t.AssigneeID == actor.ID
		if !self && !releasing {
			return ErrForbidden
		}
	}
	newTeam := t.TeamID
	if tPresent {
		newTeam = team
	}
	newAssignee := t.AssigneeID
	if aPresent {
		newAssignee = assignee
	}
	if newAssignee != nil && !assigneeOK(ctx, *newAssignee, newTeam) {
		return Bad("assignee_id", "invalid")
	}
	now := date.Now(ctx)
	status := t.Status
	if newAssignee != nil && status == "new" {
		status = "open"
	}
	if _, err := db.Exec(ctx, `UPDATE tickets SET assignee_id = ?::uuid, team_id = ?::uuid, status = ?, updated_at = ? WHERE id = ?::uuid`,
		nid(newAssignee), nid(newTeam), status, now, t.ID.String()); err != nil {
		return err
	}
	note, _, _ := in.String("note")
	meta := map[string]any{}
	if note = strings.TrimSpace(note); note != "" {
		meta["note"] = Trunc(note, 500)
	}
	if aPresent && !sameID(t.AssigneeID, newAssignee) {
		if err := Event(ctx, t.ID, &actor.ID, "ticket.assigned", VisPublic, refOf(ctx, t.AssigneeID), refOf(ctx, newAssignee), meta); err != nil {
			return err
		}
	}
	if tPresent && !sameID(t.TeamID, newTeam) {
		if err := Event(ctx, t.ID, &actor.ID, "ticket.team_changed", VisInternal, nid(t.TeamID), nid(newTeam), meta); err != nil {
			return err
		}
	}
	if status != t.Status {
		return Event(ctx, t.ID, &actor.ID, "ticket.status_changed", VisPublic, t.Status, status, map[string]any{"auto": "assigned"})
	}
	return nil
}

func sameID(a, b *uuid.UUID) bool {
	if a == nil || b == nil {
		return a == nil && b == nil
	}
	return *a == *b
}
