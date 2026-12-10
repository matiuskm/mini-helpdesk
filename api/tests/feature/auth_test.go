package feature_test

import (
	"testing"
	"time"

	"app/database/factories"
	"app/tests"
)

// TC-F01-01: login benar -> sesi dibuat, cookie HttpOnly, tidak ada token di body.
func TestF01_LoginCreatesCookieSessionWithoutTokens(t *testing.T) {
	c := tests.New(t)
	u := c.Create(factories.User)

	r := c.PostJSON("/api/auth/login", map[string]string{"email": u.Email, "password": pw}).AssertOK()
	r.AssertJSONPath("status", "ok").AssertJSONPath("user.email", u.Email)
	r.AssertJSONMissingPath("token").AssertJSONMissingPath("access_token").AssertJSONMissingPath("user.password")
	r.AssertCookiePresent("laravel_session")
	r.AssertAuthenticatedAs(&u)

	c.GetJSON("/api/me").AssertOK().AssertJSONPath("user.email", u.Email)
}

func TestF01_LoginIsCaseInsensitiveOnEmail(t *testing.T) {
	c := tests.New(t)
	u := c.Create(factories.User, func(x *modelsUser) { x.Email = "budi@kantor.id" })
	c.PostJSON("/api/auth/login", map[string]string{"email": "  BUDI@Kantor.ID ", "password": pw}).AssertOK()
	_ = u
}

// TC-F01-02: 5 gagal -> terkunci 15 menit; pesan sama untuk email terdaftar dan tidak.
func TestF01_LockoutAfterFiveFailuresDoesNotLeakExistence(t *testing.T) {
	c := tests.New(t)
	u := c.Create(factories.User)

	for i := 0; i < 4; i++ {
		c.PostJSON("/api/auth/login", map[string]string{"email": u.Email, "password": "salah-salah-salah"}).
			AssertUnauthorized().AssertJSONPath("error.code", "auth.invalid_credentials")
		c.PostJSON("/api/auth/login", map[string]string{"email": "tidak.ada@kantor.id", "password": "salah-salah-salah"}).
			AssertUnauthorized().AssertJSONPath("error.code", "auth.invalid_credentials")
	}
	// Percobaan ke-5 memicu kunci, baik untuk akun nyata maupun yang tidak ada.
	c.PostJSON("/api/auth/login", map[string]string{"email": u.Email, "password": "salah-salah-salah"}).
		AssertStatus(429).AssertJSONPath("error.code", "auth.too_many_attempts")
	c.PostJSON("/api/auth/login", map[string]string{"email": "tidak.ada@kantor.id", "password": "salah-salah-salah"}).
		AssertStatus(429).AssertJSONPath("error.code", "auth.too_many_attempts")

	// Password BENAR pun ditolak selama terkunci.
	c.PostJSON("/api/auth/login", map[string]string{"email": u.Email, "password": pw}).AssertStatus(429)

	// Setelah 15 menit bisa masuk lagi.
	c.Travel(16 * time.Minute)
	c.PostJSON("/api/auth/login", map[string]string{"email": u.Email, "password": pw}).AssertOK()
}

func TestF01_FailedLoginsAreAudited(t *testing.T) {
	c := tests.New(t)
	u := c.Create(factories.User)
	login(c, u.Email, "salah-salah-salah")
	c.AssertDatabaseHas("audit_logs", map[string]any{"action": "auth.login.failed"})
	login(c, u.Email, pw)
	c.AssertDatabaseHas("audit_logs", map[string]any{"action": "auth.login.success"})
}

