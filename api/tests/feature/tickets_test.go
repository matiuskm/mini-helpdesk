package feature_test

import (
	"regexp"
	"strings"
	"testing"
	"time"

	"go.laravel.com/db"
	"go.laravel.com/laraveltest"
	"go.laravel.com/webtest"

	"app/tests"
)

type listBody struct {
	Data []struct {
		ID     string `json:"id"`
		Number string `json:"number"`
		Title  string `json:"title"`
	} `json:"data"`
	Meta struct {
		Total      int64   `json:"total"`
		NextCursor *string `json:"next_cursor"`
	} `json:"meta"`
}

// TC-F03-01 + matriks prioritas PRD (9 sel) + nomor unik + SLA terpasang.
func TestF03_PriorityMatrixNumberAndSLA(t *testing.T) {
	c := tests.New(t)
	w := newWorld(t, c)
	want := [3][3]int{{1, 2, 3}, {2, 3, 4}, {3, 4, 4}}
	seen := map[string]bool{}
	numRe := regexp.MustCompile(`^HD-\d{4}-\d{6}$`)
	for i := 1; i <= 3; i++ {
		for u := 1; u <= 3; u++ {
			tk := newTicket(t, w.a, map[string]any{"impact": i, "urgency": u})
			if tk.Ticket.Priority != want[i-1][u-1] {
				t.Fatalf("impact %d urgency %d -> P%d, harus P%d", i, u, tk.Ticket.Priority, want[i-1][u-1])
			}
			if !numRe.MatchString(tk.Ticket.Number) || seen[tk.Ticket.Number] {
				t.Fatalf("nomor tidak valid/duplikat: %s", tk.Ticket.Number)
			}
			seen[tk.Ticket.Number] = true
			pr, err := db.SelectOne[int](c.Context(), `SELECT p.priority FROM tickets t JOIN sla_policies p ON p.id = t.sla_policy_id WHERE t.id = ?::uuid`, tk.Ticket.ID)
			if err != nil || pr != tk.Ticket.Priority {
				t.Fatalf("sla_policy_id tidak terpasang sesuai prioritas: %v %d", err, pr)
			}
		}
	}
	// Nomor berurutan tanpa celah.
	n, _ := db.SelectOne[int](c.Context(), `SELECT last_value FROM ticket_counters ORDER BY year DESC LIMIT 1`)
	if n != 9 {
		t.Fatalf("counter %d, harus 9", n)
	}
	// Validasi.
	w.a.PostJSON("/api/tickets", map[string]any{"type": "x", "title": "", "description": "", "impact": 9, "urgency": 0}).AssertStatus(422).
		AssertJSONPath("error.fields.title", "required").AssertJSONPath("error.fields.impact", "invalid")
	w.a.PostJSON("/api/tickets", map[string]any{"type": "incident", "title": "x", "description": "y", "impact": 1, "urgency": 1, "priority": 1}).
		AssertStatus(422).AssertJSONPath("error.fields.priority", "forbidden")
}

// Penomoran: UPSERT atomik pada koneksi terpisah (tes ini memakai DB sementara sendiri karena tes feature berjalan
// dalam satu transaksi per klien). 40 goroutine -> 40 nomor unik tanpa celah.
func TestF03_NumberCounterConcurrent(t *testing.T) { runCounterConcurrency(t) }

// TC-F03-02 dan IDOR dasar.
func TestF03_EmployeeCannotOpenOthersTicket(t *testing.T) {
	c := tests.New(t)
	w := newWorld(t, c)
	tk := newTicket(t, w.a, nil)
	w.b.GetJSON("/api/tickets/" + tk.Ticket.ID).AssertStatus(404).AssertJSONPath("error.code", "not_found")
	w.a.GetJSON("/api/tickets/" + tk.Ticket.ID).AssertOK()
	// Daftar: B tidak melihat tiket A.
	l := w.b.GetJSON("/api/tickets").AssertOK().JSON[listBody]()
	if len(l.Data) != 0 {
		t.Fatalf("B melihat %d tiket", len(l.Data))
	}
	w.b.GetJSON("/api/tickets/" + uuidZero).AssertStatus(404)
	w.b.GetJSON("/api/tickets/bukan-uuid").AssertStatus(404)
}

const uuidZero = "00000000-0000-0000-0000-000000000000"

