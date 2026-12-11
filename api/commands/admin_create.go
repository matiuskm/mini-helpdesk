package commands

import (
	"context"
	"errors"
	"flag"
	"strings"

	"go.laravel.com/console"
	"go.laravel.com/db"

	"app/internal/accounts"
	"app/models"
)

// AdminCreate membuat Admin pertama (atau tambahan) dari CLI saat instalasi.
// Password sementara acak dicetak SEKALI; pengguna wajib menggantinya dan menyiapkan 2FA saat login.
type AdminCreate struct {
	email, name string
}

func (*AdminCreate) Name() string { return "admin:create" }
func (*AdminCreate) Description() string {
	return "Buat akun Admin (password sementara dicetak sekali)"
}

func (c *AdminCreate) Flags(f *flag.FlagSet) {
	f.StringVar(&c.email, "email", "", "Email admin")
	f.StringVar(&c.name, "name", "Administrator", "Nama admin")
}

func (c *AdminCreate) Run(ctx context.Context, out *console.Console) error {
	email := strings.ToLower(strings.TrimSpace(c.email))
	if email == "" || !strings.Contains(email, "@") {
		return errors.New("--email wajib diisi dengan alamat email yang valid")
	}
	if n, err := db.SelectOne[int64](ctx, `SELECT count(*) FROM users WHERE email = ?`, email); err != nil {
		return err
	} else if n > 0 {
		return errors.New("email sudah terdaftar")
	}
	u, temp, err := accounts.Create(ctx, accounts.NewUser{Email: email, Name: strings.TrimSpace(c.name), Role: models.RoleAdmin})
	if err != nil {
		return err
	}
	out.Successf("Admin dibuat: %s (id %s)", u.Email, u.ID)
	out.Line("Password sementara (hanya tampil sekali, wajib diganti saat login pertama):")
	out.Line("  " + temp)
	return nil
}
