package tickets

import (
	"strings"
	"sync"
	"time"
	"unicode/utf8"

	"github.com/google/uuid"
	"go.laravel.com/db"
	"go.laravel.com/web"

	"app/internal/apierr"
	tk "app/internal/tickets"
)

// Direktori read-only untuk picker UI (Agent+). Field minimal; tanpa telepon/atribut sensitif.

type staffEntry struct {
	ID      uuid.UUID   `json:"id" db:"id"`
	Name    string      `json:"name" db:"name"`
	Role    string      `json:"role" db:"role"`
	TeamCSV string      `json:"-" db:"team_csv"`
	TeamIDs []string    `json:"team_ids" db:"-"`
}

// ListDirectoryStaff: GET /api/directory/staff?q=&team_id=
func ListDirectoryStaff(r *web.Request) *web.Response {
	if _, bad := staffOnly(r); bad != nil {
		return bad
	}
	q := r.URL.Query()
	where, args := []string{`u.is_active`, `u.role <> 'employee'`}, []any{}
	if s := strings.TrimSpace(q.Get("q")); s != "" {
		where, args = append(where, `u.name ILIKE ? ESCAPE '\'`), append(args, "%"+likeEscape(s)+"%")
	}
	if v := q.Get("team_id"); v != "" {
		id, err := uuid.Parse(v)
		if err != nil {
			return apierr.Invalid(map[string]string{"team_id": "invalid"})
		}
		where = append(where, `(EXISTS (SELECT 1 FROM team_members m WHERE m.user_id = u.id AND m.team_id = ?::uuid) OR EXISTS (SELECT 1 FROM teams l WHERE l.lead_id = u.id AND l.id = ?::uuid))`)
		args = append(args, id.String(), id.String())
	}
	rows, err := db.Select[staffEntry](r, `SELECT u.id, u.name, u.role,
		COALESCE((SELECT string_agg(m.team_id::text, ',') FROM team_members m WHERE m.user_id = u.id), '') AS team_csv
		FROM users u WHERE `+strings.Join(where, " AND ")+` ORDER BY lower(u.name) LIMIT 500`, args...)
	if err != nil {
		return web.Fail(err)
	}
	for i := range rows {
		rows[i].TeamIDs = []string{}
		if rows[i].TeamCSV != "" {
			rows[i].TeamIDs = strings.Split(rows[i].TeamCSV, ",")
		}
	}
	if rows == nil {
		rows = []staffEntry{}
	}
	return web.JSON(map[string]any{"data": rows})
}

type teamEntry struct {
	ID          uuid.UUID  `json:"id" db:"id"`
	Name        string     `json:"name" db:"name"`
	LeadID      *uuid.UUID `json:"lead_id" db:"lead_id"`
	MemberCount int64      `json:"member_count" db:"member_count"`
}

// ListDirectoryTeams: GET /api/directory/teams
func ListDirectoryTeams(r *web.Request) *web.Response {
	if _, bad := staffOnly(r); bad != nil {
		return bad
	}
	rows, err := db.Select[teamEntry](r, `SELECT t.id, t.name, t.lead_id, (SELECT count(*) FROM team_members m WHERE m.team_id = t.id) AS member_count FROM teams t ORDER BY lower(t.name)`)
	if err != nil {
		return web.Fail(err)
	}
	if rows == nil {
		rows = []teamEntry{}
	}
	return web.JSON(map[string]any{"data": rows})
}

type userEntry struct {
	ID         uuid.UUID `json:"id" db:"id"`
	Name       string    `json:"name" db:"name"`
	Email      string    `json:"email" db:"email"`
	Department *string   `json:"department" db:"department"`
}

// Batas laju sederhana per pengguna (cegah enumerasi email lewat picker): 30 permintaan/menit.
var (
	dirMu   sync.Mutex
	dirHits = map[uuid.UUID][]time.Time{}
)

func dirAllow(id uuid.UUID, now time.Time) bool {
	dirMu.Lock()
	defer dirMu.Unlock()
	cut := now.Add(-time.Minute)
	h := dirHits[id][:0]
	for _, t := range dirHits[id] {
		if t.After(cut) {
			h = append(h, t)
		}
	}
	if len(h) >= 30 {
		dirHits[id] = h
		return false
	}
	dirHits[id] = append(h, now)
	return true
}

// ListDirectoryUsers: GET /api/directory/users?q= (Agent+, q >= 2 karakter, maks 20 hasil).
func ListDirectoryUsers(r *web.Request) *web.Response {
	u, bad := staffOnly(r)
	if bad != nil {
		return bad
	}
	if !dirAllow(u.ID, time.Now()) {
		return apierr.Locked("auth.too_many_attempts", 60)
	}
	s := strings.TrimSpace(r.URL.Query().Get("q"))
	if utf8.RuneCountInString(s) < 2 {
		return apierr.Invalid(map[string]string{"q": "too_short"})
	}
	like := "%" + likeEscape(s) + "%"
	rows, err := db.Select[userEntry](r, `SELECT u.id, u.name, u.email::text AS email, d.name AS department FROM users u LEFT JOIN departments d ON d.id = u.department_id
		WHERE u.is_active AND (u.name ILIKE ? ESCAPE '\' OR u.email::text ILIKE ? ESCAPE '\') ORDER BY lower(u.name) LIMIT 20`, like, like)
	if err != nil {
		return web.Fail(err)
	}
	if rows == nil {
		rows = []userEntry{}
	}
	return web.JSON(map[string]any{"data": rows})
}

var _ = tk.IsStaff
