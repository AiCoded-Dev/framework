package web

import (
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"

	"aicoded.dev/framework/internal/routecases"
	"aicoded.dev/framework/manifest"
	"aicoded.dev/framework/runnerproto"
)

func TestRouterServesCases(t *testing.T) {
	for _, c := range routecases.Cases {
		routes := map[string]Route{}
		for _, f := range c.Folders {
			r := &fakeRoute{name: f, access: Access{Roles: []string{"*"}}, log: &callLog{}}
			if !slices.Contains(c.Keys, accessKey(f)) || slices.Contains(c.Layouts, f) {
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

// An anonymous request reaches exactly the public paths. A fake page has no live values, so on a
// public live path the checks pass and the handler answers 404 instead of upgrading.
func TestMuxPublicCases(t *testing.T) {
	for _, c := range routecases.Cases {
		routes := map[string]Route{}
		for _, f := range c.Folders {
			r := &fakeRoute{name: f, access: Access{Roles: []string{"*"}}, log: &callLog{}}
			if slices.Contains(c.PublicKeys, accessKey(f)) {
				r.access = Access{Public: true}
			}
			if slices.Contains(c.NoRule, f) {
				r.access = Access{}
			}
			if !slices.Contains(c.Keys, accessKey(f)) || slices.Contains(c.Layouts, f) {
				r.layout, r.children = true, defaultPage(f, c.Folders)
			}
			routes[f] = r
		}
		r := request(http.MethodGet, c.Path, "", nil)
		live := strings.HasSuffix(r.URL.Path, liveSuffix)
		if live {
			r.Header.Set("Connection", "Upgrade")
			r.Header.Set("Upgrade", "websocket")
			r.Header.Set(runnerproto.SameOriginHeader, runnerproto.SameOriginValue)
		}
		w := httptest.NewRecorder()
		h := New(routes, Options{})
		h.ServeHTTP(w, r)
		_, _, _, known := h.(*mux).match(strings.TrimSuffix(r.URL.Path, liveSuffix))
		switch {
		case !c.Public && !known:
			assert.Equal(t, http.StatusNotFound, w.Code, "%v at %s", c.Folders, c.Path)
		case !c.Public:
			assert.Equal(t, http.StatusUnauthorized, w.Code, "%v at %s", c.Folders, c.Path)
		case live:
			assert.Equal(t, http.StatusNotFound, w.Code, "%v at %s", c.Folders, c.Path)
		default:
			assert.Contains(t, []int{http.StatusOK, http.StatusFound}, w.Code, "%v at %s", c.Folders, c.Path)
		}
	}
}

func TestMatchRouteUsesRouterPaths(t *testing.T) {
	keys := map[string]manifest.Access{"/notes/{id}": {}}
	assert.Equal(t, "/notes/{id}", manifest.MatchRoute(keys, "/notes/12"+liveSuffix))
	assert.Equal(t, manifest.TargetAssets, manifest.MatchRoute(keys, assetsPrefix+"x.js"))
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
		if rest, ok := strings.CutPrefix(g, strings.TrimSuffix(f, "/")+"/"); ok && rest != "" && !strings.Contains(rest, "/") {
			if _, _, param := paramFolder(rest); !param {
				return rest
			}
		}
	}
	return ""
}
