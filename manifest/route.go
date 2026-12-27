package manifest

import (
	"net/url"
	"strings"
)

// What MatchRoute and Routes.Match return for the framework's assets, with the app's own
// /robots.txt and /favicon.ico, and for a path that matches no page.
const (
	TargetAssets = "assets"
	TargetOther  = "other"
)

// SitemapPath is the path of the sitemap that an app serves when its root page's data provider has
// a Sitemap method.
const SitemapPath = "/sitemap.xml"

const (
	assetsPrefix = "/_aicoded/assets/"
	liveSuffix   = "/__ws"
)

// rootFiles are the paths of the files an app may have in pages/ and serves at its root.
var rootFiles = map[string]bool{"/robots.txt": true, "/favicon.ico": true}

// PageKind says whom the page at a path is for.
type PageKind int

const (
	// NoPage is the kind of TargetAssets and of a path that matches no key.
	NoPage PageKind = iota
	// EmployeesPage opens to a viewer signed in through the company login.
	EmployeesPage
	// PublicPage opens to anyone and learns nothing of who opens it.
	PublicPage
	// OptionalPage opens to anyone and learns who the visitor is when one is signed in.
	OptionalPage
	// VisitorsPage opens only to a visitor signed in through visitor login.
	VisitorsPage
)

// Kind returns whom the page of a is for, never NoPage. An entry that Parse refuses gets the
// narrower of the kinds it could mean: an employees' page when it has require, an unknown visitor,
// visitor: optional without public, or public with guard, shared or visitor_roles, and a visitors'
// page when it is both public and visitor: required.
func (a Access) Kind() PageKind {
	switch {
	case len(a.Require) > 0:
		return EmployeesPage
	case a.Visitor == VisitorRequired:
		return VisitorsPage
	case a.Guard || a.Shared || len(a.VisitorRoles) > 0:
		return EmployeesPage
	case a.Public && a.Visitor == VisitorOptional:
		return OptionalPage
	case a.Public && a.Visitor == "":
		return PublicPage
	}
	return EmployeesPage
}

// MatchRoute returns the key of access whose page the pages handler serves at path, a request
// target such as an http.Request's RequestURI: an escaped path with an optional query. A page's
// live connection, at the page's path followed by /__ws, matches the page. It returns
// TargetAssets for a path under /_aicoded/assets/ and for /robots.txt and /favicon.ico, whether or
// not the app has such a file and a key matches them, and TargetOther for a path that matches no
// key. The result is always a key of access or one of these constants, never text from path.
//
// Keys do not say whether a parameter takes only numbers, so a key may match a path where the
// pages handler answers 404. A caller that matches many paths against the same keys uses
// NewRoutes once instead.
func MatchRoute(access map[string]Access, path string) string {
	return NewRoutes(access).Match(path)
}

// Routes is the compiled form of an access section, safe for concurrent use.
type Routes struct {
	root routeNode
}

// NewRoutes compiles the keys of access and the kind of each entry.
func NewRoutes(access map[string]Access) *Routes {
	r := &Routes{}
	for k, a := range access {
		r.root.add(k, a.Kind())
	}
	return r
}

// Match returns what MatchRoute returns for path and the keys r was compiled from.
func (r *Routes) Match(path string) string {
	n, assets := r.find(path)
	switch {
	case assets:
		return TargetAssets
	case n == nil || n.key == "":
		return TargetOther
	}
	return n.key
}

// Kind returns the kind of the entry whose key is Match(path), and NoPage for TargetAssets and
// TargetOther. NoPage does not mean that the path is open to anyone: it is also the kind of a
// folder without a key above an employees' page. Unknown tells such a folder from an unknown path.
func (r *Routes) Kind(path string) PageKind {
	n, _ := r.find(path)
	if n == nil {
		return NoPage
	}
	return n.kind
}

// Public reports whether Kind(path) is PublicPage or OptionalPage, the pages open to anyone.
func (r *Routes) Public(path string) bool {
	k := r.Kind(path)
	return k == PublicPage || k == OptionalPage
}

// Unknown reports whether path matches no key and no key below the folder at path is of an
// employees' page. It is true for a path that does not parse and false for TargetAssets. A
// folder above an employees' page is not unknown, since it may be a layout, which has no key
// and opens its default page.
func (r *Routes) Unknown(path string) bool {
	n, assets := r.find(path)
	return !assets && (n == nil || n.key == "" && !n.closed)
}

// find returns the node of the folder at path, which may have no key, or nil when no key is at
// or below it, and whether path is one of TargetAssets.
func (r *Routes) find(path string) (*routeNode, bool) {
	u, err := url.ParseRequestURI(path)
	if err != nil {
		return nil, false
	}
	if strings.HasPrefix(u.Path, assetsPrefix) || rootFiles[u.Path] {
		return nil, true
	}
	n := &r.root
	for _, seg := range routeSegments(strings.TrimSuffix(u.Path, liveSuffix)) {
		if seg == "" {
			return nil, false
		}
		next := n.static[seg]
		if next == nil {
			next = n.param
		}
		if next == nil {
			return nil, false
		}
		n = next
	}
	return n, false
}

// routeNode is one folder of the access keys: its static folders by name, its parameter folder and
// the key of the page at it, if any. kind is the kind of the entry of key, NoPage without one, and
// closed whether a key below the folder is of an employees' page.
type routeNode struct {
	static map[string]*routeNode
	param  *routeNode
	key    string
	kind   PageKind
	closed bool
}

// add puts key, whose entry is of kind, into the tree below n. A key with an empty segment
// matches no path and is left out; of two keys at the same folder, which differ only in
// parameter names, the smaller one stays.
func (n *routeNode) add(key string, kind PageKind) {
	segs := routeSegments(key)
	for _, seg := range segs {
		if seg == "" {
			return
		}
	}
	for _, seg := range segs {
		n.closed = n.closed || kind == EmployeesPage
		if len(seg) > 2 && seg[0] == '{' && seg[len(seg)-1] == '}' {
			if n.param == nil {
				n.param = &routeNode{}
			}
			n = n.param
			continue
		}
		if n.static == nil {
			n.static = map[string]*routeNode{}
		}
		next := n.static[seg]
		if next == nil {
			next = &routeNode{}
			n.static[seg] = next
		}
		n = next
	}
	if n.key == "" || key < n.key {
		n.key, n.kind = key, kind
	}
}

// routeSegments splits p into its segments as the pages handler does: slashes at either end are
// dropped and an empty path has none.
func routeSegments(p string) []string {
	p = strings.Trim(p, "/")
	if p == "" {
		return nil
	}
	return strings.Split(p, "/")
}
