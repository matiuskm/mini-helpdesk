package feature_test

import (
	"context"
	"fmt"
	"os"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"
	"go.laravel.com/db"
	"go.laravel.com/laraveltest"
	"go.laravel.com/webtest"

	"app/internal/tickets"
	"app/tests"
)

func TestF03_CancelOnlyNewByRequester(t *testing.T) {
	c := tests.New(t)
	w := newWorld(t, c)
	tk := newTicket(t, w.a, nil)
	w.b.PostJSON("/api/tickets/"+tk.Ticket.ID+"/cancel", nil).AssertStatus(404)
	w.ag.PostJSON("/api/tickets/"+tk.Ticket.ID+"/cancel", nil).AssertForbidden() // staf bukan pemohon
	w.a.PostJSON("/api/tickets/"+tk.Ticket.ID+"/cancel", map[string]any{"reason": "salah"}).AssertOK().AssertJSONPath("ticket.status", "cancelled")
	t2 := newTicket(t, w.a, nil)
	w.ag.PostJSON("/api/tickets/"+t2.Ticket.ID+"/assign", map[string]any{"assignee_id": w.agent.ID.String()}).AssertOK().AssertJSONPath("ticket.status", "open")
	w.a.PostJSON("/api/tickets/"+t2.Ticket.ID+"/cancel", nil).AssertStatus(409).AssertJSONPath("error.code", "ticket.not_new")
}

func TestF03_PriorityOverrideNeedsReasonAndIsAudited(t *testing.T) {
	c := tests.New(t)
	w := newWorld(t, c)
	tk := newTicket(t, w.a, nil) // P3
	id := tk.Ticket.ID
	w.ag.PatchJSON("/api/tickets/"+id, map[string]any{"priority": 1}).AssertStatus(422).AssertJSONPath("error.fields.priority_reason", "reason_required")
	w.a.PatchJSON("/api/tickets/"+id, map[string]any{"priority": 1, "priority_reason": "x"}).AssertStatus(422).AssertJSONPath("error.fields.priority", "forbidden")
	w.ag.PatchJSON("/api/tickets/"+id, map[string]any{"priority": 1, "priority_reason": "Direksi terdampak"}).AssertOK().
		AssertJSONPath("ticket.priority", float64(1)).AssertJSONPath("ticket.priority_overridden", true)
	c.AssertDatabaseHas("audit_logs", db.Values{"action": "ticket.priority_overridden"})
	// Override bertahan saat impact berubah; null mengembalikan ke matriks.
	w.ag.PatchJSON("/api/tickets/"+id, map[string]any{"impact": 3}).AssertOK().AssertJSONPath("ticket.priority", float64(1))
	w.ag.PatchJSON("/api/tickets/"+id, map[string]any{"priority": nil}).AssertOK().AssertJSONPath("ticket.priority", float64(4))
	// Tanpa override, perubahan dampak menghitung ulang.
	t2 := newTicket(t, w.a, nil)
	w.ag.PatchJSON("/api/tickets/"+t2.Ticket.ID, map[string]any{"impact": 1, "urgency": 1}).AssertOK().AssertJSONPath("ticket.priority", float64(1))
	// Admin mengubah matriks (diaudit); tiket baru memakainya.
	w.ag.PutJSON("/api/admin/settings/priority-matrix", map[string]any{"matrix": [][]int{{1, 1, 1}, {1, 1, 1}, {1, 1, 1}}}).AssertForbidden()
	w.ad.PutJSON("/api/admin/settings/priority-matrix", map[string]any{"matrix": [][]int{{1, 1, 1}, {1, 1, 1}, {1, 1, 9}}}).AssertStatus(422)
	w.ad.PutJSON("/api/admin/settings/priority-matrix", map[string]any{"matrix": [][]int{{1, 1, 1}, {1, 1, 1}, {1, 1, 4}}}).AssertOK()
	c.AssertDatabaseHas("audit_logs", db.Values{"action": "setting.priority_matrix_changed"})
	if n := newTicket(t, w.a, map[string]any{"impact": 2, "urgency": 2}); n.Ticket.Priority != 1 {
		t.Fatalf("matriks baru tidak dipakai: P%d", n.Ticket.Priority)
	}
}

