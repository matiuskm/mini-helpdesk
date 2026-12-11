// Package attachments berisi seluruh logika lampiran aman (F-05, PRD Bagian 8.2): batas ukuran,
// validasi tipe & isi, penyimpanan di luar web root, pemindaian ClamAV asinkron, sanitasi gambar,
// kuota, dan pembersihan. Handler HTTP ada di handlers/attach; paket ini tidak mengenal HTTP.
package attachments

import (
	"context"
	"encoding/json"
	"strings"

	"go.laravel.com/db"
)

const MiB = 1 << 20

// Limits adalah batas lampiran yang berlaku. Semua nilai dapat diubah Admin sampai batas keras.
type Limits struct {
	MaxFileBytes     int64 `json:"max_file_bytes"`      // per file
	MaxFilesPerReply int   `json:"max_files_per_reply"` // jumlah file per balasan/pembuatan tiket
	MaxReplyBytes    int64 `json:"max_reply_bytes"`     // total per balasan
	MaxTicketBytes   int64 `json:"max_ticket_bytes"`    // total per tiket
	DailyQuotaBytes  int64 `json:"daily_quota_bytes"`   // kuota unggah per pengguna per hari
	MaxNameLen       int   `json:"max_name_len"`        // panjang nama file (karakter)
}

// Defaults dan Hard mengikuti tabel batas PRD Bagian 8.2.
var (
	Defaults = Limits{10 * MiB, 5, 25 * MiB, 100 * MiB, 200 * MiB, 150}
	Hard     = Limits{25 * MiB, 10, 50 * MiB, 250 * MiB, 1024 * MiB, 255}
)

// Dimensi gambar (anti decompression bomb): tetap, sama dengan batas keras.
const (
	MaxImageSide   = 8000
	MaxImagePixels = 40_000_000
)

const settingKey = "attachments.limits"

// Validate memastikan nilai positif dan tidak melewati batas keras. Mengembalikan peta field -> kode.
func (l Limits) Validate() map[string]string {
	bad := map[string]string{}
	chk := func(name string, v, hard int64) {
		switch {
		case v < 1:
			bad[name] = "invalid"
		case v > hard:
			bad[name] = "exceeds_hard_limit"
		}
	}
	chk("max_file_bytes", l.MaxFileBytes, Hard.MaxFileBytes)
	chk("max_files_per_reply", int64(l.MaxFilesPerReply), int64(Hard.MaxFilesPerReply))
	chk("max_reply_bytes", l.MaxReplyBytes, Hard.MaxReplyBytes)
	chk("max_ticket_bytes", l.MaxTicketBytes, Hard.MaxTicketBytes)
	chk("daily_quota_bytes", l.DailyQuotaBytes, Hard.DailyQuotaBytes)
	chk("max_name_len", int64(l.MaxNameLen), int64(Hard.MaxNameLen))
	if len(bad) == 0 {
		// Konsistensi: satu file tidak boleh lebih besar dari total per balasan, dst.
		if l.MaxFileBytes > l.MaxReplyBytes {
			bad["max_file_bytes"] = "exceeds_reply_total"
		}
		if l.MaxReplyBytes > l.MaxTicketBytes {
			bad["max_reply_bytes"] = "exceeds_ticket_total"
		}
	}
	return bad
}

// LoadLimits membaca batas dari settings; field kosong/tidak valid memakai default, dan
// setiap nilai dipotong ke batas keras sehingga data settings yang rusak tidak melonggarkan keamanan.
func LoadLimits(ctx context.Context) Limits {
	l := Defaults
	raw, err := db.SelectOne[string](ctx, `SELECT value::text FROM settings WHERE key = ?`, settingKey)
	if err != nil || strings.TrimSpace(raw) == "" {
		return l
	}
	var in struct {
		MaxFileBytes     *int64 `json:"max_file_bytes"`
		MaxFilesPerReply *int   `json:"max_files_per_reply"`
		MaxReplyBytes    *int64 `json:"max_reply_bytes"`
		MaxTicketBytes   *int64 `json:"max_ticket_bytes"`
		DailyQuotaBytes  *int64 `json:"daily_quota_bytes"`
		MaxNameLen       *int   `json:"max_name_len"`
	}
	if json.Unmarshal([]byte(raw), &in) != nil {
		return l
	}
	pick := func(dst *int64, v *int64, hard int64) {
		if v != nil && *v >= 1 {
			*dst = min(*v, hard)
		}
	}
	pickInt := func(dst *int, v *int, hard int) {
		if v != nil && *v >= 1 {
			*dst = min(*v, hard)
		}
	}
	pick(&l.MaxFileBytes, in.MaxFileBytes, Hard.MaxFileBytes)
	pickInt(&l.MaxFilesPerReply, in.MaxFilesPerReply, Hard.MaxFilesPerReply)
	pick(&l.MaxReplyBytes, in.MaxReplyBytes, Hard.MaxReplyBytes)
	pick(&l.MaxTicketBytes, in.MaxTicketBytes, Hard.MaxTicketBytes)
	pick(&l.DailyQuotaBytes, in.DailyQuotaBytes, Hard.DailyQuotaBytes)
	pickInt(&l.MaxNameLen, in.MaxNameLen, Hard.MaxNameLen)
	return l
}

// SaveLimits menyimpan batas (sudah divalidasi pemanggil).
func SaveLimits(ctx context.Context, l Limits) error {
	b, err := json.Marshal(l)
	if err != nil {
		return err
	}
	_, err = db.Exec(ctx, `INSERT INTO settings (key, value) VALUES (?, ?::jsonb)
		ON CONFLICT (key) DO UPDATE SET value = EXCLUDED.value, updated_at = now()`, settingKey, string(b))
	return err
}
