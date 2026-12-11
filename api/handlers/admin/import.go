package admin

import (
	"cmp"
	"context"
	"encoding/csv"
	"io"
	"strings"
	"time"

	"github.com/google/uuid"
	"go.laravel.com/auth"
	"go.laravel.com/db"
	"go.laravel.com/model"
	"go.laravel.com/web"

	"app/internal/accounts"
	"app/internal/apierr"
	"app/internal/audit"
	"app/models"
)

const (
	importMaxRows  = 2000
	importMaxBytes = 1 << 20 // 1 MiB
)

type importForm struct {
	CSV    string `json:"csv"`
	DryRun bool   `json:"dry_run"`
}

type importRow struct {
	Line         int
	Email, Name  string
	Role         string
	DeptCode     string
	ManagerEmail string
	Location     *string
	Phone        *string
	Locale       string
	deptID       *uuid.UUID
	existing     *models.User
}

type rowError struct {
	Line  int    `json:"line"`
	Email string `json:"email"`
	Field string `json:"field"`
	Code  string `json:"code"`
}

// newUserToken adalah token "atur password" untuk satu akun baru hasil impor. Token mentah
// hanya muncul di respons ini; di database hanya tersimpan hash SHA-256-nya.
type newUserToken struct {
	Email     string    `json:"email"`
	Token     string    `json:"token"`
	ExpiresAt time.Time `json:"expires_at"`
}

// ImportUsers (FR-09): pratinjau (dry_run) lalu eksekusi. Idempotent menurut email:
// email yang sudah ada diperbarui (tanpa menyentuh password/2FA), yang baru dibuat TANPA password
// yang bisa dipakai (hash tak-cocok, must_change_password=true) dan diberi token sekali pakai
// (72 jam) untuk mengatur password lewat POST /api/auth/reset-password. Tidak ada hashing massal
// per baris, sehingga cepat dan cost bcrypt login tetap 12. Baris yang salah dilaporkan dan
// dilewati; baris valid diimpor dalam satu transaksi.
func ImportUsers(r *web.Request) *web.Response {
	form, err := r.Bind[importForm]()
	if err != nil {
		return apierr.New(400, "bad_request")
	}
	if len(form.CSV) == 0 || len(form.CSV) > importMaxBytes {
		return apierr.Invalid(map[string]string{"csv": "size"})
	}
	rows, errs, fatal := parseImport(r, form.CSV)
	if fatal != "" {
		return apierr.Invalid(map[string]string{"csv": fatal})
	}
	if errs == nil {
		errs = []rowError{}
	}

	created, updated := 0, 0
	for i := range rows {
		if rows[i].existing == nil {
			created++
		} else {
			updated++
		}
	}
	summary := map[string]any{
		"total": len(rows) + len(errs), "valid": len(rows), "created": created, "updated": updated,
		"skipped": len(errs), "errors": errs, "dry_run": form.DryRun,
	}
	if form.DryRun {
		return web.JSON(summary)
	}

	unusable := ""
	if created > 0 {
		if unusable, err = accounts.UnusableHash(r); err != nil {
			return web.Fail(err)
		}
	}
	tokens := []newUserToken{}
	type roleChange struct{ id, from, to string }
	var changes []roleChange
	err = db.Transaction(r, func(ctx context.Context) error {
		tokens, changes = tokens[:0], changes[:0]
		for _, row := range rows {
			if row.existing != nil {
				if row.Role != "" && row.Role != row.existing.Role {
					changes = append(changes, roleChange{row.existing.ID.String(), row.existing.Role, row.Role})
				}
				if _, err := db.Exec(ctx, `UPDATE users SET name = ?, role = COALESCE(NULLIF(?, ''), role), department_id = ?::uuid, location = ?, phone = ?, locale = COALESCE(NULLIF(?, ''), locale), updated_at = now() WHERE id = ?::uuid`,
					row.Name, row.Role, ptrUUID(row.deptID), ptrString(row.Location), ptrString(row.Phone), row.Locale, row.existing.ID.String()); err != nil {
					return err
				}
				continue
			}
			u, _, err := accounts.Create(ctx, accounts.NewUser{
				Email: row.Email, Name: row.Name, Role: cmp.Or(row.Role, models.RoleEmployee), DepartmentID: row.deptID,
				Location: row.Location, Phone: row.Phone, Locale: row.Locale, PasswordHash: unusable,
			})
			if err != nil {
				return err
			}
			raw, exp, err := accounts.IssueToken(ctx, u.ID, accounts.TokenSetup, accounts.SetupTTL)
			if err != nil {
				return err
			}
			tokens = append(tokens, newUserToken{Email: row.Email, Token: raw, ExpiresAt: exp})
		}
		// Atasan diselesaikan setelah semua akun ada (atasan boleh berada di berkas yang sama).
		for _, row := range rows {
			if row.ManagerEmail == "" {
				continue
			}
			if _, err := db.Exec(ctx, `UPDATE users SET manager_id = (SELECT id FROM users WHERE email = ?) WHERE email = ? AND id <> (SELECT id FROM users WHERE email = ?)`,
				row.ManagerEmail, row.Email, row.ManagerEmail); err != nil {
				return err
			}
		}
		return nil
	})
	if err != nil {
		return web.Fail(err)
	}
	// Setiap perubahan role lewat impor dicatat terpisah (aktor = admin pengimpor, dari -> ke).
	for _, ch := range changes {
		audit.Log(r, audit.Entry{Action: audit.UserRoleChanged, ObjectType: "user", ObjectID: ch.id,
			Meta: map[string]any{"from": ch.from, "to": ch.to, "via": "import"}})
	}
	// Audit hanya memuat jumlah dan email baris; token tidak pernah masuk log.
	audit.Log(r, audit.Entry{Action: audit.UserImported, ObjectType: "user", Meta: map[string]any{
		"created": created, "updated": updated, "skipped": len(errs), "role_changes": len(changes)}})
	summary["new_users"] = tokens
	return web.JSON(summary).WithHeader("Cache-Control", "no-store")
}