func TestF03_VisibilityByTeam(t *testing.T) {
	c := tests.New(t)
	w := newWorld(t, c)
	tk := newTicket(t, w.a, nil) // tanpa tim: terlihat semua agent
	w.ag.GetJSON("/api/tickets/" + tk.Ticket.ID).AssertOK()
	w.ag2.GetJSON("/api/tickets/" + tk.Ticket.ID).AssertOK()
	setTeam(t, c, tk.Ticket.ID, w.team1)
	w.ag.GetJSON("/api/tickets/" + tk.Ticket.ID).AssertOK()
	w.ld.GetJSON("/api/tickets/" + tk.Ticket.ID).AssertOK()
	w.ag2.GetJSON("/api/tickets/" + tk.Ticket.ID).AssertStatus(404)
	w.ad.GetJSON("/api/tickets/" + tk.Ticket.ID).AssertOK()
	if l := w.ag2.GetJSON("/api/tickets").AssertOK().JSON[listBody](); len(l.Data) != 0 {
		t.Fatal("agent tim lain melihat tiket tim 1")
	}
	// Ditugaskan oleh lead -> terlihat meski beda tim; agent tidak boleh menugaskan orang lain.
	w.ag.PostJSON("/api/tickets/"+tk.Ticket.ID+"/assign", map[string]any{"assignee_id": w.agent2.ID.String()}).AssertForbidden()
	w.ld.PostJSON("/api/tickets/"+tk.Ticket.ID+"/assign", map[string]any{"assignee_id": w.agent2.ID.String()}).AssertStatus(422) // bukan anggota tim 1
	w.ag.PostJSON("/api/tickets/"+tk.Ticket.ID+"/assign", map[string]any{"team_id": w.team1}).AssertForbidden()
	w.ld.PostJSON("/api/tickets/"+tk.Ticket.ID+"/assign", map[string]any{"team_id": w.team2, "assignee_id": w.agent2.ID.String()}).AssertOK()
	w.ag2.GetJSON("/api/tickets/" + tk.Ticket.ID).AssertOK()
	// On-behalf-of hanya Agent+.
	w.a.PostJSON("/api/tickets", map[string]any{"type": "incident", "title": "x", "description": "y", "impact": 1, "urgency": 1, "requester_id": w.empB.ID.String()}).AssertStatus(422)
	ob := newTicket(t, w.ag, map[string]any{"requester_id": w.empB.ID.String()})
	w.b.GetJSON("/api/tickets/" + ob.Ticket.ID).AssertOK()
}

func TestF03_WatcherReadOnly(t *testing.T) {
	c := tests.New(t)
	w := newWorld(t, c)
	tk := newTicket(t, w.a, nil)
	id := tk.Ticket.ID
	w.b.GetJSON("/api/tickets/" + id).AssertStatus(404)
	w.b.PostJSON("/api/tickets/"+id+"/watchers", map[string]any{"user_id": w.empB.ID.String()}).AssertStatus(404)
	w.a.PostJSON("/api/tickets/"+id+"/watchers", map[string]any{"email": w.empB.Email}).AssertStatus(202)
	// R1: respons identik untuk email tak ada / staf / format salah (tanpa oracle), dan staf tidak ikut ditambahkan.
	for _, body := range []map[string]any{{"email": "tidak-ada@kantor.id"}, {"user_id": w.agent.ID.String()}, {"email": w.agent.Email}, {"user_id": "bukan-uuid"}, {}} {
		r := w.a.PostJSON("/api/tickets/"+id+"/watchers", body).AssertStatus(202)
		if got := dump(r.JSON[map[string]any]()); got != `{"status":"ok"}` {
			t.Fatalf("respons beda: %s", got)
		}
	}
	if n, _ := db.SelectOne[int](c.Context(), `SELECT count(*) FROM ticket_watchers WHERE ticket_id = ?::uuid`, id); n != 1 {
		t.Fatalf("watcher = %d, harus 1 (hanya empB)", n)
	}
	w.ag.PostJSON("/api/tickets/"+id+"/watchers", map[string]any{"email": "tidak-ada@kantor.id"}).AssertStatus(422) // staf: pakai directory
	w.b.GetJSON("/api/tickets/" + id).AssertOK()
	if l := w.b.GetJSON("/api/tickets?watching=1").AssertOK().JSON[listBody](); len(l.Data) != 1 {
		t.Fatal("daftar watching kosong")
	}
	w.b.PostJSON("/api/tickets/"+id+"/comments", map[string]any{"body": "ikut"}).AssertForbidden()
	w.b.PatchJSON("/api/tickets/"+id, map[string]any{"title": "ubah"}).AssertForbidden()
	w.b.PostJSON("/api/tickets/"+id+"/cancel", nil).AssertForbidden()
	w.b.DeleteJSON("/api/tickets/"+id+"/watchers/"+w.empB.ID.String(), nil).AssertOK()
	w.b.GetJSON("/api/tickets/" + id).AssertStatus(404)
}

