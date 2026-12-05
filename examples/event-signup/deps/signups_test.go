package deps

import (
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"aicoded.dev/framework/sqldb/sqltest"
)

func TestSignupProblems(t *testing.T) {
	for _, c := range []struct{ name, email, nameProblem, emailProblem string }{
		{"Ann Lee", "ann@example.com", "", ""},
		{"", "ann@example.com", "Enter your name.", ""},
		{strings.Repeat("a", 101), "ann@example.com", "Use at most 100 characters.", ""},
		{"Ann Lee", "Ann <ann@example.com>", "", "Enter an email address."},
		{"Ann Lee", "not an address", "", "Enter an email address."},
		{"Ann Lee", strings.Repeat("a", 250) + "@example.com", "", "Use at most 254 characters."},
	} {
		nameProblem, emailProblem := SignupProblems(c.name, c.email)
		assert.Equal(t, []string{c.nameProblem, c.emailProblem}, []string{nameProblem, emailProblem}, c)
	}
}

func TestSignups(t *testing.T) {
	db := sqltest.Open(t)
	_, err := db.ExecContext(t.Context(), "DELETE FROM signups")
	require.NoError(t, err)
	d := &Deps{DB: db}
	ann, err := d.AddSignup(t.Context(), "Ann Lee", "ann@example.com", Morning)
	require.NoError(t, err)
	bo, err := d.AddSignup(t.Context(), "Bo Chan", "bo@example.org", Afternoon)
	require.NoError(t, err)
	_, err = d.AddSignup(t.Context(), "Cy", "cy@example.org", "evening")
	require.Error(t, err, "a session is morning or afternoon")

	got, err := d.Signups(t.Context())
	require.NoError(t, err)
	require.Len(t, got, 2)
	assert.Equal(t, []int64{bo, ann}, []int64{got[0].ID, got[1].ID}, "newest first")
	assert.Equal(t, Signup{ID: ann, Name: "Ann Lee", Email: "ann@example.com", Session: Morning, Created: got[1].Created}, got[1])
}
