package tickets

import (
	"context"
	"errors"
	"strings"

	"github.com/google/uuid"
	"go.laravel.com/date"
	"go.laravel.com/db"

	"app/internal/audit"
	"app/models"
)

// ---------- Hook lampiran (diimplementasikan modul lampiran, agent B) ----------

// AttachmentMover memindahkan lampiran saat tiket digabung (FR-18). Implementasi bawaan: no-op.
// Dipanggil DI DALAM transaksi merge; kembalikan galat untuk membatalkan merge.
type AttachmentMover interface {
	MoveAttachments(ctx context.Context, fromTicket, toTicket uuid.UUID) error
}

type noopMover struct{}

func (noopMover) MoveAttachments(context.Context, uuid.UUID, uuid.UUID) error { return nil }

var attachments AttachmentMover = noopMover{}

// SetAttachmentMover dipasang saat registrasi rute modul lampiran (satu kali, saat startup).
func SetAttachmentMover(m AttachmentMover) {
	if m != nil {
		attachments = m
	}
}

// ---------- Watcher (FR-17) ----------

// AddWatcher: staf boleh menambah siapa pun; pemohon (Employee) hanya pengguna ber-role employee.
func AddWatcher(ctx context.Context, actor models.User, t *Ticket, target uuid.UUID) error {
	if !IsStaff(actor) && !t.IsRequester(actor) {
		return ErrForbidden
	}
	role, ok := activeRole(ctx, target)
	if !ok || (!IsStaff(actor) && role != models.RoleEmployee) {
		return Bad("user", "invalid")
	}
	res, err := db.Exec(ctx, `INSERT INTO ticket_watchers (ticket_id, user_id, added_by, created_at) VALUES (?::uuid, ?::uuid, ?::uuid, ?) ON CONFLICT DO NOTHING`,
		t.ID.String(), target.String(), actor.ID.String(), date.Now(ctx))
	if err != nil {
		return err
	}
	if n, _ := res.RowsAffected(); n > 0 {
		return Event(ctx, t.ID, &actor.ID, "watcher.added", VisInternal, nil, refOf(ctx, &target), nil)
	}
	return nil
}

func RemoveWatcher(ctx context.Context, actor models.User, t *Ticket, target uuid.UUID) error {
	if !IsStaff(actor) && !t.IsRequester(actor) && actor.ID != target {
		return ErrForbidden
	}
	if !IsStaff(actor) {
		if role, ok := db.SelectOne[string](ctx, `SELECT role FROM users WHERE id = ?::uuid`, target.String()); ok == nil && role != models.RoleEmployee {
			return ErrNotFound // watcher staf tidak terlihat oleh Employee
		}
	}
	res, err := db.Exec(ctx, `DELETE FROM ticket_watchers WHERE ticket_id = ?::uuid AND user_id = ?::uuid`, t.ID.String(), target.String())
	if err != nil {
		return err
	}
	if n, _ := res.RowsAffected(); n > 0 {
		return Event(ctx, t.ID, &actor.ID, "watcher.removed", VisInternal, refOf(ctx, &target), nil, nil)
	}
	return nil
}

// ---------- Relasi tiket (FR-18) ----------

const (
	LinkParent  = "parent"
	LinkChild   = "child"
	LinkRelated = "related"
)

// AddLink: staf menautkan tiket ini dengan target (target harus terlihat oleh pemanggil).
func AddLink(ctx context.Context, actor models.User, t *Ticket, kind string, targetID uuid.UUID) (uuid.UUID, error) {
	if !IsStaff(actor) {
		return uuid.Nil, ErrForbidden
	}
	if targetID == t.ID {
		return uuid.Nil, Bad("target_id", "invalid")
	}
	if _, err := Load(ctx, actor, targetID); err != nil {
		if errors.Is(err, ErrNotFound) {
			return uuid.Nil, Bad("target_id", "not_found")
		}
		return uuid.Nil, err
	}
	a, b, typ := t.ID, targetID, "related"
	switch kind {
	case LinkParent: // target adalah induk dari tiket ini
		a, b, typ = targetID, t.ID, "parent_of"
	case LinkChild: // tiket ini induk dari target
		a, b, typ = t.ID, targetID, "parent_of"
	case LinkRelated:
	default:
		return uuid.Nil, Bad("type", "invalid")
	}
	id := uuid.Must(uuid.NewV7())
	res, err := db.Exec(ctx, `INSERT INTO ticket_links (id, ticket_id, linked_id, type, created_by, created_at) VALUES (?::uuid, ?::uuid, ?::uuid, ?, ?::uuid, ?)
		ON CONFLICT DO NOTHING`, id.String(), a.String(), b.String(), typ, actor.ID.String(), date.Now(ctx))
	if err != nil {
		return uuid.Nil, err
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return uuid.Nil, Conflict("link.exists")
	}
	if err := Event(ctx, t.ID, &actor.ID, "link.added", VisInternal, nil, map[string]any{"type": kind, "ticket_id": targetID.String()}, nil); err != nil {
		return uuid.Nil, err
	}
	return id, nil
}

