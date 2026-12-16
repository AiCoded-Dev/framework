// Package errorpage is the app's error page.
package errorpage

import (
	_ "database/sql"
	_ "database/sql/driver"
	_ "log/slog"

	// TestErrorPage expects every building block, one import per line, in the order of lint.Blocks.
	_ "aicoded.dev/framework/app"
	_ "aicoded.dev/framework/auth"
	_ "aicoded.dev/framework/config"
	_ "aicoded.dev/framework/filestore"
	_ "aicoded.dev/framework/mailer"
	_ "aicoded.dev/framework/outbound"
	_ "aicoded.dev/framework/rpc"
	_ "aicoded.dev/framework/secrets"
	_ "aicoded.dev/framework/sqldb"
	_ "aicoded.dev/framework/telemetry"
	_ "aicoded.dev/framework/web"
	_ "aicoded.dev/framework/web/form"
	_ "aicoded.dev/framework/web/reactive"
)
