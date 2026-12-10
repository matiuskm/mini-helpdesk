package migrations

import (
	"context"
	"fmt"
	"os"
	"regexp"

	"go.laravel.com/db"
)

// identitySchema membuat skema P-01 (F-01, F-02, F-15 dasar) dengan SQL murni agar
// persis sesuai PRD Bagian 7: UUID (v7 dibuat framework, uuidv7() PG18 sebagai cadangan),
// citext untuk email, timestamptz, dan audit_logs append-only.
//
// Deviasi dari PRD §7 (dicatat di PROGRESS): kolom hash bernama `password` (nama bawaan
// framework untuk auth), role memakai text+CHECK (bukan ENUM) agar pemetaan Go sederhana.
func identitySchema(ctx context.Context) error {
	stmts := []string{
		`CREATE EXTENSION IF NOT EXISTS citext`,

		`CREATE TABLE departments (
			id uuid PRIMARY KEY DEFAULT uuidv7(),
			name text NOT NULL UNIQUE,
			code text NOT NULL UNIQUE,
			created_at timestamptz NOT NULL DEFAULT now(),
			updated_at timestamptz NOT NULL DEFAULT now()
		)`,

		`CREATE TABLE users (
			id uuid PRIMARY KEY DEFAULT uuidv7(),
			email citext NOT NULL UNIQUE,
			name text NOT NULL CHECK (length(name) BETWEEN 1 AND 150),
			password text NOT NULL,
			remember_token text,
			role text NOT NULL DEFAULT 'employee' CHECK (role IN ('employee','agent','team_lead','admin')),
			department_id uuid REFERENCES departments(id) ON DELETE SET NULL,
			manager_id uuid REFERENCES users(id) ON DELETE SET NULL,
			location text,
			phone text,
			locale text NOT NULL DEFAULT 'id' CHECK (locale IN ('id','en')),
			theme text NOT NULL DEFAULT 'system' CHECK (theme IN ('light','dark','system')),
			timezone text NOT NULL DEFAULT 'Asia/Jakarta',
			totp_secret_enc text,
			totp_enabled_at timestamptz,
			totp_last_step bigint NOT NULL DEFAULT 0,
			must_change_password boolean NOT NULL DEFAULT false,
			password_changed_at timestamptz,
			is_active boolean NOT NULL DEFAULT true,
			deactivated_at timestamptz,
			last_login_at timestamptz,
			created_at timestamptz NOT NULL DEFAULT now(),
			updated_at timestamptz NOT NULL DEFAULT now(),
			CHECK (manager_id IS NULL OR manager_id <> id)
		)`,
		`CREATE INDEX users_role_active ON users (role, is_active)`,
		`CREATE INDEX users_department ON users (department_id)`,

		`CREATE TABLE teams (
			id uuid PRIMARY KEY DEFAULT uuidv7(),
			name text NOT NULL UNIQUE,
			lead_id uuid REFERENCES users(id) ON DELETE SET NULL,
			routing_mode text NOT NULL DEFAULT 'manual' CHECK (routing_mode IN ('manual','round_robin','load')),
			created_at timestamptz NOT NULL DEFAULT now(),
			updated_at timestamptz NOT NULL DEFAULT now()
		)`,
		`CREATE TABLE team_members (
			team_id uuid NOT NULL REFERENCES teams(id) ON DELETE CASCADE,
			user_id uuid NOT NULL REFERENCES users(id) ON DELETE CASCADE,
			availability text NOT NULL DEFAULT 'available' CHECK (availability IN ('available','busy','away')),
			created_at timestamptz NOT NULL DEFAULT now(),
			PRIMARY KEY (team_id, user_id)
		)`,
		`CREATE INDEX team_members_user ON team_members (user_id)`,

		// FR-02: tidak boleh sama dengan 5 password terakhir.
		`CREATE TABLE password_history (
			id bigserial PRIMARY KEY,
			user_id uuid NOT NULL REFERENCES users(id) ON DELETE CASCADE,
			password text NOT NULL,
			created_at timestamptz NOT NULL DEFAULT now()
		)`,
		`CREATE INDEX password_history_user ON password_history (user_id, id DESC)`,

		// FR-04: kode pemulihan 2FA sekali pakai (disimpan sebagai hash).
		`CREATE TABLE recovery_codes (
			id bigserial PRIMARY KEY,
			user_id uuid NOT NULL REFERENCES users(id) ON DELETE CASCADE,
			code_hash text NOT NULL,
			used_at timestamptz,
			created_at timestamptz NOT NULL DEFAULT now()
		)`,
		`CREATE INDEX recovery_codes_user ON recovery_codes (user_id) WHERE used_at IS NULL`,

		`CREATE TABLE settings (
			key text PRIMARY KEY,
			value jsonb NOT NULL,
			updated_at timestamptz NOT NULL DEFAULT now()
		)`,
		`INSERT INTO settings (key, value) VALUES ('security.require_2fa_all', 'false'::jsonb)`,

		// Sesi database: user_id uuid (bukan bigint bawaan scaffold).
		`CREATE TABLE sessions (
			id varchar(255) PRIMARY KEY,
			user_id uuid REFERENCES users(id) ON DELETE CASCADE,
			ip_address varchar(45),
			user_agent text,
			payload text NOT NULL,
			last_activity timestamptz NOT NULL
		)`,
		`CREATE INDEX sessions_user ON sessions (user_id)`,
		`CREATE INDEX sessions_last_activity ON sessions (last_activity)`,

		`CREATE TABLE audit_logs (
			id bigserial PRIMARY KEY,
			actor_id uuid,
			action text NOT NULL,
			object_type text,
			object_id text,
			ip inet,
			user_agent text,
			meta jsonb,
			created_at timestamptz NOT NULL DEFAULT now()
		)`,
		`CREATE INDEX audit_logs_created ON audit_logs (created_at DESC, id DESC)`,
		`CREATE INDEX audit_logs_actor ON audit_logs (actor_id, created_at DESC)`,
		`CREATE INDEX audit_logs_action ON audit_logs (action, created_at DESC)`,

		// Append-only dipaksa di dua lapis: (1) trigger ini berlaku untuk SEMUA role,
		// (2) role aplikasi hanya diberi SELECT+INSERT (lihat migrasi app_role).
		`CREATE FUNCTION audit_logs_immutable() RETURNS trigger LANGUAGE plpgsql AS $$
		BEGIN
			RAISE EXCEPTION 'audit_logs bersifat append-only (% ditolak)', TG_OP USING ERRCODE = 'insufficient_privilege';
		END $$`,
		`CREATE TRIGGER audit_logs_no_update_delete BEFORE UPDATE OR DELETE ON audit_logs
			FOR EACH ROW EXECUTE FUNCTION audit_logs_immutable()`,
		`CREATE TRIGGER audit_logs_no_truncate BEFORE TRUNCATE ON audit_logs
			FOR EACH STATEMENT EXECUTE FUNCTION audit_logs_immutable()`,
	}

	for _, s := range stmts {
		if _, err := db.Exec(ctx, s); err != nil {
			return fmt.Errorf("identity schema: %w (statement: %.80s)", err, s)
		}
	}
	return nil
}

