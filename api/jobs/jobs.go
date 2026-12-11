package jobs

import "app/internal/attachments"

var All = []any{
	attachments.ScanJob{},
	attachments.ReconcileJob{},
	attachments.CleanupJob{},
}
