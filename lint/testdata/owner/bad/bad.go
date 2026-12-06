// Package bad compares the viewer's Subject before it checks Authenticated().
package bad

import (
	"context"
	"database/sql"
	"errors"
	"strings"

	"aicoded.dev/framework/auth"
)

// Row is a record with an owner.
type Row struct{ Owner string }

type session struct{ auth.Identity }

var errForbidden = errors.New("forbidden")

// Owns compares the viewer's Subject without checking Authenticated().
func Owns(ctx context.Context, row Row) bool {
	v := auth.Viewer(ctx)
	p := &v
	s := session{v}
	_ = auth.Viewer(ctx).Subject == row.Owner
	_ = p.Subject == row.Owner
	_ = s.Subject == row.Owner
	_ = strings.EqualFold(v.Subject, row.Owner)
	_ = v.Authenticated() || v.Subject == row.Owner
	_ = !v.Authenticated() && v.Subject == row.Owner
	_ = p.Authenticated() && v.Subject == row.Owner
	return v.Subject == row.Owner
}

// Check checks too late, in a block that does not enclose the comparison, or without leaving.
func Check(ctx context.Context, row Row, ok bool) error {
	v := auth.Viewer(ctx)
	if row.Owner != v.Subject {
		return errForbidden
	}
	if ok {
		if !v.Authenticated() {
			return errForbidden
		}
	}
	if !v.Authenticated() {
		ok = false
	}
	switch v.Subject {
	case row.Owner:
		return nil
	}
	switch {
	case row.Owner != v.Subject:
		return errForbidden
	case !v.Authenticated():
		return errForbidden
	}
	if !v.Authenticated() {
		return errForbidden
	}
	return nil
}

// Order compares with strings.Compare, and in cases that a viewer who is not signed in reaches.
func Order(ctx context.Context, row Row, n int) int {
	v := auth.Viewer(ctx)
	switch {
	case !v.Authenticated():
		_ = v.Subject == row.Owner
		fallthrough
	case n > 0:
		_ = v.Subject == row.Owner
	}
	return strings.Compare(row.Owner, v.Subject)
}

// UserID is a viewer's Subject kept as its own type.
type UserID string

// Polarity checks Authenticated(), but lets a viewer who is not signed in through.
func Polarity(ctx context.Context, row Row) error {
	v := auth.Viewer(ctx)
	if v.Authenticated() && row.Owner != v.Subject {
		return errForbidden
	}
	if v.Authenticated() {
		if row.Owner != v.Subject {
			return errForbidden
		}
	}
	_ = !v.Authenticated() || v.Subject == row.Owner
	_ = v.Authenticated() && !(v.Subject == row.Owner)
	switch row.Owner {
	case "x", v.Subject:
		return nil
	}
	_ = UserID(row.Owner) == UserID(v.Subject)
	_ = strings.ToLower(v.Subject) == row.Owner
	_ = row.Owner != strings.TrimSpace(strings.ToUpper(v.Subject))
	return nil
}

// Inverted turns a test around with a comparison, a call or a ! around strings.Compare.
func Inverted(ctx context.Context, row Row) error {
	v := auth.Viewer(ctx)
	if v.Authenticated() && (row.Owner == v.Subject) == false {
		return errForbidden
	}
	if v.Authenticated() && (row.Owner == v.Subject) != true {
		return errForbidden
	}
	if v.Authenticated() {
		if (row.Owner == v.Subject) == false {
			return errForbidden
		}
	}
	if v.Authenticated() && !(strings.Compare(row.Owner, v.Subject) == 0) {
		return errForbidden
	}
	_ = !v.Authenticated() || strings.Compare(row.Owner, v.Subject) == 0
	_ = v.Authenticated() && (strings.Compare(row.Owner, v.Subject)) != 0
	_ = v.Authenticated() && not(row.Owner == v.Subject)
	return nil
}

func not(b bool) bool { return !b }

func find(owner string) []Row { return nil }

// Uses uses the Subject's value without a check, or with one that does not cover it.
func Uses(ctx context.Context, row Row, ch chan string) string {
	v := auth.Viewer(ctx)
	p := &v
	_ = find(v.Subject)
	me := v.Subject
	_ = Row{Owner: UserIDOf(v.Subject)}
	_ = &v.Subject
	_ = v.Subject + "x"
	_ = v.Subject < row.Owner
	if v.Authenticated() {
		_ = find(v.Subject)
	}
	_ = v.Authenticated() && len(find(v.Subject)) > 0
	_ = !v.Authenticated() || len(find(v.Subject)) == 0
	if !v.Authenticated() {
		me = ""
	} else {
		me = v.Subject
	}
	switch {
	case !v.Authenticated():
	default:
		row.Owner = v.Subject
	}
	func() {
		if !v.Authenticated() {
			return
		}
		me = v.Subject
		row.Owner = v.Subject
	}()
	if !p.Authenticated() {
		return me
	}
	_ = find(v.Subject)
	if !v.Authenticated() {
		return ""
	}
	ch <- v.Subject
	return v.Subject
}

// UserIDOf returns s.
func UserIDOf(s string) string { return s }

// Named keys a record on the viewer's Name without checking Authenticated(): in a comparison, a
// query and a helper of the app.
func Named(ctx context.Context, row Row, tx *sql.Tx) bool {
	v := auth.Viewer(ctx)
	_ = len(find(v.Name)) > 0
	_, _ = tx.ExecContext(ctx, "DELETE FROM notes WHERE author_name = ?", v.Name)
	_ = find(strings.ToLower(v.Name))
	return v.Name == row.Owner
}