func RemoveLink(ctx context.Context, actor models.User, t *Ticket, linkID uuid.UUID) error {
	if !IsStaff(actor) {
		return ErrForbidden
	}
	res, err := db.Exec(ctx, `DELETE FROM ticket_links WHERE id = ?::uuid AND (ticket_id = ?::uuid OR linked_id = ?::uuid)`, linkID.String(), t.ID.String(), t.ID.String())
	if err != nil {
		return err
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return ErrNotFound
	}
	return Event(ctx, t.ID, &actor.ID, "link.removed", VisInternal, map[string]any{"link_id": linkID.String()}, nil, nil)
}

// Merge menggabungkan tiket duplikat `child` ke induk `target` (TC-F03-04): komentar dipindah ke induk,
// lampiran lewat hook, tiket anak Closed + tautan duplicate_of. Pemohon/watcher anak menjadi watcher induk.
func Merge(ctx context.Context, actor models.User, child, target *Ticket) ([]audit.Entry, error) {
	if !IsStaff(actor) {
		return nil, ErrForbidden
	}
	if child.ID == target.ID || child.MergedIntoID != nil || target.MergedIntoID != nil ||
		child.Status == "closed" || child.Status == "cancelled" || target.Status == "closed" || target.Status == "cancelled" {
		return nil, Conflict("ticket.merge_invalid")
	}
	now := date.Now(ctx)
	cid, tid := child.ID.String(), target.ID.String()
	if _, err := db.Exec(ctx, `UPDATE comments SET origin_ticket_id = COALESCE(origin_ticket_id, ticket_id), ticket_id = ?::uuid, updated_at = ? WHERE ticket_id = ?::uuid`, tid, now, cid); err != nil {
		return nil, err
	}
	if err := attachments.MoveAttachments(ctx, child.ID, target.ID); err != nil {
		return nil, err
	}
	if _, err := db.Exec(ctx, `DELETE FROM ticket_links WHERE LEAST(ticket_id, linked_id) = LEAST(?::uuid, ?::uuid) AND GREATEST(ticket_id, linked_id) = GREATEST(?::uuid, ?::uuid)`, cid, tid, cid, tid); err != nil {
		return nil, err
	}
	if _, err := db.Exec(ctx, `INSERT INTO ticket_links (ticket_id, linked_id, type, created_by, created_at) VALUES (?::uuid, ?::uuid, 'duplicate_of', ?::uuid, ?)`, cid, tid, actor.ID.String(), now); err != nil {
		return nil, err
	}
	if _, err := db.Exec(ctx, `INSERT INTO ticket_watchers (ticket_id, user_id, added_by, created_at)
		SELECT ?::uuid, u, ?::uuid, ? FROM (SELECT requester_id AS u FROM tickets WHERE id = ?::uuid UNION SELECT user_id FROM ticket_watchers WHERE ticket_id = ?::uuid) x
		ON CONFLICT DO NOTHING`, tid, actor.ID.String(), now, cid, cid); err != nil {
		return nil, err
	}
	if _, err := db.Exec(ctx, `UPDATE tickets SET status = 'closed', pending_reason = NULL, sla_paused_at = NULL, closed_at = ?, merged_into_id = ?::uuid, updated_at = ? WHERE id = ?::uuid`, now, tid, now, cid); err != nil {
		return nil, err
	}
	if _, err := db.Exec(ctx, `UPDATE tickets SET updated_at = ? WHERE id = ?::uuid`, now, tid); err != nil {
		return nil, err
	}
	meta := map[string]any{"into": target.Number, "from": child.Number}
	if err := Event(ctx, child.ID, &actor.ID, "ticket.merged", VisPublic, child.Status, "closed", map[string]any{"into": target.Number, "into_id": tid}); err != nil {
		return nil, err
	}
	if err := Event(ctx, target.ID, &actor.ID, "ticket.merged_in", VisPublic, nil, nil, meta); err != nil {
		return nil, err
	}
	if err := RefreshSearch(ctx, child.ID); err != nil {
		return nil, err
	}
	if err := RefreshSearch(ctx, target.ID); err != nil {
		return nil, err
	}
	return []audit.Entry{{Action: audit.TicketMerged, ObjectType: "ticket", ObjectID: cid, Meta: map[string]any{"from": child.Number, "into": target.Number, "into_id": tid}}}, nil
}

// ParseUUIDs mengubah daftar string menjadi UUID unik; ok=false bila ada yang tidak valid.
func ParseUUIDs(in []string) ([]uuid.UUID, bool) {
	seen := map[uuid.UUID]bool{}
	var out []uuid.UUID
	for _, s := range in {
		id, err := uuid.Parse(strings.TrimSpace(s))
		if err != nil {
			return nil, false
		}
		if !seen[id] {
			seen[id] = true
			out = append(out, id)
		}
	}
	return out, true
}
