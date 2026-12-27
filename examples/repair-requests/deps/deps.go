// Package deps holds what the pages share: the database of repair requests and the rule of who may
// open one.
package deps

import (
	"context"
	"database/sql"

	"aicoded.dev/framework/sqldb"
)

// Deps is filled by Start before the app serves.
type Deps struct {
	DB *sql.DB
}

// Start opens the database.
func (d *Deps) Start(ctx context.Context) error {
	db, err := sqldb.Open(ctx)
	if err != nil {
		return err
	}
	d.DB = db
	return nil
}
