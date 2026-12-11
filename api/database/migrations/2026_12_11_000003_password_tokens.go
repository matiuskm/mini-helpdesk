package migrations

import (
	"context"
	"fmt"
	"os"

	"go.laravel.com/db"
)

// passwordTokens membuat tabel token sekali pakai untuk lupa password (purpose 'reset', 30 menit)
// dan atur-password awal akun hasil impor (purpose 'setup', 72 jam). Hanya hash SHA-256 yang disimpan.
func passwordTokens(ctx context.Context) error {
	stmts := []string{
		`CREATE TABLE password_tokens (
			id bigserial PRIMARY KEY,
			user_id uuid NOT NULL REFERENCES users(id) ON DELETE CASCADE,
			token_hash text NOT NULL UNIQUE,
			purpose text NOT NULL CHECK (purpose IN ('reset','setup')),
			expires_at timestamptz NOT NULL,
			used_at timestamptz,
			created_at timestamptz NOT NULL DEFAULT now()
		)`,
		`CREATE INDEX password_tokens_user ON password_tokens (user_id, purpose) WHERE used_at IS NULL`,
		`CREATE INDEX password_tokens_expires ON password_tokens (expires_at)`,
	}
	for _, s := range stmts {
		if _, err := db.Exec(ctx, s); err != nil {
			return fmt.Errorf("password tokens: %w (statement: %.60s)", err, s)
		}
	}

	// Beri hak ke role aplikasi secara eksplisit bila sudah ada (default privileges biasanya sudah
	// cukup, tetapi ini tidak bergantung pada siapa pemilik tabel), dan tegaskan ulang bahwa
	// audit_logs tetap hanya SELECT+INSERT.
	role := os.Getenv("HELPDESK_APP_DB_USER")
	if role == "" {
		role = "helpdesk_app"
	}
	if !safeIdent.MatchString(role) {
		return fmt.Errorf("HELPDESK_APP_DB_USER tidak valid")
	}
	exists, err := db.SelectOne[bool](ctx, `SELECT EXISTS (SELECT 1 FROM pg_roles WHERE rolname = ?)`, role)
	if err != nil {
		return err
	}
	if !exists {
		return nil
	}
	for _, s := range []string{
		fmt.Sprintf(`GRANT SELECT, INSERT, UPDATE, DELETE ON password_tokens TO %s`, role),
		fmt.Sprintf(`GRANT USAGE, SELECT ON SEQUENCE password_tokens_id_seq TO %s`, role),
		fmt.Sprintf(`REVOKE UPDATE, DELETE, TRUNCATE ON audit_logs FROM %s`, role),
	} {
		if _, err := db.Exec(ctx, s); err != nil {
			return fmt.Errorf("password tokens grant: %w (statement: %.60s)", err, s)
		}
	}
	return nil
}
