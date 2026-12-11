package feature_test

import (
	"fmt"
	"net/http"
	"strings"
	"testing"
	"time"

	"go.laravel.com/db"

	"app/database/factories"
	"app/tests"
)

type errBody struct {
	Error struct {
		Code       string `json:"code"`
		RetryAfter int    `json:"retry_after"`
	} `json:"error"`
}

func bad(email string) map[string]string {
	return map[string]string{"email": email, "password": "salah-salah-salah"}
}

// T1: kunci TETAP 15 menit penuh sejak kegagalan ke-5, tidak habis sendiri setelah beberapa menit.
func TestF01_LockoutIsFixedFifteenMinutes(t *testing.T) {
	c := tests.New(t)
	u := c.Create(factories.User)
	for _, email := range []string{u.Email, "hantu@kantor.id"} {
		cl := c.NewBrowser()
		for i := 0; i < 4; i++ {
			cl.PostJSON("/api/auth/login", bad(email)).AssertUnauthorized()
		}
		first := cl.PostJSON("/api/auth/login", bad(email)).AssertStatus(429).JSON[errBody]().Error
		if first.Code != "auth.too_many_attempts" || first.RetryAfter < 890 || first.RetryAfter > 900 {
			t.Fatalf("%s: retry_after awal %+v", email, first)
		}
		// Tiga menit kemudian tetap terkunci (dulu sudah longgar), sisa waktu nyata ~12 menit.
		cl.Travel(3 * time.Minute)
		r := cl.PostJSON("/api/auth/login", map[string]string{"email": email, "password": pw}).AssertStatus(429).JSON[errBody]().Error
		if r.RetryAfter < 705 || r.RetryAfter > 720 {
			t.Fatalf("%s: sisa kunci %d, harus ~720", email, r.RetryAfter)
		}
		// Percobaan saat terkunci tidak memperpanjang kunci.
		cl.PostJSON("/api/auth/login", bad(email)).AssertStatus(429)
		cl.Travel(10 * time.Minute) // total 13 menit
		cl.PostJSON("/api/auth/login", map[string]string{"email": email, "password": pw}).AssertStatus(429)
		cl.Travel(3 * time.Minute) // total 16 menit > 15 dari kunci pertama
		if email == u.Email {
			cl.PostJSON("/api/auth/login", map[string]string{"email": email, "password": pw}).AssertOK()
		} else {
			cl.PostJSON("/api/auth/login", bad(email)).AssertUnauthorized()
		}
	}
}

func TestF01_LoginSuccessResetsFailureCounter(t *testing.T) {
	c := tests.New(t)
	u := c.Create(factories.User)
	for round := 0; round < 3; round++ {
		for i := 0; i < 4; i++ {
			c.PostJSON("/api/auth/login", bad(u.Email)).AssertUnauthorized()
		}
		c.NewBrowser().PostJSON("/api/auth/login", map[string]string{"email": u.Email, "password": pw}).AssertOK()
	}
}

func TestF01_PerIPFailureLimitIsLooser(t *testing.T) {
	c := tests.New(t)
	u := c.Create(factories.User)
	for i := 0; i < 30; i++ {
		c.PostJSON("/api/auth/login", bad(fmt.Sprintf("nobody%d@kantor.id", i)))
	}
	c.PostJSON("/api/auth/login", map[string]string{"email": u.Email, "password": pw}).AssertStatus(429)
	c.Travel(16 * time.Minute)
	c.PostJSON("/api/auth/login", map[string]string{"email": u.Email, "password": pw}).AssertOK()
}

