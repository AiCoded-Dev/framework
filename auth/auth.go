package auth

import (
	"context"

	"aicoded.dev/framework/internal/identity"
)

// Identity is a viewer verified by the company login. The zero Identity has no roles or groups.
type Identity = identity.Identity

// Viewer returns the viewer of the request ctx belongs to, or the zero Identity outside a request.
func Viewer(ctx context.Context) Identity {
	return identity.From(ctx)
}

// SiteVisitor is a visitor signed in through visitor login, never an employee. The zero
// SiteVisitor is nobody.
type SiteVisitor = identity.Visitor

// Visitor returns the signed-in visitor of the request ctx belongs to, or the zero SiteVisitor
// when nobody is signed in and on an employees' page.
func Visitor(ctx context.Context) SiteVisitor {
	return identity.VisitorFrom(ctx)
}
