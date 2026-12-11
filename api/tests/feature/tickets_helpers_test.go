package feature_test

import (
	"encoding/json"
	"strings"
	"testing"

	"github.com/google/uuid"
	"go.laravel.com/db"
	"go.laravel.com/laraveltest"
	"go.laravel.com/webtest"

	"app/database/factories"
	"app/models"
)

type tkBody struct {
	Ticket struct {
		ID       string `json:"id"`
		Number   string `json:"number"`
		Status   string `json:"status"`
		Priority int    `json:"priority"`
	} `json:"ticket"`
}

func mkTeam(t *testing.T, c *laraveltest.Client, name string, members ...models.User) string {
	t.Helper()
	id := uuid.Must(uuid.NewV7()).String()
	if _, err := db.Exec(c.Context(), `INSERT INTO teams (id, name) VALUES (?::uuid, ?)`, id, name+"-"+id[:8]); err != nil {
		t.Fatal(err)
	}
	for _, m := range members {
		if _, err := db.Exec(c.Context(), `INSERT INTO team_members (team_id, user_id) VALUES (?::uuid, ?::uuid)`, id, m.ID.String()); err != nil {
			t.Fatal(err)
		}
	}
	return id
}

func setTeam(t *testing.T, c *laraveltest.Client, ticketID, teamID string) {
	t.Helper()
	if _, err := db.Exec(c.Context(), `UPDATE tickets SET team_id = ?::uuid WHERE id = ?::uuid`, teamID, ticketID); err != nil {
		t.Fatal(err)
	}
}

func newTicket(t *testing.T, cl *laraveltest.Client, extra map[string]any) tkBody {
	t.Helper()
	body := map[string]any{"type": "incident", "title": "Wi-Fi lantai 3 mati", "description": "Sejak pagi **tidak bisa** konek.", "impact": 2, "urgency": 2}
	for k, v := range extra {
		body[k] = v
	}
	return cl.PostJSON("/api/tickets", body).AssertCreated().JSON[tkBody]()
}

// dump mengubah respons menjadi teks JSON untuk pengecekan "tidak ada kebocoran".
func dump(v any) string {
	b, _ := json.Marshal(v)
	return string(b)
}

func contains(s, sub string) bool { return strings.Contains(s, sub) }

type world struct {
	c                          *laraveltest.Client
	admin, lead, agent, agent2 models.User
	empA, empB, empC           models.User
	team1, team2               string
	a, b, ag, ag2, ld, ad      *laraveltest.Client // klien per pengguna
}

func newWorld(t *testing.T, c *laraveltest.Client) *world {
	w := &world{c: c}
	w.admin = c.Create(factories.User, factories.Admin)
	w.lead = c.Create(factories.User, factories.TeamLead)
	w.agent = c.Create(factories.User, factories.Agent)
	w.agent2 = c.Create(factories.User, factories.Agent)
	w.empA, w.empB, w.empC = c.Create(factories.User), c.Create(factories.User), c.Create(factories.User)
	w.team1 = mkTeam(t, c, "T1", w.agent, w.lead)
	w.team2 = mkTeam(t, c, "T2", w.agent2)
	if _, err := db.Exec(c.Context(), `UPDATE teams SET lead_id = ?::uuid WHERE id = ?::uuid`, w.lead.ID.String(), w.team1); err != nil {
		t.Fatal(err)
	}
	w.a, w.b = as(c.NewBrowser(), w.empA), as(c.NewBrowser(), w.empB)
	w.ag, w.ag2 = as(c.NewBrowser(), w.agent), as(c.NewBrowser(), w.agent2)
	w.ld, w.ad = as(c.NewBrowser(), w.lead), as(c.NewBrowser(), w.admin)
	return w
}

type testClient = laraveltest.Client
type testResp = webtest.Response

func callT(cl *laraveltest.Client, method, path string, body map[string]any) *webtest.Response {
	switch method {
	case "POST":
		return cl.PostJSON(path, body)
	case "PATCH":
		return cl.PatchJSON(path, body)
	case "PUT":
		return cl.PutJSON(path, body)
	case "DELETE":
		return cl.DeleteJSON(path, body)
	}
	return cl.GetJSON(path)
}
