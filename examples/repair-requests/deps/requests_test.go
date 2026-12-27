package deps

import (
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"aicoded.dev/framework/auth"
	"aicoded.dev/framework/sqldb/sqltest"
)

var (
	ana = auth.SiteVisitor{ID: "vis_ana", Name: "Ana", Email: "ana@example.com", EmailVerified: true}
	// other says it has ana's name and address, which its login provider does not vouch for.
	other = auth.SiteVisitor{ID: "vis_other", Name: "Ana", Email: "ana@example.com"}
)

func TestCanOpen(t *testing.T) {
	assert.True(t, CanOpen(ana, Request{Visitor: "vis_ana"}))
	assert.False(t, CanOpen(other, Request{Visitor: "vis_ana", Name: "Ana", Email: "ana@example.com"}), "a name and an address prove nothing")
	assert.False(t, CanOpen(auth.SiteVisitor{}, Request{}), "no one opens nothing, not even a request with no visitor")
}

func TestFrom(t *testing.T) {
	assert.Equal(t, "Ana, ana@example.com", Request{Name: "Ana", Email: "ana@example.com", EmailVerified: true}.From())
	assert.Equal(t, "Ana, ana@example.com (not verified)", Request{Name: "Ana", Email: "ana@example.com"}.From())
	assert.Equal(t, "No name, no email address", Request{}.From())
}

func TestTextProblems(t *testing.T) {
	for _, c := range []struct{ title, details, titleProblem, detailsProblem string }{
		{"Bicycle", "The chain slips.", "", ""},
		{"", "", "Say what needs repair.", "Describe the problem."},
		{strings.Repeat("é", 101), strings.Repeat("é", 2001), "Use at most 100 characters.", "Use at most 2000 characters."},
	} {
		titleProblem, detailsProblem := TextProblems(c.title, c.details)
		assert.Equal(t, []string{c.titleProblem, c.detailsProblem}, []string{titleProblem, detailsProblem}, c)
	}
}

func TestRequests(t *testing.T) {
	db := sqltest.Open(t)
	ctx := t.Context()
	_, err := db.ExecContext(ctx, "DELETE FROM requests")
	require.NoError(t, err)
	d := &Deps{DB: db}
	bicycle, err := d.AddRequest(ctx, ana, "Bicycle", "The chain slips.")
	require.NoError(t, err)
	lamp, err := d.AddRequest(ctx, other, "Lamp", "It flickers.")
	require.NoError(t, err)

	mine, err := d.RequestsOf(ctx, ana)
	require.NoError(t, err)
	require.Len(t, mine, 1, "a visitor sees only their own requests, whatever another one's address says")
	assert.Equal(t, Request{ID: bicycle, Visitor: "vis_ana", Name: "Ana", Email: "ana@example.com", EmailVerified: true,
		Title: "Bicycle", Details: "The chain slips.", Created: mine[0].Created}, mine[0])
	all, err := d.AllRequests(ctx)
	require.NoError(t, err)
	require.Len(t, all, 2)
	assert.Equal(t, []int64{lamp, bicycle}, []int64{all[0].ID, all[1].ID}, "newest first")

	_, err = d.Request(ctx, lamp+1)
	require.ErrorIs(t, err, ErrNoRequest)
	_, err = d.AddRequest(ctx, auth.SiteVisitor{}, "Chair", "A leg is loose.")
	require.ErrorIs(t, err, ErrNoVisitor)
	_, err = d.RequestsOf(ctx, auth.SiteVisitor{})
	require.ErrorIs(t, err, ErrNoVisitor)
}
