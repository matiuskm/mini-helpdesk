package feature_test

import (
	"context"
	"regexp"
	"sync"
	"testing"
	"time"

	"go.laravel.com/db"

	"app/database/factories"
	"app/handlers/authh"
	"app/internal/mailer"
	"app/tests"
)

// outbox menangkap email yang dikirim mailer selama tes.
type outbox struct {
	mu   sync.Mutex
	msgs []mailer.Message
}

func captureMail(t *testing.T) *outbox {
	t.Helper()
	o := &outbox{}
	oldDeliver, oldMin := mailer.Deliver, authh.ForgotMinDuration
	mailer.Deliver = func(_ context.Context, m mailer.Message) error {
		o.mu.Lock()
		o.msgs = append(o.msgs, m)
		o.mu.Unlock()
		return nil
	}
	authh.ForgotMinDuration = 0
	t.Cleanup(func() { mailer.Deliver, authh.ForgotMinDuration = oldDeliver, oldMin })
	return o
}

// wait menunggu hingga n email terkirim (pengiriman berjalan asinkron) lalu mengembalikannya.
func (o *outbox) wait(t *testing.T, n int) []mailer.Message {
	t.Helper()
	for i := 0; i < 200; i++ {
		o.mu.Lock()
		got := append([]mailer.Message(nil), o.msgs...)
		o.mu.Unlock()
		if len(got) >= n {
			return got
		}
		time.Sleep(10 * time.Millisecond)
	}
	t.Fatalf("email yang terkirim kurang dari %d", n)
	return nil
}

func (o *outbox) count() int {
	o.mu.Lock()
	defer o.mu.Unlock()
	return len(o.msgs)
}

var tokenRe = regexp.MustCompile(`#token=([A-Za-z0-9_-]+)`)

func tokenOf(t *testing.T, m mailer.Message) string {
	t.Helper()
	g := tokenRe.FindStringSubmatch(m.Text)
	if g == nil {
		t.Fatalf("tautan reset tidak ada di email")
	}
	return g[1]
}

const newPw = "Sandi-Baru_Aman-42"

func TestFR05_ForgotPasswordIsUniformForKnownAndUnknownEmail(t *testing.T) {
	mail := captureMail(t)
	c := tests.New(t)
	u := c.Create(factories.User)
	inactive := c.Create(factories.User, func(x *modelsUser) { x.IsActive = false })

	known := c.NewBrowser().PostJSON("/api/auth/forgot-password", map[string]string{"email": u.Email}).AssertStatus(202)
	unknown := c.NewBrowser().PostJSON("/api/auth/forgot-password", map[string]string{"email": "tidak.ada@kantor.id"}).AssertStatus(202)
	off := c.NewBrowser().PostJSON("/api/auth/forgot-password", map[string]string{"email": inactive.Email}).AssertStatus(202)
	junk := c.NewBrowser().PostJSON("/api/auth/forgot-password", map[string]string{"email": "bukan-email"}).AssertStatus(202)
	known.AssertJSONPath("status", "ok")
	unknown.AssertJSONPath("status", "ok")
	off.AssertJSONPath("status", "ok")
	junk.AssertJSONPath("status", "ok")

	// Hanya akun aktif yang menerima email; token tersimpan sebagai hash, bukan mentah.
	msgs := mail.wait(t, 1)
	time.Sleep(50 * time.Millisecond)
	if len(msgs) != 1 || mail.count() != 1 || msgs[0].To != u.Email {
		t.Fatalf("email terkirim: %d", mail.count())
	}
	raw := tokenOf(t, msgs[0])
	c.AssertDatabaseCount("password_tokens", 1)
	if n, _ := db.SelectOne[int64](c.Context(), `SELECT count(*) FROM password_tokens WHERE token_hash = ?`, raw); n != 0 {
		t.Fatal("token mentah tersimpan")
	}
	if n, _ := db.SelectOne[int64](c.Context(), `SELECT count(*) FROM password_tokens WHERE purpose='reset' AND expires_at > now() + interval '29 minutes' AND expires_at <= now() + interval '30 minutes'`); n != 1 {
		t.Fatal("masa berlaku harus 30 menit")
	}
	c.AssertDatabaseHas("audit_logs", db.Values{"action": "auth.password_reset_requested"})
	c.AssertDatabaseCount("audit_logs", 1)
}