// TC-F03-03
func TestF03_ReopenWindow(t *testing.T) {
	c := tests.New(t)
	w := newWorld(t, c)
	old := newTicket(t, w.a, nil)
	fresh := newTicket(t, w.a, nil)
	for id, days := range map[string]int{old.Ticket.ID: 8, fresh.Ticket.ID: 6} {
		if _, err := db.Exec(c.Context(), `UPDATE tickets SET status = 'resolved', resolved_at = now() - make_interval(days => ?) WHERE id = ?::uuid`, days, id); err != nil {
			t.Fatal(err)
		}
	}
	w.a.PostJSON("/api/tickets/"+old.Ticket.ID+"/reopen", nil).AssertStatus(409).AssertJSONPath("error.code", "ticket.reopen_window_expired")
	w.a.PostJSON("/api/tickets/"+fresh.Ticket.ID+"/reopen", nil).AssertOK().AssertJSONPath("ticket.status", "open")
	// Closed 3 hari lalu juga boleh.
	if _, err := db.Exec(c.Context(), `UPDATE tickets SET status = 'closed', closed_at = now() - interval '3 days' WHERE id = ?::uuid`, old.Ticket.ID); err != nil {
		t.Fatal(err)
	}
	w.a.PostJSON("/api/tickets/"+old.Ticket.ID+"/reopen", nil).AssertOK()
	// Employee lain: 404.
	w.b.PostJSON("/api/tickets/"+old.Ticket.ID+"/reopen", nil).AssertStatus(404)
}

// TC-F03-04
func TestF03_MergeDuplicate(t *testing.T) {
	c := tests.New(t)
	w := newWorld(t, c)
	parent := newTicket(t, w.a, map[string]any{"title": "VPN gagal"})
	dup := newTicket(t, w.b, map[string]any{"title": "VPN tidak bisa login"})
	w.b.PostJSON("/api/tickets/"+dup.Ticket.ID+"/comments", map[string]any{"body": "Masih gagal juga"}).AssertCreated()
	w.ad.PostJSON("/api/tickets/"+dup.Ticket.ID+"/comments", map[string]any{"kind": "internal", "body": "catatan agent"}).AssertCreated()
	w.b.PostJSON("/api/tickets/"+dup.Ticket.ID+"/merge", map[string]any{"target_id": parent.Ticket.ID}).AssertForbidden()
	w.ad.PostJSON("/api/tickets/"+dup.Ticket.ID+"/merge", map[string]any{"target_id": parent.Ticket.ID}).AssertOK().AssertJSONPath("ticket.status", "closed")
	cm := w.ad.GetJSON("/api/tickets/" + parent.Ticket.ID + "/comments").AssertOK().JSON[struct {
		Data []struct {
			Body string `json:"body"`
		} `json:"data"`
	}]()
	if len(cm.Data) != 2 {
		t.Fatalf("komentar di induk %d, harus 2", len(cm.Data))
	}
	if n, _ := db.SelectOne[int](c.Context(), `SELECT count(*) FROM comments WHERE ticket_id = ?::uuid`, dup.Ticket.ID); n != 0 {
		t.Fatalf("komentar masih di anak: %d", n)
	}
	lk := w.ad.GetJSON("/api/tickets/" + dup.Ticket.ID + "/links").AssertOK().JSON[struct {
		Data []struct {
			Type   string `json:"type"`
			Ticket struct {
				Number string `json:"number"`
			} `json:"ticket"`
		} `json:"data"`
	}]()
	if len(lk.Data) != 1 || lk.Data[0].Type != "duplicate_of" || lk.Data[0].Ticket.Number != parent.Ticket.Number {
		t.Fatalf("tautan: %+v", lk.Data)
	}
	c.AssertDatabaseHas("audit_logs", db.Values{"action": "ticket.merged"})
	// Tidak bisa merge ulang / ke diri sendiri.
	w.ad.PostJSON("/api/tickets/"+dup.Ticket.ID+"/merge", map[string]any{"target_id": parent.Ticket.ID}).AssertStatus(409)
	w.ad.PostJSON("/api/tickets/"+parent.Ticket.ID+"/merge", map[string]any{"target_id": parent.Ticket.ID}).AssertStatus(409)
	// Pemohon anak kini watcher induk.
	w.b.GetJSON("/api/tickets/" + parent.Ticket.ID).AssertOK()
}