func TestF03_SearchFiltersPagination(t *testing.T) {
	c := tests.New(t)
	w := newWorld(t, c)
	var nums []string
	for i, title := range []string{"Printer lantai dua macet", "VPN tidak bisa konek", "Laptop lambat", "Email tidak masuk", "Akses folder bersama"} {
		tk := newTicket(t, w.a, map[string]any{"title": title, "urgency": 1 + i%3})
		nums = append(nums, tk.Ticket.Number)
	}
	count := func(qs string) int {
		return len(w.ag.GetJSON("/api/tickets?" + qs).AssertOK().JSON[listBody]().Data)
	}
	if count("q=printer") != 1 || count("q=print") != 1 || count("q=printer+macet") != 1 || count("q=vpn+printer") != 0 {
		t.Fatal("pencarian judul/prefix salah")
	}
	if count("q="+nums[2]) != 1 || count("q="+strings.ToLower(nums[3])) != 1 {
		t.Fatal("pencarian nomor salah")
	}
	if count("q=%27%3B+DROP+TABLE+tickets%3B--") != 0 {
		t.Fatal("input aneh harus aman")
	}
	// Komentar publik ikut terindeks.
	tk := newTicket(t, w.a, map[string]any{"title": "Monitor"})
	w.a.PostJSON("/api/tickets/"+tk.Ticket.ID+"/comments", map[string]any{"body": "layar berkedip-kedip"}).AssertCreated()
	if count("q=berkedip") != 1 || len(w.a.GetJSON("/api/tickets?q=berkedip").AssertOK().JSON[listBody]().Data) != 1 {
		t.Fatal("komentar publik tidak terindeks")
	}
	// Filter.
	if count("status=new") != 6 || count("status=open") != 0 || count("priority=1,2") != 6-count("priority=3,4") {
		t.Fatal("filter status/prioritas")
	}
	w.ag.PostJSON("/api/tickets/"+tk.Ticket.ID+"/assign", map[string]any{"assignee_id": w.agent.ID.String()}).AssertOK()
	if count("assignee_id=me") != 1 || count("assignee_id=none") != 5 || count("status=open") != 1 {
		t.Fatal("filter assignee")
	}
	w.ag.PatchJSON("/api/tickets/"+tk.Ticket.ID, map[string]any{"tags": []string{"Layar"}}).AssertOK()
	if count("tag=layar") != 1 || count("created_from=2000-01-01T00:00:00Z") != 6 || count("created_to=2000-01-01T00:00:00Z") != 0 {
		t.Fatal("filter tag/tanggal")
	}
	w.ag.GetJSON("/api/tickets?status=ngawur").AssertStatus(422)
	w.ag.GetJSON("/api/tickets?sort=%3B+drop").AssertStatus(400)
	// Offset + sort.
	l := w.ag.GetJSON("/api/tickets?per_page=2&page=2&sort=number&dir=asc").AssertOK().JSON[listBody]()
	if l.Meta.Total != 6 || len(l.Data) != 2 || l.Data[0].Number != nums[2] {
		t.Fatalf("offset: %+v", l)
	}
	// Cursor: telusuri semua halaman tanpa duplikat.
	seen := map[string]bool{}
	cursor := ""
	for i := 0; i < 10; i++ {
		l := w.ag.GetJSON("/api/tickets?per_page=2&cursor=" + cursor).AssertOK().JSON[listBody]()
		for _, d := range l.Data {
			if seen[d.ID] {
				t.Fatalf("duplikat di cursor: %s", d.ID)
			}
			seen[d.ID] = true
		}
		if l.Meta.NextCursor == nil {
			break
		}
		cursor = *l.Meta.NextCursor
	}
	if len(seen) != 6 {
		t.Fatalf("cursor mengembalikan %d tiket", len(seen))
	}
	w.ag.GetJSON("/api/tickets?cursor=zzz").AssertStatus(400)
	w.ag.GetJSON("/api/tickets?cursor=&sort=priority").AssertStatus(400)
}

