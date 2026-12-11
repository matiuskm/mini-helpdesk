package admin

import (
	"strings"
	"time"

	"github.com/google/uuid"
	"go.laravel.com/db"
	"go.laravel.com/web"

	"app/internal/apierr"
	"app/internal/audit"
)

type department struct {
	ID        uuid.UUID `json:"id"`
	Name      string    `json:"name"`
	Code      string    `json:"code"`
	Users     int64     `json:"user_count"`
	CreatedAt time.Time `json:"created_at"`
}

type departmentInput struct {
	Name *string `json:"name"`
	Code *string `json:"code"`
}

func (in departmentInput) check(creating bool) map[string]string {
	bad := map[string]string{}
	if creating || in.Name != nil {
		if in.Name == nil || strings.TrimSpace(*in.Name) == "" {
			bad["name"] = "required"
		} else if tooLong(*in.Name, 100) {
			bad["name"] = "too_long"
		}
	}
	if creating || in.Code != nil {
		if in.Code == nil || strings.TrimSpace(*in.Code) == "" {
			bad["code"] = "required"
		} else if c := strings.TrimSpace(*in.Code); len(c) > 20 || strings.ContainsAny(c, " ,;\"'") {
			bad["code"] = "invalid"
		}
	}
	return bad
}

func ListDepartments(r *web.Request) *web.Response {
	rows, err := db.Select[department](r, `
		SELECT d.id, d.name, d.code, d.created_at, count(u.id) AS users
		FROM departments d LEFT JOIN users u ON u.department_id = d.id
		GROUP BY d.id ORDER BY lower(d.name)`)
	if err != nil {
		return web.Fail(err)
	}
	return web.JSON(map[string]any{"data": rows})
}

func CreateDepartment(r *web.Request) *web.Response {
	in, err := r.Bind[departmentInput]()
	if err != nil {
		return apierr.New(400, "bad_request")
	}
	if bad := in.check(true); len(bad) > 0 {
		return apierr.Invalid(bad)
	}
	id := uuid.Must(uuid.NewV7())
	if _, err := db.Exec(r, `INSERT INTO departments (id, name, code) VALUES (?::uuid, ?, ?)`, id.String(), strings.TrimSpace(*in.Name), strings.TrimSpace(*in.Code)); err != nil {
		if pgCode(err) == "23505" {
			return apierr.Invalid(map[string]string{"code": "taken"})
		}
		return web.Fail(err)
	}
	audit.Log(r, audit.Entry{Action: audit.DepartmentChanged, ObjectType: "department", ObjectID: id.String(), Meta: map[string]any{"op": "create"}})
	return web.JSON(map[string]any{"id": id}).WithStatus(201)
}

func UpdateDepartment(r *web.Request) *web.Response {
	id, ok := pathUUID(r, "id")
	if !ok || !exists(r, "departments", id) {
		return notFound()
	}
	in, err := r.Bind[departmentInput]()
	if err != nil {
		return apierr.New(400, "bad_request")
	}
	if bad := in.check(false); len(bad) > 0 {
		return apierr.Invalid(bad)
	}
	if in.Name != nil {
		if _, err := db.Exec(r, `UPDATE departments SET name = ?, updated_at = now() WHERE id = ?::uuid`, strings.TrimSpace(*in.Name), id.String()); err != nil {
			if pgCode(err) == "23505" {
				return apierr.Invalid(map[string]string{"name": "taken"})
			}
			return web.Fail(err)
		}
	}
	if in.Code != nil {
		if _, err := db.Exec(r, `UPDATE departments SET code = ?, updated_at = now() WHERE id = ?::uuid`, strings.TrimSpace(*in.Code), id.String()); err != nil {
			if pgCode(err) == "23505" {
				return apierr.Invalid(map[string]string{"code": "taken"})
			}
			return web.Fail(err)
		}
	}
	audit.Log(r, audit.Entry{Action: audit.DepartmentChanged, ObjectType: "department", ObjectID: id.String(), Meta: map[string]any{"op": "update"}})
	return web.JSON(map[string]string{"status": "ok"})
}

func DeleteDepartment(r *web.Request) *web.Response {
	id, ok := pathUUID(r, "id")
	if !ok || !exists(r, "departments", id) {
		return notFound()
	}
	if n, _ := db.SelectOne[int64](r, `SELECT count(*) FROM users WHERE department_id = ?::uuid`, id.String()); n > 0 {
		return apierr.New(409, "department.in_use")
	}
	if _, err := db.Exec(r, `DELETE FROM departments WHERE id = ?::uuid`, id.String()); err != nil {
		return web.Fail(err)
	}
	audit.Log(r, audit.Entry{Action: audit.DepartmentChanged, ObjectType: "department", ObjectID: id.String(), Meta: map[string]any{"op": "delete"}})
	return web.JSON(map[string]string{"status": "ok"})
}
