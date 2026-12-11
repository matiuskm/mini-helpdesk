package tickets

import (
	"context"
	"errors"
	"strings"
	"time"

	"github.com/google/uuid"
	"go.laravel.com/date"
	"go.laravel.com/db"

	"app/internal/audit"
	"app/internal/richtext"
	"app/models"
)

type Comment struct {
	ID            uuid.UUID  `db:"id"`
	TicketID      uuid.UUID  `db:"ticket_id"`
	AuthorID      uuid.UUID  `db:"author_id"`
	Kind          string     `db:"kind"`
	BodyMD        string     `db:"body_md"`
	BodyHTML      string     `db:"body_html"`
	EditedUntil   time.Time  `db:"edited_until"`
	EditedAt      *time.Time `db:"edited_at"`
	RetractedAt   *time.Time `db:"retracted_at"`
	RetractReason *string    `db:"retract_reason"`
	CreatedAt     time.Time  `db:"created_at"`
}

const CommentCols = `c.id, c.ticket_id, c.author_id, c.kind, c.body_md, c.body_html, c.edited_until, c.edited_at, c.retracted_at, c.retract_reason, c.created_at`

// LoadComment memuat komentar bila tiketnya terlihat DAN komentar itu boleh dilihat (Employee tidak
// melihat catatan internal -> 404, bukan 403).
func LoadComment(ctx context.Context, u models.User, id uuid.UUID) (*Comment, error) {
	cond, args := VisibleSQL(u, "t")
	extra := ""
	if !IsStaff(u) {
		extra = ` AND c.kind = 'public'`
	}
	c, err := db.SelectOne[Comment](ctx, `SELECT `+CommentCols+` FROM comments c JOIN tickets t ON t.id = c.ticket_id WHERE c.id = ?::uuid AND `+cond+extra,
		append([]any{id.String()}, args...)...)
	if err != nil {
		var nf *db.NotFoundError
		if errors.As(err, &nf) {
			return nil, ErrNotFound
		}
		return nil, err
	}
	return &c, nil
}

func commentAllowed(u models.User, t *Ticket, kind string) error {
	switch kind {
	case "internal":
		if !IsStaff(u) {
			return ErrForbidden
		}
	case "public":
		if !IsStaff(u) {
			if !t.IsRequester(u) {
				return ErrForbidden // watcher hanya membaca
			}
			if t.Status == "closed" || t.Status == "cancelled" {
				return Conflict("ticket.not_commentable")
			}
		}
	default:
		return Bad("kind", "invalid")
	}
	return nil
}

func checkBody(body string) (string, error) {
	body = strings.TrimSpace(body)
	if body == "" {
		return "", Bad("body", "required")
	}
	if len(body) > richtext.MaxLen {
		return "", Bad("body", "too_long")
	}
	return body, nil
}

// AddComment menambah balasan publik / catatan internal (FR-24, FR-25). Mengembalikan ID komentar.
func AddComment(ctx context.Context, actor models.User, t *Ticket, kind, body string, mentions []uuid.UUID) (uuid.UUID, error) {
	if err := commentAllowed(actor, t, kind); err != nil {
		return uuid.Nil, err
	}
	body, err := checkBody(body)
	if err != nil {
		return uuid.Nil, err
	}
	if len(mentions) > 0 && kind != "internal" {
		return uuid.Nil, Bad("mentions", "invalid")
	}
	var mentioned []uuid.UUID
	seen := map[uuid.UUID]bool{}
	for _, m := range mentions {
		if seen[m] {
			continue
		}
		seen[m] = true
		role, ok := activeRole(ctx, m)
		if !ok || role == models.RoleEmployee || !CanViewTicket(ctx, models.User{ID: m, Role: role}, t.ID) {
			return uuid.Nil, Bad("mentions", "invalid")
		}
		mentioned = append(mentioned, m)
	}
	now := date.Now(ctx)
	id := uuid.Must(uuid.NewV7())
	window := time.Duration(SettingInt(ctx, "comment.edit_minutes", 5)) * time.Minute
	if _, err := db.Exec(ctx, `INSERT INTO comments (id, ticket_id, author_id, kind, body_md, body_html, edited_until, created_at, updated_at)
		VALUES (?::uuid, ?::uuid, ?::uuid, ?, ?, ?, ?, ?, ?)`,
		id.String(), t.ID.String(), actor.ID.String(), kind, body, richtext.Render(body), now.Add(window), now, now); err != nil {
		return uuid.Nil, err
	}
	for _, m := range mentioned {
		if _, err := db.Exec(ctx, `INSERT INTO comment_mentions (comment_id, user_id, created_at) VALUES (?::uuid, ?::uuid, ?)`, id.String(), m.String(), now); err != nil {
			return uuid.Nil, err
		}
	}
	sets, args := `updated_at = ?`, []any{now}
	autoOpen := false
	if kind == "public" {
		if t.IsRequester(actor) && t.Status == "pending" && t.PendingReason != nil && *t.PendingReason == "requester" {
			sets += `, status = 'open', pending_reason = NULL, sla_paused_at = NULL` // balasan pemohon melanjutkan (PRD)
			autoOpen = true
		}
		if IsStaff(actor) && !t.IsRequester(actor) && t.FirstRespondedAt == nil {
			sets += `, first_responded_at = ?`
			args = append(args, now)
		}
	}
	if _, err := db.Exec(ctx, `UPDATE tickets SET `+sets+` WHERE id = ?::uuid`, append(args, t.ID.String())...); err != nil {
		return uuid.Nil, err
	}
	vis := VisPublic
	if kind == "internal" {
		vis = VisInternal
	}
	if err := Event(ctx, t.ID, &actor.ID, "comment.added", vis, nil, nil, map[string]any{"comment_id": id.String(), "kind": kind}); err != nil {
		return uuid.Nil, err
	}
	if autoOpen {
		if err := Event(ctx, t.ID, &actor.ID, "ticket.status_changed", VisPublic, "pending", "open", map[string]any{"auto": "requester_replied"}); err != nil {
			return uuid.Nil, err
		}
	}
	return id, RefreshSearch(ctx, t.ID)
}

