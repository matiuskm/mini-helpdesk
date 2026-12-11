package attachments

import (
	"context"
	"crypto/sha256"
	"database/sql"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"os"
	"time"

	"github.com/google/uuid"
	"go.laravel.com/db"
	"go.laravel.com/event"
	"go.laravel.com/queue"

	"app/events"
	"app/internal/audit"
)

// ScanJob memindai satu lampiran secara asinkron (ATT-05). Jika pemindai tidak terjangkau, job GAGAL
// dan dicoba ulang dengan backoff; berkas tetap `scanning` sehingga tidak bisa diunduh (fail closed).
type ScanJob struct {
	AttachmentID uuid.UUID
}

func (ScanJob) JobName() string { return "attachments.scan" }

func (ScanJob) JobOptions() queue.Options {
	return queue.Options{
		Tries:   12,
		Backoff: []time.Duration{15 * time.Second, 30 * time.Second, time.Minute, 2 * time.Minute, 5 * time.Minute},
		Timeout: 3 * time.Minute,
	}
}

func (j ScanJob) Handle(ctx context.Context) error {
	return ScanOne(ctx, StoreFromEnv(), CurrentScanner(), j.AttachmentID)
}

// ReconcileJob: dijadwalkan; mencoba ulang berkas `scanning` yang macet dan menandai yang kedaluwarsa.
type ReconcileJob struct{}

func (ReconcileJob) JobName() string { return "attachments.reconcile" }
func (ReconcileJob) Handle(ctx context.Context) error {
	_, _, err := Reconcile(ctx)
	return err
}

// CleanupJob: dijadwalkan; menghapus file yatim > 24 jam (FR-36).
type CleanupJob struct{}

func (CleanupJob) JobName() string { return "attachments.cleanup" }
func (CleanupJob) Handle(ctx context.Context) error {
	_, err := Cleanup(ctx, StoreFromEnv())
	return err
}

const (
	// OrphanAge: upload yang tak selesai dibersihkan setelah 24 jam (FR-36).
	OrphanAge = 24 * time.Hour
	// StuckAfter: `scanning` tanpa kemajuan selama ini diantrekan ulang.
	StuckAfter = 15 * time.Minute
	// ScanDeadline: setelah ini `scanning` ditandai failed (pemindai mati sangat lama).
	ScanDeadline = 24 * time.Hour
)

func fileSHA(f *os.File) (string, error) {
	h := sha256.New()
	if _, err := io.Copy(h, f); err != nil {
		return "", err
	}
	return hex.EncodeToString(h.Sum(nil)), nil
}

func markFailed(ctx context.Context, row *Row, code string) error {
	if _, err := db.Exec(ctx, `UPDATE attachments SET scan_status = 'failed', scan_error = ?, scanned_at = now(), updated_at = now()
		WHERE id = ?::uuid AND scan_status = 'scanning'`, code, row.ID.String()); err != nil {
		return err
	}
	act := audit.AttachmentScanFailed
	if code == "integrity" {
		act = audit.AttachmentIntegrity
	}
	audit.LogContext(ctx, audit.Entry{Action: act, ObjectType: "attachment", ObjectID: row.ID.String(),
		Meta: map[string]any{"ticket_id": row.TicketID.String(), "reason": code}})
	return nil
}

// ScanOne memproses satu lampiran. Mengembalikan galat hanya bila perlu dicoba ulang.
func ScanOne(ctx context.Context, st Store, sc Scanner, id uuid.UUID) error {
	row, err := Get(ctx, id)
	if err != nil {
		return err
	}
	if row == nil {
		return queue.Delete()
	}
	if row.ScanStatus != StatusScanning {
		return nil // sudah diproses (idempoten)
	}
	path, err := st.Path(row.StorageKey)
	if err != nil {
		return markFailed(ctx, row, "bad_key")
	}
	f, err := os.Open(path)
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return markFailed(ctx, row, "file_missing")
		}
		return err
	}
	defer f.Close()

	// 1. Integritas (ATT-08).
	sum, err := fileSHA(f)
	if err != nil {
		return err
	}
	if sum != row.SHA256 {
		return markFailed(ctx, row, "integrity")
	}
	// 2. ZIP: periksa jumlah entri & rasio kompresi tanpa ekstraksi (ATT-07).
	kind := allowed[row.Ext].kind
	if kind == KindZip {
		if err := InspectZip(path, row.Ext); err != nil {
			return markFailed(ctx, row, "zip_suspicious")
		}
	}
	// 3. ClamAV (fail closed).
	if _, err := f.Seek(0, io.SeekStart); err != nil {
		return err
	}
	res, err := sc.Scan(ctx, f)
	switch {
	case errors.Is(err, ErrScannerUnavailable):
		_, _ = db.Exec(ctx, `UPDATE attachments SET scan_attempts = scan_attempts + 1, scan_error = 'scanner_unavailable', updated_at = now()
			WHERE id = ?::uuid AND scan_status = 'scanning'`, row.ID.String())
		return err
	case errors.Is(err, ErrScanRejected):
		return markFailed(ctx, row, "scan_rejected")
	case err != nil:
		return err
	}
	if res.Infected {
		return quarantine(ctx, st, row, res.Signature)
	}
	// 4. Sanitasi gambar (ATT-06), lalu 5. tandai bersih.
	return finishClean(ctx, st, row, kind, path)
}