// TC-F03-05
func TestF03_BulkLimit(t *testing.T) {
	c := tests.New(t)
	w := newWorld(t, c)
	ids := make([]string, 150)
	for i := range ids {
		ids[i] = uuidZero
	}
	w.ag.PostJSON("/api/tickets/bulk", map[string]any{"ticket_ids": ids, "action": "add_tag", "tag": "vpn"}).AssertStatus(422).AssertJSONPath("error.code", "bulk.too_many")
	w.a.PostJSON("/api/tickets/bulk", map[string]any{"ticket_ids": []string{uuidZero}, "action": "add_tag", "tag": "x"}).AssertForbidden()

	t1, t2 := newTicket(t, w.a, nil), newTicket(t, w.a, nil)
	setTeam(t, c, t2.Ticket.ID, w.team2) // tidak terlihat oleh agent (tim 1)
	res := w.ag.PostJSON("/api/tickets/bulk", map[string]any{"ticket_ids": []string{t1.Ticket.ID, t2.Ticket.ID}, "action": "add_tag", "tag": "VPN"}).AssertOK().JSON[struct {
		Succeeded int `json:"succeeded"`
		Failed    int `json:"failed"`
		Results   []struct {
			ID    string `json:"id"`
			OK    bool   `json:"ok"`
			Error string `json:"error"`
		} `json:"results"`
	}]()
	if res.Succeeded != 1 || res.Failed != 1 || res.Results[1].Error != "not_found" {
		t.Fatalf("hasil bulk: %+v", res)
	}
	// Bulk status + prioritas.
	w.ag.PostJSON("/api/tickets/bulk", map[string]any{"ticket_ids": []string{t1.Ticket.ID}, "action": "status", "status": "open"}).AssertOK().AssertJSONPath("succeeded", float64(1))
	w.ag.PostJSON("/api/tickets/bulk", map[string]any{"ticket_ids": []string{t1.Ticket.ID}, "action": "priority", "priority": 1}).AssertOK().AssertJSONPath("failed", float64(1)) // alasan wajib
	w.ag.PostJSON("/api/tickets/bulk", map[string]any{"ticket_ids": []string{t1.Ticket.ID}, "action": "priority", "priority": 1, "reason": "CEO terdampak"}).AssertOK().AssertJSONPath("succeeded", float64(1))
}

// TC-F04-01
func TestF04_InternalNotesNeverReachEmployee(t *testing.T) {
	c := tests.New(t)
	w := newWorld(t, c)
	tk := newTicket(t, w.a, map[string]any{"title": "Printer macet"})
	id := tk.Ticket.ID
	w.ag.PostJSON("/api/tickets/"+id+"/comments", map[string]any{"kind": "internal", "body": "RAHASIA-INTERNAL-XYZ cek toner"}).AssertCreated()
	w.ag.PostJSON("/api/tickets/"+id+"/comments", map[string]any{"kind": "public", "body": "Kami cek besok"}).AssertCreated()
	w.ag.PostJSON("/api/tickets/"+id+"/watchers", map[string]any{"user_id": w.agent2.ID.String()}).AssertCreated()
	w.ag.PostJSON("/api/tickets/"+id+"/watchers", map[string]any{"user_id": w.empC.ID.String()}).AssertCreated()
	w.ag.PatchJSON("/api/tickets/"+id, map[string]any{"tags": []string{"printer"}, "priority": 1, "priority_reason": "RAHASIA-ALASAN"}).AssertOK()

	for _, p := range []string{"", "/comments", "/timeline", "/watchers", "/links"} {
		b := dump(w.a.GetJSON("/api/tickets/" + id + p).AssertOK().JSON[map[string]any]())
		for _, leak := range []string{"RAHASIA-INTERNAL", "RAHASIA-ALASAN", w.agent2.Email, "\"internal\"", "total_minutes", "sla_policy_id", "printer\""} {
			if contains(b, leak) {
				t.Fatalf("GET %s membocorkan %q: %s", p, leak, b)
			}
		}
	}
	cm := w.a.GetJSON("/api/tickets/" + id + "/comments").AssertOK().JSON[struct {
		Data []struct {
			Kind string `json:"kind"`
		} `json:"data"`
	}]()
	if len(cm.Data) != 1 || cm.Data[0].Kind != "public" {
		t.Fatalf("employee melihat %+v", cm.Data)
	}
	// Watcher non-staf terlihat, staf tidak.
	wl := dump(w.a.GetJSON("/api/tickets/" + id + "/watchers").AssertOK().JSON[map[string]any]())
	if !contains(wl, w.empC.Name) || contains(wl, w.agent2.Name) {
		t.Fatalf("watchers: %s", wl)
	}
	// Agent melihat semuanya.
	if b := dump(w.ag.GetJSON("/api/tickets/" + id + "/comments").AssertOK().JSON[map[string]any]()); !contains(b, "RAHASIA-INTERNAL") {
		t.Fatal("agent harus melihat catatan internal")
	}
	// Employee tidak bisa menulis catatan internal.
	w.a.PostJSON("/api/tickets/"+id+"/comments", map[string]any{"kind": "internal", "body": "x"}).AssertForbidden()
	// Pencarian: Employee tidak menemukan lewat teks internal, agent menemukan.
	if l := w.a.GetJSON("/api/tickets?q=RAHASIA-INTERNAL-XYZ").AssertOK().JSON[listBody](); len(l.Data) != 0 {
		t.Fatal("employee mencari catatan internal")
	}
	if l := w.ag.GetJSON("/api/tickets?q=RAHASIA").AssertOK().JSON[listBody](); len(l.Data) != 1 {
		t.Fatalf("agent harus menemukan lewat catatan internal, dapat %d", len(l.Data))
	}
	// Employee tidak melihat tag/tim di daftar.
	if b := dump(w.a.GetJSON("/api/tickets").AssertOK().JSON[map[string]any]()); contains(b, "\"tags\"") || contains(b, "\"team\"") {
		t.Fatalf("daftar employee: %s", b)
	}
}