// TC-F01-03: Admin tanpa 2FA dipaksa menyiapkan 2FA sebelum masuk.
func TestF01_AdminMustEnrollTwoFactorBeforeEntering(t *testing.T) {
	c := tests.New(t)
	admin := c.Create(factories.User, factories.Admin)

	c.PostJSON("/api/auth/login", map[string]string{"email": admin.Email, "password": pw}).
		AssertOK().AssertJSONPath("status", "needs_2fa_setup").AssertJSONMissingPath("user")
	c.GetJSON("/api/me").AssertUnauthorized() // belum masuk

	setup := c.PostJSON("/api/auth/2fa/setup", nil).AssertOK()
	type setupResp struct {
		Secret string `json:"secret"`
		URI    string `json:"otpauth_uri"`
	}
	s := setup.JSON[setupResp]()
	if s.Secret == "" || s.URI == "" {
		t.Fatalf("setup tidak mengembalikan rahasia: %+v", s)
	}

	// Kode salah ditolak.
	c.PostJSON("/api/auth/2fa/enable", map[string]string{"code": "000000"}).AssertUnauthorized()
	// Kode benar mengaktifkan, memberi 10 kode pemulihan, dan masuk.
	c.PostJSON("/api/auth/2fa/enable", map[string]string{"code": currentCode(t, s.Secret, 0)}).
		AssertOK().AssertJSONPath("status", "ok").AssertJSONCount("recovery_codes", 10)
	c.GetJSON("/api/me").AssertOK().AssertJSONPath("user.totp_enabled", true)

	// Rahasia 2FA tersimpan terenkripsi, bukan polos.
	c.AssertDatabaseMissing("users", map[string]any{"totp_secret_enc": s.Secret})
}

func TestF01_TwoFactorLoginWithTOTPAndReplayProtection(t *testing.T) {
	c := tests.New(t)
	admin := c.Create(factories.User, factories.Admin)
	secret := enroll(t, c, admin.Email)

	b := c.NewBrowser()
	b.PostJSON("/api/auth/login", map[string]string{"email": admin.Email, "password": pw}).
		AssertOK().AssertJSONPath("status", "needs_2fa")
	b.GetJSON("/api/me").AssertUnauthorized()
	b.PostJSON("/api/auth/2fa/verify", map[string]string{"code": "123456"}).AssertUnauthorized()
	code := currentCode(t, secret, 1) // langkah berikutnya, belum dipakai saat enroll
	b.PostJSON("/api/auth/2fa/verify", map[string]string{"code": code}).AssertOK().AssertJSONPath("status", "ok")
	b.GetJSON("/api/me").AssertOK()

	// Kode yang sama tidak boleh dipakai ulang (replay) di browser lain.
	b2 := c.NewBrowser()
	b2.PostJSON("/api/auth/login", map[string]string{"email": admin.Email, "password": pw}).AssertOK()
	b2.PostJSON("/api/auth/2fa/verify", map[string]string{"code": code}).AssertUnauthorized()
}

func TestF01_RecoveryCodeWorksOnce(t *testing.T) {
	c := tests.New(t)
	admin := c.Create(factories.User, factories.Admin)
	_, codes := enrollWithCodes(t, c, admin.Email)

	b := c.NewBrowser()
	b.PostJSON("/api/auth/login", map[string]string{"email": admin.Email, "password": pw})
	b.PostJSON("/api/auth/2fa/verify", map[string]string{"recovery_code": codes[0]}).AssertOK()

	b2 := c.NewBrowser()
	b2.PostJSON("/api/auth/login", map[string]string{"email": admin.Email, "password": pw})
	b2.PostJSON("/api/auth/2fa/verify", map[string]string{"recovery_code": codes[0]}).AssertUnauthorized()
	c.AssertDatabaseHas("audit_logs", map[string]any{"action": "auth.2fa.recovery_used"})
}

// TC-F01-04: sesi idle 31 menit ditolak; aktivitas sebelum 30 menit memperpanjang.
func TestF01_IdleTimeout(t *testing.T) {
	c := tests.New(t)
	u := c.Create(factories.User)
	login(c, u.Email, pw)

	c.Travel(20 * time.Minute)
	c.GetJSON("/api/me").AssertOK() // aktivitas -> timer idle di-reset
	c.Travel(31 * time.Minute)
	c.GetJSON("/api/me").AssertUnauthorized()
}

func TestF01_AbsoluteSessionLimit12Hours(t *testing.T) {
	c := tests.New(t)
	u := c.Create(factories.User)
	login(c, u.Email, pw)
	// Terus aktif tiap 20 menit (tidak pernah idle) tetap harus berakhir tepat setelah 12 jam.
	for i := 1; i <= 36; i++ { // 36 x 20 menit = 12 jam
		c.Travel(20 * time.Minute)
		res := c.GetJSON("/api/me")
		if i < 36 {
			res.AssertOK()
		} else {
			res.AssertUnauthorized().AssertJSONPath("error.code", "auth.session_expired")
		}
	}
	c.Travel(time.Minute)
	c.GetJSON("/api/me").AssertUnauthorized()
}

