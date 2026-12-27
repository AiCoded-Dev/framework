package good

import (
	"context"
	"database/sql"
	"fmt"
	"strings"

	"aicoded.dev/framework/auth"
	"aicoded.dev/framework/web"
)

// Card is what a page shows of its visitor.
type Card struct{ Name, Email string }

// VisitorID uses the visitor's ID only after Authenticated(), and shows the Name with no check.
func VisitorID(ctx context.Context, owner string, db *sql.DB, data *Card) error {
	v := auth.Visitor(ctx)
	data.Name = v.Name
	_ = v.ID == ""
	_ = v.Authenticated() && v.ID == owner
	if !v.Authenticated() {
		return web.Forbidden()
	}
	_, err := db.ExecContext(ctx, "INSERT INTO visitors (id, email, proved) VALUES (?, ?, ?)", v.ID, v.Email, v.EmailVerified)
	if err != nil || v.ID != owner {
		return web.Forbidden()
	}
	return nil
}

// VisitorEmail shows the visitor's Email with no check, and matches it only after EmailVerified.
func VisitorEmail(ctx context.Context, invited string, db *sql.DB, p *Card) error {
	v := auth.Visitor(ctx)
	p.Email = v.Email
	_ = Card{Email: v.Email}
	_ = fmt.Sprintf("Signed in as %s", v.Email)
	_ = web.EscapeHTML(strings.TrimSpace(v.Email))
	_ = v.Email == "" || len(v.Email) > 100
	_ = v.EmailVerified && v.Email == invited
	_ = !v.EmailVerified || v.Email != invited
	if v.EmailVerified {
		_ = strings.EqualFold(v.Email, invited)
	}
	if !v.EmailVerified {
		return web.Forbidden()
	}
	_ = v.Email == invited
	_, err := db.ExecContext(ctx, "DELETE FROM invites WHERE email = ?", v.Email)
	return err
}
