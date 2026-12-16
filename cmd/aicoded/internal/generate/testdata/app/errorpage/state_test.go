package errorpage

import (
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"aicoded.dev/framework/web"
)

// Data may outlive the answer, when the server already uses the request for something else.
func TestStateKeepsOnlyTheFailure(t *testing.T) {
	p := NewRoute(&DP{})
	s, want := p.NewState(), p.NewState().(*state)
	want.failure = web.Failure{Status: 404, Path: "/nowhere"}
	r := &web.Request{Request: httptest.NewRequestWithContext(t.Context(), http.MethodGet, "/nowhere", nil)}
	require.NoError(t, s.Data(t.Context(), r, want.failure))
	assert.Equal(t, want, s)
}
