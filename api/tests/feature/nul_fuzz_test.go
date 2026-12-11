package feature_test

import (
	"strings"
	"testing"

	"app/tests"
)

// T2: byte NUL di input teks mana pun ditolak di tepi API (422 validation.invalid_characters), tidak pernah 5xx.
func TestInput_NULRejectedEverywhere(t *testing.T) {
	c := tests.New(t)
	w := newWorld(t, c)
	tk := newTicket(t, w.a, nil)
	id := tk.Ticket.ID
	cm := w.ag.PostJSON("/api/tickets/"+id+"/comments", map[string]any{"body": "x"}).AssertCreated().JSON[struct {
		Comment struct {
			ID string `json:"id"`
		} `json:"comment"`
	}]().Comment.ID
	can := w.ag.PostJSON("/api/canned-responses", map[string]any{"title": "c", "body_id": "x"}).AssertCreated().JSON[struct {
		ID string `json:"id"`
	}]().ID
	view := w.ag.PostJSON("/api/saved-views", map[string]any{"name": "v"}).AssertCreated().JSON[struct {
		ID string `json:"id"`
	}]().ID
	nul := "a\x00b"
	type rt struct {
		cl           *testClient
		method, path string
		body         map[string]any
	}
	T := "/api/tickets/" + id
	rts := []rt{
		{w.a, "POST", "/api/tickets", map[string]any{"type": "incident", "title": nul, "description": "d", "impact": 1, "urgency": 1}},
		{w.a, "POST", "/api/tickets", map[string]any{"type": "incident", "title": "t", "description": nul, "impact": 1, "urgency": 1}},
		{w.a, "POST", "/api/tickets", map[string]any{"type": "incident", "title": "t", "description": "d", "impact": 1, "urgency": 1, "location": nul}},
		{w.ag, "PATCH", T, map[string]any{"title": nul}},
		{w.ag, "PATCH", T, map[string]any{"tags": []string{nul}}},
		{w.ag, "PATCH", T, map[string]any{"priority": 1, "priority_reason": nul}},
		{w.ag, "POST", T + "/status", map[string]any{"status": "open", "note": nul}},
		{w.ag, "POST", T + "/assign", map[string]any{"assignee_id": nul}},
		{w.a, "POST", T + "/cancel", map[string]any{"reason": nul}},
		{w.a, "POST", T + "/comments", map[string]any{"body": nul}},
		{w.a, "PATCH", "/api/comments/" + cm, map[string]any{"body": nul}},
		{w.ad, "POST", "/api/comments/" + cm + "/retract", map[string]any{"reason": nul}},
		{w.ag, "POST", T + "/watchers", map[string]any{"email": nul}},
		{w.a, "POST", T + "/watchers", map[string]any{"email": nul}},
		{w.ag, "POST", T + "/links", map[string]any{"type": nul, "target_id": nul}},
		{w.ag, "POST", T + "/time", map[string]any{"minutes": 5, "note": nul}},
		{w.ag, "POST", "/api/tickets/bulk", map[string]any{"ticket_ids": []string{id}, "action": "add_tag", "tag": nul}},
		{w.ad, "POST", "/api/admin/categories", map[string]any{"name_id": nul, "name_en": "x"}},
		{w.ag, "POST", "/api/canned-responses", map[string]any{"title": nul, "body_id": "x"}},
		{w.ag, "PATCH", "/api/canned-responses/" + can, map[string]any{"body_en": nul}},
		{w.ag, "POST", "/api/canned-responses/" + can + "/render", map[string]any{"ticket_id": id, "locale": nul}},
		{w.a, "POST", "/api/saved-views", map[string]any{"name": nul}},
		{w.a, "POST", "/api/saved-views", map[string]any{"name": "n", "filters": map[string]any{"q": nul}}},
		{w.ag, "PATCH", "/api/saved-views/" + view, map[string]any{"name": nul}},
		{w.a, "PATCH", "/api/me", map[string]any{"phone": nul}},
		{w.ad, "POST", "/api/admin/users", map[string]any{"email": "z@kantor.id", "name": nul, "role": "agent"}},
		{w.ad, "POST", "/api/admin/users/import", map[string]any{"csv": "email,name\nx@y.id," + nul}},
		{c.NewBrowser(), "POST", "/api/auth/login", map[string]any{"email": nul, "password": nul}},
		{c.NewBrowser(), "POST", "/api/auth/forgot-password", map[string]any{"email": nul}},
	}
	for _, r := range rts {
		res := callT(r.cl, r.method, r.path, r.body)
		if res.Status >= 500 {
			t.Fatalf("%s %s -> %d", r.method, r.path, res.Status)
		}
		res.AssertStatus(422).AssertJSONPath("error.code", "validation.invalid_characters")
	}
	// Query string / path.
	for _, p := range []string{"/api/tickets?q=%00", "/api/tickets?q=a%00b", "/api/tickets?status=%00", "/api/tickets?%00=1", "/api/tags?q=%00",
		"/api/directory/staff?q=%00", "/api/directory/users?q=ab%00", "/api/reports/time?from=%00", "/api/admin/users?q=%00", "/api/admin/audit-logs?action=%00"} {
		cl := w.ad
		res := cl.GetJSON(p)
		if res.Status >= 500 {
			t.Fatalf("GET %s -> %d", p, res.Status)
		}
		res.AssertStatus(422).AssertJSONPath("error.code", "validation.invalid_characters")
	}
	w.ag.GetJSON("/api/tickets/%00").AssertStatus(422)
	// Backslash literal sebelum "u0000" bukan NUL.
	w.a.PostJSON(T+"/comments", map[string]any{"body": `C:\u0000 literal`}).AssertCreated()
	// Form-urlencoded dan JSON mentah.
	if r := c.NewBrowser().PostJSON("/api/auth/login", nil); r.Status >= 500 {
		t.Fatal("login tanpa body")
	}
}

