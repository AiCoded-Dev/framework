package server

import (
	"context"
	"crypto/ed25519"
	"errors"
	"fmt"
	"slices"
	"time"

	"connectrpc.com/connect"

	"aicoded.dev/framework/runnerproto/runnerv1"
	"aicoded.dev/framework/runnerproto/viewer"
)

// visitorsProtocol is the first version of the runner protocol with visitors.
const visitorsProtocol = 5

// ErrNoVisitor is what Visitors returns for an id with no account of the app.
var ErrNoVisitor = errors.New("server: no such visitor")

type visitorsService struct{ s *Server }

// SetRoles hands Visitors a change of a visitor's roles that an employee's request asks for.
func (vs visitorsService) SetRoles(ctx context.Context, req *connect.Request[runnerv1.SetRolesRequest]) (*connect.Response[runnerv1.SetRolesResponse], error) {
	m, id := vs.s.m, req.Msg.GetVisitorId()
	if err := vs.s.fromEmployee(req.Msg.GetViewer(), time.Now()); err != nil {
		return nil, CodedError(connect.CodePermissionDenied, "E-RUN-027",
			fmt.Sprintf("only a request of an employee may change a visitor's roles: %v", err),
			"call auth.SetVisitorRoles with the context of the request an employees' page is serving")
	}
	if m.Visitors == nil {
		return nil, CodedError(connect.CodePermissionDenied, "E-RUN-028", m.App+" has no visitor login, so no one has a visitor role",
			"declare visitors and its roles in aicoded.yaml, or do not call auth.SetVisitorRoles")
	}
	roles := slices.Compact(slices.Sorted(slices.Values(req.Msg.GetRoles())))
	for _, r := range roles {
		if !slices.Contains(m.Visitors.Roles, r) {
			return nil, CodedError(connect.CodePermissionDenied, "E-RUN-028", quote(r)+" is not a visitor role of "+m.App,
				"add the role to roles under visitors in aicoded.yaml, or correct its name")
		}
	}
	if !viewer.ValidVisitorID(id) {
		return nil, noVisitor("the visitor's id is malformed")
	}
	err := vs.s.providers.Visitors.SetRoles(ctx, id, roles)
	if errors.Is(err, ErrNoVisitor) {
		return nil, noVisitor("no visitor of " + m.App + " has the id " + quote(id))
	}
	if err != nil {
		return nil, providerError(err)
	}
	return connect.NewResponse(&runnerv1.SetRolesResponse{}), nil
}

// fromEmployee returns why token is not one the runner issued to the app for a request of an
// employee, or nil when it is.
func (s *Server) fromEmployee(token string, now time.Time) error {
	if token == "" {
		return errors.New("this one carries no viewer")
	}
	keys := make([]ed25519.PublicKey, len(s.viewers))
	for i, k := range s.viewers {
		keys[i] = k
	}
	c, err := verifyForwarded(keys, token, s.m.App, now)
	if err != nil {
		return err
	}
	return employee(c)
}

// employee returns why c are not the claims of an employee's own request, or nil when they are.
func employee(c viewer.Claims) error {
	switch {
	case c.VisitorID != "" || c.Anonymous:
		return errors.New("this one comes from a visitor")
	case c.Caller != "":
		return errors.New("this one is a call from another app")
	case c.Subject == "":
		return errors.New("this one names no employee")
	}
	return nil
}

func noVisitor(msg string) error {
	return CodedError(connect.CodeNotFound, "E-RUN-029", msg, "pass the ID that auth.Visitor returned for the visitor, as the app stored it")
}
