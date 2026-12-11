package attachments

import (
	"context"
	"sync"

	"github.com/google/uuid"

	"app/models"
)

// Access adalah kontrak otorisasi yang disuplai paket tiket (PRD ATT-09): siapa yang boleh melihat tiket,
// melihat komentar (catatan internal tidak terlihat Employee), dan mengunggah (boleh berkomentar).
// Paket ini tidak menduplikasi aturan tiket; routes menyambungkan fungsi paket internal/tickets.
// Galat basis data diperlakukan sebagai "tidak boleh" oleh implementasi (fail closed).
type Access interface {
	CanViewTicket(ctx context.Context, u models.User, ticketID uuid.UUID) bool
	CanViewComment(ctx context.Context, u models.User, commentID uuid.UUID) bool
	CanUpload(ctx context.Context, u models.User, ticketID uuid.UUID) bool
}

// denyAll adalah akses bawaan sebelum disambungkan: menolak semua (fail closed).
type denyAll struct{}

func (denyAll) CanViewTicket(context.Context, models.User, uuid.UUID) bool  { return false }
func (denyAll) CanViewComment(context.Context, models.User, uuid.UUID) bool { return false }
func (denyAll) CanUpload(context.Context, models.User, uuid.UUID) bool      { return false }

var (
	accessMu sync.RWMutex
	accessV  Access = denyAll{}
)

// SetAccess memasang implementasi otorisasi (dipakai routes saat registrasi dan oleh tes).
func SetAccess(a Access) {
	accessMu.Lock()
	defer accessMu.Unlock()
	if a == nil {
		a = denyAll{}
	}
	accessV = a
}

// CurrentAccess mengembalikan implementasi aktif.
func CurrentAccess() Access {
	accessMu.RLock()
	defer accessMu.RUnlock()
	return accessV
}