func TestFR05_ForgotPasswordHasSameMinimumDuration(t *testing.T) {
	captureMail(t)
	authh.ForgotMinDuration = 300 * time.Millisecond
	c := tests.New(t)
	u := c.Create(factories.User)
	for _, email := range []string{u.Email, "tidak.ada@kantor.id"} {
		start := time.Now()
		c.NewBrowser().PostJSON("/api/auth/forgot-password", map[string]string{"email": email}).AssertStatus(202)
		if el := time.Since(start); el < 300*time.Millisecond {
			t.Fatalf("respons terlalu cepat (%s) untuk %s", el, email)
		}
	}
}

func TestFR05_ForgotPasswordRateLimits(t *testing.T) {
	mail := captureMail(t)
	c := tests.New(t)
	u := c.Create(factories.User)

	// Per email: lebih dari 3 permintaan tetap 202 (tidak membocorkan) tetapi tidak mengirim lagi.
	for i := 0; i < 5; i++ {
		c.PostJSON("/api/auth/forgot-password", map[string]string{"email": u.Email}).AssertStatus(202)
	}
	mail.wait(t, 3)
	time.Sleep(50 * time.Millisecond)
	if mail.count() != 3 {
		t.Fatalf("batas per email: terkirim %d", mail.count())
	}
	// Per IP: 10 permintaan per 15 menit, sisanya 429.
	var last int
	for i := 0; i < 10; i++ {
		last = c.PostJSON("/api/auth/forgot-password", map[string]string{"email": "x" + string(rune('a'+i)) + "@kantor.id"}).Status
	}
	if last != 429 {
		t.Fatalf("batas per IP tidak berlaku: %d", last)
	}
	c.Travel(16 * time.Minute)
	c.PostJSON("/api/auth/forgot-password", map[string]string{"email": u.Email}).AssertStatus(202)
}

func TestFR05_ResetPasswordHappyPathRevokesSessionsAndIsSingleUse(t *testing.T) {
	mail := captureMail(t)
	c := tests.New(t)
	u := c.Create(factories.User, func(x *modelsUser) { x.MustChangePassword = true })
	other := c.NewBrowser()
	login(other, u.Email, pw)
	other.GetJSON("/api/me").AssertOK()

	c.PostJSON("/api/auth/forgot-password", map[string]string{"email": u.Email}).AssertStatus(202)
	token := tokenOf(t, mail.wait(t, 1)[0])

	b := c.NewBrowser()
	b.PostJSON("/api/auth/reset-password", map[string]string{"token": token, "password": newPw}).AssertOK().AssertJSONPath("status", "ok")
	c.AssertDatabaseHas("audit_logs", db.Values{"action": "auth.password_reset_completed"})
	other.GetJSON("/api/me").AssertUnauthorized() // semua sesi dicabut
	c.AssertDatabaseHas("users", db.Values{"email": u.Email, "must_change_password": false})

	c.NewBrowser().PostJSON("/api/auth/login", map[string]string{"email": u.Email, "password": pw}).AssertUnauthorized()
	c.NewBrowser().PostJSON("/api/auth/login", map[string]string{"email": u.Email, "password": newPw}).AssertOK()

	// Sekali pakai.
	b.PostJSON("/api/auth/reset-password", map[string]string{"token": token, "password": "Sandi-Lain_Aman-43"}).
		AssertStatus(400).AssertJSONPath("error.code", "auth.invalid_reset_token")
}

