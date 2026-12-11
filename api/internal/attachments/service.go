package attachments

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"mime/multipart"
	"net/http"
	"os"
	"strconv"
	"time"

	"github.com/google/uuid"
	"go.laravel.com/db"
	"go.laravel.com/queue"
	"go.laravel.com/web"
)

// Status pemindaian (FR-33): uploading -> scanning -> clean | infected | failed.
const (
	StatusUploading = "uploading"
	StatusScanning  = "scanning"
	StatusClean     = "clean"
	StatusInfected  = "infected"
	StatusFailed    = "failed"
)

// Row memetakan satu baris tabel attachments.
type Row struct {
	ID            uuid.UUID  `json:"id" db:"id"`
	TicketID      uuid.UUID  `json:"ticket_id" db:"ticket_id"`
	CommentID     *uuid.UUID `json:"comment_id" db:"comment_id"`
	UploaderID    uuid.UUID  `json:"uploader_id" db:"uploader_id"`
	OriginalName  string     `json:"name" db:"original_name"`
	Ext           string     `json:"-" db:"ext"`
	StorageKey    string     `json:"-" db:"storage_key"`
	Mime          string     `json:"mime" db:"mime"`
	SizeBytes     int64      `json:"size_bytes" db:"size_bytes"`
	SHA256        string     `json:"sha256" db:"sha256"`
	ScanStatus    string     `json:"scan_status" db:"scan_status"`
	ScanSignature *string    `json:"-" db:"scan_signature"`
	ScanError     *string    `json:"-" db:"scan_error"`
	ScanAttempts  int        `json:"-" db:"scan_attempts"`
	ScannedAt     *time.Time `json:"scanned_at" db:"scanned_at"`
	Sanitized     bool       `json:"sanitized" db:"sanitized"`
	QuarantinedAt *time.Time `json:"-" db:"quarantined_at"`
	CreatedAt     time.Time  `json:"created_at" db:"created_at"`
	UpdatedAt     time.Time  `json:"-" db:"updated_at"`
}

const rowCols = `id, ticket_id, comment_id, uploader_id, original_name, ext, storage_key, mime, size_bytes,
	sha256::text AS sha256, scan_status, scan_signature, scan_error, scan_attempts, scanned_at, sanitized,
	quarantined_at, created_at, updated_at`

// Get membaca satu lampiran; sql.ErrNoRows -> (nil, nil).
func Get(ctx context.Context, id uuid.UUID) (*Row, error) {
	rows, err := db.Select[Row](ctx, `SELECT `+rowCols+` FROM attachments WHERE id = ?::uuid`, id.String())
	if err != nil || len(rows) == 0 {
		return nil, err
	}
	return &rows[0], nil
}

// ListByTicket mengembalikan semua lampiran tiket (urut unggah). Penyaringan hak per komentar dilakukan pemanggil.
func ListByTicket(ctx context.Context, ticketID uuid.UUID) ([]Row, error) {
	return db.Select[Row](ctx, `SELECT `+rowCols+` FROM attachments WHERE ticket_id = ?::uuid ORDER BY created_at, id`, ticketID.String())
}

// MoveAttachments memindahkan semua lampiran tiket duplikat ke tiket induk saat merge (TC-F03-04).
// Dipanggil tiket-service lewat interface; ikut transaksi pemanggil bila ctx transaksional.
// Komentar ikut dipindah oleh pemanggil, jadi comment_id tetap valid. Batas ukuran tidak diperiksa ulang
// (operasi petugas, bukan unggahan baru).
func MoveAttachments(ctx context.Context, fromTicketID, toTicketID uuid.UUID) (int64, error) {
	res, err := db.Exec(ctx, `UPDATE attachments SET ticket_id = ?::uuid, updated_at = now() WHERE ticket_id = ?::uuid`,
		toTicketID.String(), fromTicketID.String())
	if err != nil {
		return 0, err
	}
	return res.RowsAffected()
}

// Rejection adalah penolakan unggahan yang dipetakan handler ke respons galat stabil.
type Rejection struct {
	Status    int
	Code      string
	Fields    map[string]string
	Violation bool // dihitung sebagai pelanggaran (ATT-11): audit + rate limit
	File      string
}

func (r *Rejection) Error() string { return r.Code }

func reject(status int, code, file string, violation bool, kv ...string) *Rejection {
	f := map[string]string{}
	for i := 0; i+1 < len(kv); i += 2 {
		f[kv[i]] = kv[i+1]
	}
	if file != "" {
		f["file"] = file
	}
	return &Rejection{Status: status, Code: code, Fields: f, Violation: violation, File: file}
}