var safeIdent = regexp.MustCompile(`^[a-z_][a-z0-9_]*$`)

// appRole membuat role runtime berhak terbatas. Migrasi dijalankan oleh pemilik skema
// (DATABASE_URL pemilik), API berjalan sebagai role ini sehingga SQL-injection/bug di
// aplikasi tetap tidak bisa mengubah atau menghapus audit_logs, atau mengubah skema.
// Dilewati bila HELPDESK_APP_DB_PASSWORD kosong (lingkungan uji).
func appRole(ctx context.Context) error {
	pw := os.Getenv("HELPDESK_APP_DB_PASSWORD")
	if pw == "" {
		return nil
	}
	role := os.Getenv("HELPDESK_APP_DB_USER")
	if role == "" {
		role = "helpdesk_app"
	}
	if !safeIdent.MatchString(role) {
		return fmt.Errorf("HELPDESK_APP_DB_USER tidak valid")
	}
	dbname, err := db.SelectOne[string](ctx, `SELECT current_database()`)
	if err != nil {
		return err
	}
	exists, err := db.SelectOne[bool](ctx, `SELECT EXISTS (SELECT 1 FROM pg_roles WHERE rolname = ?)`, role)
	if err != nil {
		return err
	}
	verb := `CREATE ROLE %I LOGIN PASSWORD %L NOSUPERUSER NOCREATEDB NOCREATEROLE`
	if exists {
		verb = `ALTER ROLE %I PASSWORD %L`
	}
	// format() di sisi server memastikan identifier/literal ter-quote dengan benar.
	roleStmt, err := db.SelectOne[string](ctx, `SELECT format(?::text, ?::text, ?::text)`, verb, role, pw)
	if err != nil {
		return err
	}
	stmts := []string{
		roleStmt,
		fmt.Sprintf(`GRANT CONNECT ON DATABASE "%s" TO %s`, dbname, role),
		fmt.Sprintf(`GRANT USAGE ON SCHEMA public TO %s`, role),
		fmt.Sprintf(`GRANT SELECT, INSERT, UPDATE, DELETE ON ALL TABLES IN SCHEMA public TO %s`, role),
		fmt.Sprintf(`GRANT USAGE, SELECT ON ALL SEQUENCES IN SCHEMA public TO %s`, role),
		// Tabel & sequence di migrasi berikutnya otomatis mendapat hak DML yang sama.
		fmt.Sprintf(`ALTER DEFAULT PRIVILEGES IN SCHEMA public GRANT SELECT, INSERT, UPDATE, DELETE ON TABLES TO %s`, role),
		fmt.Sprintf(`ALTER DEFAULT PRIVILEGES IN SCHEMA public GRANT USAGE, SELECT ON SEQUENCES TO %s`, role),
		// Pengecualian: audit_logs hanya baca + tambah.
		fmt.Sprintf(`REVOKE UPDATE, DELETE, TRUNCATE ON audit_logs FROM %s`, role),
		// Tabel "migrations" milik framework: aplikasi tidak perlu mengubahnya saat runtime.
	}
	for _, s := range stmts {
		if _, err := db.Exec(ctx, s); err != nil {
			return fmt.Errorf("app role: %w (statement: %.60s)", err, s)
		}
	}
	return nil
}
