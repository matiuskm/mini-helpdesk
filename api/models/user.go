package models

import (
	"context"
	"time"

	"github.com/google/uuid"
	"go.laravel.com/auth"
)

// Role pengguna (PRD Bagian 3). Satu pengguna satu role.
const (
	RoleEmployee = "employee"
	RoleAgent    = "agent"
	RoleTeamLead = "team_lead"
	RoleAdmin    = "admin"
)

var Roles = []string{RoleEmployee, RoleAgent, RoleTeamLead, RoleAdmin}

func ValidRole(r string) bool {
	for _, x := range Roles {
		if x == r {
			return true
		}
	}
	return false
}

// User memetakan tabel users. Field rahasia memakai json:"-" agar tidak pernah ikut
// terserialisasi; respons API memakai UserView (lihat PublicView) sebagai daftar-putih.
type User struct {
	ID                 uuid.UUID  `json:"id"`
	Email              string     `json:"email"`
	Name               string     `json:"name"`
	Password           string     `json:"-"`
	RememberToken      *string    `json:"-"`
	Role               string     `json:"role"`
	DepartmentID       *uuid.UUID `json:"department_id"`
	ManagerID          *uuid.UUID `json:"manager_id"`
	Location           *string    `json:"location"`
	Phone              *string    `json:"phone"`
	Locale             string     `json:"locale"`
	Theme              string     `json:"theme"`
	Timezone           string     `json:"timezone"`
	TOTPSecretEnc      *string    `json:"-" db:"totp_secret_enc"`
	TOTPEnabledAt      *time.Time `json:"-" db:"totp_enabled_at"`
	TOTPLastStep       int64      `json:"-" db:"totp_last_step"`
	MustChangePassword bool       `json:"must_change_password"`
	PasswordChangedAt  *time.Time `json:"-"`
	IsActive           bool       `json:"is_active"`
	DeactivatedAt      *time.Time `json:"deactivated_at"`
	LastLoginAt        *time.Time `json:"last_login_at"`
	CreatedAt          time.Time  `json:"created_at"`
	UpdatedAt          time.Time  `json:"updated_at"`
}

func (u User) AuthIdentifier() string { return u.ID.String() }
func (u User) AuthPassword() string   { return u.Password }
func (u User) AuthRememberToken() string {
	if u.RememberToken == nil {
		return ""
	}
	return *u.RememberToken
}

func (u User) TOTPEnabled() bool { return u.TOTPEnabledAt != nil && u.TOTPSecretEnc != nil }

// RequiresTwoFactor: FR-04, wajib untuk Admin dan Team Lead; atau semua bila diwajibkan Admin.
func (u User) RequiresTwoFactor(requireAll bool) bool {
	return requireAll || u.Role == RoleAdmin || u.Role == RoleTeamLead
}

func CurrentUser(ctx context.Context) *User { return auth.User[User](ctx) }

// UserView adalah satu-satunya bentuk pengguna yang dikirim ke browser.
type UserView struct {
	ID                 uuid.UUID  `json:"id"`
	Email              string     `json:"email"`
	Name               string     `json:"name"`
	Role               string     `json:"role"`
	DepartmentID       *uuid.UUID `json:"department_id"`
	ManagerID          *uuid.UUID `json:"manager_id"`
	Location           *string    `json:"location"`
	Phone              *string    `json:"phone"`
	Locale             string     `json:"locale"`
	Theme              string     `json:"theme"`
	Timezone           string     `json:"timezone"`
	TOTPEnabled        bool       `json:"totp_enabled"`
	TwoFactorRequired  bool       `json:"two_factor_required"`
	MustChangePassword bool       `json:"must_change_password"`
	IsActive           bool       `json:"is_active"`
	LastLoginAt        *time.Time `json:"last_login_at"`
	CreatedAt          time.Time  `json:"created_at"`
}

func (u User) PublicView(requireAll bool) UserView {
	return UserView{
		ID: u.ID, Email: u.Email, Name: u.Name, Role: u.Role,
		DepartmentID: u.DepartmentID, ManagerID: u.ManagerID,
		Location: u.Location, Phone: u.Phone,
		Locale: u.Locale, Theme: u.Theme, Timezone: u.Timezone,
		TOTPEnabled: u.TOTPEnabled(), TwoFactorRequired: u.RequiresTwoFactor(requireAll),
		MustChangePassword: u.MustChangePassword, IsActive: u.IsActive,
		LastLoginAt: u.LastLoginAt, CreatedAt: u.CreatedAt,
	}
}
