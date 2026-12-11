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

type teamRow struct {
	ID          uuid.UUID  `json:"id" db:"id"`
	Name        string     `json:"name" db:"name"`
	LeadID      *uuid.UUID `json:"lead_id" db:"lead_id"`
	RoutingMode string     `json:"routing_mode" db:"routing_mode"`
	Members     int64      `json:"member_count" db:"members"`
	CreatedAt   time.Time  `json:"created_at" db:"created_at"`
}

type memberRow struct {
	UserID       uuid.UUID `json:"user_id" db:"user_id"`
	Name         string    `json:"name" db:"name"`
	Email        string    `json:"email" db:"email"`
	Role         string    `json:"role" db:"role"`
	Availability string    `json:"availability" db:"availability"`
}

type teamInput struct {
	Name        *string `json:"name"`
	LeadID      *string `json:"lead_id"`
	RoutingMode *string `json:"routing_mode"`
}

// Lead dan anggota tim IT harus berperan Agent/Team Lead/Admin dan aktif.
const staffRoles = `('agent','team_lead','admin')`

func isStaff(r *web.Request, id uuid.UUID) bool {
	n, err := db.SelectOne[int64](r, `SELECT count(*) FROM users WHERE id = ?::uuid AND is_active AND role IN `+staffRoles, id.String())
	return err == nil && n > 0
}

func (in teamInput) check(r *web.Request, creating bool) (map[string]string, *uuid.UUID) {
	bad := map[string]string{}
	if creating || in.Name != nil {
		if in.Name == nil || strings.TrimSpace(*in.Name) == "" {
			bad["name"] = "required"
		} else if tooLong(*in.Name, 100) {
			bad["name"] = "too_long"
		}
	}
	if in.RoutingMode != nil {
		switch *in.RoutingMode {
		case "manual", "round_robin", "load":
		default:
			bad["routing_mode"] = "invalid"
		}
	}
	lead, ok := optUUID(in.LeadID)
	if !ok || (lead != nil && !isStaff(r, *lead)) {
		bad["lead_id"] = "invalid"
	}
	return bad, lead
}

func ListTeams(r *web.Request) *web.Response {
	rows, err := db.Select[teamRow](r, `
		SELECT t.id, t.name, t.lead_id, t.routing_mode, t.created_at, count(m.user_id) AS members
		FROM teams t LEFT JOIN team_members m ON m.team_id = t.id
		GROUP BY t.id ORDER BY lower(t.name)`)
	if err != nil {
		return web.Fail(err)
	}
	return web.JSON(map[string]any{"data": rows})
}

func GetTeam(r *web.Request) *web.Response {
	id, ok := pathUUID(r, "id")
	if !ok {
		return notFound()
	}
	t, err := db.SelectOne[teamRow](r, `
		SELECT t.id, t.name, t.lead_id, t.routing_mode, t.created_at, 0::bigint AS members FROM teams t WHERE t.id = ?::uuid`, id.String())
	if err != nil {
		return notFound()
	}
	members, err := db.Select[memberRow](r, `
		SELECT m.user_id, u.name, u.email, u.role, m.availability
		FROM team_members m JOIN users u ON u.id = m.user_id
		WHERE m.team_id = ?::uuid ORDER BY lower(u.name)`, id.String())
	if err != nil {
		return web.Fail(err)
	}
	t.Members = int64(len(members))
	return web.JSON(map[string]any{"team": t, "members": members})
}

func CreateTeam(r *web.Request) *web.Response {
	in, err := r.Bind[teamInput]()
	if err != nil {
		return apierr.New(400, "bad_request")
	}
	bad, lead := in.check(r, true)
	if len(bad) > 0 {
		return apierr.Invalid(bad)
	}
	mode := "manual"
	if in.RoutingMode != nil {
		mode = *in.RoutingMode
	}
	id := uuid.Must(uuid.NewV7())
	if _, err := db.Exec(r, `INSERT INTO teams (id, name, lead_id, routing_mode) VALUES (?::uuid, ?, ?::uuid, ?)`,
		id.String(), strings.TrimSpace(*in.Name), ptrUUID(lead), mode); err != nil {
		if pgCode(err) == "23505" {
			return apierr.Invalid(map[string]string{"name": "taken"})
		}
		return web.Fail(err)
	}
	if lead != nil { // lead otomatis menjadi anggota
		_, _ = db.Exec(r, `INSERT INTO team_members (team_id, user_id) VALUES (?::uuid, ?::uuid) ON CONFLICT DO NOTHING`, id.String(), lead.String())
	}
	audit.Log(r, audit.Entry{Action: audit.TeamCreated, ObjectType: "team", ObjectID: id.String()})
	return web.JSON(map[string]any{"id": id}).WithStatus(201)
}