func TestF01_TwoFactorAttemptsLockFixedFifteenMinutes(t *testing.T) {
	c := tests.New(t)
	admin := c.Create(factories.User, factories.Admin)
	secret := enroll(t, c, admin.Email)
	b := c.NewBrowser()
	b.PostJSON("/api/auth/login", map[string]string{"email": admin.Email, "password": pw}).AssertOK()
	for i := 0; i < 4; i++ {
		b.PostJSON("/api/auth/2fa/verify", map[string]string{"code": "000000"}).AssertUnauthorized()
	}
	b.PostJSON("/api/auth/2fa/verify", map[string]string{"code": "000000"}).AssertStatus(429)
	b.Travel(3 * time.Minute)
	b.PostJSON("/api/auth/2fa/verify", map[string]string{"code": currentCode(t, secret, 1)}).AssertStatus(429)
	b.Travel(13 * time.Minute)
	b.PostJSON("/api/auth/login", map[string]string{"email": admin.Email, "password": pw}).AssertOK()
	b.PostJSON("/api/auth/2fa/verify", map[string]string{"code": currentCode(t, secret, 32)}).AssertOK()
}

// T3: tamu anonim tidak membuat baris sessions; login/pra-auth tetap membuatnya.
func TestSessions_AnonymousRequestsDoNotCreateRows(t *testing.T) {
	c := tests.New(t)
	u := c.Create(factories.User)
	count := func() int64 {
		n, err := db.SelectOne[int64](c.Context(), `SELECT count(*) FROM sessions`)
		if err != nil {
			t.Fatal(err)
		}
		return n
	}
	for i := 0; i < 20; i++ {
		c.NewBrowser().GetJSON("/api/me").AssertUnauthorized()
	}
	c.NewBrowser().PostJSON("/api/auth/login", bad(u.Email))
	c.NewBrowser().PostJSON("/api/auth/forgot-password", map[string]string{"email": "x@kantor.id"})
	if n := count(); n != 0 {
		t.Fatalf("tamu membuat %d baris sessions", n)
	}
	login(c.NewBrowser(), u.Email, pw)
	if n := count(); n != 1 {
		t.Fatalf("login harus membuat 1 sesi, ada %d", n)
	}
	// Pra-auth (menunggu 2FA) harus tersimpan.
	admin := c.Create(factories.User, factories.Admin)
	b := c.NewBrowser()
	b.PostJSON("/api/auth/login", map[string]string{"email": admin.Email, "password": pw}).AssertJSONPath("status", "needs_2fa_setup")
	b.PostJSON("/api/auth/2fa/setup", nil).AssertOK()
	if n := count(); n != 2 {
		t.Fatalf("pra-auth harus tersimpan, ada %d", n)
	}
}

// R1: tidak ada CORS (same-origin lewat proxy).
func TestR1_NoCORSHeaders(t *testing.T) {
	c := tests.New(t)
	r := c.WithHeader("Origin", "https://jahat.example").GetJSON("/api/me")
	if v := r.Header.Get("Access-Control-Allow-Origin"); v != "" {
		t.Fatalf("Access-Control-Allow-Origin = %q", v)
	}
	req, _ := http.NewRequest("OPTIONS", "/api/auth/login", nil)
	req.Header.Set("Origin", "https://jahat.example")
	req.Header.Set("Access-Control-Request-Method", "POST")
	if v := c.Do(req).Header.Get("Access-Control-Allow-Origin"); v != "" {
		t.Fatalf("preflight Access-Control-Allow-Origin = %q", v)
	}
}

// R3: galat lapisan framework diseragamkan.
func TestR3_FrameworkErrorsUseStandardShape(t *testing.T) {
	c := tests.New(t)
	c.NewBrowser().GetJSON("/api/me").AssertUnauthorized().AssertJSONPath("error.code", "auth.unauthenticated")
	emp := c.Create(factories.User)
	as(c.NewBrowser(), emp).GetJSON("/api/admin/users").AssertForbidden().AssertJSONPath("error.code", "auth.forbidden")
	u := c.Create(factories.User)
	login(c, u.Email, pw)
	c.WithHeader("Sec-Fetch-Site", "cross-site").PostJSON("/api/auth/logout-all", nil).
		AssertForbidden().AssertJSONPath("error.code", "auth.csrf_mismatch")
	c.GetJSON("/api/tidak-ada").AssertNotFound().AssertJSONPath("error.code", "not_found")
}