// TC-F01-05: POST tanpa token CSRF dari origin lain -> 403.
func TestF01_CSRFRejectsCrossSitePostWithoutToken(t *testing.T) {
	c := tests.New(t)
	u := c.Create(factories.User)
	login(c, u.Email, pw)

	c.WithHeader("Sec-Fetch-Site", "cross-site").
		PostJSON("/api/auth/logout-all", nil).AssertForbidden()
	c.GetJSON("/api/me").AssertOK() // tidak ikut keluar
}

func TestF01_ChangePasswordPolicyAndHistory(t *testing.T) {
	c := tests.New(t)
	u := c.Create(factories.User)
	login(c, u.Email, pw)

	bad := func(newPw, code string) {
		c.PostJSON("/api/auth/password", map[string]string{"current_password": pw, "new_password": newPw}).
			AssertStatus(422).AssertJSONPath("error.fields.new_password", code)
	}
	bad("pendek1!", "password.too_short")
	bad("password1234", "password.common")
	bad(pw, "password.reused")

	// Salah password lama
	c.PostJSON("/api/auth/password", map[string]string{"current_password": "salah", "new_password": "Sandi-Baru_Aman-42"}).AssertUnauthorized()

	c.PostJSON("/api/auth/password", map[string]string{"current_password": pw, "new_password": "Sandi-Baru_Aman-42"}).AssertOK()
	// Password lama kini ada di riwayat -> ditolak.
	c.PostJSON("/api/auth/password", map[string]string{"current_password": "Sandi-Baru_Aman-42", "new_password": pw}).
		AssertStatus(422).AssertJSONPath("error.fields.new_password", "password.reused")

	// Login dengan sandi baru berhasil, sandi lama gagal.
	b := c.NewBrowser()
	b.PostJSON("/api/auth/login", map[string]string{"email": u.Email, "password": pw}).AssertUnauthorized()
	b.PostJSON("/api/auth/login", map[string]string{"email": u.Email, "password": "Sandi-Baru_Aman-42"}).AssertOK()
}

func TestF01_MustChangePasswordBlocksOtherEndpoints(t *testing.T) {
	c := tests.New(t)
	u := c.Create(factories.User, func(x *modelsUser) { x.MustChangePassword = true })
	login(c, u.Email, pw)

	c.GetJSON("/api/me").AssertOK().AssertJSONPath("user.must_change_password", true)
	c.GetJSON("/api/auth/sessions").AssertForbidden().AssertJSONPath("error.code", "auth.password_change_required")
	c.PostJSON("/api/auth/password", map[string]string{"current_password": pw, "new_password": "Sandi-Baru_Aman-42"}).AssertOK()
	c.GetJSON("/api/auth/sessions").AssertOK()
}

func TestF01_SessionsListAndLogoutAll(t *testing.T) {
	c := tests.New(t)
	u := c.Create(factories.User)
	login(c, u.Email, pw)
	other := c.NewBrowser()
	login(other, u.Email, pw)

	c.GetJSON("/api/auth/sessions").AssertOK().AssertJSONCount("sessions", 2)
	c.PostJSON("/api/auth/logout-all", nil).AssertOK()
	c.GetJSON("/api/me").AssertUnauthorized()
	other.GetJSON("/api/me").AssertUnauthorized()
}

func TestF01_ProfileUpdateValidatesPreferences(t *testing.T) {
	c := tests.New(t)
	u := c.Create(factories.User)
	login(c, u.Email, pw)
	c.PatchJSON("/api/me", map[string]string{"locale": "en", "theme": "dark"}).AssertOK().
		AssertJSONPath("user.locale", "en").AssertJSONPath("user.theme", "dark")
	c.PatchJSON("/api/me", map[string]string{"locale": "fr"}).AssertStatus(422)
	c.PatchJSON("/api/me", map[string]string{"role": "admin"}).AssertOK().AssertJSONPath("user.role", "employee")
}
