package web

import (
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"

	"aicoded.dev/framework/internal/routecases"
)

func TestRouterServesCases(t *testing.T) {
	for _, c := range routecases.Cases {
		routes := map[string]Route{}
		for _, f := range c.Folders {
			r := &fakeRoute{name: f, access: Access{Roles: []string{"*"}}, log: &callLog{}}
			if !slices.Contains(c.Keys, accessKey(f)) {
				r.layout, r.children = true, defaultPage(f, c.Folders)
			}
			routes[f] = r
		}
		w := httptest.NewRecorder()
		New(routes, Options{}).ServeHTTP(w, request(http.MethodGet, c.Path, "alice", nil))
		if c.Want == "" {
			assert.NotEqual(t, http.StatusOK, w.Code, "%v at %s", c.Folders, c.Path)
			continue
		}
		assert.Equal(t, http.StatusOK, w.Code, "%v at %s", c.Folders, c.Path)
		assert.Equal(t, c.Want, accessKey(w.Header().Get("X-Route")), "%v at %s", c.Folders, c.Path)
	}
}

// accessKey returns the access key of the page folder f: /notes/n_id becomes /notes/{id}.
func accessKey(f string) string {
	segs := segments(f)
	for i, s := range segs {
		if name, _, ok := paramFolder(s); ok {
			segs[i] = "{" + name + "}"
		}
	}
	return "/" + strings.Join(segs, "/")
}

// defaultPage returns the first folder right below f in folders that is not a parameter folder,
// relative to f, or "".
func defaultPage(f string, folders []string) string {
	for _, g := range folders {
		if rest, ok := strings.CutPrefix(g, f+"/"); ok && !strings.Contains(rest, "/") {
			if _, _, param := paramFolder(rest); !param {
				return rest
			}
		}
	}
	return ""
}
