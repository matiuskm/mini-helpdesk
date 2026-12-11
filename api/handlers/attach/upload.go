package attach

import (
	"errors"
	"net/http"

	"github.com/google/uuid"
	"go.laravel.com/auth"
	"go.laravel.com/db"
	"go.laravel.com/web"

	"app/internal/apierr"
	"app/internal/attachments"
	"app/internal/audit"
	"app/internal/lockout"
	"app/models"
)

// Upload (POST /api/tickets/{id}/attachments[?comment_id=...]): multipart di-STREAM ke disk.
// Field berkas: `file` atau `files` (boleh banyak). Semua-atau-tidak. Respons 201 berisi lampiran
// (status `scanning` atau `clean` bila pemindaian sudah selesai) dan sisa kuota harian (TC-F05-09).
func Upload(r *web.Request) *web.Response {
	user := auth.User[models.User](r)
	if user == nil {
		return apierr.Unauthorized()
	}
	ticketID, ok := pathUUID(r, "id")
	if !ok {
		return apierr.NotFound()
	}
	acc := attachments.CurrentAccess()
	if !acc.CanViewTicket(r, *user, ticketID) {
		return apierr.NotFound() // tidak membocorkan keberadaan tiket (SEC-01)
	}
	if !acc.CanUpload(r, *user, ticketID) {
		return apierr.Forbidden()
	}

	var commentID *uuid.UUID
	if c := r.URL.Query().Get("comment_id"); c != "" {
		id, err := uuid.Parse(c)
		if err != nil {
			return apierr.Invalid(map[string]string{"comment_id": "invalid"})
		}
		// Hanya penulis komentar itu sendiri yang boleh melampirkan, dan komentar harus milik tiket ini.
		n, err := db.SelectOne[int64](r, `SELECT count(*) FROM comments WHERE id = ?::uuid AND ticket_id = ?::uuid AND author_id = ?::uuid`,
			id.String(), ticketID.String(), user.ID.String())
		if err != nil {
			return web.Fail(err)
		}
		if n == 0 {
			return apierr.NotFound()
		}
		if !acc.CanViewComment(r, *user, id) {
			return apierr.NotFound()
		}
		commentID = &id
	}

	if left, err := lockout.Check(r, violationKey(user.ID)); err == nil && left > 0 {
		return apierr.Locked("attachment.rate_limited", left)
	}

	limits := attachments.LoadLimits(r)
	mr, err := r.MultipartReader()
	if err != nil {
		return apierr.New(http.StatusUnsupportedMediaType, "attachment.multipart_required")
	}
	rows, err := attachments.Receive(r, mr, attachments.ReceiveInput{
		Store: attachments.StoreFromEnv(), Limits: limits, TicketID: ticketID, CommentID: commentID, UploaderID: user.ID,
	})
	if err != nil {
		var rej *attachments.Rejection
		if errors.As(err, &rej) {
			recordViolation(r, user, ticketID, rej)
			return apierr.WithFields(rej.Status, rej.Code, rej.Fields)
		}
		return web.Fail(err)
	}

	views := make([]view, 0, len(rows))
	for _, row := range rows {
		views = append(views, toView(row))
		audit.Log(r, audit.Entry{Action: audit.AttachmentUploaded, ObjectType: "attachment", ObjectID: row.ID.String(),
			Meta: map[string]any{"ticket_id": ticketID.String(), "size_bytes": row.SizeBytes, "ext": row.Ext}})
	}
	quota, _ := attachments.QuotaFor(r, user.ID, limits)
	return web.JSON(map[string]any{"data": views, "quota": quota}).WithStatus(http.StatusCreated)
}

// recordViolation mencatat pelanggaran ke audit dan menghitungnya untuk rate-limit (ATT-11).
func recordViolation(r *web.Request, user *models.User, ticketID uuid.UUID, rej *attachments.Rejection) {
	if !rej.Violation {
		return
	}
	action := audit.AttachmentRejected
	if rej.Code == "attachment.quota_exceeded" {
		action = audit.AttachmentQuotaHit
	}
	audit.Log(r, audit.Entry{Action: action, ObjectType: "ticket", ObjectID: ticketID.String(),
		Meta: map[string]any{"code": rej.Code, "file": rej.File}})
	if left, err := lockout.Fail(r, violationKey(user.ID), violationPolicy); err == nil && left > 0 {
		audit.Log(r, audit.Entry{Action: audit.AttachmentRateLimited, ObjectType: "user", ObjectID: user.ID.String(),
			Meta: map[string]any{"retry_after": left}})
	}
}

// Quota (GET /api/attachments/quota): sisa kuota unggah harian dan batas yang berlaku bagi pengguna.
func Quota(r *web.Request) *web.Response {
	user := auth.User[models.User](r)
	limits := attachments.LoadLimits(r)
	q, err := attachments.QuotaFor(r, user.ID, limits)
	if err != nil {
		return web.Fail(err)
	}
	return web.JSON(map[string]any{"quota": q, "limits": limits})
}
