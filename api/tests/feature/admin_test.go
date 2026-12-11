package feature_test

import (
	"fmt"
	"strings"
	"testing"
	"time"

	"go.laravel.com/db"

	"app/database/factories"
	"app/tests"
)

// TC-F02-02: Agent membuka manajemen user -> 403 dari backend (semua endpoint admin).
func TestF02_NonAdminsAreRejectedOnEveryAdminEndpoint(t *testing.T) {
	c := tests.New(t)
	agent := c.Create(factories.User, factories.Agent)
	lead := c.Create(factories.User, factories.TeamLead)
	emp := c.Create(factories.User)
	target := c.Create(factories.User)

	gets := []string{"/api/admin/users", "/api/admin/users/" + target.ID.String(), "/api/admin/departments",
		"/api/admin/teams", "/api/admin/audit-logs", "/api/admin/settings/security"}
	posts := []string{"/api/admin/users", "/api/admin/users/import", "/api/admin/users/" + target.ID.String() + "/deactivate",
		"/api/admin/users/" + target.ID.String() + "/reset-password", "/api/admin/users/" + target.ID.String() + "/reset-2fa",
		"/api/admin/departments", "/api/admin/teams"}
	for _, role := range []string{"agent", "team_lead", "employee"} {
		cl := as(c.NewBrowser(), map[string]modelsUser{"agent": agent, "team_lead": lead, "employee": emp}[role])
		for _, p := range gets {
			cl.GetJSON(p).AssertForbidden()
		}
		for _, p := range posts {
			cl.PostJSON(p, map[string]any{}).AssertForbidden()
		}
		cl.PutJSON("/api/admin/settings/security", map[string]any{"require_2fa_all": true}).AssertForbidden()
	}
	// Tidak login sama sekali -> 401.
	c.NewBrowser().GetJSON("/api/admin/users").AssertUnauthorized()
}

func TestF02_AdminCreatesUserWithTemporaryPassword(t *testing.T) {
	c := tests.New(t)
	admin := c.Create(factories.User, factories.Admin)
	a := as(c, admin)

	res := a.PostJSON("/api/admin/users", map[string]any{"email": "Siti@Kantor.ID", "name": "Siti Rahma", "role": "agent"}).AssertCreated()
	tmp := res.JSON[struct {
		TempPassword string `json:"temp_password"`
	}]().TempPassword
	if len(tmp) < 12 {
		t.Fatalf("password sementara terlalu pendek: %q", tmp)
	}
	res.AssertJSONMissingPath("user.password")
	c.AssertDatabaseHas("users", db.Values{"email": "siti@kantor.id", "must_change_password": true})
	// Email ganda ditolak.
	a.PostJSON("/api/admin/users", map[string]any{"email": "siti@kantor.id", "name": "X", "role": "employee"}).
		AssertStatus(422).AssertJSONPath("error.fields.email", "taken")

	// Pengguna baru: login dengan password sementara dan dipaksa ganti password.
	b := c.NewBrowser()
	b.PostJSON("/api/auth/login", map[string]string{"email": "siti@kantor.id", "password": tmp}).AssertOK().
		AssertJSONPath("user.must_change_password", true)
	b.GetJSON("/api/auth/sessions").AssertForbidden()
	c.AssertDatabaseHas("audit_logs", db.Values{"action": "user.created"})
}

func TestF02_AdminValidation(t *testing.T) {
	c := tests.New(t)
	a := as(c, c.Create(factories.User, factories.Admin))
	a.PostJSON("/api/admin/users", map[string]any{"email": "bukan-email", "name": "", "role": "root"}).
		AssertStatus(422).AssertJSONPath("error.fields.email", "invalid").
		AssertJSONPath("error.fields.name", "required").AssertJSONPath("error.fields.role", "invalid")
}

// TC-F02-03: pengguna dinonaktifkan saat login -> sesi dicabut seketika.
func TestF02_DeactivatedUserLosesSessionImmediately(t *testing.T) {
	c := tests.New(t)
	admin := c.Create(factories.User, factories.Admin)
	victim := c.Create(factories.User)
	vb := c.NewBrowser()
	login(vb, victim.Email, pw)
	vb.GetJSON("/api/me").AssertOK()

	as(c, admin).PostJSON("/api/admin/users/"+victim.ID.String()+"/deactivate", nil).AssertOK()

	vb.GetJSON("/api/me").AssertUnauthorized()
	c.NewBrowser().PostJSON("/api/auth/login", map[string]string{"email": victim.Email, "password": pw}).AssertUnauthorized()
	// Riwayat tetap utuh: baris pengguna masih ada.
	c.AssertDatabaseHas("users", db.Values{"id": victim.ID.String(), "is_active": false})
	c.AssertDatabaseHas("audit_logs", db.Values{"action": "user.deactivated"})

	as(c, admin).PostJSON("/api/admin/users/"+victim.ID.String()+"/activate", nil).AssertOK()
	c.NewBrowser().PostJSON("/api/auth/login", map[string]string{"email": victim.Email, "password": pw}).AssertOK()
}

