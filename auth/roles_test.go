package auth_test

import (
	"context"
	"testing"

	"connectrpc.com/connect"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"aicoded.dev/framework/auth"
	"aicoded.dev/framework/internal/errs"
	"aicoded.dev/framework/internal/identity"
	"aicoded.dev/framework/internal/runner"
	"aicoded.dev/framework/runnerproto/runnerv1"
)

// fakeVisitors keeps the last request and answers with err.
type fakeVisitors struct {
	got *runnerv1.SetRolesRequest
	err error
}

func (f *fakeVisitors) SetRoles(_ context.Context, r *connect.Request[runnerv1.SetRolesRequest]) (*connect.Response[runnerv1.SetRolesResponse], error) {
	f.got = r.Msg
	return connect.NewResponse(&runnerv1.SetRolesResponse{}), f.err
}

func TestSetVisitorRoles(t *testing.T) {
	f := &fakeVisitors{}
	ctx := identity.WithToken(runner.With(t.Context(), &runner.Session{Visitors: f}), "v1.alice")
	require.NoError(t, auth.SetVisitorRoles(ctx, "vis_1", "beta", "premium"))
	assert.Equal(t, "v1.alice", f.got.GetViewer())
	assert.Equal(t, "vis_1", f.got.GetVisitorId())
	assert.Equal(t, []string{"beta", "premium"}, f.got.GetRoles())

	f.err = connect.NewError(connect.CodePermissionDenied, errs.New("E-RUN-028", "no such role", "add it"))
	err := auth.SetVisitorRoles(ctx, "vis_1", "gold")
	assert.Equal(t, "E-RUN-028", errs.Code(err))
	require.NotErrorIs(t, err, auth.ErrNoVisitor)

	gone := errs.New("E-RUN-029", "no such visitor", "pass the stored ID")
	f.err = connect.NewError(connect.CodeNotFound, gone)
	err = auth.SetVisitorRoles(ctx, "vis_1")
	require.ErrorIs(t, err, auth.ErrNoVisitor)
	assert.Equal(t, "E-RUN-029", errs.Code(err))
	require.EqualError(t, err, gone.Error())

	f.err = connect.NewError(connect.CodeUnavailable, nil)
	err = auth.SetVisitorRoles(ctx, "vis_1")
	assert.Equal(t, connect.CodeUnavailable, connect.CodeOf(err))
	assert.Empty(t, errs.Code(err))
	require.NotErrorIs(t, err, auth.ErrNoVisitor)

	require.ErrorIs(t, auth.SetVisitorRoles(context.Background(), "vis_1"), runner.ErrNoRunner)
}
