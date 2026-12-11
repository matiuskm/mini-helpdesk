package attach

import (
	"io"
	"net/http"
	"strconv"

	"github.com/google/uuid"
	"go.laravel.com/auth"
	"go.laravel.com/db"
	"go.laravel.com/web"

	"app/internal/apierr"
	"app/internal/attachments"
	"app/internal/audit"
	"app/models"
)

// canSee menerapkan ATT-09: hak atas tiket, dan bila lampiran milik komentar, hak atas komentar itu
// (catatan internal tidak terlihat Employee). Hasil false diperlakukan sebagai 404.
func canSee(r *web.Request, user *models.User, a attachments.Row, cache map[uuid.UUID]bool) bool {
	acc := attachments.CurrentAccess()
	if !acc.CanViewTicket(r, *user, a.TicketID) {
		return false
	}
	if a.CommentID == nil {
		return true
	}
	if v, hit := cache[*a.CommentID]; hit {
		return v
	}
	ok := acc.CanViewComment(r, *user, *a.CommentID)
	cache[*a.CommentID] = ok
	return ok
}

// Download (GET /api/attachments/{id}/download[?inline=1]): hanya berkas `clean`, setelah otorisasi dan
// verifikasi SHA-256 (ATT-08); disajikan streaming dari disk dengan header aman (ATT-04, TC-F05-11).
func Download(r *web.Request) *web.Response {
	user := auth.User[models.User](r)
	id, ok := pathUUID(r, "id")
	if !ok {
		return apierr.NotFound()
	}
	row, err := attachments.Get(r, id)
	if err != nil {
		return web.Fail(err)
	}
	if row == nil {
		return apierr.NotFound()
	}
	if !canSee(r, user, *row, map[uuid.UUID]bool{}) {
		return apierr.NotFound()
	}
	if row.ScanStatus != attachments.StatusClean {
		return apierr.WithFields(http.StatusConflict, "attachment.not_available", map[string]string{"scan_status": row.ScanStatus})
	}

	f, err := attachments.StoreFromEnv().Open(row.StorageKey)
	if err != nil {
		return web.Fail(err)
	}
	sum, err := attachments.FileSHA256(f)
	if err != nil {
		f.Close()
		return web.Fail(err)
	}
	if sum != row.SHA256 { // berkas berubah di disk
		f.Close()
		_, _ = db.Exec(r, `UPDATE attachments SET scan_status = 'failed', scan_error = 'integrity', updated_at = now() WHERE id = ?::uuid`, row.ID.String())
		audit.Log(r, audit.Entry{Action: audit.AttachmentIntegrity, ObjectType: "attachment", ObjectID: row.ID.String(),
			Meta: map[string]any{"ticket_id": row.TicketID.String()}})
		return apierr.WithFields(http.StatusConflict, "attachment.not_available", map[string]string{"scan_status": attachments.StatusFailed})
	}
	if _, err := f.Seek(0, io.SeekStart); err != nil {
		f.Close()
		return web.Fail(err)
	}

	kind := "attachment"
	if r.URL.Query().Get("inline") == "1" && previewable(*row) {
		kind = "inline" // hanya gambar bersih yang sudah disanitasi
	}
	res := web.Stream(func(w io.Writer) error {
		defer f.Close()
		_, err := io.Copy(w, f)
		return err
	})
	return res.
		WithHeader("Content-Type", row.Mime).
		WithHeader("Content-Length", strconv.FormatInt(row.SizeBytes, 10)).
		WithHeader("Content-Disposition", contentDisposition(kind, row.OriginalName)).
		WithHeader("X-Content-Type-Options", "nosniff").
		WithHeader("Content-Security-Policy", "default-src 'none'; sandbox").
		WithHeader("Cross-Origin-Resource-Policy", "same-origin").
		WithHeader("Cache-Control", "private, no-store")
}

// List (GET /api/tickets/{id}/attachments): lampiran yang boleh dilihat pemanggil.
func List(r *web.Request) *web.Response {
	user := auth.User[models.User](r)
	ticketID, ok := pathUUID(r, "id")
	if !ok {
		return apierr.NotFound()
	}
	if !attachments.CurrentAccess().CanViewTicket(r, *user, ticketID) {
		return apierr.NotFound()
	}
	rows, err := attachments.ListByTicket(r, ticketID)
	if err != nil {
		return web.Fail(err)
	}
	cache := map[uuid.UUID]bool{}
	out := make([]view, 0, len(rows))
	for _, a := range rows {
		if a.ScanStatus == attachments.StatusUploading {
			continue
		}
		if a.CommentID != nil && !canSee(r, user, a, cache) {
			continue
		}
		out = append(out, toView(a))
	}
	return web.JSON(map[string]any{"data": out})
}