func TestF02_SafetyRules(t *testing.T) {
	c := tests.New(t)
	admin := c.Create(factories.User, factories.Admin)
	a := as(c, admin)
	// Tidak bisa menonaktifkan diri sendiri / mengubah role sendiri / menurunkan admin terakhir.
	a.PostJSON("/api/admin/users/"+admin.ID.String()+"/deactivate", nil).AssertStatus(409).AssertJSONPath("error.code", "user.cannot_deactivate_self")
	a.PatchJSON("/api/admin/users/"+admin.ID.String(), map[string]any{"role": "employee"}).AssertStatus(409).AssertJSONPath("error.code", "user.cannot_change_own_role")

	// Admin lain boleh dinonaktifkan selama masih ada admin aktif lain.
	admin2 := c.Create(factories.User, factories.Admin)
	a.PostJSON("/api/admin/users/"+admin2.ID.String()+"/deactivate", nil).AssertOK()
}

func TestF02_RoleChangeIsAuditedAndImmediate(t *testing.T) {
	c := tests.New(t)
	admin := c.Create(factories.User, factories.Admin)
	user := c.Create(factories.User)
	ub := c.NewBrowser()
	login(ub, user.Email, pw)
	ub.GetJSON("/api/admin/users").AssertForbidden()

	as(c, admin).PatchJSON("/api/admin/users/"+user.ID.String(), map[string]any{"role": "admin"}).AssertOK().
		AssertJSONPath("user.role", "admin")
	ub.GetJSON("/api/admin/users").AssertOK() // role dibaca dari DB tiap request
	c.AssertDatabaseHas("audit_logs", db.Values{"action": "user.role_changed", "object_id": user.ID.String()})
}

func TestF02_ManagerCycleRejected(t *testing.T) {
	c := tests.New(t)
	a := as(c, c.Create(factories.User, factories.Admin))
	u1 := c.Create(factories.User)
	u2 := c.Create(factories.User)
	a.PatchJSON("/api/admin/users/"+u2.ID.String(), map[string]any{"manager_id": u1.ID.String()}).AssertOK()
	a.PatchJSON("/api/admin/users/"+u1.ID.String(), map[string]any{"manager_id": u2.ID.String()}).
		AssertStatus(422).AssertJSONPath("error.fields.manager_id", "cycle")
	a.PatchJSON("/api/admin/users/"+u1.ID.String(), map[string]any{"manager_id": u1.ID.String()}).AssertStatus(422)
}

func TestF02_ResetPasswordAndTwoFactor(t *testing.T) {
	c := tests.New(t)
	admin := c.Create(factories.User, factories.Admin)
	user := c.Create(factories.User, factories.TeamLead)
	enroll(t, c, user.Email)
	ub := c.NewBrowser()
	ub.PostJSON("/api/auth/login", map[string]string{"email": user.Email, "password": pw}).AssertOK().AssertJSONPath("status", "needs_2fa")

	a := as(c, admin)
	tmp := a.PostJSON("/api/admin/users/"+user.ID.String()+"/reset-password", nil).AssertOK().
		JSON[struct {
		T string `json:"temp_password"`
	}]().T
	// Password lama tidak berlaku; yang sementara berlaku dan wajib diganti.
	c.NewBrowser().PostJSON("/api/auth/login", map[string]string{"email": user.Email, "password": pw}).AssertUnauthorized()

	a.PostJSON("/api/admin/users/"+user.ID.String()+"/reset-2fa", nil).AssertOK()
	b := c.NewBrowser()
	b.PostJSON("/api/auth/login", map[string]string{"email": user.Email, "password": tmp}).AssertOK().
		AssertJSONPath("status", "needs_2fa_setup") // Team Lead wajib 2FA lagi
	c.AssertDatabaseHas("audit_logs", db.Values{"action": "user.password_reset"})
	c.AssertDatabaseHas("audit_logs", db.Values{"action": "user.2fa_reset"})
}

