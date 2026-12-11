package tickets

import (
	"context"
	"encoding/json"
	"fmt"
	"time"

	"github.com/google/uuid"
	"go.laravel.com/db"
)

// Matrix: baris = dampak (1 tinggi..3 rendah), kolom = urgensi; nilai = prioritas 1..4 (PRD F-03).
type Matrix [3][3]int

var DefaultMatrix = Matrix{{1, 2, 3}, {2, 3, 4}, {3, 4, 4}}

const settingMatrix = "ticket.priority_matrix"

func LoadMatrix(ctx context.Context) Matrix {
	var m Matrix
	if SettingJSON(ctx, settingMatrix, &m) && m.Valid() == nil {
		return m
	}
	return DefaultMatrix
}

func (m Matrix) Valid() error {
	for _, row := range m {
		for _, v := range row {
			if v < 1 || v > 4 {
				return fmt.Errorf("nilai matriks harus 1..4")
			}
		}
	}
	return nil
}

func SaveMatrix(ctx context.Context, m Matrix) error {
	b, _ := json.Marshal(m)
	_, err := db.Exec(ctx, `INSERT INTO settings (key, value) VALUES (?, ?::jsonb)
		ON CONFLICT (key) DO UPDATE SET value = EXCLUDED.value, updated_at = now()`, settingMatrix, string(b))
	return err
}

// PriorityFor menghitung prioritas otomatis; impact/urgency di luar 1..3 menghasilkan 0.
func PriorityFor(ctx context.Context, impact, urgency int) int {
	if impact < 1 || impact > 3 || urgency < 1 || urgency > 3 {
		return 0
	}
	return LoadMatrix(ctx)[impact-1][urgency-1]
}

// SLAPolicyFor mengembalikan kebijakan SLA default untuk prioritas. P-02 hanya memasang ID; due date
// dan timer dihitung di P-03 (kalender jam kerja, jeda saat Pending).
func SLAPolicyFor(ctx context.Context, priority int) *uuid.UUID {
	s, err := db.SelectOne[string](ctx, `SELECT id::text FROM sla_policies WHERE priority = ?`, priority)
	if err != nil {
		return nil
	}
	id, err := uuid.Parse(s)
	if err != nil {
		return nil
	}
	return &id
}

// ---------- Penomoran HD-YYYY-NNNNNN ----------

// CounterSQL: UPSERT atomik; baris tahun dikunci sampai transaksi pembuatan tiket selesai, jadi tidak ada
// duplikat dan (karena rollback ikut membatalkan kenaikan) tidak ada celah.
const CounterSQL = `INSERT INTO ticket_counters (year, last_value) VALUES (?, 1)
	ON CONFLICT (year) DO UPDATE SET last_value = ticket_counters.last_value + 1 RETURNING last_value`

var wib = time.FixedZone("WIB", 7*3600)

func NextNumber(ctx context.Context, now time.Time) (string, error) {
	year := now.In(wib).Year()
	n, err := db.SelectOne[int64](ctx, CounterSQL, year)
	if err != nil {
		return "", err
	}
	return fmt.Sprintf("HD-%d-%06d", year, n), nil
}