func UpdateTeam(r *web.Request) *web.Response {
	id, ok := pathUUID(r, "id")
	if !ok || !exists(r, "teams", id) {
		return notFound()
	}
	in, err := r.Bind[teamInput]()
	if err != nil {
		return apierr.New(400, "bad_request")
	}
	bad, lead := in.check(r, false)
	if len(bad) > 0 {
		return apierr.Invalid(bad)
	}
	if in.Name != nil {
		if _, err := db.Exec(r, `UPDATE teams SET name = ?, updated_at = now() WHERE id = ?::uuid`, strings.TrimSpace(*in.Name), id.String()); err != nil {
			if pgCode(err) == "23505" {
				return apierr.Invalid(map[string]string{"name": "taken"})
			}
			return web.Fail(err)
		}
	}
	if in.RoutingMode != nil {
		if _, err := db.Exec(r, `UPDATE teams SET routing_mode = ?, updated_at = now() WHERE id = ?::uuid`, *in.RoutingMode, id.String()); err != nil {
			return web.Fail(err)
		}
	}
	if in.LeadID != nil {
		if _, err := db.Exec(r, `UPDATE teams SET lead_id = ?::uuid, updated_at = now() WHERE id = ?::uuid`, ptrUUID(lead), id.String()); err != nil {
			return web.Fail(err)
		}
		if lead != nil {
			_, _ = db.Exec(r, `INSERT INTO team_members (team_id, user_id) VALUES (?::uuid, ?::uuid) ON CONFLICT DO NOTHING`, id.String(), lead.String())
		}
	}
	audit.Log(r, audit.Entry{Action: audit.TeamUpdated, ObjectType: "team", ObjectID: id.String()})
	return web.JSON(map[string]string{"status": "ok"})
}

func DeleteTeam(r *web.Request) *web.Response {
	id, ok := pathUUID(r, "id")
	if !ok || !exists(r, "teams", id) {
		return notFound()
	}
	if _, err := db.Exec(r, `DELETE FROM teams WHERE id = ?::uuid`, id.String()); err != nil {
		return web.Fail(err)
	}
	audit.Log(r, audit.Entry{Action: audit.TeamDeleted, ObjectType: "team", ObjectID: id.String()})
	return web.JSON(map[string]string{"status": "ok"})
}

type memberInput struct {
	UserID       string  `json:"user_id"`
	Availability *string `json:"availability"`
}

// SetMember menambah anggota atau mengubah ketersediaannya (idempotent).
func SetMember(r *web.Request) *web.Response {
	id, ok := pathUUID(r, "id")
	if !ok || !exists(r, "teams", id) {
		return notFound()
	}
	in, err := r.Bind[memberInput]()
	if err != nil {
		return apierr.New(400, "bad_request")
	}
	uid, err := uuid.Parse(in.UserID)
	if err != nil || !isStaff(r, uid) {
		return apierr.Invalid(map[string]string{"user_id": "invalid"})
	}
	avail := "available"
	if in.Availability != nil {
		switch *in.Availability {
		case "available", "busy", "away":
			avail = *in.Availability
		default:
			return apierr.Invalid(map[string]string{"availability": "invalid"})
		}
	}
	if _, err := db.Exec(r, `INSERT INTO team_members (team_id, user_id, availability) VALUES (?::uuid, ?::uuid, ?)
		ON CONFLICT (team_id, user_id) DO UPDATE SET availability = EXCLUDED.availability`, id.String(), uid.String(), avail); err != nil {
		return web.Fail(err)
	}
	audit.Log(r, audit.Entry{Action: audit.TeamMember, ObjectType: "team", ObjectID: id.String(), Meta: map[string]any{"op": "set", "user_id": uid.String()}})
	return web.JSON(map[string]string{"status": "ok"})
}

func RemoveMember(r *web.Request) *web.Response {
	id, ok1 := pathUUID(r, "id")
	uid, ok2 := pathUUID(r, "user_id")
	if !ok1 || !ok2 {
		return notFound()
	}
	if _, err := db.Exec(r, `DELETE FROM team_members WHERE team_id = ?::uuid AND user_id = ?::uuid`, id.String(), uid.String()); err != nil {
		return web.Fail(err)
	}
	// Jika yang dikeluarkan adalah lead, kosongkan posisi lead.
	_, _ = db.Exec(r, `UPDATE teams SET lead_id = NULL, updated_at = now() WHERE id = ?::uuid AND lead_id = ?::uuid`, id.String(), uid.String())
	audit.Log(r, audit.Entry{Action: audit.TeamMember, ObjectType: "team", ObjectID: id.String(), Meta: map[string]any{"op": "remove", "user_id": uid.String()}})
	return web.JSON(map[string]string{"status": "ok"})
}