func TestF02_RequireTwoFactorForEveryone(t *testing.T) {
	c := tests.New(t)
	a := as(c, c.Create(factories.User, factories.Admin))
	emp := c.Create(factories.User)
	c.NewBrowser().PostJSON("/api/auth/login", map[string]string{"email": emp.Email, "password": pw}).AssertOK().AssertJSONPath("status", "ok")
	a.PutJSON("/api/admin/settings/security", map[string]any{"require_2fa_all": true}).AssertOK()
	c.NewBrowser().PostJSON("/api/auth/login", map[string]string{"email": emp.Email, "password": pw}).AssertOK().AssertJSONPath("status", "needs_2fa_setup")
}

// TC-F02-01: impor 500 baris dengan 3 baris salah -> 497 masuk, 3 dilaporkan; impor ulang tanpa duplikat.
func TestF02_ImportCSVIsIdempotentAndReportsErrors(t *testing.T) {
	c := tests.New(t)
	a := as(c, c.Create(factories.User, factories.Admin))
	a.PostJSON("/api/admin/departments", map[string]any{"name": "Keuangan", "code": "FIN"}).AssertCreated()

	var sb strings.Builder
	sb.WriteString("email,name,role,department,manager_email,location,phone,locale\n")
	for i := 0; i < 500; i++ {
		switch i {
		case 10:
			sb.WriteString("bukan-email,Salah Email,employee,,,,,\n")
		case 20:
			sb.WriteString(fmt.Sprintf("u%d@kantor.id,Role Salah,superuser,,,,,\n", i))
		case 30:
			sb.WriteString(fmt.Sprintf("u%d@kantor.id,Dept Salah,employee,NOPE,,,,\n", i))
		default:
			dept := ""
			if i%2 == 0 {
				dept = "FIN"
			}
			mgr := ""
			if i > 100 {
				mgr = "u100@kantor.id"
			}
			sb.WriteString(fmt.Sprintf("u%d@kantor.id,Karyawan %d,employee,%s,%s,Jakarta,0812%d,id\n", i, i, dept, mgr, i))
		}
	}
	csv := sb.String()

	type summary struct {
		Total   int `json:"total"`
		Valid   int `json:"valid"`
		Created int `json:"created"`
		Updated int `json:"updated"`
		Errors  []struct {
			Line  int    `json:"line"`
			Email string `json:"email"`
			Field string `json:"field"`
			Code  string `json:"code"`
		} `json:"errors"`
		Skipped  int `json:"skipped"`
		NewUsers []struct {
			Email     string `json:"email"`
			Token     string `json:"token"`
			ExpiresAt string `json:"expires_at"`
		} `json:"new_users"`
	}

	// Pratinjau tidak menulis apa pun.
	pre := a.PostJSON("/api/admin/users/import", map[string]any{"csv": csv, "dry_run": true}).AssertOK().JSON[summary]()
	if pre.Valid != 497 || len(pre.Errors) != 3 || pre.Created != 497 {
		t.Fatalf("pratinjau: %+v", pre)
	}
	c.AssertDatabaseCount("users", 1)

	started := time.Now()
	res := a.PostJSON("/api/admin/users/import", map[string]any{"csv": csv}).AssertOK()
	run := res.JSON[summary]()
	// Tanpa hashing massal: 500 baris harus selesai jauh di bawah batas waktu (dulu >30 dtk).
	if el := time.Since(started); el > 20*time.Second {
		t.Fatalf("impor terlalu lambat: %s", el)
	}
	if run.Created != 497 || len(run.NewUsers) != 497 || run.Skipped != 3 || len(run.Errors) != 3 {
		t.Fatalf("impor: created=%d tokens=%d skipped=%d", run.Created, len(run.NewUsers), run.Skipped)
	}
	// Token unik, cukup panjang (>=32 byte -> 43 karakter base64url), dan HANYA hash yang tersimpan.
	seen := map[string]bool{}
	for _, nu := range run.NewUsers {
		if len(nu.Token) < 43 || seen[nu.Token] || nu.ExpiresAt == "" {
			t.Fatalf("token tidak valid untuk %s", nu.Email)
		}
		seen[nu.Token] = true
	}
	c.AssertDatabaseCount("password_tokens", 497)
	raw := run.NewUsers[0].Token
	if n, _ := db.SelectOne[int64](c.Context(), `SELECT count(*) FROM password_tokens WHERE token_hash = ?`, raw); n != 0 {
		t.Fatal("token mentah tersimpan di database")
	}
	if n, _ := db.SelectOne[int64](c.Context(), `SELECT count(*) FROM password_tokens WHERE purpose = 'setup' AND expires_at > now() + interval '71 hours' AND expires_at < now() + interval '73 hours'`); n != 497 {
		t.Fatalf("masa berlaku 72 jam: %d", n)
	}
	if n, _ := db.SelectOne[int64](c.Context(), `SELECT count(*) FROM users WHERE email LIKE 'u%@kantor.id' AND must_change_password`); n != 497 {
		t.Fatalf("must_change_password: %d", n)
	}
	res.AssertJSONMissingPath("credentials")
	c.AssertDatabaseCount("users", 498)
	c.AssertDatabaseHas("audit_logs", db.Values{"action": "user.imported"})

	// Atasan terhubung walau berada di berkas yang sama.
	n, err := db.SelectOne[int64](c.Context(), `SELECT count(*) FROM users WHERE manager_id IS NOT NULL`)
	if err != nil || n == 0 {
		t.Fatalf("atasan tidak terhubung: n=%d err=%v", n, err)
	}

	// Impor ulang: tidak ada duplikat, semuanya 'updated', tanpa kredensial baru.
	again := a.PostJSON("/api/admin/users/import", map[string]any{"csv": csv}).AssertOK().JSON[summary]()
	if again.Created != 0 || again.Updated != 497 || len(again.NewUsers) != 0 || again.Skipped != 3 {
		t.Fatalf("impor ulang: %+v", again)
	}
	c.AssertDatabaseCount("users", 498)
}

