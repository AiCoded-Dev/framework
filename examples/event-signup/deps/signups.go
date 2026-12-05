package deps

import (
	"context"
	"net/mail"
	"time"
	"unicode/utf8"
)

// Session is the part of the open day a visitor signs up for.
type Session string

// The sessions of the open day.
const (
	Morning   Session = "morning"
	Afternoon Session = "afternoon"
)

// Sessions lists every session, in order.
var Sessions = []Session{Morning, Afternoon}

// Label returns the session as people read it.
func (s Session) Label() string {
	switch s {
	case Morning:
		return "Morning, 10:00 to 12:00"
	case Afternoon:
		return "Afternoon, 14:00 to 16:00"
	}
	return string(s)
}

// Signup is one visitor's sign-up. It has no owner: the visitor was not signed in.
type Signup struct {
	ID      int64
	Name    string
	Email   string
	Session Session
	Created time.Time
}

// SignupProblems returns what is wrong with the name and email address of a sign-up, each ""
// when nothing is.
func SignupProblems(name, email string) (nameProblem, emailProblem string) {
	switch {
	case name == "":
		nameProblem = "Enter your name."
	case utf8.RuneCountInString(name) > 100:
		nameProblem = "Use at most 100 characters."
	}
	switch {
	case !plainAddress(email):
		emailProblem = "Enter an email address."
	case len(email) > 254:
		emailProblem = "Use at most 254 characters."
	}
	return nameProblem, emailProblem
}

// plainAddress reports whether s is an email address and nothing else: no display name, angle
// brackets or comment, which would reach the mail's text.
func plainAddress(s string) bool {
	a, err := mail.ParseAddress(s)
	return err == nil && a.Name == "" && a.Address == s
}

// AddSignup stores a sign-up and returns its id.
func (d *Deps) AddSignup(ctx context.Context, name, email string, session Session) (int64, error) {
	res, err := d.DB.ExecContext(ctx, "INSERT INTO signups (name, email, session, created) VALUES (?, ?, ?, ?)",
		name, email, session, time.Now().UTC())
	if err != nil {
		return 0, err
	}
	return res.LastInsertId()
}

// Signups returns every sign-up, newest first. Only the organisers' page calls it.
func (d *Deps) Signups(ctx context.Context) ([]Signup, error) {
	rows, err := d.DB.QueryContext(ctx, "SELECT id, name, email, session, created FROM signups ORDER BY id DESC")
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []Signup
	for rows.Next() {
		var s Signup
		if err := rows.Scan(&s.ID, &s.Name, &s.Email, &s.Session, &s.Created); err != nil {
			return nil, err
		}
		out = append(out, s)
	}
	return out, rows.Err()
}
