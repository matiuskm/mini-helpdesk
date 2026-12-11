package audit

import (
	"context"
	"encoding/json"
	"log/slog"

	"go.laravel.com/db"
)

// Aksi lampiran (F-05, ATT-05/ATT-11).
const (
	AttachmentUploaded     = "attachment.uploaded"
	AttachmentRejected     = "attachment.rejected"
	AttachmentQuotaHit     = "attachment.quota_exceeded"
	AttachmentInfected     = "attachment.infected"
	AttachmentScanFailed   = "attachment.scan_failed"
	AttachmentIntegrity    = "attachment.integrity_failed"
	AttachmentDownloaded   = "attachment.downloaded"
	AttachmentOrphanPurged = "attachment.orphans_purged"
	AttachmentRateLimited  = "attachment.rate_limited"
)

// LogContext mencatat audit dari konteks tanpa request HTTP (worker/job terjadwal).
// Pelaku diambil dari e.Actor (boleh nil = sistem). Kegagalan hanya dilog.
func LogContext(ctx context.Context, e Entry) {
	var actorArg any
	if e.Actor != nil {
		actorArg = e.Actor.String()
	}
	meta := []byte("{}")
	if len(e.Meta) > 0 {
		if b, err := json.Marshal(e.Meta); err == nil {
			meta = b
		}
	}
	if _, err := db.Exec(ctx,
		`INSERT INTO audit_logs (actor_id, action, object_type, object_id, meta)
		 VALUES (?::uuid, ?, NULLIF(?, ''), NULLIF(?, ''), ?::jsonb)`,
		actorArg, e.Action, e.ObjectType, e.ObjectID, string(meta)); err != nil {
		slog.ErrorContext(ctx, "audit log gagal ditulis", "action", e.Action, "error", err)
	}
}