func TestF04_MentionsAndTimeline(t *testing.T) {
	c := tests.New(t)
	w := newWorld(t, c)
	tk := newTicket(t, w.a, nil)
	id := tk.Ticket.ID
	setTeam(t, c, id, w.team1)
	w.ag.PostJSON("/api/tickets/"+id+"/comments", map[string]any{"kind": "internal", "body": "cc", "mentions": []string{w.lead.ID.String()}}).AssertCreated()
	c.AssertDatabaseHas("comment_mentions", db.Values{"user_id": w.lead.ID.String()})
	w.ag.PostJSON("/api/tickets/"+id+"/comments", map[string]any{"kind": "internal", "body": "cc", "mentions": []string{w.agent2.ID.String()}}).AssertStatus(422) // tak boleh melihat tiket
	w.ag.PostJSON("/api/tickets/"+id+"/comments", map[string]any{"kind": "internal", "body": "cc", "mentions": []string{w.empB.ID.String()}}).AssertStatus(422)
	w.ag.PostJSON("/api/tickets/"+id+"/comments", map[string]any{"kind": "public", "body": "cc", "mentions": []string{w.lead.ID.String()}}).AssertStatus(422)
	w.ag.PostJSON("/api/tickets/"+id+"/comments", map[string]any{"body": "balasan"}).AssertCreated()
	if got, _ := db.SelectOne[bool](c.Context(), `SELECT first_responded_at IS NOT NULL FROM tickets WHERE id = ?::uuid`, id); !got {
		t.Fatal("first_responded_at tidak terisi")
	}
	tl := w.ag.GetJSON("/api/tickets/" + id + "/timeline").AssertOK().JSON[struct {
		Data []struct {
			Type string `json:"type"`
		} `json:"data"`
	}]()
	pub := w.a.GetJSON("/api/tickets/" + id + "/timeline").AssertOK().JSON[struct {
		Data []struct {
			Type string `json:"type"`
		} `json:"data"`
	}]()
	if len(tl.Data) <= len(pub.Data) || len(pub.Data) != 2 { // created + 1 balasan publik
		t.Fatalf("linimasa staf %d publik %d", len(tl.Data), len(pub.Data))
	}
	// Append-only: UPDATE/DELETE ditolak database.
	if _, err := db.Exec(c.Context(), `UPDATE ticket_events SET type = 'x' WHERE ticket_id = ?::uuid`, id); err == nil {
		t.Fatal("UPDATE ticket_events harus ditolak")
	}
	if _, err := db.Exec(c.Context(), `DELETE FROM ticket_events WHERE ticket_id = ?::uuid`, id); err == nil {
		t.Fatal("DELETE ticket_events harus ditolak")
	}
}

func TestF04_TimeTracking(t *testing.T) {
	c := tests.New(t)
	w := newWorld(t, c)
	tk := newTicket(t, w.a, nil)
	id := tk.Ticket.ID
	w.a.GetJSON("/api/tickets/" + id + "/time").AssertForbidden()
	w.ag.PostJSON("/api/tickets/"+id+"/time", map[string]any{"minutes": 0}).AssertStatus(422)
	w.ag.PostJSON("/api/tickets/"+id+"/time", map[string]any{"minutes": 30, "note": "diagnosa"}).AssertCreated()
	w.ag.PostJSON("/api/tickets/"+id+"/timer/start", nil).AssertOK()
	w.ag.PostJSON("/api/tickets/"+id+"/timer/start", nil).AssertStatus(409).AssertJSONPath("error.code", "timer.already_running")
	w.ag.Travel(125 * time.Second)
	w.ag.PostJSON("/api/timer/stop", nil).AssertOK().AssertJSONPath("entry.minutes", float64(3))
	w.ag.PostJSON("/api/timer/stop", nil).AssertStatus(404)
	w.ag.GetJSON("/api/tickets/" + id + "/time").AssertOK().AssertJSONPath("total_minutes", float64(33))
	w.ag.GetJSON("/api/tickets/" + id).AssertOK().AssertJSONPath("ticket.total_minutes", float64(33))
	w.ad.PostJSON("/api/tickets/"+id+"/time", map[string]any{"minutes": 10}).AssertCreated()
	rep := w.ag.GetJSON("/api/reports/time").AssertOK().JSON[struct {
		Total   int64 `json:"total_minutes"`
		ByAgent []struct {
			Minutes int64 `json:"minutes"`
		} `json:"by_agent"`
	}]()
	if rep.Total != 33 || len(rep.ByAgent) != 1 { // agent hanya melihat miliknya
		t.Fatalf("laporan agent: %+v", rep)
	}
	if r := w.ad.GetJSON("/api/reports/time").AssertOK().JSON[struct{ Total int64 `json:"total_minutes"` }](); r.Total != 43 {
		t.Fatalf("laporan admin: %d", r.Total)
	}
	w.a.GetJSON("/api/reports/time").AssertForbidden()
	// Entri milik agent lain tidak bisa dihapus agent lain di tiket yang terlihat.
	e := w.ad.GetJSON("/api/tickets/" + id + "/time").AssertOK().JSON[struct {
		Data []struct {
			ID     string `json:"id"`
			UserID string `json:"user_id"`
		} `json:"data"`
	}]()
	for _, x := range e.Data {
		if x.UserID == w.admin.ID.String() {
			w.ag.DeleteJSON("/api/time-entries/"+x.ID, nil).AssertForbidden()
		}
	}
}

