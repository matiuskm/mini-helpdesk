package admin

import (
	"strings"

	"github.com/google/uuid"
	"go.laravel.com/auth"
	"go.laravel.com/date"
	"go.laravel.com/db"
	"go.laravel.com/hash"
	"go.laravel.com/model"
	"go.laravel.com/rate"
	"go.laravel.com/web"

	"app/internal/accounts"
	"app/internal/apierr"
	"app/internal/audit"
	"app/models"
)

type userInput struct {
	Email        *string `json:"email"`
	Name         *string `json:"name"`
	Role         *string `json:"role"`
	DepartmentID *string `json:"department_id"`
	ManagerID    *string `json:"manager_id"`
	Location     *string `json:"location"`
	Phone        *string `json:"phone"`
	Locale       *string `json:"locale"`
	Timezone     *string `json:"timezone"`
}

// validate memeriksa input pembuatan/pengubahan. self adalah ID pengguna yang diubah (uuid.Nil saat membuat).
func (in userInput) validate(r *web.Request, self uuid.UUID, creating bool) (map[string]string, *uuid.UUID, *uuid.UUID) {
	bad := map[string]string{}
	if creating || in.Email != nil {
		e := ""
		if in.Email != nil {
			e = strings.ToLower(strings.TrimSpace(*in.Email))
		}
		if e == "" || len(e) > 254 || !emailRe.MatchString(e) {
			bad["email"] = "invalid"
		}
	}
	if creating || in.Name != nil {
		n := ""
		if in.Name != nil {
			n = strings.TrimSpace(*in.Name)
		}
		if n == "" {
			bad["name"] = "required"
		} else if tooLong(n, 150) {
			bad["name"] = "too_long"
		}
	}
	if creating || in.Role != nil {
		if in.Role == nil || !models.ValidRole(*in.Role) {
			bad["role"] = "invalid"
		}
	}
	if in.Locale != nil && *in.Locale != "id" && *in.Locale != "en" {
		bad["locale"] = "invalid"
	}
	if in.Timezone != nil && !validTimezone(*in.Timezone) {
		bad["timezone"] = "invalid"
	}
	if in.Phone != nil && tooLong(*in.Phone, 40) {
		bad["phone"] = "too_long"
	}
	if in.Location != nil && tooLong(*in.Location, 100) {
		bad["location"] = "too_long"
	}
	dept, ok := optUUID(in.DepartmentID)
	if !ok || (dept != nil && !exists(r, "departments", *dept)) {
		bad["department_id"] = "invalid"
	}
	mgr, ok := optUUID(in.ManagerID)
	if !ok || (mgr != nil && !exists(r, "users", *mgr)) {
		bad["manager_id"] = "invalid"
	} else if mgr != nil && self != uuid.Nil && managerCycle(r, self, *mgr) {
		bad["manager_id"] = "cycle"
	}
	return bad, dept, mgr
}

// managerCycle: true bila menjadikan cand sebagai atasan self membuat rantai atasan melingkar.
func managerCycle(r *web.Request, self, cand uuid.UUID) bool {
	cur := cand
	for i := 0; i < 50; i++ {
		if cur == self {
			return true
		}
		next, err := db.SelectOne[*string](r, `SELECT manager_id::text FROM users WHERE id = ?::uuid`, cur.String())
		if err != nil || next == nil {
			return false
		}
		id, err := uuid.Parse(*next)
		if err != nil {
			return false
		}
		cur = id
	}
	return true
}

type adminUserView struct {
	models.UserView
	DeactivatedAt any `json:"deactivated_at"`
}

func viewUser(r *web.Request, u *models.User) adminUserView {
	return adminUserView{UserView: u.PublicView(accounts.RequireTwoFactorForAll(r)), DeactivatedAt: u.DeactivatedAt}
}

