package admin

import (
	"go.laravel.com/db"
	"go.laravel.com/web"

	"app/internal/accounts"
	"app/internal/apierr"
	"app/internal/audit"
)

type securitySettings struct {
	Require2FAAll bool `json:"require_2fa_all"`
}

func GetSecuritySettings(r *web.Request) *web.Response {
	return web.JSON(securitySettings{Require2FAAll: accounts.RequireTwoFactorForAll(r)})
}

// PutSecuritySettings: Admin dapat mewajibkan 2FA untuk semua pengguna (FR-04).
func PutSecuritySettings(r *web.Request) *web.Response {
	in, err := r.Bind[securitySettings]()
	if err != nil {
		return apierr.New(400, "bad_request")
	}
	v := "false"
	if in.Require2FAAll {
		v = "true"
	}
	if _, err := db.Exec(r, `INSERT INTO settings (key, value) VALUES ('security.require_2fa_all', ?::jsonb)
		ON CONFLICT (key) DO UPDATE SET value = EXCLUDED.value, updated_at = now()`, v); err != nil {
		return web.Fail(err)
	}
	audit.Log(r, audit.Entry{Action: audit.SettingChanged, ObjectType: "setting", ObjectID: "security.require_2fa_all", Meta: map[string]any{"value": in.Require2FAAll}})
	return web.JSON(in)
}
