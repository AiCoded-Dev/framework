// Package deps holds what the pages share: the database of sign-ups and the address where the app
// mails the organisers.
package deps

import (
	"context"
	"database/sql"

	"aicoded.dev/framework/config"
	"aicoded.dev/framework/sqldb"
)

// Deps is filled by Start before the app serves.
type Deps struct {
	DB *sql.DB
	// TeamAddress is the setting team_address, where the app mails the organisers.
	TeamAddress string
}

// Start opens the database and reads where to mail the organisers.
func (d *Deps) Start(ctx context.Context) error {
	db, err := sqldb.Open(ctx)
	if err != nil {
		return err
	}
	team, err := config.String(ctx, "team_address")
	if err != nil {
		return err
	}
	d.DB, d.TeamAddress = db, team
	return nil
}
