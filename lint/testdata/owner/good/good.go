// Package good checks Authenticated() before it compares the viewer's Subject.
package good

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"strings"

	"aicoded.dev/framework/auth"
	"aicoded.dev/framework/web"
)

// Row is a record with an owner.
type Row struct{ Owner string }

// Mail is a record whose Subject is not a viewer's.
type Mail struct{ Subject string }

var errForbidden = errors.New("forbidden")

// Owns checks Authenticated() in the same && chain, before or after the comparison.
func Owns(ctx context.Context, row Row, m Mail) bool {
	v := auth.Viewer(ctx)
	_ = v.Authenticated() && (v.Subject == row.Owner || v.HasRole("hr"))
	_ = v.Subject == row.Owner && v.Authenticated()
	_ = auth.Viewer(ctx).Authenticated() && auth.Viewer(ctx).Subject == row.Owner
	_ = row.Owner == "x" || m.Subject == row.Owner
	_ = v.Subject == "" || v.Subject != "admin"
	return v.Authenticated() && v.Subject == row.Owner
}

// Deny refuses a viewer who is not signed in in the same || chain, before the comparison.
func Deny(ctx context.Context, row Row) error {
	v := auth.Viewer(ctx)
	if !v.Authenticated() || row.Owner != v.Subject {
		return errForbidden
	}
	return nil
}

// Branch compares in a branch that only a signed-in viewer reaches.
func Branch(ctx context.Context, row Row) error {
	v := auth.Viewer(ctx)
	if v.Authenticated() {
		_ = row.Owner == v.Subject
	}
	if !v.Authenticated() {
		return errForbidden
	} else if v.Subject != row.Owner {
		return errForbidden
	}
	return nil
}

// Switch refuses a viewer who is not signed in in an earlier case.
func Switch(ctx context.Context, row Row) error {
	v := auth.Viewer(ctx)
	switch {
	case !v.Authenticated():
		return errForbidden
	case row.Owner != v.Subject:
		return errForbidden
	default:
		_ = v.Subject == row.Owner
	}
	return nil
}

// Leave returns before the comparisons when the viewer is not signed in.
func Leave(ctx context.Context, rows []Row) error {
	v := auth.Viewer(ctx)
	if !v.Authenticated() {
		return errForbidden
	}
	_ = slices.DeleteFunc(rows, func(r Row) bool { return r.Owner != v.Subject })
	for _, r := range rows {
		switch v.Subject {
		case r.Owner:
			return nil
		}
	}
	return nil
}

// Must panics when the viewer is not signed in.
func Must(ctx context.Context, row Row) bool {
	v := auth.Viewer(ctx)
	if !v.Authenticated() {
		panic("not signed in")
	}
	return v.Subject == row.Owner
}

// UserID is a viewer's Subject kept as its own type.
type UserID string

// Polarity allows the owner under Authenticated() && and refuses anyone else under
// !Authenticated() ||, also through ! and a conversion.
func Polarity(ctx context.Context, row Row) bool {
	v := auth.Viewer(ctx)
	_ = !v.Authenticated() || !(v.Subject == row.Owner)
	_ = !(v.Authenticated() && v.Subject == row.Owner)
	_ = v.Authenticated() && strings.Compare(row.Owner, v.Subject) == 0
	_ = !v.Authenticated() || 0 != strings.Compare(v.Subject, row.Owner)
	_ = v.Authenticated() && ((strings.Compare(row.Owner, v.Subject))) == 0
	return v.Authenticated() && UserID(v.Subject) == UserID(row.Owner)
}

// Cases compares in the cases of a switch after the viewer is known to be signed in.
func Cases(ctx context.Context, row Row) error {
	v := auth.Viewer(ctx)
	if !v.Authenticated() {
		return errForbidden
	}
	switch row.Owner {
	case "x", v.Subject:
		return nil
	}
	return nil
}

func find(owner string) []Row { return nil }

// Uses uses the Subject's value only where the viewer is signed in.
func Uses(ctx context.Context, row Row) (string, error) {
	v := auth.Viewer(ctx)
	_ = len(v.Subject) == 0 || strings.TrimSpace(v.Subject) == ""
	v.Subject = "x"
	if !v.Authenticated() {
		_ = row.Owner
	} else {
		local := v.Subject
		_ = find(local)
		out := &Row{}
		out.Owner = v.Subject
		_ = find(v.Subject)
	}
	switch {
	case !v.Authenticated():
	default:
		var local = Row{Owner: v.Subject}
		_ = local
	}
	var me string
	if !v.Authenticated() {
		return "", errForbidden
	}
	me = v.Subject
	func() { me = UserIDOf(v.Subject) }()
	_ = find(v.Subject)
	_ = Row{Owner: v.Subject}
	row.Owner = v.Subject
	_ = row
	return me, nil
}

// UserIDOf returns s.
func UserIDOf(s string) string { return s }

// Named shows the viewer's Name with no check, and keys a record on it only after
// Authenticated(), as for the Subject.
func Named(ctx context.Context, row Row, data *Shown) bool {
	v := auth.Viewer(ctx)
	data.Viewer = v.Name
	data.Hello = fmt.Sprintf("Hi %s", v.Name)
	data.Intro = web.EscapeHTML(strings.TrimSpace(v.Name))
	_ = Row{Owner: v.Name}
	_ = len(v.Name)
	_ = v.Name == ""
	if v.Authenticated() && v.Name == row.Owner {
		return true
	}
	if !v.Authenticated() {
		return false
	}
	return len(find(v.Name)) > 0
}

// Shown is what a page shows of its viewer.
type Shown struct {
	Viewer, Hello string
	Intro         web.SafeHTML
}
