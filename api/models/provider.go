package models

import (
	"context"

	"go.laravel.com/auth"
	"go.laravel.com/model"
)

// Users memodifikasi penyedia pengguna bawaan: akun nonaktif tidak bisa login DAN
// langsung kehilangan sesi (Find dipanggil di setiap request), memenuhi TC-F02-03.
type Users struct {
	auth.ModelUsers[User]
}

func (Users) Find(ctx context.Context, id string) (*User, error) {
	user, err := model.Query[User]().Where("is_active", "=", true).Find(ctx, id)
	return auth.Found(&user, err)
}

func (Users) FindForLogin(ctx context.Context, email string) (*User, error) {
	user, err := model.Query[User]().Where("is_active", "=", true).Where("email", "=", email).First(ctx)
	return auth.Found(&user, err)
}
