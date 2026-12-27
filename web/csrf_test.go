package web

import (
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"

	"aicoded.dev/framework/internal/identity"
	"aicoded.dev/framework/internal/runner"
)

var testKey = []byte("0123456789abcdef0123456789abcdef")

func TestCSRF(t *testing.T) {
	now := time.Unix(1_800_000_000, 0)
	tok := mintCSRF(testKey, viewerForms, "notes", "alice", now)
	assert.True(t, verifyCSRF(testKey, viewerForms, "notes", "alice", tok, now))
	assert.True(t, verifyCSRF(testKey, viewerForms, "notes", "alice", tok, now.Add(csrfLifetime)))
	assert.True(t, verifyCSRF(testKey, viewerForms, "notes", "alice", tok, now.Add(-csrfSkew+time.Second)))
	assert.NotEqual(t, tok, mintCSRF(testKey, viewerForms, "notes", "alice", now), "nonce")

	assert.False(t, verifyCSRF(testKey, viewerForms, "notes", "bob", tok, now), "other viewer")
	assert.False(t, verifyCSRF(testKey, viewerForms, "other", "alice", tok, now), "other app")
	assert.False(t, verifyCSRF([]byte("another key, also 32 bytes long!"), viewerForms, "notes", "alice", tok, now), "other key")
	assert.False(t, verifyCSRF(testKey, viewerForms, "notes", "alice", tok, now.Add(csrfLifetime+time.Second)), "expired")
	assert.False(t, verifyCSRF(testKey, viewerForms, "notes", "alice", tok, now.Add(-csrfSkew-time.Second)), "from the future")
	assert.False(t, verifyCSRF(testKey, viewerForms, "notes", "", mintCSRF(testKey, viewerForms, "notes", "", now), now), "no viewer")
	assert.False(t, verifyCSRF(testKey, visitorForms, "notes", "alice", tok, now), "a viewer's token for a visitor")
	assert.False(t, verifyCSRF(testKey, viewerForms, "notes", "vis_a", mintCSRF(testKey, visitorForms, "notes", "vis_a", now), now), "a visitor's token for a viewer")

	parts := strings.Split(tok, ".")
	later := parts[0] + "." + "1800003600" + "." + parts[2]
	assert.False(t, verifyCSRF(testKey, viewerForms, "notes", "alice", later, now), "changed issue time")
	for _, bad := range []string{"", "a.b", "a.b.c", tok + ".x", strings.Repeat("A", 200), parts[0] + "." + parts[1] + "."} {
		assert.False(t, verifyCSRF(testKey, viewerForms, "notes", "alice", bad, now), "%q", bad)
	}
}

// Forms that were open before a release keep working after it.
func TestViewerTokenFormat(t *testing.T) {
	const tok = "AAAAAAAAAAAAAAAAAAAAAA.1800000000.2mnjNbbwiDaNxeA2CjVqGJlbCEtQKKTmoTIywy9IzU4"
	assert.True(t, verifyCSRF(testKey, viewerForms, "notes", "alice", tok, time.Unix(1_800_000_000, 0)))
}

func TestRequestCSRFToken(t *testing.T) {
	session := &runner.Session{App: "notes", CSRFKey: testKey}
	r := &Request{session: session, viewer: identity.Identity{Subject: "alice"}}
	tok := r.CSRFToken()
	assert.Equal(t, tok, r.CSRFToken())
	assert.True(t, verifyCSRF(testKey, viewerForms, "notes", "alice", tok, time.Now()))

	r = &Request{session: session, visitor: identity.Visitor{ID: "vis_a"}}
	assert.True(t, verifyCSRF(testKey, visitorForms, "notes", "vis_a", r.CSRFToken(), time.Now()))
	assert.Empty(t, (&Request{session: session}).CSRFToken(), "no one")
}
