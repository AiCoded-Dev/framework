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

const owner = "owner@example.com"

func lookup(email string, proved bool) bool { return proved && email != "" }

// EmailConstant matches the visitor's Email with a constant, a switch or a map.
func EmailConstant(ctx context.Context, invited string, admins map[string]bool) {
	v := auth.Visitor(ctx)
	_ = v.Email == "owner@example.com"
	_ = strings.EqualFold(owner, v.Email)
	_ = strings.Compare(v.Email, owner) == 0
	switch v.Email {
	case "", "a@example.com":
	}
	switch invited {
	case v.Email:
	}
	switch owner {
	case v.Email:
	}
	_ = !v.Authenticated() || v.Email != "a@example.com"
	_ = !v.EmailVerified || v.Email == invited
	_ = lookup(v.Email, !v.EmailVerified)
	_ = admins[v.Email]
	_ = v.EmailVerified && admins[v.Email]
	admins[strings.ToLower(v.Email)] = true
}

type querier interface {
	QueryRowContext(ctx context.Context, query string, args ...any) *sql.Row
}

// EmailSQL chooses records by the visitor's Email in statements that also get EmailVerified.
func EmailSQL(ctx context.Context, db *sql.DB, stmt *sql.Stmt, q querier, query string) {
	v := auth.Visitor(ctx)
	_, _ = db.ExecContext(ctx, "UPDATE bookings SET seen = 1 WHERE email = ? AND verified = ?", v.Email, v.EmailVerified)
	_, _ = db.ExecContext(ctx, "UPDATE a JOIN b ON b.email = ? SET a.verified = ?", v.Email, v.EmailVerified)
	_, _ = db.ExecContext(ctx, "UPDATE a SET verified = ? ORDER BY email = ? LIMIT 1", v.EmailVerified, v.Email)
	_, _ = db.ExecContext(ctx, "UPDATE a SET verified = ?, n = (SELECT n FROM b WHERE email = ?)", v.EmailVerified, v.Email)
	_, _ = db.Exec("DELETE FROM bookings WHERE email = ? AND verified = ?", v.Email, v.EmailVerified)
	_, _ = db.Exec("REPLACE INTO bookings (email, verified) VALUES (?, ?)", v.Email, v.EmailVerified)
	_, _ = db.Exec("INSERT INTO a (n) SELECT n FROM b WHERE email = ? AND verified = ?", v.Email, v.EmailVerified)
	_ = q.QueryRowContext(ctx, "SELECT id FROM bookings WHERE email = ? AND verified = ?", v.Email, v.EmailVerified)
	_, _ = db.ExecContext(ctx, query, v.Email, v.EmailVerified)
	_, _ = stmt.ExecContext(ctx, v.Email, v.EmailVerified)
}
