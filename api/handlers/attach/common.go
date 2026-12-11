// Package attach berisi endpoint lampiran aman (F-05): unggah stream, unduh terotorisasi, daftar,
// kuota, serta dashboard penyimpanan & pengaturan untuk Admin.
package attach

import (
	"fmt"
	"net/http"
	"strings"
	"time"

	"github.com/google/uuid"
	"go.laravel.com/web"

	"app/internal/attachments"
	"app/internal/lockout"
)

// UploadPattern adalah pola rute unggah (dipakai StreamBody untuk menandai rute tanpa parse otomatis).
const UploadPattern = "/api/tickets/{id}/attachments"

// StreamBody mencegah framework mem-parse multipart ke berkas sementara SEBELUM handler (termasuk dari
// middleware CSRF): handler membaca aliran sendiri sehingga batas ukuran dapat menghentikan unggahan
// begitu terlampaui. Dipasang di awal stack Web (bootstrap), hanya berlaku untuk rute unggah.
type StreamBody struct{}

func (StreamBody) Handle(r *web.Request, next web.Next) *web.Response {
	if r.Method == http.MethodPost {
		if rt := r.Route(); rt.URI == UploadPattern {
			rt.Standard = true
			r.SetRoute(rt)
		}
	}
	return next(r)
}

// Pelanggaran (file ditolak, terinfeksi, kuota habis) dihitung per pengguna (ATT-11):
// 10 pelanggaran dalam 15 menit mengunci unggahan 15 menit.
var violationPolicy = lockout.Policy{Max: 10, Window: 15 * time.Minute, Lock: 15 * time.Minute}

func violationKey(userID uuid.UUID) string { return lockout.UserKey("attviol", userID.String()) }

func pathUUID(r *web.Request, name string) (uuid.UUID, bool) {
	id, err := uuid.Parse(r.PathValue(name))
	return id, err == nil
}

// view adalah bentuk lampiran yang dikirim ke klien (daftar putih; storage_key tidak pernah keluar).
type view struct {
	ID         uuid.UUID  `json:"id"`
	TicketID   uuid.UUID  `json:"ticket_id"`
	CommentID  *uuid.UUID `json:"comment_id"`
	UploaderID uuid.UUID  `json:"uploader_id"`
	Name       string     `json:"name"`
	Mime       string     `json:"mime"`
	SizeBytes  int64      `json:"size_bytes"`
	ScanStatus string     `json:"scan_status"`
	Sanitized  bool       `json:"sanitized"`
	// Previewable: gambar bersih yang sudah disanitasi boleh ditampilkan inline (?inline=1).
	Previewable bool       `json:"previewable"`
	CreatedAt   time.Time  `json:"created_at"`
	ScannedAt   *time.Time `json:"scanned_at"`
	DownloadURL string     `json:"download_url,omitempty"`
}

func toView(a attachments.Row) view {
	v := view{ID: a.ID, TicketID: a.TicketID, CommentID: a.CommentID, UploaderID: a.UploaderID, Name: a.OriginalName,
		Mime: a.Mime, SizeBytes: a.SizeBytes, ScanStatus: a.ScanStatus, Sanitized: a.Sanitized,
		Previewable: previewable(a), CreatedAt: a.CreatedAt, ScannedAt: a.ScannedAt}
	if a.ScanStatus == attachments.StatusClean {
		v.DownloadURL = "/api/attachments/" + a.ID.String() + "/download"
	}
	return v
}

func previewable(a attachments.Row) bool {
	return a.ScanStatus == attachments.StatusClean && a.Sanitized && attachments.IsImageExt(a.Ext)
}

// contentDisposition membangun header RFC 6266/5987: fallback ASCII + filename* UTF-8 ter-encode persen.
func contentDisposition(kind, name string) string {
	var ascii strings.Builder
	for _, c := range name {
		switch {
		case c < 0x20 || c >= 0x7f || c == '"' || c == '\\' || c == '/' || c == '%' || c == ';':
			ascii.WriteByte('_')
		default:
			ascii.WriteRune(c)
		}
	}
	var enc strings.Builder
	for _, b := range []byte(name) {
		if b < 0x80 && (b >= '0' && b <= '9' || b >= 'a' && b <= 'z' || b >= 'A' && b <= 'Z' || strings.IndexByte("!#$&+-.^_`|~", b) >= 0) {
			enc.WriteByte(b)
		} else {
			fmt.Fprintf(&enc, "%%%02X", b)
		}
	}
	return fmt.Sprintf(`%s; filename="%s"; filename*=UTF-8''%s`, kind, ascii.String(), enc.String())
}
