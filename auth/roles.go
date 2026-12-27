package auth

import (
	"context"
	"errors"
	"fmt"

	"connectrpc.com/connect"

	"aicoded.dev/framework/internal/errs"
	"aicoded.dev/framework/internal/identity"
	"aicoded.dev/framework/internal/runner"
	"aicoded.dev/framework/runnerproto/runnerv1"
)

// ErrNoVisitor tells, with errors.Is, that SetVisitorRoles found no visitor of this app with the ID,
// such as one whose account was deleted (E-RUN-029).
var ErrNoVisitor = errors.New("auth: no such visitor")

// noVisitorError is the runner's refusal E-RUN-029, which is also ErrNoVisitor.
type noVisitorError struct{ coded *errs.Error }

func (e noVisitorError) Error() string   { return e.coded.Error() }
func (e noVisitorError) Unwrap() []error { return []error{e.coded, ErrNoVisitor} }

// SetVisitorRoles replaces the visitor roles of the visitor whose ID is visitorID, and returns
// once they are stored. With no roles, the visitor loses every role. Call it with the context of
// a request to an employees' page: a request of a visitor is refused (E-RUN-027). Each role must
// be in roles under visitors in aicoded.yaml (E-RUN-028), and the visitor must have an account in
// this app: the error for one who has none, such as after the account was deleted, is ErrNoVisitor
// for errors.Is (E-RUN-029).
//
// The app decides who gets a role: the runner checks that an employee's request asks for the
// change, not which employee it is or whom the role goes to. So a visitor role must never open data
// beyond this app's own.
//
// The runner that serves the request applies the change at once. Other runners follow within 15
// minutes, or 30 while the control plane is unreachable, so a visitor may keep a role they lost for
// that long.
func SetVisitorRoles(ctx context.Context, visitorID string, roles ...string) error {
	s := runner.From(ctx)
	if s == nil || s.Visitors == nil {
		return runner.ErrNoRunner
	}
	_, err := s.Visitors.SetRoles(ctx, connect.NewRequest(&runnerv1.SetRolesRequest{
		Viewer: identity.Token(ctx), VisitorId: visitorID, Roles: roles}))
	if err == nil {
		return nil
	}
	var ce *connect.Error
	if errors.As(err, &ce) {
		if coded, ok := errs.Parse(ce.Message()); ok {
			if coded.Code == "E-RUN-029" {
				return noVisitorError{coded}
			}
			return coded
		}
	}
	return fmt.Errorf("auth: set a visitor's roles: %w", err)
}
