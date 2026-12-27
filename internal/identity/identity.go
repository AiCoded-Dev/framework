// Package identity carries the verified viewer or the signed-in visitor of a request in its
// context, with their token and, while serving a call from another app, that app.
package identity

import (
	"context"
	"slices"
)

// Identity is a viewer verified by the company login. The zero Identity has no roles or groups.
type Identity struct {
	// Subject is the viewer's stable id, at most 512 bytes; empty only for the zero Identity.
	Subject string
	Name    string
	Groups  []string
	Roles   []string
}

// HasRole reports whether the viewer has role.
func (i Identity) HasRole(role string) bool { return slices.Contains(i.Roles, role) }

// InGroup reports whether the viewer is in group.
func (i Identity) InGroup(group string) bool { return slices.Contains(i.Groups, group) }

// Authenticated reports whether this is a verified viewer rather than the zero Identity.
func (i Identity) Authenticated() bool { return i.Subject != "" }

func (i Identity) clone() Identity {
	i.Groups, i.Roles = slices.Clone(i.Groups), slices.Clone(i.Roles)
	return i
}

// Visitor is a visitor signed in through visitor login, never an employee. The zero Visitor is
// nobody.
type Visitor struct {
	// ID is the stable id of the visitor's account in this app, at most 80 bytes; empty only for
	// the zero Visitor.
	ID string
	// Name and Email are what the visitor's login provider says of them; either may be empty.
	Name, Email string
	// EmailVerified reports whether the provider vouches that Email is the visitor's.
	EmailVerified bool
	// Roles are visitor roles, which the app gave; they are never roles of employees.
	Roles []string
}

// HasRole reports whether the visitor has the visitor role role.
func (v Visitor) HasRole(role string) bool { return slices.Contains(v.Roles, role) }

// Authenticated reports whether this is a signed-in visitor rather than the zero Visitor.
func (v Visitor) Authenticated() bool { return v.ID != "" }

func (v Visitor) clone() Visitor {
	v.Roles = slices.Clone(v.Roles)
	return v
}

type (
	ctxKey     struct{}
	visitorKey struct{}
	tokenKey   struct{}
	callerKey  struct{}
)

// With returns a copy of ctx carrying a copy of id.
func With(ctx context.Context, id Identity) context.Context {
	return context.WithValue(ctx, ctxKey{}, id.clone())
}

// From returns a copy of the identity carried by ctx, or the zero Identity. Changing the copy
// does not change what ctx carries.
func From(ctx context.Context) Identity {
	id, _ := ctx.Value(ctxKey{}).(Identity)
	return id.clone()
}

// WithVisitor returns a copy of ctx carrying a copy of v.
func WithVisitor(ctx context.Context, v Visitor) context.Context {
	return context.WithValue(ctx, visitorKey{}, v.clone())
}

// VisitorFrom returns a copy of the visitor carried by ctx, or the zero Visitor. Changing the
// copy does not change what ctx carries.
func VisitorFrom(ctx context.Context) Visitor {
	v, _ := ctx.Value(visitorKey{}).(Visitor)
	return v.clone()
}

// Anonymous returns a copy of ctx that carries no viewer, no visitor and no token.
func Anonymous(ctx context.Context) context.Context {
	return WithToken(WithVisitor(With(ctx, Identity{}), Visitor{}), "")
}

// WithToken returns a copy of ctx carrying the viewer token of the request being served.
func WithToken(ctx context.Context, token string) context.Context {
	return context.WithValue(ctx, tokenKey{}, token)
}

// Token returns the viewer token ctx carries, or "".
func Token(ctx context.Context) string {
	t, _ := ctx.Value(tokenKey{}).(string)
	return t
}

// WithCaller returns a copy of ctx carrying the app whose call is being served.
func WithCaller(ctx context.Context, app string) context.Context {
	return context.WithValue(ctx, callerKey{}, app)
}

// Caller returns the app whose call ctx serves, or "".
func Caller(ctx context.Context) string {
	app, _ := ctx.Value(callerKey{}).(string)
	return app
}