func i64(n int64) string { return strconv.FormatInt(n, 10) }

// Quota adalah status kuota unggah harian (jendela bergulir 24 jam) seorang pengguna.
type Quota struct {
	LimitBytes     int64 `json:"limit_bytes"`
	UsedBytes      int64 `json:"used_bytes"`
	RemainingBytes int64 `json:"remaining_bytes"`
}

func QuotaFor(ctx context.Context, userID uuid.UUID, l Limits) (Quota, error) {
	used, err := db.SelectOne[int64](ctx,
		`SELECT COALESCE(sum(size_bytes), 0)::bigint FROM attachments WHERE uploader_id = ?::uuid AND created_at > now() - interval '24 hours'`, userID.String())
	if err != nil {
		return Quota{}, err
	}
	return Quota{LimitBytes: l.DailyQuotaBytes, UsedBytes: used, RemainingBytes: max(0, l.DailyQuotaBytes-used)}, nil
}

// ReceiveInput adalah parameter satu permintaan unggah.
type ReceiveInput struct {
	Store      Store
	Limits     Limits
	TicketID   uuid.UUID
	CommentID  *uuid.UUID
	UploaderID uuid.UUID
}

// FieldNames: nama field multipart yang diterima sebagai berkas.
func isFileField(name string) bool { return name == "file" || name == "files" || name == "files[]" }

// Receive membaca multipart SECARA STREAM: tiap berkas ditulis ke disk sambil dihitung SHA-256, dan aliran
// dihentikan begitu melewati batas (per file, total per balasan, sisa kuota) tanpa membaca sisanya.
// Operasi bersifat semua-atau-tidak: bila satu berkas ditolak, berkas lain dari permintaan yang sama dibuang.
// Baris hasil berstatus `scanning` dan job pemindaian sudah didispatch.
func Receive(ctx context.Context, mr *multipart.Reader, in ReceiveInput) (out []Row, err error) {
	var created []Row
	defer func() {
		if err != nil {
			for _, row := range created {
				discard(ctx, in.Store, row)
			}
			out = nil
		}
	}()

	quota, qerr := QuotaFor(ctx, in.UploaderID, in.Limits)
	if qerr != nil {
		return nil, qerr
	}
	if quota.RemainingBytes <= 0 {
		return nil, quotaRejection("", quota)
	}

	var reqTotal int64
	nfiles := 0
	for {
		part, perr := mr.NextPart()
		if perr == io.EOF {
			break
		}
		if perr != nil {
			return nil, streamError(perr, in.Limits)
		}
		if part.FileName() == "" || !isFileField(part.FormName()) {
			_, _ = io.Copy(io.Discard, io.LimitReader(part, 4096))
			continue
		}
		nfiles++
		if nfiles > in.Limits.MaxFilesPerReply {
			return nil, reject(http.StatusUnprocessableEntity, "attachment.too_many_files", "", false, "max_files", strconv.Itoa(in.Limits.MaxFilesPerReply))
		}
		row, rerr := receiveOne(ctx, part, in, &reqTotal, quota)
		if row != nil {
			created = append(created, *row)
		}
		if rerr != nil {
			return nil, rerr
		}
	}
	if nfiles == 0 {
		return nil, reject(http.StatusUnprocessableEntity, "attachment.no_file", "", false)
	}

	// Semua lolos: tandai scanning lalu antrekan pemindaian.
	for _, row := range created {
		if _, err := db.Exec(ctx, `UPDATE attachments SET scan_status = 'scanning', updated_at = now() WHERE id = ?::uuid AND scan_status = 'uploading'`, row.ID.String()); err != nil {
			return nil, err
		}
	}
	committed := created
	created = nil // lolos: jangan dibuang oleh defer
	for _, row := range committed {
		if _, derr := queue.Dispatch(ctx, ScanJob{AttachmentID: row.ID}); derr != nil {
			// Pada queue sync, galat job (mis. pemindai mati) sampai sini; berkas tetap `scanning` (fail closed)
			// dan akan dicoba ulang oleh rekonsiliasi.
			slog.WarnContext(ctx, "pemindaian lampiran belum selesai", "attachment", row.ID, "error", derr)
		}
	}
	for _, row := range committed {
		cur, gerr := Get(ctx, row.ID)
		if gerr != nil || cur == nil {
			return nil, fmt.Errorf("attachments: baca ulang %s: %v", row.ID, gerr)
		}
		out = append(out, *cur)
	}
	return out, nil
}

