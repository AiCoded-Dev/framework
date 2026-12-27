package dev

import (
	"context"
	"net/http"
	"net/url"
	"path"
	"slices"
	"strings"
	"sync"

	"aicoded.dev/framework/manifest"
	"aicoded.dev/framework/runnerproto/server"
)

const (
	// visitorCookie holds the id of the test visitor signed in to an app.
	visitorCookie     = "aicoded_dev_visitor"
	visitorPrefix     = "/_aicoded/visitor/"
	visitorLoginPath  = visitorPrefix + "login"
	visitorLogoutPath = visitorPrefix + "logout"
)

// TestVisitor is a visitor that aicoded dev signs in without a provider.
type TestVisitor struct {
	ID, Name, Email string
	EmailVerified   bool
	Roles           []string
}

// TestVisitors returns the test visitors of the app of m, none when it has no visitor login:
// vis_test, vis_no-email, who has no email, and vis_role-<role> for each of visitors.roles.
func TestVisitors(m manifest.Manifest) []TestVisitor {
	if m.Visitors == nil {
		return nil
	}
	vs := []TestVisitor{
		{ID: "vis_test", Name: "Test visitor", Email: "test@example.com", EmailVerified: true},
		{ID: "vis_no-email", Name: "Visitor without an email"},
	}
	for _, r := range m.Visitors.Roles {
		vs = append(vs, TestVisitor{ID: "vis_role-" + r, Name: "Visitor with the role " + r, Email: "role-" + r + "@example.com",
			EmailVerified: true, Roles: []string{r}})
	}
	return vs
}

// visitorStore keeps the test visitors of one app, the roles the app gave them and their live
// connections, for the life of aicoded dev and across the app's restarts.
type visitorStore struct {
	mu       sync.Mutex
	visitors []TestVisitor
	declared []string            // visitors.roles
	roles    map[string][]string // by id, of each visitor whose roles the app set
	live     map[*context.CancelFunc]string
}

func newVisitorStore() *visitorStore {
	return &visitorStore{roles: map[string][]string{}, live: map[*context.CancelFunc]string{}}
}

// declare makes the visitors those of m, the app's latest permission list. Roles the app gave
// stay, and count while m declares them.
func (s *visitorStore) declare(m manifest.Manifest) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.visitors, s.declared = TestVisitors(m), nil
	if m.Visitors != nil {
		s.declared = m.Visitors.Roles
	}
}

// all returns the app's visitors with the roles each has now, none when it has no visitor login.
func (s *visitorStore) all() []TestVisitor {
	s.mu.Lock()
	defer s.mu.Unlock()
	vs := slices.Clone(s.visitors)
	for i, v := range vs {
		if set, ok := s.roles[v.ID]; ok {
			vs[i].Roles = slices.DeleteFunc(slices.Clone(set), func(r string) bool { return !slices.Contains(s.declared, r) })
		}
	}
	return vs
}

// find returns the visitor id with the roles it has now.
func (s *visitorStore) find(id string) (TestVisitor, bool) {
	vs := s.all()
	i := slices.IndexFunc(vs, func(v TestVisitor) bool { return v.ID == id })
	if i < 0 {
		return TestVisitor{}, false
	}
	return vs[i], true
}

// SetRoles replaces the roles of the visitor id and ends its live connections.
func (s *visitorStore) SetRoles(_ context.Context, id string, roles []string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if !slices.ContainsFunc(s.visitors, func(v TestVisitor) bool { return v.ID == id }) {
		return server.ErrNoVisitor
	}
	s.roles[id] = slices.Clone(roles)
	s.end(id)
	return nil
}

// track has cancel called when the live connections of the visitor id end, until the function it
// returns is called. A caller tracks a connection before it reads the visitor's roles, so that no
// change of them is missed.
func (s *visitorStore) track(id string, cancel context.CancelFunc) (untrack func()) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.live[&cancel] = id
	return func() {
		s.mu.Lock()
		defer s.mu.Unlock()
		delete(s.live, &cancel)
	}
}

// signOut ends the live connections of the visitor id, and none when id is empty, for a browser
// with no visitor. A connection opened later with the old cookie is not closed.
func (s *visitorStore) signOut(id string) {
	if id == "" {
		return
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	s.end(id)
}

// end ends the live connections of the visitor id. The caller holds s.mu.
func (s *visitorStore) end(id string) {
	for cancel, owner := range s.live {
		if owner == id {
			(*cancel)()
		}
	}
}

// anyVisitor takes every change of roles and keeps none: the delivery pipeline names the visitors
// of its simulated attacks, and their roles, in each token it asks for.
type anyVisitor struct{}

func (anyVisitor) SetRoles(context.Context, string, []string) error { return nil }

// visitor answers r, whose path starts with visitorPrefix, for the app of s: it signs a test
// visitor in or out. It answers 404 to any other path, and to every path of an app without
// visitor login.
func (s *visitorStore) visitor(w http.ResponseWriter, r *http.Request) {
	visitors := s.all()
	login := r.URL.Path == visitorLoginPath
	switch {
	case len(visitors) == 0 || !login && r.URL.Path != visitorLogoutPath:
		http.NotFound(w, r)
		return
	case login && (r.Method == http.MethodGet || r.Method == http.MethodHead):
		page(w, http.StatusOK, "visitors", visitors)
		return
	case r.Method != http.MethodPost:
		allow := http.MethodPost
		if login {
			allow = "GET, HEAD, POST"
		}
		w.Header().Set("Allow", allow)
		http.Error(w, http.StatusText(http.StatusMethodNotAllowed), http.StatusMethodNotAllowed)
		return
	case !sameOrigin(r):
		http.Error(w, "cross-site request refused", http.StatusForbidden)
		return
	}
	c := &http.Cookie{Name: visitorCookie, Path: "/", MaxAge: -1, Secure: true, HttpOnly: true, SameSite: http.SameSiteLaxMode}
	to := "/"
	if login {
		id := r.PostFormValue("id")
		if !slices.ContainsFunc(visitors, func(v TestVisitor) bool { return v.ID == id }) {
			http.Error(w, "unknown test visitor", http.StatusBadRequest)
			return
		}
		c.Value, c.MaxAge = id, 0
		to = returnPath(r.URL.Query().Get("return"))
	}
	s.signOut(visitorID(r))
	http.SetCookie(w, c)
	http.Redirect(w, r, to, http.StatusSeeOther) //nolint:gosec // G710: to is "/" or returnPath, which only passes paths of the app itself
}

// visitorID returns the id in the visitor cookie of r, or "".
func visitorID(r *http.Request) string {
	c, err := r.Cookie(visitorCookie)
	if err != nil {
		return ""
	}
	return c.Value
}

// loginFor returns the address of the login page that leads back to the page r asks for.
func loginFor(r *http.Request) string {
	u := url.URL{Path: visitorLoginPath, RawQuery: url.Values{"return": {r.URL.RequestURI()}}.Encode()}
	return u.String()
}

// returnPath returns p when it is the path, with an optional query, of a page of the app's own, and
// / for anything a browser could take for another site and for a path under /_aicoded/, before or
// after its dot segments are resolved. ParseRequestURI refuses control characters.
func returnPath(p string) string {
	u, err := url.ParseRequestURI(p)
	raw, _, _ := strings.Cut(p, "?")
	if err != nil || !strings.HasPrefix(raw, "/") || strings.HasPrefix(raw, "//") || strings.Contains(raw, `\`) ||
		strings.HasPrefix(u.Path, "/_aicoded/") || strings.HasPrefix(path.Clean(u.Path)+"/", "/_aicoded/") {
		return "/"
	}
	return p
}