// Fuzz ringan: tipe salah, unicode ekstrem, string 1 MB -> tidak ada 5xx.
func TestInput_FuzzNo5xx(t *testing.T) {
	c := tests.New(t)
	w := newWorld(t, c)
	tk := newTicket(t, w.a, nil)
	T := "/api/tickets/" + tk.Ticket.ID
	big := strings.Repeat("x", 1<<20)
	weird := []any{123, true, nil, []any{"a"}, map[string]any{"a": 1}, 1.5, -1, 1e12, "\U0001F600\u202e\u200b\ufeff\ufffd", "'; DROP TABLE tickets;--", strings.Repeat("é", 5000), big}
	fields := []string{"title", "description", "type", "category_id", "impact", "urgency", "location", "tags", "priority", "priority_reason",
		"status", "pending_reason", "assignee_id", "team_id", "body", "kind", "mentions", "minutes", "note", "spent_on", "target_id", "user_id", "email",
		"name", "filters", "sort", "dir", "shared", "ticket_ids", "action", "matrix", "reason", "locale", "ticket_id"}
	type target struct {
		cl           *testClient
		method, path string
	}
	targets := []target{
		{w.ag, "POST", "/api/tickets"}, {w.ag, "PATCH", T}, {w.ag, "POST", T + "/status"}, {w.ld, "POST", T + "/assign"},
		{w.ag, "POST", T + "/comments"}, {w.ag, "POST", T + "/watchers"}, {w.a, "POST", T + "/watchers"}, {w.ag, "POST", T + "/links"},
		{w.ag, "POST", T + "/time"}, {w.ag, "POST", "/api/tickets/bulk"}, {w.ag, "POST", "/api/canned-responses"},
		{w.ag, "POST", "/api/saved-views"}, {w.ad, "PUT", "/api/admin/settings/priority-matrix"}, {w.ad, "POST", "/api/admin/categories"},
		{w.ag, "POST", T + "/merge"}, {w.a, "POST", T + "/cancel"},
	}
	for _, tg := range targets {
		for _, f := range fields {
			for _, v := range weird {
				res := callT(tg.cl, tg.method, tg.path, map[string]any{f: v})
				if res.Status >= 500 {
					t.Fatalf("%s %s field=%s -> %d", tg.method, tg.path, f, res.Status)
				}
			}
		}
	}
	// Query aneh.
	for _, q := range []string{"q=" + strings.Repeat("a", 100000), "q=%F0%9F%98%80%E2%80%AE", "q=%27%22%5C", "page=-1&per_page=99999999", "page=abc", "sort=title%27", "cursor=" + strings.Repeat("A", 5000)} {
		if res := w.ag.GetJSON("/api/tickets?" + q); res.Status >= 500 {
			t.Fatalf("GET ?%s -> %d", q[:min(len(q), 40)], res.Status)
		}
	}
	// Body bukan JSON / array / kosong.
	for _, raw := range []any{"bukan json", []any{1, 2}, "", 42} {
		if res := callT(w.ag, "POST", "/api/tickets", map[string]any{"x": raw}); res.Status >= 500 {
			t.Fatal("5xx")
		}
	}
}

// R2.
func TestF04_TimeEntryDateBounds(t *testing.T) {
	c := tests.New(t)
	w := newWorld(t, c)
	tk := newTicket(t, w.a, nil)
	p := "/api/tickets/" + tk.Ticket.ID + "/time"
	w.ag.PostJSON(p, map[string]any{"minutes": 5, "spent_on": "2999-01-01"}).AssertStatus(422).AssertJSONPath("error.fields.spent_on", "invalid")
	w.ag.PostJSON(p, map[string]any{"minutes": 5, "spent_on": "2001-01-01"}).AssertStatus(422)
	w.ag.PostJSON(p, map[string]any{"minutes": 1441}).AssertStatus(422)
	w.ag.PostJSON(p, map[string]any{"minutes": 5, "spent_on": "2026-02-30"}).AssertStatus(422)
	w.ag.PostJSON(p, map[string]any{"minutes": 5}).AssertCreated()
}