func TestF04_CannedResponses(t *testing.T) {
	c := tests.New(t)
	w := newWorld(t, c)
	tk := newTicket(t, w.a, map[string]any{"title": "Printer macet"})
	w.a.PostJSON("/api/canned-responses", map[string]any{"title": "x", "body_id": "y"}).AssertForbidden()
	id := w.ag.PostJSON("/api/canned-responses", map[string]any{"title": "Salam", "body_id": "Halo {{requester.name}}, tiket {{ticket.number}} ({{ticket.title}}) ditangani {{agent.name}}. {{x.y}}", "body_en": "Hi {{requester.name}}"}).AssertCreated().JSON[struct{ ID string `json:"id"` }]().ID
	got := w.ag.PostJSON("/api/canned-responses/"+id+"/render", map[string]any{"ticket_id": tk.Ticket.ID}).AssertOK().JSON[struct{ Body string `json:"body"` }]().Body
	for _, want := range []string{w.empA.Name, tk.Ticket.Number, "Printer macet", w.agent.Name, "{{x.y}}"} {
		if !contains(got, want) {
			t.Fatalf("render tanpa %q: %s", want, got)
		}
	}
	if b := w.ag.PostJSON("/api/canned-responses/"+id+"/render", map[string]any{"ticket_id": tk.Ticket.ID, "locale": "en"}).AssertOK().JSON[struct{ Body string `json:"body"` }]().Body; !contains(b, "Hi ") {
		t.Fatal("locale en")
	}
	// Pribadi: agent lain 404. Tim: hanya lead tim/admin yang membuat; anggota bisa memakai.
	w.ag2.PostJSON("/api/canned-responses/"+id+"/render", map[string]any{"ticket_id": tk.Ticket.ID}).AssertStatus(404)
	w.ag.PostJSON("/api/canned-responses", map[string]any{"title": "Tim", "body_id": "x", "team_id": w.team1}).AssertForbidden()
	tid := w.ld.PostJSON("/api/canned-responses", map[string]any{"title": "Tim", "body_id": "Pesan tim", "team_id": w.team1}).AssertCreated().JSON[struct{ ID string `json:"id"` }]().ID
	w.ag.PostJSON("/api/canned-responses/"+tid+"/render", map[string]any{"ticket_id": tk.Ticket.ID}).AssertOK()
	w.ag.PatchJSON("/api/canned-responses/"+tid, map[string]any{"title": "ubah"}).AssertForbidden()
	w.ag2.PostJSON("/api/canned-responses/"+tid+"/render", map[string]any{"ticket_id": tk.Ticket.ID}).AssertStatus(404)
	w.ag.DeleteJSON("/api/canned-responses/"+id, nil).AssertOK()
}

func TestF03_SavedViews(t *testing.T) {
	c := tests.New(t)
	w := newWorld(t, c)
	pv := w.ag.PostJSON("/api/saved-views", map[string]any{"name": "Punya saya", "filters": map[string]any{"assignee_id": "me"}}).AssertCreated().JSON[struct{ ID string `json:"id"` }]().ID
	sv := w.ag.PostJSON("/api/saved-views", map[string]any{"name": "Antrean", "filters": map[string]any{"status": "new"}, "shared": true}).AssertCreated().JSON[struct{ ID string `json:"id"` }]().ID
	w.a.PostJSON("/api/saved-views", map[string]any{"name": "x", "shared": true}).AssertStatus(422)
	w.a.PostJSON("/api/saved-views", map[string]any{"name": "tiket saya", "filters": map[string]any{"status": "open"}}).AssertCreated()
	type vl struct{ Data []struct {
		Name string `json:"name"`
	} `json:"data"` }
	if v := w.ag2.GetJSON("/api/saved-views").AssertOK().JSON[vl](); len(v.Data) != 1 || v.Data[0].Name != "Antrean" {
		t.Fatalf("agent2: %+v", v.Data)
	}
	if v := w.a.GetJSON("/api/saved-views").AssertOK().JSON[vl](); len(v.Data) != 1 {
		t.Fatalf("employee tidak boleh melihat view bersama: %+v", v.Data)
	}
	w.ag2.PatchJSON("/api/saved-views/"+pv, map[string]any{"name": "x"}).AssertStatus(404)
	w.ag2.PatchJSON("/api/saved-views/"+sv, map[string]any{"name": "x"}).AssertForbidden()
	w.a.DeleteJSON("/api/saved-views/"+sv, nil).AssertStatus(404)
	w.ad.PatchJSON("/api/saved-views/"+sv, map[string]any{"name": "Antrean baru"}).AssertOK()
	w.ag.DeleteJSON("/api/saved-views/"+pv, nil).AssertOK()
}

