package deps

import (
	"cmp"
	"context"
	"database/sql"
	"errors"
	"time"
	"unicode/utf8"

	"aicoded.dev/framework/auth"
)

// Priority is the visitor role that opens the page of priority repairs.
const Priority = "priority"

// Request is a repair a visitor asked for.
type Request struct {
	ID int64
	// Visitor is the ID of the visitor who sent it.
	Visitor string
	// Name and Email are the visitor's when they sent it, for the workshop to read; either may be
	// empty.
	Name, Email string
	// EmailVerified tells whether Email was known to be the visitor's.
	EmailVerified bool
	Title         string
	Details       string
	Created       time.Time
}

// From returns who sent the request, as the workshop reads it. It marks an address that may be
// someone else's.
func (r Request) From() string {
	name, email := cmp.Or(r.Name, "No name"), r.Email
	switch {
	case email == "":
		email = "no email address"
	case !r.EmailVerified:
		email += " (not verified)"
	}
	return name + ", " + email
}

var (
	// ErrNoRequest is the error of an id no request has.
	ErrNoRequest = errors.New("no such request")
	// ErrNoVisitor is the error of a use of requests with no visitor signed in.
	ErrNoVisitor = errors.New("no visitor")
)

// CanOpen reports whether visitor may open r: they sent it.
func CanOpen(visitor auth.SiteVisitor, r Request) bool {
	return visitor.Authenticated() && visitor.ID == r.Visitor
}

// TextProblems returns what is wrong with a request's title and details, each "" when nothing is.
func TextProblems(title, details string) (titleProblem, detailsProblem string) {
	switch {
	case title == "":
		titleProblem = "Say what needs repair."
	case utf8.RuneCountInString(title) > 100:
		titleProblem = "Use at most 100 characters."
	}
	switch {
	case details == "":
		detailsProblem = "Describe the problem."
	case utf8.RuneCountInString(details) > 2000:
		detailsProblem = "Use at most 2000 characters."
	}
	return titleProblem, detailsProblem
}

const columns = "id, visitor, name, email, email_verified, title, details, created"

// AddRequest stores a request of visitor and returns its id.
func (d *Deps) AddRequest(ctx context.Context, visitor auth.SiteVisitor, title, details string) (int64, error) {
	if !visitor.Authenticated() {
		return 0, ErrNoVisitor
	}
	res, err := d.DB.ExecContext(ctx, `INSERT INTO requests (visitor, name, email, email_verified, title, details, created)
		VALUES (?, ?, ?, ?, ?, ?, UTC_TIMESTAMP())`,
		visitor.ID, visitor.Name, visitor.Email, visitor.EmailVerified, title, details)
	if err != nil {
		return 0, err
	}
	return res.LastInsertId()
}

// RequestsOf returns the requests visitor sent, newest first.
func (d *Deps) RequestsOf(ctx context.Context, visitor auth.SiteVisitor) ([]Request, error) {
	if !visitor.Authenticated() {
		return nil, ErrNoVisitor
	}
	return list(d.DB.QueryContext(ctx, "SELECT "+columns+" FROM requests WHERE visitor = ? ORDER BY id DESC", visitor.ID))
}

// Request returns the request id, or ErrNoRequest. It checks nothing about the visitor: the page's
// Guard does, with CanOpen.
func (d *Deps) Request(ctx context.Context, id int64) (Request, error) {
	r, err := scan(d.DB.QueryRowContext(ctx, "SELECT "+columns+" FROM requests WHERE id = ?", id))
	if errors.Is(err, sql.ErrNoRows) {
		return Request{}, ErrNoRequest
	}
	return r, err
}

// AllRequests returns every request, newest first. Only the workshop's page calls it.
func (d *Deps) AllRequests(ctx context.Context) ([]Request, error) {
	return list(d.DB.QueryContext(ctx, "SELECT "+columns+" FROM requests ORDER BY id DESC"))
}

// list reads the requests of rows, whose columns are columns, and closes rows.
func list(rows *sql.Rows, err error) ([]Request, error) {
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []Request
	for rows.Next() {
		r, err := scan(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, r)
	}
	return out, rows.Err()
}

// scan reads a request from a row that holds the columns.
func scan(row interface{ Scan(...any) error }) (Request, error) {
	var r Request
	err := row.Scan(&r.ID, &r.Visitor, &r.Name, &r.Email, &r.EmailVerified, &r.Title, &r.Details, &r.Created)
	return r, err
}