// EditComment: hanya penulis, dalam jendela 5 menit (FR-28), revisi lama disimpan (comment_revisions).
func EditComment(ctx context.Context, actor models.User, c *Comment, body string) error {
	if c.AuthorID != actor.ID {
		return &Fail{Status: 403, Code: "comment.not_author"}
	}
	if c.RetractedAt != nil {
		return Conflict("comment.already_retracted")
	}
	now := date.Now(ctx)
	if now.After(c.EditedUntil) {
		return Conflict("comment.edit_window_expired")
	}
	body, err := checkBody(body)
	if err != nil {
		return err
	}
	if body == c.BodyMD {
		return nil
	}
	rev, err := db.SelectOne[int64](ctx, `SELECT count(*) + 1 FROM comment_revisions WHERE comment_id = ?::uuid`, c.ID.String())
	if err != nil {
		return err
	}
	if _, err := db.Exec(ctx, `INSERT INTO comment_revisions (comment_id, revision, body_md, body_html, edited_by, created_at) VALUES (?::uuid, ?, ?, ?, ?::uuid, ?)`,
		c.ID.String(), rev, c.BodyMD, c.BodyHTML, actor.ID.String(), now); err != nil {
		return err
	}
	if _, err := db.Exec(ctx, `UPDATE comments SET body_md = ?, body_html = ?, edited_at = ?, updated_at = ? WHERE id = ?::uuid`,
		body, richtext.Render(body), now, now, c.ID.String()); err != nil {
		return err
	}
	if err := Event(ctx, c.TicketID, &actor.ID, "comment.edited", VisInternal, nil, nil, map[string]any{"comment_id": c.ID.String(), "revision": rev}); err != nil {
		return err
	}
	return RefreshSearch(ctx, c.TicketID)
}

// Retract: Admin "menarik" komentar dengan alasan (soft-retract; baris tidak dihapus). Mengembalikan entri audit.
func Retract(ctx context.Context, actor models.User, c *Comment, reason string) ([]audit.Entry, error) {
	if actor.Role != models.RoleAdmin {
		return nil, ErrForbidden
	}
	reason = strings.TrimSpace(reason)
	if reason == "" || len([]rune(reason)) > 500 {
		return nil, Bad("reason", "reason_required")
	}
	if c.RetractedAt != nil {
		return nil, Conflict("comment.already_retracted")
	}
	now := date.Now(ctx)
	if _, err := db.Exec(ctx, `UPDATE comments SET retracted_at = ?, retracted_by = ?::uuid, retract_reason = ?, updated_at = ? WHERE id = ?::uuid`,
		now, actor.ID.String(), reason, now, c.ID.String()); err != nil {
		return nil, err
	}
	if err := Event(ctx, c.TicketID, &actor.ID, "comment.retracted", VisInternal, nil, nil, map[string]any{"comment_id": c.ID.String(), "reason": reason}); err != nil {
		return nil, err
	}
	if err := RefreshSearch(ctx, c.TicketID); err != nil {
		return nil, err
	}
	return []audit.Entry{{Action: audit.CommentRetracted, ObjectType: "comment", ObjectID: c.ID.String(),
		Meta: map[string]any{"ticket_id": c.TicketID.String(), "reason": reason, "author_id": c.AuthorID.String()}}}, nil
}