// T2: kolom role opsional dan pengamanannya.
func TestF02_ImportRoleColumnRules(t *testing.T) {
	c := tests.New(t)
	admin := c.Create(factories.User, factories.Admin)
	other := c.Create(factories.User, factories.Admin)
	agent := c.Create(factories.User, factories.Agent, func(x *modelsUser) { x.IsActive = false })
	a := as(c, admin)
	roleOf := func(email string) string {
		r, _ := db.SelectOne[string](c.Context(), `SELECT role FROM users WHERE email = ?`, email)
		return r
	}
	type result struct {
		Errors []struct {
			Email string `json:"email"`
			Field string `json:"field"`
			Code  string `json:"code"`
		} `json:"errors"`
	}
	imp := func(csv string) result {
		return a.PostJSON("/api/admin/users/import", map[string]any{"csv": csv}).AssertOK().JSON[result]()
	}

	// (a) tanpa kolom role: baru = employee, yang ada tidak berubah (admin tetap admin); (e) is_active tidak berubah.
	imp(fmt.Sprintf("email,name\nbaru@kantor.id,Baru\n%s,Nama Baru\n%s,Agen\n", other.Email, agent.Email))
	if roleOf("baru@kantor.id") != "employee" || roleOf(other.Email) != "admin" || roleOf(agent.Email) != "agent" {
		t.Fatal("role tanpa kolom role salah")
	}
	// Kolom role ada tetapi sel kosong: sama.
	imp(fmt.Sprintf("email,name,role\n%s,Nama Lagi,\n", other.Email))
	if roleOf(other.Email) != "admin" {
		t.Fatal("role kosong tidak boleh mengubah")
	}
	c.AssertDatabaseHas("users", db.Values{"email": agent.Email, "is_active": false})

	// (b) nilai tidak valid ditolak.
	res := imp(fmt.Sprintf("email,name,role\n%s,X,superuser\n", other.Email))
	if len(res.Errors) != 1 || res.Errors[0].Field != "role" || res.Errors[0].Code != "invalid" || roleOf(other.Email) != "admin" {
		t.Fatalf("role invalid: %+v", res.Errors)
	}

	// (c) mengubah role diri sendiri ditolak; role yang sama diperbolehkan.
	res = imp(fmt.Sprintf("email,name,role\n%s,Saya,employee\n", admin.Email))
	if len(res.Errors) != 1 || res.Errors[0].Code != "cannot_change_own_role" || roleOf(admin.Email) != "admin" {
		t.Fatalf("own role: %+v", res.Errors)
	}
	if res = imp(fmt.Sprintf("email,name,role\n%s,Saya,admin\n", admin.Email)); len(res.Errors) != 0 {
		t.Fatalf("role sama harus boleh: %+v", res.Errors)
	}

	// (d) perubahan role sah tercatat di audit user.role_changed (aktor, target, dari -> ke).
	imp(fmt.Sprintf("email,name,role\n%s,Agen,team_lead\n", agent.Email))
	if roleOf(agent.Email) != "team_lead" {
		t.Fatal("role eksplisit harus diterapkan")
	}
	n, _ := db.SelectOne[int64](c.Context(), `SELECT count(*) FROM audit_logs WHERE action = 'user.role_changed' AND actor_id = ?::uuid AND object_id = ?
		AND meta->>'from' = 'agent' AND meta->>'to' = 'team_lead'`, admin.ID.String(), agent.ID.String())
	if n != 1 {
		t.Fatalf("audit role_changed: %d", n)
	}
	// (e) tetap nonaktif walau diimpor.
	c.AssertDatabaseHas("users", db.Values{"email": agent.Email, "is_active": false})

	// Admin lain boleh diturunkan eksplisit selama masih ada admin aktif lain (aktor).
	imp(fmt.Sprintf("email,name,role\n%s,X,employee\n", other.Email))
	if roleOf(other.Email) != "employee" {
		t.Fatal("turun role eksplisit gagal")
	}
	if !strings.Contains(roleOf(admin.Email), "admin") {
		t.Fatal("admin pengimpor berubah")
	}
}