// TC-F04-02
func TestF04_XSSIsSanitized(t *testing.T) {
	c := tests.New(t)
	w := newWorld(t, c)
	payload := "<script>alert(1)</script> <img src=x onerror=alert(2)> [x](javascript:alert(3)) [y](data:text/html;base64,AAA) [ok](https://contoh.id)"
	tk := newTicket(t, w.a, map[string]any{"description": payload})
	cm := w.a.PostJSON("/api/tickets/"+tk.Ticket.ID+"/comments", map[string]any{"body": payload}).AssertCreated().JSON[struct {
		Comment struct {
			BodyHTML string `json:"body_html"`
		} `json:"comment"`
	}]()
	d := w.a.GetJSON("/api/tickets/" + tk.Ticket.ID).AssertOK().JSON[struct {
		Ticket struct {
			DescriptionHTML string `json:"description_html"`
		} `json:"ticket"`
	}]()
	for _, h := range []string{cm.Comment.BodyHTML, d.Ticket.DescriptionHTML} {
		l := strings.ToLower(h)
		for _, bad := range []string{"<script", "<img", "javascript:", "data:text", "onerror=alert(2)>"} {
			if strings.Contains(l, bad) {
				t.Fatalf("HTML tidak aman (%q): %s", bad, h)
			}
		}
		if !contains(h, `href="https://contoh.id"`) || !contains(h, `rel="noopener noreferrer"`) {
			t.Fatalf("tautan sah hilang / tanpa rel: %s", h)
		}
	}
}

// TC-F04-03
func TestF04_EditWindowAndRevisions(t *testing.T) {
	c := tests.New(t)
	w := newWorld(t, c)
	tk := newTicket(t, w.a, nil)
	id := tk.Ticket.ID
	mk := func() string {
		return w.a.PostJSON("/api/tickets/"+id+"/comments", map[string]any{"body": "asli"}).AssertCreated().JSON[struct {
			Comment struct {
				ID string `json:"id"`
			} `json:"comment"`
		}]().Comment.ID
	}
	c1 := mk()
	w.b.PatchJSON("/api/comments/"+c1, map[string]any{"body": "x"}).AssertStatus(404)
	w.ag.PatchJSON("/api/comments/"+c1, map[string]any{"body": "x"}).AssertStatus(403).AssertJSONPath("error.code", "comment.not_author")
	w.a.Travel(4 * time.Minute)
	w.a.PatchJSON("/api/comments/"+c1, map[string]any{"body": "revisi 1"}).AssertOK().AssertJSONPath("comment.body", "revisi 1")
	w.a.PatchJSON("/api/comments/"+c1, map[string]any{"body": "revisi 2"}).AssertOK()
	revs := w.a.GetJSON("/api/comments/" + c1 + "/revisions").AssertOK().JSON[struct {
		Data []struct {
			Revision int    `json:"revision"`
			Body     string `json:"body"`
		} `json:"data"`
	}]()
	if len(revs.Data) != 2 || revs.Data[0].Body != "asli" || revs.Data[1].Body != "revisi 1" {
		t.Fatalf("revisi: %+v", revs.Data)
	}
	w.a.Travel(2 * time.Minute) // total 6 menit
	w.a.PatchJSON("/api/comments/"+c1, map[string]any{"body": "terlambat"}).AssertStatus(409).AssertJSONPath("error.code", "comment.edit_window_expired")
	// Tidak ada rute DELETE komentar.
	w.a.DeleteJSON("/api/comments/"+c1, nil).AssertStatus(405)
}

