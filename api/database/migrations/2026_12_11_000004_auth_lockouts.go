package migrations

import (
	"context"
	"fmt"

	"go.laravel.com/db"
)

// authLockouts menyimpan penghitung kegagalan login/2FA dengan kunci buram (hash email, id
// pengguna, atau IP) untuk kunci tetap 15 menit. Terpisah dari users agar email tak terdaftar
// diperlakukan sama.
func authLockouts(ctx context.Context) error {
	for _, s := range []string{
		`CREATE TABLE auth_lockouts (
			key text PRIMARY KEY,
			failures integer NOT NULL DEFAULT 0,
			last_failed_at timestamptz NOT NULL,
			locked_until timestamptz
		)`,
		`CREATE INDEX auth_lockouts_last_failed ON auth_lockouts (last_failed_at)`,
	} {
		if _, err := db.Exec(ctx, s); err != nil {
			return fmt.Errorf("auth lockouts: %w", err)
		}
	}
	return nil
}