func quarantine(ctx context.Context, st Store, row *Row, sig string) error {
	if err := st.Quarantine(row.StorageKey); err != nil && !errors.Is(err, os.ErrNotExist) {
		return fmt.Errorf("karantina: %w", err)
	}
	if _, err := db.Exec(ctx, `UPDATE attachments SET scan_status = 'infected', scan_signature = ?, scan_error = NULL,
		quarantined_at = now(), scanned_at = now(), updated_at = now() WHERE id = ?::uuid AND scan_status = 'scanning'`, sig, row.ID.String()); err != nil {
		return err
	}
	uploader := row.UploaderID
	audit.LogContext(ctx, audit.Entry{Action: audit.AttachmentInfected, ObjectType: "attachment", ObjectID: row.ID.String(),
		Meta: map[string]any{"ticket_id": row.TicketID.String(), "uploader_id": uploader.String(), "signature": sig, "name": row.OriginalName}})
	// Notifikasi Admin: belum ada tabel notifikasi (P-03). Event ini yang akan didengarkan listener-nya.
	if err := event.Dispatch(ctx, events.AttachmentInfected{AttachmentID: row.ID, TicketID: row.TicketID, UploaderID: uploader, Signature: sig}); err != nil {
		slog.WarnContext(ctx, "event AttachmentInfected gagal", "error", err)
	}
	return nil
}

func finishClean(ctx context.Context, st Store, row *Row, kind Kind, path string) error {
	newSize, newSum, sanitized := row.SizeBytes, row.SHA256, false
	var tmpPath string
	if kind.IsImage() {
		tmp, err := st.NewTemp()
		if err != nil {
			return err
		}
		tmpPath = tmp.Name()
		defer os.Remove(tmpPath) // no-op setelah rename
		h := sha256.New()
		cw := &countWriter{w: io.MultiWriter(tmp, h)}
		ok, rerr := Reencode(path, kind, cw)
		cerr := tmp.Close()
		switch {
		case errors.Is(rerr, ErrImageInvalid) || errors.Is(rerr, ErrImageTooBig):
			return markFailed(ctx, row, "image_invalid")
		case rerr != nil:
			return rerr
		case cerr != nil:
			return cerr
		}
		// Hasil lebih besar dari batas keras: pertahankan asli (tidak dipratinjau inline, hanya diunduh).
		if ok && cw.n > 0 && cw.n <= Hard.MaxFileBytes {
			newSize, newSum, sanitized = cw.n, hex.EncodeToString(h.Sum(nil)), true
		} else {
			tmpPath = ""
		}
	}
	return db.Transaction(ctx, func(ctx context.Context) error {
		res, err := db.Exec(ctx, `UPDATE attachments SET scan_status = 'clean', scan_error = NULL, scanned_at = now(), updated_at = now(),
			size_bytes = ?, sha256 = ?, sanitized = ? WHERE id = ?::uuid AND scan_status = 'scanning'`,
			newSize, newSum, sanitized, row.ID.String())
		if err != nil {
			return err
		}
		if n, _ := res.RowsAffected(); n == 0 {
			return nil
		}
		if tmpPath != "" {
			return st.Replace(tmpPath, row.StorageKey)
		}
		return nil
	})
}

type countWriter struct {
	w io.Writer
	n int64
}

