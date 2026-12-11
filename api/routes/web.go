package routes

import (
	"net/http"

	"go.laravel.com/auth"
	"go.laravel.com/config"
	"go.laravel.com/routing"
	"go.laravel.com/web"

	"app/handlers/admin"
	"app/handlers/authh"
	tickethandlers "app/handlers/tickets"
	"app/internal/guard"
)

// Web mendaftarkan seluruh API. Semua endpoint yang memakai sesi harus berada di grup `web`
// (cookie sesi + CSRF, keputusan D-16), dengan awalan /api agar satu origin lewat proxy.
func Web(route *routing.Router, cfg *config.Config) {
	api := route.Prefix("/api").JSON()

	// --- Publik / pra-autentikasi (rate limit di dalam handler) ---
	api.Post("/auth/login", authh.Login)
	api.Post("/auth/2fa/verify", authh.Verify2FA)
	api.Post("/auth/2fa/setup", authh.Setup2FA)   // sesi pra-auth (enroll) ATAU login penuh
	api.Post("/auth/2fa/enable", authh.Enable2FA) // idem
	api.Post("/auth/logout", authh.Logout)
	api.Post("/auth/forgot-password", authh.ForgotPassword)
	api.Post("/auth/reset-password", authh.ResetPassword)

	// --- Terautentikasi ---
	mustChangeOK := guard.Active{Allow: []string{"/api/me", "/api/auth/password", "/api/auth/logout"}}
	api.Middleware(auth.Authenticate{}, mustChangeOK).Group(func(a *routing.Router) {
		a.Get("/me", authh.Me)
		a.Patch("/me", authh.UpdateProfile)

		a.Post("/auth/password", authh.ChangePassword)
		a.Post("/auth/2fa/disable", authh.Disable2FA)
		a.Post("/auth/2fa/recovery-codes", authh.RegenerateRecoveryCodes)

		a.Get("/auth/sessions", authh.ListSessions)
		a.Post("/auth/sessions/revoke", authh.RevokeSession)
		a.Post("/auth/logout-all", authh.LogoutAll)
	})

	// --- Tiket & komunikasi (P-02, F-03/F-04) ---
	tickethandlers.RegisterTicketRoutes(api, mustChangeOK)

	// --- Khusus Admin (role dicek di backend; non-Admin mendapat 403) ---
	api.Middleware(auth.Authenticate{}, mustChangeOK, guard.Admin()).Prefix("/admin").Group(func(a *routing.Router) {
		a.Get("/users", admin.ListUsers)
		a.Post("/users", admin.CreateUser)
		a.Post("/users/import", admin.ImportUsers)
		a.Get("/users/{id}", admin.GetUser)
		a.Patch("/users/{id}", admin.UpdateUser)
		a.Post("/users/{id}/deactivate", admin.Deactivate)
		a.Post("/users/{id}/activate", admin.Activate)
		a.Post("/users/{id}/reset-password", admin.ResetPassword)
		a.Post("/users/{id}/reset-2fa", admin.Reset2FA)

		a.Get("/departments", admin.ListDepartments)
		a.Post("/departments", admin.CreateDepartment)
		a.Patch("/departments/{id}", admin.UpdateDepartment)
		a.Delete("/departments/{id}", admin.DeleteDepartment)

		a.Get("/teams", admin.ListTeams)
		a.Post("/teams", admin.CreateTeam)
		a.Get("/teams/{id}", admin.GetTeam)
		a.Patch("/teams/{id}", admin.UpdateTeam)
		a.Delete("/teams/{id}", admin.DeleteTeam)
		a.Post("/teams/{id}/members", admin.SetMember)
		a.Delete("/teams/{id}/members/{user_id}", admin.RemoveMember)

		a.Get("/audit-logs", admin.ListAudit)
		a.Get("/settings/security", admin.GetSecuritySettings)
		a.Put("/settings/security", admin.PutSecuritySettings)
	})

	RegisterAttachmentRoutes(api, mustChangeOK) // F-05 lampiran aman (routes/attachments.go)

	route.Fallback(func(*web.Request) *web.Response {
		return web.Abort(http.StatusNotFound)
	})
}
