package server

import (
	"errors"
	"testing"
	"time"

	"connectrpc.com/connect"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"aicoded.dev/framework/manifest"
	"aicoded.dev/framework/runnerproto/runnerv1"
	"aicoded.dev/framework/runnerproto/viewer"
)

const visitorID = "vis_ana-1"

// serveVisitors serves notes with visitor login and the visitor roles beta and premium. Its
// tokens are m's.
func serveVisitors(t *testing.T) (c clients, f *fakes, m *testMinter) {
	m = newMinter(t)
	c, f = serveWith(t, func(o *Options) {
		o.Manifest.Visitors = &manifest.Visitors{Login: manifest.VisitorLogin{Aicoded: true}, Roles: []string{"beta", "premium"}}
		o.ViewerKeys = append(o.ViewerKeys, m.pub)
	})
	return c, f, m
}

func setRoles(t *testing.T, c clients, token, id string, roles ...string) error {
	_, err := c.visitors.SetRoles(t.Context(), connect.NewRequest(&runnerv1.SetRolesRequest{Viewer: token, VisitorId: id, Roles: roles}))
	return err
}

func TestSetRoles(t *testing.T) {
	c, f, m := serveVisitors(t)
	live := m.mint(t, "alice", nil, "notes", time.Now().Add(-9*time.Minute))
	require.NoError(t, setRoles(t, c, live, visitorID, "premium", "beta", "premium"), "a live page sends the token it opened with")
	require.NoError(t, setRoles(t, c, live, visitorID))
	assert.Equal(t, []string{"set " + visitorID + " beta premium", "set " + visitorID}, f.visitors.seen(), "sorted, each once; then none")
}

func TestSetRolesRefuses(t *testing.T) {
	c, f, m := serveVisitors(t)
	bare, bareFakes := serveWith(t, func(o *Options) { o.ViewerKeys = append(o.ViewerKeys, m.pub) })
	now := time.Now()
	sign := func(claims viewer.Claims) string {
		claims.Audience, claims.IssuedAt, claims.Expires = "notes", now.Unix(), now.Add(viewer.MaxLifetime).Unix()
		token, err := viewer.Sign(m.priv, claims)
		require.NoError(t, err)
		return token
	}
	alice := m.mint(t, "alice", []string{"staff"}, "notes", now)
	for _, tc := range []struct {
		name, token, id, role, want string
		c                           clients
	}{
		{"no token", "", visitorID, "premium", "E-RUN-027", c},
		{"a malformed token", "v1.forged", visitorID, "premium", "E-RUN-027", c},
		{"a visitor's token", sign(viewer.Claims{VisitorID: visitorID, Roles: []string{"premium"}}), visitorID, "premium", "E-RUN-027", c},
		{"an anonymous token", sign(viewer.Claims{Anonymous: true}), visitorID, "premium", "E-RUN-027", c},
		{"an app's token", sign(viewer.Claims{App: true, Caller: "shop"}), visitorID, "premium", "E-RUN-027", c},
		{"a call's token", sign(viewer.Claims{Subject: "alice", Caller: "shop"}), visitorID, "premium", "E-RUN-027", c},
		{"a token of 11 minutes ago", m.mint(t, "alice", nil, "notes", now.Add(-11*time.Minute)), visitorID, "premium", "E-RUN-027", c},
		{"a token for another app", m.mint(t, "alice", nil, "shop", now), visitorID, "premium", "E-RUN-027", c},
		{"a token of another runner", newMinter(t).mint(t, "alice", nil, "notes", now), visitorID, "premium", "E-RUN-027", c},
		{"no visitors section", alice, visitorID, "premium", "E-RUN-028", bare},
		{"an undeclared role", alice, visitorID, "staff", "E-RUN-028", c},
		{"a malformed id", alice, "ana@acme.example", "premium", "E-RUN-029", c},
	} {
		err := setRoles(t, tc.c, tc.token, tc.id, "beta", tc.role)
		assert.Equal(t, tc.want, coded(t, err).Code, tc.name)
		code := connect.CodePermissionDenied
		if tc.want == "E-RUN-029" {
			code = connect.CodeNotFound
		}
		assert.Equal(t, code, connect.CodeOf(err), tc.name)
		assert.NotContains(t, err.Error(), "ana@", tc.name)
	}
	assert.Empty(t, f.visitors.seen())
	assert.Empty(t, bareFakes.visitors.seen())
}

// A token names either a person of the company, in its subject, or no employee at all.
func TestEmployeeNeedsSubject(t *testing.T) {
	require.NoError(t, employee(viewer.Claims{Subject: "alice"}))
	require.Error(t, employee(viewer.Claims{Name: "Alice", Roles: []string{"staff"}}))
}

func TestSetRolesProviderErrors(t *testing.T) {
	c, f, m := serveVisitors(t)
	set := func(err error) error {
		f.visitors.fail(err)
		return setRoles(t, c, m.mint(t, "alice", nil, "notes", time.Now()), visitorID, "premium")
	}
	err := set(ErrNoVisitor)
	assert.Equal(t, "E-RUN-029", coded(t, err).Code)
	assert.Equal(t, connect.CodeNotFound, connect.CodeOf(err))

	err = set(connect.NewError(connect.CodeUnavailable, errors.New("try again")))
	assert.Equal(t, connect.CodeUnavailable, connect.CodeOf(err))
	require.ErrorContains(t, err, "try again")

	err = set(errors.New("db at 10.0.0.7: Ana"))
	assert.Equal(t, connect.CodeInternal, connect.CodeOf(err))
	assert.NotContains(t, err.Error(), "10.0.0.7")
}
