package migrations

import (
	"context"
	"fmt"

	"go.laravel.com/db"
)

// attachmentsSchema membuat tabel lampiran aman (F-05, PRD Bagian 7 & 8.2).
//
// Deviasi dari DDL PRD (dicatat di PROGRESS): scan_status memakai text+CHECK (konsisten dengan
// keputusan P-01 untuk role), serta kolom tambahan ext, scan_signature, scan_error,
// scan_attempts, sanitized, quarantined_at untuk pemindaian asinkron & karantina.
//
// FK ke tickets/comments dibuat hanya bila tabelnya ada. Migrasi tiket (awalan 2026_12_12_0100xx)
// selalu berjalan lebih dulu, jadi pada instalasi normal FK selalu terpasang.
func attachmentsSchema(ctx context.Context) error {
	stmts := []string{
		`CREATE TABLE attachments (
			id uuid PRIMARY KEY DEFAULT uuidv7(),
			ticket_id uuid NOT NULL,
			comment_id uuid,
			uploader_id uuid NOT NULL REFERENCES users(id),
			original_name text NOT NULL CHECK (length(original_name) BETWEEN 1 AND 255),
			ext text NOT NULL,
			storage_key text NOT NULL UNIQUE
				CHECK (storage_key ~ '^[0-9a-f]{8}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{12}$'),
			mime text NOT NULL,
			size_bytes bigint NOT NULL CHECK (size_bytes > 0 AND size_bytes <= 26214400),
			sha256 char(64) NOT NULL CHECK (sha256 ~ '^[0-9a-f]{64}$'),
			scan_status text NOT NULL DEFAULT 'uploading'
				CHECK (scan_status IN ('uploading','scanning','clean','infected','failed')),
			scan_signature text,
			scan_error text,
			scan_attempts integer NOT NULL DEFAULT 0,
			scanned_at timestamptz,
			sanitized boolean NOT NULL DEFAULT false,
			quarantined_at timestamptz,
			created_at timestamptz NOT NULL DEFAULT now(),
			updated_at timestamptz NOT NULL DEFAULT now()
		)`,
		`CREATE INDEX attachments_ticket ON attachments (ticket_id)`,
		`CREATE INDEX attachments_comment ON attachments (comment_id) WHERE comment_id IS NOT NULL`,
		`CREATE INDEX attachments_uploader_day ON attachments (uploader_id, created_at)`,
		`CREATE INDEX attachments_status ON attachments (scan_status, updated_at)`,
	}
	for _, s := range stmts {
		if _, err := db.Exec(ctx, s); err != nil {
			return fmt.Errorf("attachments: %w (statement: %.60s)", err, s)
		}
	}
	for _, fk := range []struct{ table, col, name string }{
		{"tickets", "ticket_id", "attachments_ticket_fk"},
		{"comments", "comment_id", "attachments_comment_fk"},
	} {
		has, err := db.SelectOne[bool](ctx, `SELECT to_regclass('public.`+fk.table+`') IS NOT NULL`)
		if err != nil {
			return err
		}
		if !has {
			continue
		}
		if _, err := db.Exec(ctx, fmt.Sprintf(`ALTER TABLE attachments ADD CONSTRAINT %s FOREIGN KEY (%s) REFERENCES %s(id)`, fk.name, fk.col, fk.table)); err != nil {
			return fmt.Errorf("attachments fk %s: %w", fk.name, err)
		}
	}
	// Batas default F-05 (8.2) disimpan di settings; Admin dapat mengubah hingga batas keras.
	_, err := db.Exec(ctx, `INSERT INTO settings (key, value) VALUES ('attachments.limits', '{}'::jsonb) ON CONFLICT (key) DO NOTHING`)
	return err
}
