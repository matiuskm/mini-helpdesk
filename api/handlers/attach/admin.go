package attach

import (
	"strconv"
	"time"

	"github.com/google/uuid"
	"go.laravel.com/db"
	"go.laravel.com/web"

	"app/internal/apierr"
	"app/internal/attachments"
	"app/internal/audit"
)

type statusUsage struct {
	Status string `json:"status" db:"scan_status"`
	Files  int64  `json:"files" db:"files"`
	Bytes  int64  `json:"bytes" db:"bytes"`
}

type userUsage struct {
	UserID uuid.UUID `json:"user_id" db:"user_id"`
	Name   string    `json:"name" db:"name"`
	Email  string    `json:"email" db:"email"`
	Files  int64     `json:"files" db:"files"`
	Bytes  int64     `json:"bytes" db:"bytes"`
}

type ticketUsage struct {
	TicketID uuid.UUID `json:"ticket_id" db:"ticket_id"`
	Number   string    `json:"number" db:"number"`
	Files    int64     `json:"files" db:"files"`
	Bytes    int64     `json:"bytes" db:"bytes"`
}

// Storage (GET /api/admin/storage, FR-35/ATT-10): total pemakaian, 10 pengguna & tiket terbesar,
// pemakaian disk volume, dan alert (>=80% warning, >=90% critical).
func Storage(r *web.Request) *web.Response {
	byStatus, err := db.Select[statusUsage](r, `SELECT scan_status, count(*)::bigint AS files, COALESCE(sum(size_bytes), 0)::bigint AS bytes
		FROM attachments GROUP BY scan_status ORDER BY scan_status`)
	if err != nil {
		return web.Fail(err)
	}
	var totalFiles, totalBytes int64
	for _, s := range byStatus {
		totalFiles += s.Files
		totalBytes += s.Bytes
	}
	topUsers, err := db.Select[userUsage](r, `SELECT a.uploader_id AS user_id, u.name, u.email::text AS email, count(*)::bigint AS files, sum(a.size_bytes)::bigint AS bytes
		FROM attachments a JOIN users u ON u.id = a.uploader_id GROUP BY a.uploader_id, u.name, u.email ORDER BY bytes DESC, a.uploader_id LIMIT 10`)
	if err != nil {
		return web.Fail(err)
	}
	topTickets, err := db.Select[ticketUsage](r, `SELECT a.ticket_id, t.number, count(*)::bigint AS files, sum(a.size_bytes)::bigint AS bytes
		FROM attachments a JOIN tickets t ON t.id = a.ticket_id GROUP BY a.ticket_id, t.number ORDER BY bytes DESC, a.ticket_id LIMIT 10`)
	if err != nil {
		return web.Fail(err)
	}
	disk, err := attachments.StoreFromEnv().DiskUsage()
	if err != nil {
		return web.Fail(err)
	}
	return web.JSON(map[string]any{
		"total":       map[string]int64{"files": totalFiles, "bytes": totalBytes},
		"by_status":   byStatus,
		"top_users":   topUsers,
		"top_tickets": topTickets,
		"disk":        disk,
		"limits":      attachments.LoadLimits(r),
	})
}

type adminRow struct {
	ID            uuid.UUID  `json:"id" db:"id"`
	TicketID      uuid.UUID  `json:"ticket_id" db:"ticket_id"`
	UploaderID    uuid.UUID  `json:"uploader_id" db:"uploader_id"`
	UploaderEmail string     `json:"uploader_email" db:"uploader_email"`
	Name          string     `json:"name" db:"original_name"`
	SizeBytes     int64      `json:"size_bytes" db:"size_bytes"`
	ScanStatus    string     `json:"scan_status" db:"scan_status"`
	Signature     *string    `json:"signature" db:"scan_signature"`
	ScanError     *string    `json:"scan_error" db:"scan_error"`
	ScannedAt     *time.Time `json:"scanned_at" db:"scanned_at"`
	CreatedAt     time.Time  `json:"created_at" db:"created_at"`
}

// List (GET /api/admin/attachments?status=infected|failed|scanning|clean): daftar untuk Admin (hanya lihat;
// pelepasan karantina tidak disediakan).
func AdminList(r *web.Request) *web.Response {
	q := r.URL.Query()
	status := q.Get("status")
	if status == "" {
		status = attachments.StatusInfected
	}
	switch status {
	case attachments.StatusInfected, attachments.StatusFailed, attachments.StatusScanning, attachments.StatusClean, attachments.StatusUploading:
	default:
		return apierr.Invalid(map[string]string{"status": "invalid"})
	}
	page, _ := strconv.Atoi(q.Get("page"))
	per, _ := strconv.Atoi(q.Get("per_page"))
	if page < 1 {
		page = 1
	}
	if per < 1 || per > 100 {
		per = 25
	}
	total, err := db.SelectOne[int64](r, `SELECT count(*) FROM attachments WHERE scan_status = ?`, status)
	if err != nil {
		return web.Fail(err)
	}
	rows, err := db.Select[adminRow](r, `SELECT a.id, a.ticket_id, a.uploader_id, u.email::text AS uploader_email, a.original_name, a.size_bytes,
		a.scan_status, a.scan_signature, a.scan_error, a.scanned_at, a.created_at
		FROM attachments a JOIN users u ON u.id = a.uploader_id WHERE a.scan_status = ?
		ORDER BY a.created_at DESC, a.id DESC LIMIT ? OFFSET ?`, status, per, (page-1)*per)
	if err != nil {
		return web.Fail(err)
	}
	return web.JSON(map[string]any{"data": rows, "meta": map[string]int64{"page": int64(page), "per_page": int64(per), "total": total}})
}

// GetSettings (GET /api/admin/settings/attachments): batas berlaku + batas keras sistem.
func GetSettings(r *web.Request) *web.Response {
	return web.JSON(map[string]any{"limits": attachments.LoadLimits(r), "hard_limits": attachments.Hard, "defaults": attachments.Defaults})
}

// PutSettings (PUT /api/admin/settings/attachments): Admin mengubah batas hingga batas keras (FR-30).
func PutSettings(r *web.Request) *web.Response {
	in, err := r.Bind[attachments.Limits]()
	if err != nil {
		return apierr.New(400, "bad_request")
	}
	if bad := in.Validate(); len(bad) > 0 {
		return apierr.Invalid(bad)
	}
	if err := attachments.SaveLimits(r, in); err != nil {
		return web.Fail(err)
	}
	audit.Log(r, audit.Entry{Action: audit.SettingChanged, ObjectType: "setting", ObjectID: "attachments.limits",
		Meta: map[string]any{"limits": in}})
	return web.JSON(map[string]any{"limits": in})
}
