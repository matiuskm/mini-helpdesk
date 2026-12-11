package migrations

import (
	"context"
	"fmt"
	"os"

	"go.laravel.com/db"
)

// ticketSchema membuat skema P-02 (F-03 tiket inti, F-04 komunikasi). SQL murni agar sesuai PRD §7.
//
// Deviasi dari PRD (dicatat): status/priority memakai text+CHECK (konsisten dengan P-01), `in_progress`
// digabung ke `open` (keputusan PM); `description_html` disimpan bersama sumber markdown (`description_md`).
// Kolom SLA hanya dipasang (`sla_policy_id`); perhitungan due date/timer ditunda ke P-03.
func ticketSchema(ctx context.Context) error {
	stmts := []string{
		`CREATE TABLE categories (
			id uuid PRIMARY KEY DEFAULT uuidv7(),
			parent_id uuid REFERENCES categories(id) ON DELETE RESTRICT,
			name_id text NOT NULL CHECK (length(name_id) BETWEEN 1 AND 100),
			name_en text NOT NULL CHECK (length(name_en) BETWEEN 1 AND 100),
			default_team_id uuid REFERENCES teams(id) ON DELETE SET NULL,
			sort_order int NOT NULL DEFAULT 0,
			is_active boolean NOT NULL DEFAULT true,
			created_at timestamptz NOT NULL DEFAULT now(),
			updated_at timestamptz NOT NULL DEFAULT now()
		)`,
		`CREATE INDEX categories_parent ON categories (parent_id)`,

		`CREATE TABLE sla_policies (
			id uuid PRIMARY KEY DEFAULT uuidv7(),
			priority smallint NOT NULL UNIQUE CHECK (priority BETWEEN 1 AND 4),
			name text NOT NULL,
			first_response_minutes int NOT NULL CHECK (first_response_minutes > 0),
			resolution_minutes int NOT NULL CHECK (resolution_minutes > 0),
			clock text NOT NULL CHECK (clock IN ('business','24x7')),
			created_at timestamptz NOT NULL DEFAULT now(),
			updated_at timestamptz NOT NULL DEFAULT now()
		)`,

		// Penomoran HD-YYYY-NNNNNN: satu baris per tahun, dikunci lewat UPSERT atomik di transaksi pembuatan tiket.
		`CREATE TABLE ticket_counters (
			year int PRIMARY KEY,
			last_value int NOT NULL
		)`,

		`CREATE TABLE tickets (
			id uuid PRIMARY KEY DEFAULT uuidv7(),
			number text NOT NULL UNIQUE,
			type text NOT NULL CHECK (type IN ('incident','request','question')),
			title varchar(150) NOT NULL,
			description_md text NOT NULL,
			description_html text NOT NULL,
			category_id uuid REFERENCES categories(id),
			catalog_item_id uuid,
			impact smallint NOT NULL CHECK (impact BETWEEN 1 AND 3),
			urgency smallint NOT NULL CHECK (urgency BETWEEN 1 AND 3),
			priority smallint NOT NULL CHECK (priority BETWEEN 1 AND 4),
			priority_overridden boolean NOT NULL DEFAULT false,
			priority_reason text,
			status text NOT NULL DEFAULT 'new' CHECK (status IN ('new','open','pending','resolved','closed','cancelled')),
			pending_reason text CHECK (pending_reason IN ('requester','third_party')),
			requester_id uuid NOT NULL REFERENCES users(id),
			created_by_id uuid NOT NULL REFERENCES users(id),
			assignee_id uuid REFERENCES users(id),
			team_id uuid REFERENCES teams(id) ON DELETE SET NULL,
			location text,
			sla_policy_id uuid REFERENCES sla_policies(id),
			first_response_due_at timestamptz,
			resolution_due_at timestamptz,
			first_responded_at timestamptz,
			resolved_at timestamptz,
			closed_at timestamptz,
			sla_paused_at timestamptz,
			merged_into_id uuid REFERENCES tickets(id),
			form_data jsonb,
			search_vector tsvector,
			search_internal tsvector,
			created_at timestamptz NOT NULL DEFAULT now(),
			updated_at timestamptz NOT NULL DEFAULT now(),
			CHECK ((status = 'pending') = (pending_reason IS NOT NULL))
		)`,
		`CREATE INDEX tickets_status_prio ON tickets (status, priority, resolution_due_at)`,
		`CREATE INDEX tickets_requester ON tickets (requester_id, created_at DESC)`,
		`CREATE INDEX tickets_assignee ON tickets (assignee_id, status)`,
		`CREATE INDEX tickets_team ON tickets (team_id, status)`,
		`CREATE INDEX tickets_created ON tickets (created_at DESC, id DESC)`,
		`CREATE INDEX tickets_updated ON tickets (updated_at DESC, id DESC)`,
		`CREATE INDEX tickets_search ON tickets USING gin (search_vector)`,
		`CREATE INDEX tickets_search_internal ON tickets USING gin (search_internal)`,

		`CREATE TABLE tags (
			id uuid PRIMARY KEY DEFAULT uuidv7(),
			name text NOT NULL UNIQUE CHECK (name = lower(name) AND length(name) BETWEEN 1 AND 30),
			created_at timestamptz NOT NULL DEFAULT now()
		)`,
		`CREATE TABLE ticket_tags (
			ticket_id uuid NOT NULL REFERENCES tickets(id) ON DELETE CASCADE,
			tag_id uuid NOT NULL REFERENCES tags(id) ON DELETE CASCADE,
			PRIMARY KEY (ticket_id, tag_id)
		)`,
		`CREATE INDEX ticket_tags_tag ON ticket_tags (tag_id)`,

		`CREATE TABLE ticket_watchers (
			ticket_id uuid NOT NULL REFERENCES tickets(id) ON DELETE CASCADE,
			user_id uuid NOT NULL REFERENCES users(id),
			added_by uuid REFERENCES users(id),
			created_at timestamptz NOT NULL DEFAULT now(),
			PRIMARY KEY (ticket_id, user_id)
		)`,
		`CREATE INDEX ticket_watchers_user ON ticket_watchers (user_id)`,

		// type: duplicate_of (ticket_id adalah duplikat dari linked_id), parent_of (ticket_id induk linked_id), related.
		`CREATE TABLE ticket_links (
			id uuid PRIMARY KEY DEFAULT uuidv7(),
			ticket_id uuid NOT NULL REFERENCES tickets(id) ON DELETE CASCADE,
			linked_id uuid NOT NULL REFERENCES tickets(id) ON DELETE CASCADE,
			type text NOT NULL CHECK (type IN ('duplicate_of','parent_of','related')),
			created_by uuid REFERENCES users(id),
			created_at timestamptz NOT NULL DEFAULT now(),
			CHECK (ticket_id <> linked_id)
		)`,
		`CREATE UNIQUE INDEX ticket_links_pair ON ticket_links (LEAST(ticket_id, linked_id), GREATEST(ticket_id, linked_id))`,
		`CREATE INDEX ticket_links_a ON ticket_links (ticket_id)`,
		`CREATE INDEX ticket_links_b ON ticket_links (linked_id)`,

		`CREATE TABLE comments (
			id uuid PRIMARY KEY DEFAULT uuidv7(),
			ticket_id uuid NOT NULL REFERENCES tickets(id),
			author_id uuid NOT NULL REFERENCES users(id),
			kind text NOT NULL CHECK (kind IN ('public','internal')),
			body_md text NOT NULL,
			body_html text NOT NULL,
			edited_until timestamptz NOT NULL,
			edited_at timestamptz,
			retracted_at timestamptz,
			retracted_by uuid REFERENCES users(id),
			retract_reason text,
			origin_ticket_id uuid REFERENCES tickets(id),
			created_at timestamptz NOT NULL DEFAULT now(),
			updated_at timestamptz NOT NULL DEFAULT now()
		)`,
		`CREATE INDEX comments_ticket ON comments (ticket_id, created_at, id)`,

		`CREATE TABLE comment_revisions (
			id bigserial PRIMARY KEY,
			comment_id uuid NOT NULL REFERENCES comments(id),
			revision int NOT NULL,
			body_md text NOT NULL,
			body_html text NOT NULL,
			edited_by uuid NOT NULL REFERENCES users(id),
			created_at timestamptz NOT NULL DEFAULT now(),
			UNIQUE (comment_id, revision)
		)`,
		`CREATE TABLE comment_mentions (
			comment_id uuid NOT NULL REFERENCES comments(id),
			user_id uuid NOT NULL REFERENCES users(id),
			created_at timestamptz NOT NULL DEFAULT now(),
			PRIMARY KEY (comment_id, user_id)
		)`,

		// Linimasa (FR-23): append-only. visibility menentukan apa yang boleh dilihat Employee.
		`CREATE TABLE ticket_events (
			id bigserial PRIMARY KEY,
			ticket_id uuid NOT NULL REFERENCES tickets(id),
			actor_id uuid REFERENCES users(id),
			type text NOT NULL,
			visibility text NOT NULL DEFAULT 'internal' CHECK (visibility IN ('public','internal')),
			old_value jsonb,
			new_value jsonb,
			meta jsonb,
			created_at timestamptz NOT NULL DEFAULT now()
		)`,
		`CREATE INDEX ticket_events_ticket ON ticket_events (ticket_id, id)`,

		`CREATE FUNCTION append_only_guard() RETURNS trigger LANGUAGE plpgsql AS $$
		BEGIN
			RAISE EXCEPTION '% bersifat append-only (% ditolak)', TG_TABLE_NAME, TG_OP USING ERRCODE = 'insufficient_privilege';
		END $$`,
		`CREATE TRIGGER ticket_events_no_update_delete BEFORE UPDATE OR DELETE ON ticket_events
			FOR EACH ROW EXECUTE FUNCTION append_only_guard()`,
		`CREATE TRIGGER ticket_events_no_truncate BEFORE TRUNCATE ON ticket_events
			FOR EACH STATEMENT EXECUTE FUNCTION append_only_guard()`,
		`CREATE TRIGGER comment_revisions_no_update_delete BEFORE UPDATE OR DELETE ON comment_revisions
			FOR EACH ROW EXECUTE FUNCTION append_only_guard()`,
		`CREATE TRIGGER comment_revisions_no_truncate BEFORE TRUNCATE ON comment_revisions
			FOR EACH STATEMENT EXECUTE FUNCTION append_only_guard()`,

		`CREATE TABLE canned_responses (
			id uuid PRIMARY KEY DEFAULT uuidv7(),
			owner_id uuid REFERENCES users(id) ON DELETE CASCADE,
			team_id uuid REFERENCES teams(id) ON DELETE CASCADE,
			title text NOT NULL CHECK (length(title) BETWEEN 1 AND 120),
			body_id text NOT NULL DEFAULT '',
			body_en text NOT NULL DEFAULT '',
			created_at timestamptz NOT NULL DEFAULT now(),
			updated_at timestamptz NOT NULL DEFAULT now(),
			CHECK ((owner_id IS NULL) <> (team_id IS NULL)),
			CHECK (body_id <> '' OR body_en <> '')
		)`,
		`CREATE TABLE saved_views (
			id uuid PRIMARY KEY DEFAULT uuidv7(),
			owner_id uuid NOT NULL REFERENCES users(id) ON DELETE CASCADE,
			name text NOT NULL CHECK (length(name) BETWEEN 1 AND 80),
			filters jsonb NOT NULL DEFAULT '{}'::jsonb,
			sort text NOT NULL DEFAULT 'created_at',
			dir text NOT NULL DEFAULT 'desc' CHECK (dir IN ('asc','desc')),
			shared boolean NOT NULL DEFAULT false,
			created_at timestamptz NOT NULL DEFAULT now(),
			updated_at timestamptz NOT NULL DEFAULT now()
		)`,
		`CREATE INDEX saved_views_owner ON saved_views (owner_id)`,

		`CREATE TABLE time_entries (
			id uuid PRIMARY KEY DEFAULT uuidv7(),
			ticket_id uuid NOT NULL REFERENCES tickets(id),
			user_id uuid NOT NULL REFERENCES users(id),
			minutes int NOT NULL CHECK (minutes BETWEEN 1 AND 1440),
			note text,
			spent_on date NOT NULL DEFAULT current_date,
			source text NOT NULL DEFAULT 'manual' CHECK (source IN ('manual','timer')),
			created_at timestamptz NOT NULL DEFAULT now(),
			updated_at timestamptz NOT NULL DEFAULT now()
		)`,
		`CREATE INDEX time_entries_ticket ON time_entries (ticket_id)`,
		`CREATE INDEX time_entries_user ON time_entries (user_id, spent_on)`,
		`CREATE TABLE time_timers (
			user_id uuid PRIMARY KEY REFERENCES users(id) ON DELETE CASCADE,
			ticket_id uuid NOT NULL REFERENCES tickets(id),
			started_at timestamptz NOT NULL
		)`,

		// Pengaturan default (dapat diubah Admin). Matriks: baris = dampak (1 tinggi), kolom = urgensi (1 tinggi).
		`INSERT INTO settings (key, value) VALUES
			('ticket.priority_matrix', '[[1,2,3],[2,3,4],[3,4,4]]'::jsonb),
			('ticket.reopen_days', '7'::jsonb),
			('comment.edit_minutes', '5'::jsonb),
			('ticket.autoclose_resolved_days', '3'::jsonb),
			('ticket.pending_reminder_days', '[2,5]'::jsonb),
			('ticket.pending_autoresolve_days', '7'::jsonb)`,

		// Kebijakan SLA default PRD F-07 (hari kerja dihitung 8 jam; perhitungan due date di P-03).
		`INSERT INTO sla_policies (priority, name, first_response_minutes, resolution_minutes, clock) VALUES
			(1, 'P1 Kritis', 15, 240, '24x7'),
			(2, 'P2 Tinggi', 30, 480, 'business'),
			(3, 'P3 Sedang', 240, 1440, 'business'),
			(4, 'P4 Rendah', 480, 2400, 'business')`,
	}
	for _, s := range stmts {
		if _, err := db.Exec(ctx, s); err != nil {
			return fmt.Errorf("ticket schema: %w (statement: %.80s)", err, s)
		}
	}
	if err := seedCategories(ctx); err != nil {
		return err
	}
	// Role aplikasi (bila dipakai): linimasa & revisi tidak boleh di-UPDATE/DELETE (selain trigger di atas).
	if os.Getenv("HELPDESK_APP_DB_PASSWORD") != "" {
		role := os.Getenv("HELPDESK_APP_DB_USER")
		if role == "" {
			role = "helpdesk_app"
		}
		if !safeIdent.MatchString(role) {
			return fmt.Errorf("HELPDESK_APP_DB_USER tidak valid")
		}
		for _, t := range []string{"ticket_events", "comment_revisions"} {
			if _, err := db.Exec(ctx, fmt.Sprintf(`REVOKE UPDATE, DELETE, TRUNCATE ON %s FROM %s`, t, role)); err != nil {
				return fmt.Errorf("revoke %s: %w", t, err)
			}
		}
	}
	return nil
}

