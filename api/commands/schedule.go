package commands

import (
	"context"

	"go.laravel.com/schedule"

	"app/internal/attachments"
)

// Tugas terjadwal ditambahkan di P-03 (SLA, eskalasi, retensi, backup).
func Schedule(ctx context.Context, s *schedule.Schedule) {
	// F-05: rekonsiliasi pemindaian macet (tiap 5 menit) dan pembersihan file yatim > 24 jam (FR-36, tiap jam).
	s.Job(attachments.ReconcileJob{}).EveryFiveMinutes().Name("attachments:reconcile")
	s.Job(attachments.CleanupJob{}).Hourly().Name("attachments:cleanup")
}