func TestF03_CategoriesAndTags(t *testing.T) {
	c := tests.New(t)
	w := newWorld(t, c)
	tree := w.a.GetJSON("/api/categories").AssertOK().JSON[struct {
		Data []struct {
			ID       string `json:"id"`
			NameID   string `json:"name_id"`
			Children []struct {
				ID string `json:"id"`
			} `json:"children"`
		} `json:"data"`
	}]()
	if len(tree.Data) != 6 || tree.Data[0].NameID != "Perangkat Keras" || len(tree.Data[0].Children) == 0 {
		t.Fatalf("seed kategori: %+v", tree.Data)
	}
	parent := tree.Data[0].ID
	w.ag.PostJSON("/api/admin/categories", map[string]any{"name_id": "X", "name_en": "X"}).AssertForbidden()
	sub := w.ad.PostJSON("/api/admin/categories", map[string]any{"parent_id": parent, "name_id": "Monitor", "name_en": "Monitor", "default_team_id": w.team1}).AssertCreated().JSON[struct{ ID string `json:"id"` }]().ID
	w.ad.PostJSON("/api/admin/categories", map[string]any{"parent_id": sub, "name_id": "Cucu", "name_en": "Grandchild"}).AssertStatus(422) // maks dua tingkat
	tk := newTicket(t, w.a, map[string]any{"category_id": sub})
	if tm, _ := db.SelectOne[string](c.Context(), `SELECT team_id::text FROM tickets WHERE id = ?::uuid`, tk.Ticket.ID); tm != w.team1 {
		t.Fatal("tim default kategori tidak terpasang")
	}
	if l := w.ag.GetJSON("/api/tickets?category_id=" + parent).AssertOK().JSON[listBody](); len(l.Data) != 1 {
		t.Fatal("filter kategori induk harus mencakup anak")
	}
	w.ad.PatchJSON("/api/admin/categories/"+sub, map[string]any{"is_active": false}).AssertOK()
	w.a.PostJSON("/api/tickets", map[string]any{"type": "incident", "title": "x", "description": "y", "impact": 1, "urgency": 1, "category_id": sub}).AssertStatus(422)
	w.ag.PatchJSON("/api/tickets/"+tk.Ticket.ID, map[string]any{"tags": []string{"A B"}}).AssertStatus(422)
	w.ag.PatchJSON("/api/tickets/"+tk.Ticket.ID, map[string]any{"tags": []string{"Jaringan", "vpn"}}).AssertOK()
	if tg := w.ag.GetJSON("/api/tags?q=jar").AssertOK().JSON[struct{ Data []string `json:"data"` }](); len(tg.Data) != 1 {
		t.Fatalf("tags: %v", tg.Data)
	}
	w.a.GetJSON("/api/tags").AssertForbidden()
	w.a.PostJSON("/api/tickets", map[string]any{"type": "incident", "title": "x", "description": "y", "impact": 1, "urgency": 1, "tags": []string{"a"}}).AssertStatus(422)
}

func TestDirectoryRBAC(t *testing.T) {
	c := tests.New(t)
	w := newWorld(t, c)
	for _, p := range []string{"/api/directory/staff", "/api/directory/teams", "/api/directory/users?q=ab", "/api/admin/categories"} {
		if strings.HasPrefix(p, "/api/admin") {
			continue
		}
		w.a.GetJSON(p).AssertForbidden()
		c.NewBrowser().GetJSON(p).AssertUnauthorized()
		w.ag.GetJSON(p).AssertOK()
		w.ld.GetJSON(p).AssertOK()
	}
	st := w.ag.GetJSON("/api/directory/staff").AssertOK().JSON[struct {
		Data []struct {
			ID      string   `json:"id"`
			Role    string   `json:"role"`
			TeamIDs []string `json:"team_ids"`
		} `json:"data"`
	}]()
	if len(st.Data) != 4 {
		t.Fatalf("staf: %d", len(st.Data))
	}
	if b := dump(w.ag.GetJSON("/api/directory/staff").AssertOK().JSON[map[string]any]()); contains(b, "email") || contains(b, "phone") {
		t.Fatal("direktori staf membocorkan atribut")
	}
	if n := len(w.ag.GetJSON("/api/directory/staff?team_id=" + w.team2).AssertOK().JSON[struct{ Data []struct {
			ID string `json:"id"`
		} `json:"data"` }]().Data); n != 1 {
		t.Fatalf("filter tim: %d", n)
	}
	w.ag.GetJSON("/api/directory/users?q=a").AssertStatus(422).AssertJSONPath("error.fields.q", "too_short")
	if n := len(w.ag.GetJSON("/api/directory/users?q="+w.empA.Email[:6]).AssertOK().JSON[struct{ Data []struct {
			ID string `json:"id"`
		} `json:"data"` }]().Data); n < 1 {
		t.Fatal("pencarian pengguna kosong")
	}
	if n := w.ag.GetJSON("/api/directory/teams").AssertOK().JSON[struct{ Data []struct {
			ID string `json:"id"`
		} `json:"data"` }](); len(n.Data) != 2 {
		t.Fatal("tim")
	}
}

