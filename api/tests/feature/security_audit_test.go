package feature_test

import (
	"os"
	"regexp"
	"strings"
	"testing"

	"github.com/google/uuid"
	"go.laravel.com/db"
	"go.laravel.com/laraveltest"
	"golang.org/x/crypto/bcrypt"

	"app/database/factories"
	"app/database/migrations"
	"app/tests"
)

// PP-F01-01: hash password di database adalah bcrypt dengan cost >= 12 (konfigurasi produksi).
func TestPPF01_PasswordHashIsBcryptCost12InDatabase(t *testing.T) {
	c := tests.New(t, laraveltest.Env(map[string]string{"BCRYPT_ROUNDS": "12"}))
	a := as(c, c.Create(factories.User, factories.Admin))
	a.PostJSON("/api/admin/users", map[string]any{"email": "hash@kantor.id", "name": "Hash", "role": "employee"}).AssertCreated()

	h, err := db.SelectOne[string](c.Context(), `SELECT password FROM users WHERE email = 'hash@kantor.id'`)
	if err != nil {
		t.Fatal(err)
	}
	if !regexp.MustCompile(`^\$2[aby]\$(\d\d)\$`).MatchString(h) {
		t.Fatalf("bukan bcrypt: %.7s", h)
	}
	if cost, err := bcrypt.Cost([]byte(h)); err != nil || cost < 12 {
		t.Fatalf("cost bcrypt %d (err %v), harus >= 12", cost, err)
	}
	// Ganti password lewat reset juga tersimpan dengan cost >= 12.
	u := c.Create(factories.User)
	tmp := a.PostJSON("/api/admin/users/"+u.ID.String()+"/reset-password", nil).AssertOK().
		JSON[struct {
		T string `json:"temp_password"`
	}]().T
	h2, _ := db.SelectOne[string](c.Context(), `SELECT password FROM users WHERE id = ?::uuid`, u.ID.String())
	if cost, _ := bcrypt.Cost([]byte(h2)); cost < 12 {
		t.Fatalf("cost reset %d", cost)
	}
	c.NewBrowser().PostJSON("/api/auth/login", map[string]string{"email": u.Email, "password": tmp}).AssertOK()
}

// PP-F02-01: SEMUA rute /api/admin/* (dibaca dari routes/web.go, jadi rute baru ikut teruji)
// menolak Agent, Team Lead, dan Employee dengan 403, serta tamu dengan 401.
func TestPPF02_EveryAdminRouteRejectsNonAdmins(t *testing.T) {
	src, err := os.ReadFile("../../routes/web.go")
	if err != nil {
		t.Fatal(err)
	}
	text := string(src)
	i := strings.Index(text, `Prefix("/admin")`)
	if i < 0 {
		t.Fatal("grup /admin tidak ditemukan di routes/web.go")
	}
	re := regexp.MustCompile(`a\.(Get|Post|Patch|Put|Delete)\("([^"]+)"`)
	routes := re.FindAllStringSubmatch(text[i:], -1)
	if len(routes) < 20 {
		t.Fatalf("hanya %d rute admin terbaca", len(routes))
	}

	c := tests.New(t)
	id := uuid.NewString()
	actors := map[string]modelsUser{
		"agent":     c.Create(factories.User, factories.Agent),
		"team_lead": c.Create(factories.User, factories.TeamLead),
		"employee":  c.Create(factories.User),
	}
	for _, rt := range routes {
		method, path := rt[1], "/api/admin"+regexp.MustCompile(`\{[a-z_]+\}`).ReplaceAllString(rt[2], id)
		for name, u := range actors {
			cl := as(c.NewBrowser(), u)
			if status := statusOf(cl, method, path); status != 403 {
				t.Errorf("%s %s sebagai %s: status %d, harus 403", method, path, name, status)
			}
		}
		if status := statusOf(c.NewBrowser(), method, path); status != 401 {
			t.Errorf("%s %s tanpa login: status %d, harus 401", method, path, status)
		}
	}
}

