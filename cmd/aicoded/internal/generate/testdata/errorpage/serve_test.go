package pages

import (
	"net/http"
	"net/http/httptest"
	"regexp"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"aicoded.dev/framework/internal/runner"
)

// get asks the app for target as a visitor who is not signed in.
func get(t *testing.T, target string) (int, string) {
	ctx := runner.With(t.Context(), &runner.Session{App: "site", CSRFKey: make([]byte, 32)})
	w := httptest.NewRecorder()
	open().ServeHTTP(w, httptest.NewRequestWithContext(ctx, http.MethodGet, "http://site.test"+target, nil))
	return w.Code, w.Body.String()
}

func TestServe(t *testing.T) {
	for target, want := range map[string]struct {
		status int
		body   string
	}{
		"/nowhere":           {404, "<h1>No such page</h1> <p>This page does not exist.</p>"},
		"/closed":            {503, "<h1>Something is wrong</h1> <p>Open 9 &lt; 17 &amp; later</p>"},
		"/%5Cevil.example":   {404, `<a href="/%5cevil.example">`},
		"//evil.example":     {404, `<a href="/evil.example">`},
		"/errorpage":         {200, "<p>An ordinary page</p>"},
		"/errorpage/nothing": {404, "<h1>No such page</h1>"},
	} {
		status, body := get(t, target)
		assert.Equal(t, want.status, status, target)
		assert.Contains(t, body, want.body, target)
	}
}

func TestAssets(t *testing.T) {
	_, body := get(t, "/nowhere")
	files := regexp.MustCompile(`(?:href|src)="(/_aicoded/assets/errorpage/[^"]+)"`).FindAllStringSubmatch(body, -1)
	require.Len(t, files, 3, "the style, the script and the image")
	for _, f := range files {
		status, _ := get(t, f[1])
		assert.Equal(t, http.StatusOK, status, f[1])
	}
}