func (c *countWriter) Write(p []byte) (int, error) {
	n, err := c.w.Write(p)
	c.n += int64(n)
	return n, err
}

// Reconcile mengantrekan ulang berkas `scanning` yang macet (> StuckAfter) dan menandai failed yang melewati
// ScanDeadline. Mengembalikan jumlah (diantrekan, kedaluwarsa).
func Reconcile(ctx context.Context) (requeued, expired int, err error) {
	type idRow struct {
		ID uuid.UUID `db:"id"`
	}
	exp, err := db.Select[Row](ctx, `SELECT `+rowCols+` FROM attachments WHERE scan_status = 'scanning' AND created_at < now() - ?::interval`,
		fmt.Sprintf("%d seconds", int(ScanDeadline.Seconds())))
	if err != nil {
		return 0, 0, err
	}
	for i := range exp {
		if err := markFailed(ctx, &exp[i], "scan_timeout"); err != nil {
			return 0, 0, err
		}
		expired++
	}
	stuck, err := db.Select[idRow](ctx, `SELECT id FROM attachments WHERE scan_status = 'scanning' AND updated_at < now() - ?::interval ORDER BY updated_at LIMIT 200`,
		fmt.Sprintf("%d seconds", int(StuckAfter.Seconds())))
	if err != nil {
		return 0, expired, err
	}
	for _, s := range stuck {
		if _, err := db.Exec(ctx, `UPDATE attachments SET updated_at = now() WHERE id = ?::uuid`, s.ID.String()); err != nil {
			return requeued, expired, err
		}
		if _, err := queue.Dispatch(ctx, ScanJob{AttachmentID: s.ID}); err != nil {
			slog.WarnContext(ctx, "reconcile: dispatch gagal", "attachment", s.ID, "error", err)
			continue
		}
		requeued++
	}
	return requeued, expired, nil
}

// CleanupResult merangkum pembersihan FR-36.
type CleanupResult struct {
	Rows  int `json:"rows"`  // baris `uploading` yatim
	Tmp   int `json:"tmp"`   // berkas sementara basi
	Files int `json:"files"` // berkas di disk tanpa baris DB
}

// Cleanup menghapus (1) baris `uploading` > 24 jam beserta berkasnya, (2) berkas tmp basi, dan
// (3) berkas di files/ tanpa baris DB yang lebih tua dari 24 jam.
func Cleanup(ctx context.Context, st Store) (CleanupResult, error) {
	var out CleanupResult
	cutoff := time.Now().Add(-OrphanAge)

	stale, err := db.Select[Row](ctx, `SELECT `+rowCols+` FROM attachments WHERE scan_status = 'uploading' AND created_at < now() - interval '24 hours'`)
	if err != nil {
		return out, err
	}
	for _, r := range stale {
		_ = st.Remove(r.StorageKey)
		if _, err := db.Exec(ctx, `DELETE FROM attachments WHERE id = ?::uuid AND scan_status = 'uploading'`, r.ID.String()); err != nil {
			return out, err
		}
		out.Rows++
	}
	if err := walkFiles(st.Root+"/tmp", func(p string, info os.FileInfo) error {
		if info.ModTime().Before(cutoff) && os.Remove(p) == nil {
			out.Tmp++
		}
		return nil
	}); err != nil {
		return out, err
	}
	if err := walkFiles(st.Root+"/files", func(p string, info os.FileInfo) error {
		key := keyFromPath(p)
		if key == "" || !info.ModTime().Before(cutoff) {
			return nil
		}
		n, err := db.SelectOne[int64](ctx, `SELECT count(*) FROM attachments WHERE storage_key = ?`, key)
		if err != nil && !errors.Is(err, sql.ErrNoRows) {
			return err
		}
		if n == 0 && os.Remove(p) == nil {
			out.Files++
		}
		return nil
	}); err != nil {
		return out, err
	}
	if out.Rows+out.Tmp+out.Files > 0 {
		audit.LogContext(ctx, audit.Entry{Action: audit.AttachmentOrphanPurged, ObjectType: "attachment",
			Meta: map[string]any{"rows": out.Rows, "tmp": out.Tmp, "files": out.Files}})
	}
	return out, nil
}

// FileSHA256 menghitung SHA-256 seluruh berkas (posisi baca berakhir di EOF; pemanggil melakukan Seek).
func FileSHA256(f *os.File) (string, error) { return fileSHA(f) }