func TestF02_ImportRejectsBadFiles(t *testing.T) {
	c := tests.New(t)
	a := as(c, c.Create(factories.User, factories.Admin))
	a.PostJSON("/api/admin/users/import", map[string]any{"csv": "nama,telepon\nA,1\n"}).AssertStatus(422).AssertJSONPath("error.fields.csv", "missing_email_column")
	a.PostJSON("/api/admin/users/import", map[string]any{"csv": ""}).AssertStatus(422)
	// Titik koma + BOM didukung.
	a.PostJSON("/api/admin/users/import", map[string]any{"csv": "\xef\xbb\xbfemail;name\nx@kantor.id;X\n"}).AssertOK().AssertJSONPath("created", 1)
}

func TestF02_TeamsAndDepartments(t *testing.T) {
	c := tests.New(t)
	a := as(c, c.Create(factories.User, factories.Admin))
	agent := c.Create(factories.User, factories.Agent)
	emp := c.Create(factories.User)

	dept := a.PostJSON("/api/admin/departments", map[string]any{"name": "TI", "code": "IT"}).AssertCreated().JSON[struct {
		ID string `json:"id"`
	}]().ID
	a.PostJSON("/api/admin/departments", map[string]any{"name": "TI 2", "code": "IT"}).AssertStatus(422)
	a.PatchJSON("/api/admin/users/"+emp.ID.String(), map[string]any{"department_id": dept}).AssertOK()
	a.DeleteJSON("/api/admin/departments/"+dept, nil).AssertStatus(409) // masih dipakai

	team := a.PostJSON("/api/admin/teams", map[string]any{"name": "Helpdesk L1", "lead_id": agent.ID.String(), "routing_mode": "round_robin"}).
		AssertCreated().JSON[struct {
		ID string `json:"id"`
	}]().ID
	// Karyawan biasa tidak boleh jadi lead/anggota tim IT.
	a.PostJSON("/api/admin/teams", map[string]any{"name": "X", "lead_id": emp.ID.String()}).AssertStatus(422)
	a.PostJSON("/api/admin/teams/"+team+"/members", map[string]any{"user_id": emp.ID.String()}).AssertStatus(422)

	a.GetJSON("/api/admin/teams/"+team).AssertOK().AssertJSONCount("members", 1).AssertJSONPath("team.routing_mode", "round_robin")
	a.PostJSON("/api/admin/teams/"+team+"/members", map[string]any{"user_id": agent.ID.String(), "availability": "busy"}).AssertOK()
	a.GetJSON("/api/admin/teams/"+team).AssertJSONPath("members.0.availability", "busy")
	a.DeleteJSON("/api/admin/teams/"+team+"/members/"+agent.ID.String(), nil).AssertOK()
	a.GetJSON("/api/admin/teams/"+team).AssertJSONCount("members", 0).AssertJSONPath("team.lead_id", nil)
	a.DeleteJSON("/api/admin/teams/"+team, nil).AssertOK()
}