func TestFR05_ResetPasswordRejectsBadTokensGenerically(t *testing.T) {
	mail := captureMail(t)
	c := tests.New(t)
	u := c.Create(factories.User)

	c.PostJSON("/api/auth/forgot-password", map[string]string{"email": u.Email}).AssertStatus(202)
	t1 := tokenOf(t, mail.wait(t, 1)[0])
	// Permintaan kedua membatalkan token pertama.
	c.PostJSON("/api/auth/forgot-password", map[string]string{"email": u.Email}).AssertStatus(202)
	t2 := tokenOf(t, mail.wait(t, 2)[1])
	if t1 == t2 {
		t.Fatal("token harus berbeda")
	}

	bad := func(token string) {
		t.Helper()
		c.NewBrowser().PostJSON("/api/auth/reset-password", map[string]string{"token": token, "password": newPw}).
			AssertStatus(400).AssertJSONPath("error.code", "auth.invalid_reset_token")
	}
	bad(t1)             // dibatalkan
	bad("")             // kosong
	bad("token-ngawur") // tidak dikenal
	bad(t2 + "x")       // salah satu karakter
	c.NewBrowser().PostJSON("/api/auth/login", map[string]string{"email": u.Email, "password": pw}).AssertOK()

	// Kedaluwarsa.
	if _, err := db.Exec(c.Context(), `UPDATE password_tokens SET expires_at = now() - interval '1 second'`); err != nil {
		t.Fatal(err)
	}
	bad(t2)

	// Akun dinonaktifkan setelah token terbit.
	c.PostJSON("/api/auth/forgot-password", map[string]string{"email": u.Email}).AssertStatus(202)
	t3 := tokenOf(t, mail.wait(t, 3)[2])
	if _, err := db.Exec(c.Context(), `UPDATE users SET is_active = false`); err != nil {
		t.Fatal(err)
	}
	bad(t3)
}

func TestFR05_ResetPasswordEnforcesPolicyWithoutBurningToken(t *testing.T) {
	mail := captureMail(t)
	c := tests.New(t)
	u := c.Create(factories.User)
	c.PostJSON("/api/auth/forgot-password", map[string]string{"email": u.Email}).AssertStatus(202)
	token := tokenOf(t, mail.wait(t, 1)[0])

	c.PostJSON("/api/auth/reset-password", map[string]string{"token": token, "password": "pendek1!"}).
		AssertStatus(422).AssertJSONPath("error.fields.password", "password.too_short")
	c.PostJSON("/api/auth/reset-password", map[string]string{"token": token, "password": "password1234"}).
		AssertStatus(422).AssertJSONPath("error.fields.password", "password.common")
	c.PostJSON("/api/auth/reset-password", map[string]string{"token": token, "password": pw}).
		AssertStatus(422).AssertJSONPath("error.fields.password", "password.reused")
	// Token masih berlaku setelah penolakan kebijakan.
	c.PostJSON("/api/auth/reset-password", map[string]string{"token": token, "password": newPw}).AssertOK()
	// Password baru kini masuk riwayat.
	c.PostJSON("/api/auth/forgot-password", map[string]string{"email": u.Email}).AssertStatus(202)
	t2 := tokenOf(t, mail.wait(t, 2)[1])
	c.PostJSON("/api/auth/reset-password", map[string]string{"token": t2, "password": newPw}).
		AssertStatus(422).AssertJSONPath("error.fields.password", "password.reused")
}

// Admin reset-password (jalur tanpa SMTP) tetap berjalan dan membatalkan token yang tertunda.
func TestFR05_AdminResetStillWorksAndInvalidatesPendingTokens(t *testing.T) {
	mail := captureMail(t)
	c := tests.New(t)
	u := c.Create(factories.User)
	c.PostJSON("/api/auth/forgot-password", map[string]string{"email": u.Email}).AssertStatus(202)
	token := tokenOf(t, mail.wait(t, 1)[0])

	a := as(c.NewBrowser(), c.Create(factories.User, factories.Admin))
	tmp := a.PostJSON("/api/admin/users/"+u.ID.String()+"/reset-password", nil).AssertOK().
		JSON[struct {
		T string `json:"temp_password"`
	}]().T
	if tmp == "" {
		t.Fatal("password sementara kosong")
	}
	c.NewBrowser().PostJSON("/api/auth/reset-password", map[string]string{"token": token, "password": newPw}).
		AssertStatus(400).AssertJSONPath("error.code", "auth.invalid_reset_token")
}