func seedCategories(ctx context.Context) error {
	type sub struct{ id, en string }
	seed := []struct {
		id, en string
		subs   []sub
	}{
		{"Perangkat Keras", "Hardware", []sub{{"Laptop/PC", "Laptop/PC"}, {"Printer & Pemindai", "Printer & Scanner"}, {"Periferal", "Peripherals"}}},
		{"Perangkat Lunak", "Software", []sub{{"Instalasi Aplikasi", "Application Install"}, {"Lisensi", "Licensing"}, {"Aplikasi Bisnis", "Business Applications"}}},
		{"Jaringan", "Network", []sub{{"Wi-Fi", "Wi-Fi"}, {"VPN", "VPN"}, {"Internet/LAN", "Internet/LAN"}}},
		{"Akun & Akses", "Accounts & Access", []sub{{"Reset Password", "Password Reset"}, {"Hak Akses", "Access Rights"}, {"Akun Baru", "New Account"}}},
		{"Email", "Email", []sub{{"Kotak Surat", "Mailbox"}, {"Spam/Phishing", "Spam/Phishing"}}},
		{"Lainnya", "Other", nil},
	}
	for i, c := range seed {
		pid, err := db.SelectOne[string](ctx, `INSERT INTO categories (name_id, name_en, sort_order) VALUES (?, ?, ?) RETURNING id::text`, c.id, c.en, i)
		if err != nil {
			return err
		}
		for j, s := range c.subs {
			if _, err := db.Exec(ctx, `INSERT INTO categories (parent_id, name_id, name_en, sort_order) VALUES (?::uuid, ?, ?, ?)`, pid, s.id, s.en, j); err != nil {
				return err
			}
		}
	}
	return nil
}