// IDOR otomatis (SEC-01): setiap rute ber-ID pada tiket/komentar/watcher/relasi/waktu/view/canned untuk
// (a) Employee tak berhak, (b) agent tim lain, (c) tanpa login.
func TestIDOR_AllTicketResources(t *testing.T) {
	c := tests.New(t)
	w := newWorld(t, c)
	tk := newTicket(t, w.a, nil)
	other := newTicket(t, w.a, nil)
	id := tk.Ticket.ID
	setTeam(t, c, id, w.team1)
	pub := w.ag.PostJSON("/api/tickets/"+id+"/comments", map[string]any{"body": "publik"}).AssertCreated().JSON[struct {
		Comment struct {
			ID string `json:"id"`
		} `json:"comment"`
	}]().Comment.ID
	internal := w.ag.PostJSON("/api/tickets/"+id+"/comments", map[string]any{"kind": "internal", "body": "internal"}).AssertCreated().JSON[struct {
		Comment struct {
			ID string `json:"id"`
		} `json:"comment"`
	}]().Comment.ID
	lid := w.ag.PostJSON("/api/tickets/"+id+"/links", map[string]any{"type": "related", "target_id": other.Ticket.ID}).AssertCreated().JSON[struct{ ID string `json:"id"` }]().ID
	te := w.ag.PostJSON("/api/tickets/"+id+"/time", map[string]any{"minutes": 5}).AssertCreated().JSON[struct {
		Entry struct {
			ID string `json:"id"`
		} `json:"entry"`
	}]().Entry.ID
	view := w.ag.PostJSON("/api/saved-views", map[string]any{"name": "v"}).AssertCreated().JSON[struct{ ID string `json:"id"` }]().ID
	can := w.ag.PostJSON("/api/canned-responses", map[string]any{"title": "c", "body_id": "x"}).AssertCreated().JSON[struct{ ID string `json:"id"` }]().ID
	T := "/api/tickets/" + id

	type rt struct {
		method, path string
		body         map[string]any
		empStatus    int // Employee tak berhak (rute khusus staf: 403 karena role, bukan karena resource)
	}
	routes := []rt{
		{"GET", T, nil, 404}, {"PATCH", T, map[string]any{"title": "x"}, 404},
		{"POST", T + "/status", map[string]any{"status": "open"}, 404}, {"POST", T + "/assign", map[string]any{"assignee_id": nil}, 404},
		{"POST", T + "/cancel", nil, 404}, {"POST", T + "/reopen", nil, 404},
		{"POST", T + "/merge", map[string]any{"target_id": other.Ticket.ID}, 404}, {"GET", T + "/timeline", nil, 404},
		{"GET", T + "/comments", nil, 404}, {"POST", T + "/comments", map[string]any{"body": "x"}, 404},
		{"PATCH", "/api/comments/" + pub, map[string]any{"body": "x"}, 404}, {"GET", "/api/comments/" + pub + "/revisions", nil, 404},
		{"POST", "/api/comments/" + pub + "/retract", map[string]any{"reason": "x"}, 404},
		{"PATCH", "/api/comments/" + internal, map[string]any{"body": "x"}, 404}, {"GET", "/api/comments/" + internal + "/revisions", nil, 404},
		{"POST", "/api/comments/" + internal + "/retract", map[string]any{"reason": "x"}, 404},
		{"GET", T + "/watchers", nil, 404}, {"POST", T + "/watchers", map[string]any{"user_id": w.empB.ID.String()}, 404},
		{"DELETE", T + "/watchers/" + w.empA.ID.String(), nil, 404},
		{"GET", T + "/links", nil, 404}, {"POST", T + "/links", map[string]any{"type": "related", "target_id": other.Ticket.ID}, 404},
		{"DELETE", T + "/links/" + lid, nil, 404},
		{"GET", T + "/time", nil, 403}, {"POST", T + "/time", map[string]any{"minutes": 1}, 403},
		{"PATCH", "/api/time-entries/" + te, map[string]any{"minutes": 2}, 403}, {"DELETE", "/api/time-entries/" + te, nil, 403},
		{"POST", T + "/timer/start", nil, 403},
		{"PATCH", "/api/saved-views/" + view, map[string]any{"name": "x"}, 404}, {"DELETE", "/api/saved-views/" + view, nil, 404},
		{"PATCH", "/api/canned-responses/" + can, map[string]any{"title": "x"}, 403}, {"DELETE", "/api/canned-responses/" + can, nil, 403},
		{"POST", "/api/canned-responses/" + can + "/render", map[string]any{"ticket_id": id}, 403},
	}
	call := func(cl *laraveltest.Client, r rt) *webtest.Response {
		switch r.method {
		case "GET":
			return cl.GetJSON(r.path)
		case "POST":
			return cl.PostJSON(r.path, r.body)
		case "PATCH":
			return cl.PatchJSON(r.path, r.body)
		}
		return cl.DeleteJSON(r.path, r.body)
	}
	for _, r := range routes {
		call(w.b, r).AssertStatus(r.empStatus)                // Employee lain
		call(c.NewBrowser(), r).AssertUnauthorized()          // tanpa login
		want := 404
		if strings.Contains(r.path, "/api/canned-responses/") { // agent2 bukan anggota/pemilik -> 404 (resource pribadi)
			want = 404
		}
		call(w.ag2, r).AssertStatus(want) // agent tim lain (tiket tim 1)
	}
	// Setelah semua percobaan, data asli tidak berubah.
	if tt, _ := db.SelectOne[string](c.Context(), `SELECT title FROM tickets WHERE id = ?::uuid`, id); tt == "x" {
		t.Fatal("IDOR: tiket berubah oleh pihak tak berhak")
	}
	for _, id := range []string{pub, internal} {
		if b, _ := db.SelectOne[string](c.Context(), `SELECT body_md FROM comments WHERE id = ?::uuid`, id); b == "x" {
			t.Fatal("IDOR: komentar berubah")
		}
	}
	// Pemilik sah tetap bisa.
	w.ag.GetJSON(T).AssertOK()
	w.a.GetJSON(T).AssertOK()
}

