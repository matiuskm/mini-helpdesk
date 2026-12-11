package migrations

import "go.laravel.com/db"

var All = []db.Migration{
	{Name: "0001_01_01_000001_create_cache_table", Run: createCacheTable},
	{Name: "0001_01_01_000002_create_jobs_table", Run: createJobsTable},
	{Name: "2026_12_11_000001_identity_schema", Run: identitySchema},
	{Name: "2026_12_11_000002_app_role", Run: appRole},
	{Name: "2026_12_11_000003_password_tokens", Run: passwordTokens},
	{Name: "2026_12_11_000004_auth_lockouts", Run: authLockouts},
	{Name: "2026_12_12_010001_ticket_schema", Run: ticketSchema},
	{Name: "2026_12_12_020001_attachments", Run: attachmentsSchema},
}