// TC-F15-01: login gagal, ekspor/ubah role tercatat; audit log tidak bisa diubah dari aplikasi.
func TestF15_AuditLogIsAppendOnlyAndReadableByAdminOnly(t *testing.T) {
	c := tests.New(t)
	admin := c.Create(factories.User, factories.Admin)
	user := c.Create(factories.User)
	login(c.NewBrowser(), user.Email, "salah-salah-salah")
	a := as(c, admin)
	a.PatchJSON("/api/admin/users/"+user.ID.String(), map[string]any{"role": "agent"}).AssertOK()

	res := a.GetJSON("/api/admin/audit-logs?action=auth.login").AssertOK()
	res.AssertJSONPathWhere("meta.total", func(n int) bool { return n >= 1 })
	res.AssertJSONPath("data.0.action", "auth.login.failed")
	a.GetJSON("/api/admin/audit-logs?action=user.role_changed").AssertOK().AssertJSONCount("data", 1)

	ctx := c.Context()
	if _, err := db.Exec(ctx, `UPDATE audit_logs SET action = 'x'`); err == nil {
		t.Fatal("UPDATE audit_logs seharusnya ditolak")
	}
	if _, err := db.Exec(ctx, `DELETE FROM audit_logs`); err == nil {
		t.Fatal("DELETE audit_logs seharusnya ditolak")
	}
	if _, err := db.Exec(ctx, `TRUNCATE audit_logs`); err == nil {
		t.Fatal("TRUNCATE audit_logs seharusnya ditolak")
	}
	as(c.NewBrowser(), user).GetJSON("/api/admin/audit-logs").AssertForbidden()
}

// Batas impor: jumlah baris dan ukuran berkas.
func TestF02_ImportEnforcesRowAndSizeLimits(t *testing.T) {
	c := tests.New(t)
	a := as(c, c.Create(factories.User, factories.Admin))
	var sb strings.Builder
	sb.WriteString("email,name\n")
	for i := 0; i < 2001; i++ {
		fmt.Fprintf(&sb, "m%d@kantor.id,M\n", i)
	}
	a.PostJSON("/api/admin/users/import", map[string]any{"csv": sb.String()}).AssertStatus(422).AssertJSONPath("error.fields.csv", "too_many_rows")
	big := "email,name\n" + strings.Repeat("x", 1<<20)
	a.PostJSON("/api/admin/users/import", map[string]any{"csv": big}).AssertStatus(422).AssertJSONPath("error.fields.csv", "size")
	c.AssertDatabaseCount("users", 1)
}

// Akun hasil impor tidak punya password yang bisa dipakai; token setup mengaktifkannya sekali saja.
func TestF02_ImportedUserCannotLoginUntilSetupTokenUsed(t *testing.T) {
	c := tests.New(t)
	a := as(c, c.Create(factories.User, factories.Admin))
	res := a.PostJSON("/api/admin/users/import", map[string]any{"csv": "email,name\nbaru@kantor.id,Orang Baru\n"}).AssertOK()
	nu := res.JSON[struct {
		NewUsers []struct {
			Email string `json:"email"`
			Token string `json:"token"`
		} `json:"new_users"`
	}]().NewUsers[0]
	if nu.Email != "baru@kantor.id" || nu.Token == "" {
		t.Fatalf("respons impor: %+v", nu)
	}
	c.NewBrowser().PostJSON("/api/auth/login", map[string]string{"email": nu.Email, "password": nu.Token}).AssertUnauthorized()
	c.NewBrowser().PostJSON("/api/auth/login", map[string]string{"email": nu.Email, "password": ""}).AssertStatus(422)

	b := c.NewBrowser()
	b.PostJSON("/api/auth/reset-password", map[string]string{"token": nu.Token, "password": "Sandi-Awal_Aman-42"}).AssertOK()
	b.PostJSON("/api/auth/reset-password", map[string]string{"token": nu.Token, "password": "Sandi-Lain_Aman-42"}).
		AssertStatus(400).AssertJSONPath("error.code", "auth.invalid_reset_token")
	c.NewBrowser().PostJSON("/api/auth/login", map[string]string{"email": nu.Email, "password": "Sandi-Awal_Aman-42"}).
		AssertOK().AssertJSONPath("user.must_change_password", false)
}
