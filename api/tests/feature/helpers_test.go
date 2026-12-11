package feature_test

import (
	"testing"
	"time"

	"go.laravel.com/laraveltest"

	"app/database/factories"
	"app/internal/totp"
	"app/models"
)

const pw = factories.TestPassword

func login(c *laraveltest.Client, email, password string) {
	c.PostJSON("/api/auth/login", map[string]string{"email": email, "password": password})
}

// currentCode menghitung kode TOTP yang valid saat ini untuk sebuah rahasia.
func currentCode(t testing.TB, secret string, offsetSteps int64) string {
	t.Helper()
	code, err := totp.Code(secret, time.Now().Unix()/totp.Period+offsetSteps)
	if err != nil {
		t.Fatal(err)
	}
	return code
}

type modelsUser = models.User

// enroll melakukan login + setup + enable 2FA untuk pengguna dan mengembalikan rahasia TOTP.
func enroll(t testing.TB, c *laraveltest.Client, email string) string {
	s, _ := enrollWithCodes(t, c, email)
	return s
}

func enrollWithCodes(t testing.TB, c *laraveltest.Client, email string) (string, []string) {
	t.Helper()
	b := c.NewBrowser()
	b.PostJSON("/api/auth/login", map[string]string{"email": email, "password": pw}).AssertOK()
	type setupResp struct {
		Secret string `json:"secret"`
	}
	type enableResp struct {
		Codes []string `json:"recovery_codes"`
	}
	s := b.PostJSON("/api/auth/2fa/setup", nil).AssertOK().JSON[setupResp]()
	e := b.PostJSON("/api/auth/2fa/enable", map[string]string{"code": currentCode(t, s.Secret, 0)}).AssertOK().JSON[enableResp]()
	return s.Secret, e.Codes
}

// as membuat klien yang bertindak sebagai pengguna dengan sesi yang sah (login_at diisi).
func as(c *laraveltest.Client, u models.User) *laraveltest.Client {
	return c.ActingAs(&u).WithSession(map[string]any{"login_at": time.Now().Unix()})
}