func TestF04_RetractByAdminOnly(t *testing.T) {
	c := tests.New(t)
	w := newWorld(t, c)
	tk := newTicket(t, w.a, nil)
	cid := w.ag.PostJSON("/api/tickets/"+tk.Ticket.ID+"/comments", map[string]any{"body": "salah kirim data pribadi"}).AssertCreated().JSON[struct {
		Comment struct {
			ID string `json:"id"`
		} `json:"comment"`
	}]().Comment.ID
	w.ag.PostJSON("/api/comments/"+cid+"/retract", map[string]any{"reason": "x"}).AssertForbidden()
	w.ad.PostJSON("/api/comments/"+cid+"/retract", map[string]any{}).AssertStatus(422)
	w.ad.PostJSON("/api/comments/"+cid+"/retract", map[string]any{"reason": "data pribadi"}).AssertOK().AssertJSONPath("comment.retracted", true)
	c.AssertDatabaseHas("audit_logs", db.Values{"action": "comment.retracted"})
	c.AssertDatabaseHas("comments", db.Values{"id": cid}) // soft: baris tetap ada
	b := dump(w.a.GetJSON("/api/tickets/" + tk.Ticket.ID + "/comments").AssertOK().JSON[map[string]any]())
	if contains(b, "salah kirim") {
		t.Fatalf("komentar ditarik masih terlihat Employee: %s", b)
	}
	w.ad.PostJSON("/api/comments/"+cid+"/retract", map[string]any{"reason": "lagi"}).AssertStatus(409)
}

func TestF03_StatusMachine(t *testing.T) {
	c := tests.New(t)
	w := newWorld(t, c)
	tk := newTicket(t, w.a, nil)
	id := tk.Ticket.ID
	st := func(cl *laraveltest.Client, s string, extra map[string]any) *webtest.Response {
		b := map[string]any{"status": s}
		for k, v := range extra {
			b[k] = v
		}
		return cl.PostJSON("/api/tickets/"+id+"/status", b)
	}
	st(w.ag, "resolved", nil).AssertStatus(409).AssertJSONPath("error.code", "ticket.invalid_transition") // new -> resolved
	st(w.a, "open", nil).AssertForbidden()
	st(w.ag, "open", nil).AssertOK()
	st(w.ag, "pending", nil).AssertStatus(422).AssertJSONPath("error.fields.pending_reason", "required")
	st(w.ag, "pending", map[string]any{"pending_reason": "requester"}).AssertOK().AssertJSONPath("ticket.status", "pending")
	// Balasan pemohon melanjutkan tiket.
	w.a.PostJSON("/api/tickets/"+id+"/comments", map[string]any{"body": "sudah saya coba"}).AssertCreated()
	w.a.GetJSON("/api/tickets/" + id).AssertOK().AssertJSONPath("ticket.status", "open")
	st(w.ag, "pending", map[string]any{"pending_reason": "third_party"}).AssertOK()
	st(w.ag, "closed", nil).AssertStatus(409)
	st(w.ag, "in_progress", nil).AssertOK().AssertJSONPath("ticket.status", "open") // alias
	st(w.ag, "resolved", nil).AssertOK()
	st(w.b, "closed", nil).AssertStatus(404)
	st(w.a, "closed", nil).AssertOK().AssertJSONPath("ticket.status", "closed")
	st(w.ag, "open", nil).AssertOK() // closed baru (< 7 hari) boleh dibuka lagi
}
