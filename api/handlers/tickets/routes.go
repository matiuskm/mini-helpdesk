package tickets

import (
	"go.laravel.com/auth"
	"go.laravel.com/routing"

	"app/internal/guard"
)

// RegisterTicketRoutes mendaftarkan rute F-03/F-04. Dipanggil dari routes/web.go dengan satu baris.
// Semua rute di grup sesi (cookie + CSRF); otorisasi per-resource dicek di backend (404 untuk resource
// yang tidak terlihat), role dicek di dalam handler/service.
func RegisterTicketRoutes(api *routing.Router, mustChangeOK guard.Active) {
	api.Middleware(auth.Authenticate{}, mustChangeOK).Group(func(a *routing.Router) {
		a.Get("/ticket-config", TicketConfig)
		a.Get("/tickets", ListTickets)
		a.Post("/tickets", CreateTicket)
		a.Post("/tickets/bulk", BulkTickets)
		a.Get("/tickets/{id}", GetTicket)
		a.Patch("/tickets/{id}", UpdateTicket)
		a.Post("/tickets/{id}/status", SetStatus)
		a.Post("/tickets/{id}/assign", AssignTicket)
		a.Post("/tickets/{id}/cancel", CancelTicket)
		a.Post("/tickets/{id}/reopen", ReopenTicket)
		a.Post("/tickets/{id}/merge", MergeTicket)
		a.Get("/tickets/{id}/timeline", Timeline)

		a.Get("/tickets/{id}/comments", ListComments)
		a.Post("/tickets/{id}/comments", AddComment)
		a.Patch("/comments/{id}", EditComment)
		a.Get("/comments/{id}/revisions", ListRevisions)
		a.Post("/comments/{id}/retract", RetractComment)

		a.Get("/tickets/{id}/watchers", ListWatchers)
		a.Post("/tickets/{id}/watchers", AddWatcher)
		a.Delete("/tickets/{id}/watchers/{user_id}", RemoveWatcher)

		a.Get("/tickets/{id}/links", ListLinks)
		a.Post("/tickets/{id}/links", AddLink)
		a.Delete("/tickets/{id}/links/{link_id}", RemoveLink)

		a.Get("/tickets/{id}/time", ListTime)
		a.Post("/tickets/{id}/time", AddTime)
		a.Patch("/time-entries/{id}", UpdateTime)
		a.Delete("/time-entries/{id}", DeleteTime)
		a.Post("/tickets/{id}/timer/start", StartTimer)
		a.Get("/timer", GetTimer)
		a.Post("/timer/stop", StopTimer)
		a.Get("/reports/time", TimeReport)

		a.Get("/directory/staff", ListDirectoryStaff)
		a.Get("/directory/teams", ListDirectoryTeams)
		a.Get("/directory/users", ListDirectoryUsers)

		a.Get("/categories", ListCategories)
		a.Get("/tags", ListTags)

		a.Get("/canned-responses", ListCanned)
		a.Post("/canned-responses", CreateCanned)
		a.Patch("/canned-responses/{id}", UpdateCanned)
		a.Delete("/canned-responses/{id}", DeleteCanned)
		a.Post("/canned-responses/{id}/render", RenderCanned)

		a.Get("/saved-views", ListViews)
		a.Post("/saved-views", CreateView)
		a.Patch("/saved-views/{id}", UpdateView)
		a.Delete("/saved-views/{id}", DeleteView)
	})

	api.Middleware(auth.Authenticate{}, mustChangeOK, guard.Admin()).Prefix("/admin").Group(func(a *routing.Router) {
		a.Post("/categories", CreateCategory)
		a.Patch("/categories/{id}", UpdateCategory)
		a.Get("/settings/priority-matrix", GetPriorityMatrix)
		a.Put("/settings/priority-matrix", PutPriorityMatrix)
	})
}