// TC-F01-03 (Team Lead): Team Lead juga wajib 2FA; sebelum lolos 2FA tidak bisa menyentuh /admin atau /me.
// Agent dan Employee tidak dipaksa (kecuali "wajib untuk semua" aktif).
func TestF01_TwoFactorMandatoryForTeamLeadNotForAgent(t *testing.T) {
	c := tests.New(t)
	lead := c.Create(factories.User, factories.TeamLead)
	agent := c.Create(factories.User, factories.Agent)

	b := c.NewBrowser()
	b.PostJSON("/api/auth/login", map[string]string{"email": lead.Email, "password": pw}).
		AssertOK().AssertJSONPath("status", "needs_2fa_setup")
	b.GetJSON("/api/me").AssertUnauthorized()
	b.GetJSON("/api/admin/users").AssertUnauthorized()

	c.NewBrowser().PostJSON("/api/auth/login", map[string]string{"email": agent.Email, "password": pw}).
		AssertOK().AssertJSONPath("status", "ok")
}

// TC-F01-02 (tambahan): respons terkunci identik untuk akun nonaktif, tidak ada, dan nyata.
func TestF01_LockoutResponseIdenticalAcrossAccountStates(t *testing.T) {
	c := tests.New(t)
	real := c.Create(factories.User)
	off := c.Create(factories.User, func(x *modelsUser) { x.IsActive = false })
	bodies := map[string]string{}
	for name, email := range map[string]string{"real": real.Email, "off": off.Email, "none": "hantu@kantor.id"} {
		cl := c.NewBrowser()
		for i := 0; i < 5; i++ {
			login(cl, email, "salah-salah-salah")
		}
		r := cl.PostJSON("/api/auth/login", map[string]string{"email": email, "password": "salah-salah-salah"}).AssertStatus(429)
		bodies[name] = r.JSON[struct {
			Error struct {
				Code string `json:"code"`
			} `json:"error"`
		}]().Error.Code
	}
	if bodies["real"] != bodies["off"] || bodies["real"] != bodies["none"] || bodies["real"] != "auth.too_many_attempts" {
		t.Fatalf("respons kunci berbeda: %v", bodies)
	}
}

// PP-F15-01: role database aplikasi (helpdesk_app) tidak punya hak UPDATE/DELETE/TRUNCATE pada
// audit_logs, tetapi punya hak DML pada tabel token. Migrasi pembuat role dijalankan dengan
// HELPDESK_APP_DB_PASSWORD terisi.
func TestPPF15_AppRoleCannotModifyAuditLogs(t *testing.T) {
	t.Setenv("HELPDESK_APP_DB_PASSWORD", "tes-role-aplikasi")
	t.Setenv("HELPDESK_APP_DB_USER", "helpdesk_app")
	c := tests.New(t)
	// Jalankan migrasi pembuat role (idempoten) persis seperti saat deploy.
	for _, m := range migrations.All {
		if m.Name == "2026_12_11_000002_app_role" {
			if err := m.Run(c.Context()); err != nil {
				t.Fatal(err)
			}
		}
	}
	has := func(table, priv string) bool {
		ok, err := db.SelectOne[bool](c.Context(), `SELECT has_table_privilege('helpdesk_app', ?, ?)`, table, priv)
		if err != nil {
			t.Fatal(err)
		}
		return ok
	}
	for _, p := range []string{"UPDATE", "DELETE", "TRUNCATE"} {
		if has("audit_logs", p) {
			t.Errorf("helpdesk_app tidak boleh %s audit_logs", p)
		}
	}
	for _, p := range []string{"SELECT", "INSERT"} {
		if !has("audit_logs", p) {
			t.Errorf("helpdesk_app harus bisa %s audit_logs", p)
		}
	}
	for _, p := range []string{"SELECT", "INSERT", "UPDATE", "DELETE"} {
		if !has("password_tokens", p) {
			t.Errorf("helpdesk_app harus bisa %s password_tokens", p)
		}
	}
	super, _ := db.SelectOne[bool](c.Context(), `SELECT rolsuper OR rolbypassrls FROM pg_roles WHERE rolname = 'helpdesk_app'`)
	if super {
		t.Fatal("helpdesk_app tidak boleh superuser/bypassrls")
	}
}

// statusOf memanggil rute dengan metode apa pun dan mengembalikan status HTTP-nya.
func statusOf(cl *laraveltest.Client, method, path string) int {
	body := map[string]any{}
	switch method {
	case "Get":
		return cl.GetJSON(path).Status
	case "Post":
		return cl.PostJSON(path, body).Status
	case "Patch":
		return cl.PatchJSON(path, body).Status
	case "Put":
		return cl.PutJSON(path, body).Status
	default:
		return cl.DeleteJSON(path, body).Status
	}
}
