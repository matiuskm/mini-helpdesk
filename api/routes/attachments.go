package routes

import (
	"context"
	"time"

	"github.com/google/uuid"
	"go.laravel.com/auth"
	"go.laravel.com/routing"
	"go.laravel.com/web"

	"app/handlers/attach"
	"app/internal/attachments"
	"app/internal/guard"
	"app/internal/tickets"
	"app/models"
)

// ticketAccess menyambungkan aturan akses tiket milik internal/tickets (sumber tunggal) ke modul lampiran.
type ticketAccess struct{}

func (ticketAccess) CanViewTicket(ctx context.Context, u models.User, id uuid.UUID) bool {
	return tickets.CanViewTicket(ctx, u, id)
}
func (ticketAccess) CanViewComment(ctx context.Context, u models.User, id uuid.UUID) bool {
	return tickets.CanViewComment(ctx, u, id)
}

// CanUpload: boleh mengunggah bila boleh berkomentar (publik, atau internal untuk staf) di tiket itu.
func (ticketAccess) CanUpload(ctx context.Context, u models.User, id uuid.UUID) bool {
	return tickets.CanAddComment(ctx, u, id, "public") || tickets.CanAddComment(ctx, u, id, "internal")
}

// ticketMover dipanggil saat merge tiket (FR-18) di dalam transaksi merge.
type ticketMover struct{}

func (ticketMover) MoveAttachments(ctx context.Context, from, to uuid.UUID) error {
	_, err := attachments.MoveAttachments(ctx, from, to)
	return err
}

// RegisterAttachmentRoutes mendaftarkan rute lampiran aman (F-05). Dipanggil dari Web() dengan awalan /api.
func RegisterAttachmentRoutes(api *routing.Router, mustChangeOK guard.Active) {
	attachments.SetAccess(ticketAccess{})
	tickets.SetAttachmentMover(ticketMover{})
	api.Middleware(auth.Authenticate{}, mustChangeOK).Group(func(a *routing.Router) {
		// Unggah: body dibaca sebagai stream oleh handler (lihat attach.StreamBody); total body dibatasi
		// batas keras per balasan + overhead multipart, nginx membatasi lebih awal (26m).
		a.Post("/tickets/{id}/attachments", attach.Upload).
			Limits(web.Limits{Uploads: 52 << 20}).
			Timeout(3 * time.Minute)
		a.Get("/tickets/{id}/attachments", attach.List)
		a.Get("/attachments/quota", attach.Quota)
		a.Get("/attachments/{id}/download", attach.Download).Timeout(5 * time.Minute)
	})
	api.Middleware(auth.Authenticate{}, mustChangeOK, guard.Admin()).Prefix("/admin").Group(func(a *routing.Router) {
		a.Get("/storage", attach.Storage)
		a.Get("/attachments", attach.AdminList)
		a.Get("/settings/attachments", attach.GetSettings)
		a.Put("/settings/attachments", attach.PutSettings)
	})
}