func quotaRejection(file string, q Quota) *Rejection {
	r := reject(http.StatusTooManyRequests, "attachment.quota_exceeded", file, true,
		"limit_bytes", i64(q.LimitBytes), "used_bytes", i64(q.UsedBytes), "remaining_bytes", i64(max(0, q.RemainingBytes)))
	return r
}

// streamError memetakan galat pembacaan multipart (termasuk body melewati batas rute) ke Rejection.
func streamError(err error, l Limits) error {
	var mbe *http.MaxBytesError
	if errors.As(err, &mbe) || web.StatusOf(err) == http.StatusRequestEntityTooLarge {
		return reject(http.StatusRequestEntityTooLarge, "attachment.request_too_large", "", true, "max_bytes", i64(l.MaxReplyBytes))
	}
	return reject(http.StatusBadRequest, "bad_request", "", false)
}

func receiveOne(ctx context.Context, part *multipart.Part, in ReceiveInput, reqTotal *int64, quota Quota) (*Row, error) {
	l := in.Limits
	name := NormalizeName(part.FileName(), l.MaxNameLen)
	ext, why := CheckName(name)
	if why != NameOK {
		return nil, reject(http.StatusUnprocessableEntity, string(why), name, true, "ext", ext)
	}

	head := make([]byte, HeaderLen)
	n, rerr := io.ReadFull(part, head)
	if rerr != nil && rerr != io.ErrUnexpectedEOF && rerr != io.EOF {
		return nil, streamError(rerr, l)
	}
	head = head[:n]
	if n == 0 {
		return nil, reject(http.StatusUnprocessableEntity, "attachment.empty", name, false)
	}
	kind := DetectKind(head)
	if !MatchExt(ext, kind) {
		return nil, reject(http.StatusUnprocessableEntity, "attachment.type_mismatch", name, true, "ext", ext)
	}

	// Batas efektif untuk berkas ini = yang terkecil dari tiga batas; alasan penolakan mengikuti batas yang tembus.
	capFile := l.MaxFileBytes
	capReply := l.MaxReplyBytes - *reqTotal
	capQuota := quota.RemainingBytes - *reqTotal
	limit := min(capFile, capReply, capQuota)

	tmp, err := in.Store.NewTemp()
	if err != nil {
		return nil, err
	}
	tmpPath := tmp.Name()
	ok := false
	defer func() {
		if !ok {
			_ = tmp.Close()
			_ = os.Remove(tmpPath)
		}
	}()
	h := sha256.New()
	w := io.MultiWriter(tmp, h)
	if _, err := w.Write(head); err != nil {
		return nil, err
	}
	size := int64(n)
	if size <= limit {
		// Baca paling banyak limit-size+1 byte: 1 byte ekstra cukup untuk tahu batas terlampaui.
		c, cerr := io.Copy(w, io.LimitReader(part, limit-size+1))
		size += c
		if cerr != nil {
			return nil, streamError(cerr, l)
		}
	}
	if size > limit {
		switch {
		case size > capFile:
			return nil, reject(http.StatusRequestEntityTooLarge, "attachment.file_too_large", name, true, "max_bytes", i64(capFile))
		case size > capReply:
			return nil, reject(http.StatusRequestEntityTooLarge, "attachment.reply_too_large", name, true, "max_bytes", i64(l.MaxReplyBytes))
		default:
			return nil, quotaRejection(name, quota)
		}
	}
	if err := tmp.Close(); err != nil {
		return nil, err
	}
	*reqTotal += size

	if rej := inspect(tmpPath, ext, kind, name); rej != nil {
		return nil, rej
	}

	key := uuid.NewString()
	row := Row{ID: uuid.New(), TicketID: in.TicketID, CommentID: in.CommentID, UploaderID: in.UploaderID,
		OriginalName: name, Ext: ext, StorageKey: key, Mime: MimeFor(ext), SizeBytes: size, SHA256: hex.EncodeToString(h.Sum(nil))}
	if err := reserve(ctx, row, l); err != nil {
		return nil, err
	}
	if err := in.Store.Commit(tmpPath, key); err != nil {
		_, _ = db.Exec(ctx, `DELETE FROM attachments WHERE id = ?::uuid`, row.ID.String())
		return nil, err
	}
	ok = true
	return &row, nil
}

