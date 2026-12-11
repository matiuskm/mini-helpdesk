// Package admin berisi endpoint manajemen (hanya role Admin): pengguna, departemen,
// tim, audit log, pengaturan keamanan. Role dicek oleh middleware guard.Admin di rute.
package admin

import (
	"errors"
	"regexp"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgconn"
	"go.laravel.com/db"
	"go.laravel.com/web"

	"app/internal/apierr"
)

var emailRe = regexp.MustCompile(`^[^@\s,;]+@[^@\s,;]+\.[^@\s,;]+$`)

type pageParams struct{ Page, PerPage, Offset int }

func paging(r *web.Request) pageParams {
	q := r.URL.Query()
	page, _ := strconv.Atoi(q.Get("page"))
	per, _ := strconv.Atoi(q.Get("per_page"))
	if page < 1 {
		page = 1
	}
	if per < 1 {
		per = 25
	}
	if per > 100 {
		per = 100
	}
	return pageParams{page, per, (page - 1) * per}
}

func listBody(data any, total int64, p pageParams) *web.Response {
	return web.JSON(map[string]any{
		"data": data,
		"meta": map[string]int64{"page": int64(p.Page), "per_page": int64(p.PerPage), "total": total},
	})
}

func pathUUID(r *web.Request, name string) (uuid.UUID, bool) {
	id, err := uuid.Parse(r.PathValue(name))
	return id, err == nil
}

func optUUID(s *string) (*uuid.UUID, bool) {
	if s == nil || strings.TrimSpace(*s) == "" {
		return nil, true
	}
	id, err := uuid.Parse(strings.TrimSpace(*s))
	if err != nil {
		return nil, false
	}
	return &id, true
}

func trimPtr(s *string) *string {
	if s == nil {
		return nil
	}
	t := strings.TrimSpace(*s)
	if t == "" {
		return nil
	}
	return &t
}

func validTimezone(tz string) bool {
	if tz == "" || len(tz) > 64 {
		return false
	}
	_, err := time.LoadLocation(tz)
	return err == nil
}

func tooLong(s string, n int) bool { return utf8.RuneCountInString(s) > n }

// pgCode mengambil kode SQLSTATE dari galat pgx (23505 = unique_violation, 23503 = foreign_key).
func pgCode(err error) string {
	var pe *pgconn.PgError
	if errors.As(err, &pe) {
		return pe.Code
	}
	return ""
}

func exists(r *web.Request, table string, id uuid.UUID) bool {
	n, err := db.SelectOne[int64](r, `SELECT count(*) FROM `+table+` WHERE id = ?::uuid`, id.String())
	return err == nil && n > 0
}

func notFound() *web.Response { return apierr.NotFound() }
