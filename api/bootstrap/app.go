package bootstrap

import (
	"os"
	"strings"

	laravel "go.laravel.com"
	"go.laravel.com/auth"
	"go.laravel.com/config"
	"go.laravel.com/db"
	"go.laravel.com/db/postgres"
	"go.laravel.com/middleware"
	"go.laravel.com/web"

	"app/commands"
	"app/database/migrations"
	"app/database/schema"
	"app/database/seeders"
	"app/handlers/attach"
	"app/internal/apierr"
	"app/internal/inputguard"
	"app/internal/lazysession"
	"app/jobs"
	"app/listeners"
	"app/models"
	"app/resources"
	"app/routes"
	"app/services"
)

func Options() laravel.Options {
	return laravel.Options{
		Routes: laravel.Routes{
			Web:      routes.Web,
			API:      routes.API,
			Channels: routes.Channels,
			Health:   "/healthz",
		},
		Middleware: func(m *laravel.Middleware, cfg *config.Config) {
			// Tamu anonim tidak boleh membuat baris sessions (lihat internal/lazysession).
			for i, mw := range m.Web {
				if ss, ok := mw.(middleware.StartSession); ok && ss.Store != nil {
					ss.Store = lazysession.Wrap(ss.Store)
					m.Web[i] = ss
				}
			}
			m.Web.Append(auth.Session[models.User]{})
			// Tolak byte NUL di semua input /api (Postgres menolaknya dengan 500 bila lolos).
			m.Web.Prepend(inputguard.Guard{})
			// Unggah lampiran dibaca sebagai stream oleh handler, bukan di-parse framework (F-05, FR-34).
			m.Web.Prepend(attach.StreamBody{})

			// Web dan API satu origin lewat proxy: CORS dimatikan (tanpa Access-Control-Allow-Origin).
			m.Global.Remove(middleware.HandleCORS{})

			// Di belakang nginx host dan Caddy (jaringan privat/Docker): percayai X-Forwarded-*
			// hanya dari rentang privat agar IP klien (audit, rate limit) akurat dan tidak bisa dipalsukan.
			m.Proxies = trustedProxies()
		},
		Errors: web.Errors{Render: apierr.RenderFramework},
		Views:  resources.Views,

		Drivers:    []db.Driver{postgres.Driver},
		Migrations: migrations.All,
		Schema:     schema.Dumps,
		Seeders:    seeders.All,

		Commands:  commands.All,
		Schedule:  commands.Schedule,
		Listeners: listeners.All,
		Jobs:      jobs.All,

		Users: []laravel.UserProvider{laravel.Users[models.User](models.Users{})},

		Services: laravel.BuildServices(services.New),
	}
}

func trustedProxies() []string {
	if v := os.Getenv("TRUSTED_PROXIES"); v != "" {
		return strings.Split(v, ",")
	}
	return []string{"127.0.0.0/8", "10.0.0.0/8", "172.16.0.0/12", "192.168.0.0/16"}
}