// ListUsers: GET /api/admin/users?q=&role=&status=&department_id=&page=&per_page=
func ListUsers(r *web.Request) *web.Response {
	p := paging(r)
	q := r.URL.Query()
	where := []string{"true"}
	args := []any{}
	if s := strings.TrimSpace(q.Get("q")); s != "" {
		where = append(where, "(email ILIKE ? OR name ILIKE ?)")
		like := "%" + strings.NewReplacer(`\`, `\\`, `%`, `\%`, `_`, `\_`).Replace(s) + "%"
		args = append(args, like, like)
	}
	if v := q.Get("role"); models.ValidRole(v) {
		where = append(where, "role = ?")
		args = append(args, v)
	}
	switch q.Get("status") {
	case "active":
		where = append(where, "is_active")
	case "inactive":
		where = append(where, "NOT is_active")
	}
	if d, err := uuid.Parse(q.Get("department_id")); err == nil {
		where = append(where, "department_id = ?::uuid")
		args = append(args, d.String())
	}
	cond := strings.Join(where, " AND ")
	total, err := db.SelectOne[int64](r, `SELECT count(*) FROM users WHERE `+cond, args...)
	if err != nil {
		return web.Fail(err)
	}
	users, err := db.Select[models.User](r,
		`SELECT * FROM users WHERE `+cond+` ORDER BY lower(name), id LIMIT ? OFFSET ?`,
		append(append([]any{}, args...), p.PerPage, p.Offset)...)
	if err != nil {
		return web.Fail(err)
	}
	requireAll := accounts.RequireTwoFactorForAll(r)
	out := make([]models.UserView, 0, len(users))
	for _, u := range users {
		out = append(out, u.PublicView(requireAll))
	}
	return listBody(out, total, p)
}

func GetUser(r *web.Request) *web.Response {
	id, ok := pathUUID(r, "id")
	if !ok {
		return notFound()
	}
	u, err := model.Find[models.User](r, id.String())
	if err != nil {
		return notFound()
	}
	return web.JSON(map[string]any{"user": viewUser(r, &u)})
}

// CreateUser (FR-08): membuat akun; password sementara acak ditampilkan SEKALI.
func CreateUser(r *web.Request) *web.Response {
	in, err := r.Bind[userInput]()
	if err != nil {
		return apierr.New(400, "bad_request")
	}
	bad, dept, mgr := in.validate(r, uuid.Nil, true)
	if len(bad) > 0 {
		return apierr.Invalid(bad)
	}
	email := strings.ToLower(strings.TrimSpace(*in.Email))
	if n, _ := db.SelectOne[int64](r, `SELECT count(*) FROM users WHERE email = ?`, email); n > 0 {
		return apierr.Invalid(map[string]string{"email": "taken"})
	}
	u, temp, err := accounts.Create(r, accounts.NewUser{
		Email: email, Name: *in.Name, Role: *in.Role,
		DepartmentID: dept, ManagerID: mgr,
		Location: trimPtr(in.Location), Phone: trimPtr(in.Phone),
		Locale: deref(in.Locale), Timezone: deref(in.Timezone),
	})
	if err != nil {
		if pgCode(err) == "23505" {
			return apierr.Invalid(map[string]string{"email": "taken"})
		}
		return web.Fail(err)
	}
	audit.Log(r, audit.Entry{Action: audit.UserCreated, ObjectType: "user", ObjectID: u.ID.String(), Meta: map[string]any{"role": u.Role}})
	return web.JSON(map[string]any{"user": viewUser(r, u), "temp_password": temp}).WithStatus(201)
}

func deref(s *string) string {
	if s == nil {
		return ""
	}
	return *s
}

// UpdateUser (FR-08, FR-10, FR-12). Perubahan role dicatat khusus di audit log.
func UpdateUser(r *web.Request) *web.Response {
	id, ok := pathUUID(r, "id")
	if !ok {
		return notFound()
	}
	in, err := r.Bind[userInput]()
	if err != nil {
		return apierr.New(400, "bad_request")
	}
	target, err := model.Find[models.User](r, id.String())
	if err != nil {
		return notFound()
	}
	bad, dept, mgr := in.validate(r, id, false)
	if len(bad) > 0 {
		return apierr.Invalid(bad)
	}
	actor := models.CurrentUser(r)

	values := db.Values{}
	changed := []string{}
	if in.Email != nil {
		e := strings.ToLower(strings.TrimSpace(*in.Email))
		if e != strings.ToLower(target.Email) {
			if n, _ := db.SelectOne[int64](r, `SELECT count(*) FROM users WHERE email = ? AND id <> ?::uuid`, e, id.String()); n > 0 {
				return apierr.Invalid(map[string]string{"email": "taken"})
			}
			values["email"] = e
			changed = append(changed, "email")
		}
	}
	if in.Name != nil {
		values["name"] = strings.TrimSpace(*in.Name)
		changed = append(changed, "name")
	}
	roleChanged := false
	oldRole := target.Role
	if in.Role != nil && *in.Role != target.Role {
		if actor.ID == id {
			return apierr.New(409, "user.cannot_change_own_role")
		}
		if target.Role == models.RoleAdmin && target.IsActive {
			if n, _ := accounts.ActiveAdminsExcept(r, id); n == 0 {
				return apierr.New(409, "user.last_admin")
			}
		}
		values["role"] = *in.Role
		roleChanged = true
	}
	if in.DepartmentID != nil {
		values["department_id"] = ptrUUID(dept)
		changed = append(changed, "department_id")
	}
	if in.ManagerID != nil {
		values["manager_id"] = ptrUUID(mgr)
		changed = append(changed, "manager_id")
	}
	if in.Location != nil {
		values["location"] = ptrString(trimPtr(in.Location))
		changed = append(changed, "location")
	}
	if in.Phone != nil {
		values["phone"] = ptrString(trimPtr(in.Phone))
		changed = append(changed, "phone")
	}
	if in.Locale != nil {
		values["locale"] = *in.Locale
		changed = append(changed, "locale")
	}
	if in.Timezone != nil {
		values["timezone"] = *in.Timezone
		changed = append(changed, "timezone")
	}
	if len(values) == 0 {
		return web.JSON(map[string]any{"user": viewUser(r, &target)})
	}
	values["updated_at"] = date.Now(r)
	if err := model.Update(r, &target, values); err != nil {
		if pgCode(err) == "23505" {
			return apierr.Invalid(map[string]string{"email": "taken"})
		}
		return web.Fail(err)
	}
	if roleChanged {
		audit.Log(r, audit.Entry{Action: audit.UserRoleChanged, ObjectType: "user", ObjectID: id.String(),
			Meta: map[string]any{"from": oldRole, "to": *in.Role}})
	}
	if len(changed) > 0 {
		audit.Log(r, audit.Entry{Action: audit.UserUpdated, ObjectType: "user", ObjectID: id.String(), Meta: map[string]any{"fields": changed}})
	}
	fresh, err := model.Find[models.User](r, id.String())
	if err != nil {
		return web.Fail(err)
	}
	return web.JSON(map[string]any{"user": viewUser(r, &fresh)})
}

func ptrUUID(u *uuid.UUID) any {
	if u == nil {
		return nil
	}
	return u.String()
}

func ptrString(s *string) any {
	if s == nil {
		return nil
	}
	return *s
}

// Deactivate (FR-08): akun dinonaktifkan, bukan dihapus; semua sesi dicabut seketika.
func Deactivate(r *web.Request) *web.Response {
	id, ok := pathUUID(r, "id")
	if !ok {
		return notFound()
	}
	target, err := model.Find[models.User](r, id.String())
	if err != nil {
		return notFound()
	}
	if auth.ID(r) == id.String() {
		return apierr.New(409, "user.cannot_deactivate_self")
	}
	if target.Role == models.RoleAdmin && target.IsActive {
		if n, _ := accounts.ActiveAdminsExcept(r, id); n == 0 {
			return apierr.New(409, "user.last_admin")
		}
	}
	if _, err := db.Exec(r, `UPDATE users SET is_active = false, deactivated_at = now(), updated_at = now() WHERE id = ?::uuid`, id.String()); err != nil {
		return web.Fail(err)
	}
	if err := accounts.RevokeSessions(r, id); err != nil {
		return web.Fail(err)
	}
	audit.Log(r, audit.Entry{Action: audit.UserDeactivated, ObjectType: "user", ObjectID: id.String()})
	return web.JSON(map[string]string{"status": "ok"})
}

func Activate(r *web.Request) *web.Response {
	id, ok := pathUUID(r, "id")
	if !ok || !exists(r, "users", id) {
		return notFound()
	}
	if _, err := db.Exec(r, `UPDATE users SET is_active = true, deactivated_at = NULL, updated_at = now() WHERE id = ?::uuid`, id.String()); err != nil {
		return web.Fail(err)
	}
	audit.Log(r, audit.Entry{Action: audit.UserActivated, ObjectType: "user", ObjectID: id.String()})
	return web.JSON(map[string]string{"status": "ok"})
}

// ResetPassword (FR-05): Admin menerbitkan password sementara (sekali tampil);
// pengguna wajib menggantinya saat login berikutnya; sesi lama dicabut; kunci login dibuka.
func ResetPassword(r *web.Request) *web.Response {
	id, ok := pathUUID(r, "id")
	if !ok {
		return notFound()
	}
	target, err := model.Find[models.User](r, id.String())
	if err != nil {
		return notFound()
	}
	temp, err := accounts.TempPassword()
	if err != nil {
		return web.Fail(err)
	}
	hashed, err := hash.Make(r, temp)
	if err != nil {
		return web.Fail(err)
	}
	if err := accounts.RecordPassword(r, id, target.Password); err != nil {
		return web.Fail(err)
	}
	if _, err := db.Exec(r, `UPDATE users SET password = ?, must_change_password = true, password_changed_at = now(), remember_token = NULL, updated_at = now() WHERE id = ?::uuid`, hashed, id.String()); err != nil {
		return web.Fail(err)
	}
	_ = accounts.RevokeSessions(r, id)
	_ = accounts.InvalidateTokens(r, id) // token reset/setup lama tidak berlaku lagi
	_ = rate.Clear(r, "login-fail:"+strings.ToLower(target.Email))
	audit.Log(r, audit.Entry{Action: audit.UserPasswordReset, ObjectType: "user", ObjectID: id.String()})
	return web.JSON(map[string]string{"temp_password": temp})
}

// Reset2FA (FR-04): hapus rahasia + kode pemulihan; sesi dicabut; wajib menyiapkan ulang saat login.
func Reset2FA(r *web.Request) *web.Response {
	id, ok := pathUUID(r, "id")
	if !ok || !exists(r, "users", id) {
		return notFound()
	}
	if _, err := db.Exec(r, `UPDATE users SET totp_secret_enc = NULL, totp_enabled_at = NULL, totp_last_step = 0, updated_at = now() WHERE id = ?::uuid`, id.String()); err != nil {
		return web.Fail(err)
	}
	if _, err := db.Exec(r, `DELETE FROM recovery_codes WHERE user_id = ?::uuid`, id.String()); err != nil {
		return web.Fail(err)
	}
	_ = accounts.RevokeSessions(r, id)
	audit.Log(r, audit.Entry{Action: audit.UserTwoFAReset, ObjectType: "user", ObjectID: id.String()})
	return web.JSON(map[string]string{"status": "ok"})
}
