// Package tickets (handlers) berisi endpoint tiket, komentar, relasi, waktu, canned response, saved view,
// dan kategori (F-03/F-04). Aturan domain ada di internal/tickets; handler hanya mem-bind, memanggil, dan
// menyerialisasi. Setiap handler memakai role yang berbeda lewat serialisasi terpisah (Employee vs staf).
package tickets

import (
	"context"
	"errors"
	"strconv"
	"strings"
	"time"

	"github.com/google/uuid"
	"go.laravel.com/auth"
	"go.laravel.com/date"
	"go.laravel.com/db"
	"go.laravel.com/web"

	"app/internal/apierr"
	"app/internal/audit"
	tk "app/internal/tickets"
	"app/models"
)

func me(r *web.Request) models.User {
	if u := auth.User[models.User](r); u != nil {
		return *u
	}
	return models.User{}
}

func pathID(r *web.Request, name string) (uuid.UUID, bool) {
	id, err := uuid.Parse(r.PathValue(name))
	return id, err == nil
}

// bind membaca body JSON longgar. Body kosong dianggap objek kosong.
func bind(r *web.Request) (tk.In, *web.Response) {
	in, err := r.Bind[map[string]any]()
	if err != nil {
		return nil, apierr.New(400, "bad_request")
	}
	if in == nil {
		in = map[string]any{}
	}
	return tk.In(in), nil
}

// mutate menjalankan fn dalam transaksi pada tiket yang terkunci dan terlihat; audit ditulis setelah commit.
func mutate(r *web.Request, id uuid.UUID, fn func(ctx context.Context, u models.User, t *tk.Ticket) ([]audit.Entry, error)) *web.Response {
	u := me(r)
	var audits []audit.Entry
	err := db.Transaction(r, func(ctx context.Context) error {
		t, err := tk.LoadForUpdate(ctx, u, id)
		if err != nil {
			return err
		}
		audits, err = fn(ctx, u, t)
		return err
	})
	if err != nil {
		return tk.Respond(err)
	}
	flush(r, audits)
	return nil
}

func flush(r *web.Request, audits []audit.Entry) {
	for _, a := range audits {
		audit.Log(r, a)
	}
}

// respondTicket memuat ulang tiket dan mengembalikan {ticket}.
func respondTicket(r *web.Request, id uuid.UUID, status int) *web.Response {
	v, p, err := ticketView(r, me(r), id)
	if err != nil {
		if f, ok := tk.AsFail(err); ok && f == tk.ErrNotFound { // aksi berhasil tetapi pelaku kehilangan akses (mis. pindah tim)
			return web.JSON(map[string]any{"status": "ok", "ticket": nil}).WithStatus(status)
		}
		return tk.Respond(err)
	}
	return web.JSON(map[string]any{"ticket": v, "permissions": p}).WithStatus(status)
}

func paging(r *web.Request) (page, per int) {
	q := r.URL.Query()
	page, _ = strconv.Atoi(q.Get("page"))
	per, _ = strconv.Atoi(q.Get("per_page"))
	if page < 1 {
		page = 1
	}
	if per < 1 {
		per = 25
	}
	if per > 100 {
		per = 100
	}
	return
}

func likeEscape(s string) string {
	return strings.NewReplacer(`\`, `\\`, `%`, `\%`, `_`, `\_`).Replace(s)
}

func isNotFound(err error) bool {
	var nf *db.NotFoundError
	return errors.As(err, &nf)
}

// uuidArray membuat literal array Postgres untuk ?::uuid[].
func uuidArray(ids []uuid.UUID) string {
	parts := make([]string, len(ids))
	for i, id := range ids {
		parts[i] = id.String()
	}
	return "{" + strings.Join(parts, ",") + "}"
}

func dateNow(r *web.Request) (time.Time, bool) { return date.Now(r), true }