func parseImport(r *web.Request, text string) ([]importRow, []rowError, string) {
	text = strings.TrimPrefix(text, "\xef\xbb\xbf")
	reader := csv.NewReader(strings.NewReader(text))
	reader.FieldsPerRecord = -1
	reader.TrimLeadingSpace = true
	if first := strings.SplitN(text, "\n", 2)[0]; strings.Count(first, ";") > strings.Count(first, ",") {
		reader.Comma = ';'
	}
	header, err := reader.Read()
	if err != nil {
		return nil, nil, "header"
	}
	col := map[string]int{}
	for i, h := range header {
		col[strings.ToLower(strings.TrimSpace(h))] = i
	}
	if _, ok := col["email"]; !ok {
		return nil, nil, "missing_email_column"
	}
	if _, ok := col["name"]; !ok {
		return nil, nil, "missing_name_column"
	}
	get := func(rec []string, k string) string {
		if i, ok := col[k]; ok && i < len(rec) {
			return strings.TrimSpace(rec[i])
		}
		return ""
	}

	// Peta kode departemen dan email yang sudah ada.
	depts := map[string]uuid.UUID{}
	drows, _ := db.Select[struct {
		ID   uuid.UUID `db:"id"`
		Code string    `db:"code"`
	}](r, `SELECT id, code FROM departments`)
	for _, d := range drows {
		depts[strings.ToLower(d.Code)] = d.ID
	}

	actor := auth.User[models.User](r)
	activeAdmins, _ := db.SelectOne[int64](r, `SELECT count(*) FROM users WHERE role = 'admin' AND is_active`)
	var rows []importRow
	var errs []rowError
	seen := map[string]int{}
	line := 1
	for {
		rec, err := reader.Read()
		if err == io.EOF {
			break
		}
		line++
		if err != nil {
			errs = append(errs, rowError{Line: line, Code: "malformed"})
			continue
		}
		if len(rows)+len(errs) >= importMaxRows {
			return nil, nil, "too_many_rows"
		}
		if len(rec) == 1 && strings.TrimSpace(rec[0]) == "" {
			continue
		}
		email := strings.ToLower(get(rec, "email"))
		bad := func(field, code string) {
			errs = append(errs, rowError{Line: line, Email: truncate(email, 120), Field: field, Code: code})
		}

		if email == "" || len(email) > 254 || !emailRe.MatchString(email) {
			bad("email", "invalid")
			continue
		}
		if _, dup := seen[email]; dup {
			bad("email", "duplicate_in_file")
			continue
		}
		name := get(rec, "name")
		if name == "" || tooLong(name, 150) {
			bad("name", "invalid")
			continue
		}
		// Kolom role opsional: kosong = akun baru jadi employee, akun yang sudah ada TIDAK diubah.
		role := strings.ToLower(get(rec, "role"))
		if role != "" && !models.ValidRole(role) {
			bad("role", "invalid")
			continue
		}
		row := importRow{Line: line, Email: email, Name: name, Role: role,
			ManagerEmail: strings.ToLower(get(rec, "manager_email")), Locale: strings.ToLower(get(rec, "locale"))}
		if row.Locale != "" && row.Locale != "id" && row.Locale != "en" {
			bad("locale", "invalid")
			continue
		}
		if code := get(rec, "department"); code != "" {
			id, ok := depts[strings.ToLower(code)]
			if !ok {
				bad("department", "unknown")
				continue
			}
			row.deptID = &id
		}
		if v := get(rec, "location"); v != "" {
			if tooLong(v, 100) {
				bad("location", "too_long")
				continue
			}
			row.Location = &v
		}
		if v := get(rec, "phone"); v != "" {
			if tooLong(v, 40) {
				bad("phone", "too_long")
				continue
			}
			row.Phone = &v
		}
		if row.ManagerEmail == email {
			bad("manager_email", "self")
			continue
		}
		if u, err := model.Query[models.User]().Where("email", "=", email).First(r); err == nil {
			row.existing = &u
			// Admin tidak boleh mengubah role-nya sendiri lewat impor (konsisten dengan PATCH 409).
			if actor != nil && u.ID == actor.ID && role != "" && role != u.Role {
				bad("role", "cannot_change_own_role")
				continue
			}
			// Menurunkan admin aktif terakhir ditolak (konsisten dengan user.last_admin).
			if role != "" && u.Role == models.RoleAdmin && role != models.RoleAdmin && u.IsActive {
				if activeAdmins <= 1 {
					bad("role", "last_admin")
					continue
				}
				activeAdmins--
			}
		}
		seen[email] = line
		rows = append(rows, row)
	}
	// Atasan harus ada di sistem atau di berkas yang sama.
	filtered := rows[:0]
	for _, row := range rows {
		if row.ManagerEmail != "" {
			_, inFile := seen[row.ManagerEmail]
			n, _ := db.SelectOne[int64](r, `SELECT count(*) FROM users WHERE email = ?`, row.ManagerEmail)
			if !inFile && n == 0 {
				errs = append(errs, rowError{Line: row.Line, Email: row.Email, Field: "manager_email", Code: "unknown"})
				continue
			}
		}
		filtered = append(filtered, row)
	}
	return filtered, errs, ""
}

func truncate(s string, n int) string {
	if len(s) > n {
		return s[:n]
	}
	return s
}