// inspect memeriksa isi yang sudah di disk: dimensi gambar dari header, struktur ZIP/OOXML/ODF.
func inspect(path, ext string, kind Kind, name string) *Rejection {
	switch {
	case kind.IsImage():
		if _, _, err := ImageSize(path, kind); err != nil {
			if errors.Is(err, ErrImageTooBig) {
				return reject(http.StatusUnprocessableEntity, "attachment.image_dimensions", name, true,
					"max_side", strconv.Itoa(MaxImageSide), "max_megapixels", strconv.Itoa(MaxImagePixels/1_000_000))
			}
			return reject(http.StatusUnprocessableEntity, "attachment.invalid_file", name, true)
		}
	case kind == KindZip:
		if err := InspectZip(path, ext); err != nil {
			switch {
			case errors.Is(err, ErrZipMacro):
				return reject(http.StatusUnprocessableEntity, "attachment.macro_not_allowed", name, true)
			case errors.Is(err, ErrZipRatio), errors.Is(err, ErrZipTooManyEntries):
				return reject(http.StatusUnprocessableEntity, "attachment.zip_suspicious", name, true)
			}
			return reject(http.StatusUnprocessableEntity, "attachment.invalid_file", name, true)
		}
	}
	return nil
}

// reserve memasukkan baris `uploading` secara ATOMIK: kunci advisory per pengguna dan per tiket membuat
// pemeriksaan total (per tiket, per balasan, kuota harian) + INSERT tahan race walau banyak unggahan paralel.
func reserve(ctx context.Context, row Row, l Limits) error {
	return db.Transaction(ctx, func(ctx context.Context) error {
		for _, k := range []string{"att:user:" + row.UploaderID.String(), "att:ticket:" + row.TicketID.String()} {
			if _, err := db.Exec(ctx, `SELECT pg_advisory_xact_lock(hashtextextended(?, 0))`, k); err != nil {
				return err
			}
		}
		ticketUsed, err := db.SelectOne[int64](ctx, `SELECT COALESCE(sum(size_bytes), 0)::bigint FROM attachments WHERE ticket_id = ?::uuid AND scan_status <> 'infected'`, row.TicketID.String())
		if err != nil {
			return err
		}
		if ticketUsed+row.SizeBytes > l.MaxTicketBytes {
			return reject(http.StatusRequestEntityTooLarge, "attachment.ticket_too_large", row.OriginalName, true,
				"max_bytes", i64(l.MaxTicketBytes), "remaining_bytes", i64(max(0, l.MaxTicketBytes-ticketUsed)))
		}
		if row.CommentID != nil {
			var g struct {
				Bytes int64 `db:"bytes"`
				Count int64 `db:"count"`
			}
			if err := db.SelectOneInto(ctx, &g, `SELECT COALESCE(sum(size_bytes), 0)::bigint AS bytes, count(*)::bigint AS count FROM attachments WHERE comment_id = ?::uuid AND scan_status <> 'infected'`, row.CommentID.String()); err != nil {
				return err
			}
			if g.Bytes+row.SizeBytes > l.MaxReplyBytes {
				return reject(http.StatusRequestEntityTooLarge, "attachment.reply_too_large", row.OriginalName, true, "max_bytes", i64(l.MaxReplyBytes))
			}
			if g.Count+1 > int64(l.MaxFilesPerReply) {
				return reject(http.StatusUnprocessableEntity, "attachment.too_many_files", row.OriginalName, false, "max_files", strconv.Itoa(l.MaxFilesPerReply))
			}
		}
		q, err := QuotaFor(ctx, row.UploaderID, l)
		if err != nil {
			return err
		}
		if row.SizeBytes > q.RemainingBytes {
			return quotaRejection(row.OriginalName, q)
		}
		_, err = db.Exec(ctx, `INSERT INTO attachments (id, ticket_id, comment_id, uploader_id, original_name, ext, storage_key, mime, size_bytes, sha256, scan_status)
			VALUES (?::uuid, ?::uuid, ?::uuid, ?::uuid, ?, ?, ?, ?, ?, ?, 'uploading')`,
			row.ID.String(), row.TicketID.String(), ptrStr(row.CommentID), row.UploaderID.String(),
			row.OriginalName, row.Ext, row.StorageKey, row.Mime, row.SizeBytes, row.SHA256)
		return err
	})
}

func ptrStr(id *uuid.UUID) any {
	if id == nil {
		return nil
	}
	return id.String()
}

// discard membatalkan satu lampiran yang belum selesai (baris + berkas).
func discard(ctx context.Context, st Store, row Row) {
	_, _ = db.Exec(ctx, `DELETE FROM attachments WHERE id = ?::uuid AND scan_status IN ('uploading','scanning')`, row.ID.String())
	_ = st.Remove(row.StorageKey)
}
