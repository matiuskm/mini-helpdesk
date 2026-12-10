package routes

import (
	"net/http"

	"go.laravel.com/auth"
	"go.laravel.com/config"
	"go.laravel.com/routing"
	"go.laravel.com/web"

	"app/handlers/authh"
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

	route.Fallback(func(*web.Request) *web.Response {
		return web.Abort(http.StatusNotFound)
	})
}
