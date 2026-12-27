package bad

import (
	"context"
	"database/sql"
	"strings"

	"aicoded.dev/framework/auth"
)

// Invite is a record that names a visitor by email.
type Invite struct{ Email string }

type visit struct{ auth.SiteVisitor }

// VisitorID uses the visitor's ID or Name before it checks Authenticated().
func VisitorID(ctx context.Context, owner string, db *sql.DB) bool {
	v := auth.Visitor(ctx)
	s := visit{v}
	_, _ = db.QueryContext(ctx, "SELECT id FROM requests WHERE visitor = ?", v.ID)
	_ = v.EmailVerified && v.ID == owner
	_ = s.ID == owner
	_ = find(v.Name)
	_ = auth.Viewer(ctx).Authenticated() && v.Name == owner
	return v.ID == owner
}

// VisitorEmail matches the visitor's Email without checking EmailVerified.
func VisitorEmail(ctx context.Context, row Invite, invited string, db *sql.DB) bool {
	v, w := auth.Visitor(ctx), auth.Visitor(ctx)
	_ = v.Email == invited
	_ = strings.EqualFold(v.Email, row.Email)
	_, _ = db.ExecContext(ctx, "DELETE FROM invites WHERE email = ?", v.Email)
	_, _ = db.ExecContext(ctx, "UPDATE invites SET proved = ? WHERE email = ?", w.EmailVerified, v.Email)
	_ = find(strings.ToLower(v.Email))
	_ = v.EmailVerified || v.Email == invited
	_ = v.EmailVerified && v.Email != invited
	_ = v.EmailVerified && len(find(v.Email)) > 0
	_ = w.EmailVerified && v.Email == invited
	switch v.Email {
	case row.Email:
		return true
	}
	if !v.Authenticated() {
		return false
	}
	_ = find(v.Email)
	_, _ = db.ExecContext(ctx, "DELETE FROM invites WHERE email = ?", v.Email)
	return strings.EqualFold(v.Email, row.Email) || v.Email == invited
}