// Sepuluh pemanggilan bersamaan pada nomor tiket lewat koneksi terpisah ke DB sementara.
func runCounterConcurrency(t *testing.T) {
	url := os.Getenv("DATABASE_URL")
	if url == "" {
		t.Skip("DATABASE_URL tidak ada")
	}
	ctx := context.Background()
	acfg, err := pgx.ParseConfig(url)
	if err != nil {
		t.Fatal(err)
	}
	acfg.Database = "postgres"
	admin, err := pgx.ConnectConfig(ctx, acfg)
	if err != nil {
		t.Fatal(err)
	}
	defer admin.Close(ctx)
	name := fmt.Sprintf("hd_conc_%d", time.Now().UnixNano())
	if _, err := admin.Exec(ctx, "CREATE DATABASE "+name); err != nil {
		t.Fatal(err)
	}
	defer admin.Exec(ctx, "DROP DATABASE "+name+" WITH (FORCE)")
	cfg, _ := pgx.ParseConfig(url)
	cfg.Database = name
	setup, err := pgx.ConnectConfig(ctx, cfg)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := setup.Exec(ctx, `CREATE TABLE ticket_counters (year int PRIMARY KEY, last_value int NOT NULL); CREATE TABLE numbers (n int PRIMARY KEY)`); err != nil {
		t.Fatal(err)
	}
	setup.Close(ctx)
	sql := strings.Replace(tickets.CounterSQL, "?", "$1", 1)
	const workers = 40
	var wg sync.WaitGroup
	errs := make(chan error, workers)
	for i := 0; i < workers; i++ {
		wg.Add(1)
		go func(i int) {
			defer wg.Done()
			conn, err := pgx.ConnectConfig(ctx, cfg)
			if err != nil {
				errs <- err
				return
			}
			defer conn.Close(ctx)
			tx, err := conn.Begin(ctx)
			if err != nil {
				errs <- err
				return
			}
			var n int
			if err := tx.QueryRow(ctx, sql, 2026).Scan(&n); err != nil {
				errs <- err
				return
			}
			if i%5 == 0 { // sebagian transaksi batal: tidak boleh meninggalkan celah
				_ = tx.Rollback(ctx)
				return
			}
			if _, err := tx.Exec(ctx, `INSERT INTO numbers VALUES ($1)`, n); err != nil {
				errs <- err
				return
			}
			errs <- tx.Commit(ctx)
		}(i)
	}
	wg.Wait()
	close(errs)
	for e := range errs {
		if e != nil {
			t.Fatal(e)
		}
	}
	chk, _ := pgx.ConnectConfig(ctx, cfg)
	defer chk.Close(ctx)
	var cnt, max, last int
	if err := chk.QueryRow(ctx, `SELECT count(*), max(n), (SELECT last_value FROM ticket_counters) FROM numbers`).Scan(&cnt, &max, &last); err != nil {
		t.Fatal(err)
	}
	if cnt != workers-workers/5 || max != cnt || last != cnt {
		t.Fatalf("nomor bercelah/duplikat: count=%d max=%d last=%d", cnt, max, last)
	}
}
