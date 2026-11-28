package manifest

import (
	"net/url"
	"strings"
)

// What MatchRoute and Routes.Match return for the framework's assets and for a path that matches no page.
const (
	TargetAssets = "assets"
	TargetOther  = "other"
)

const (
	assetsPrefix = "/_aicoded/assets/"
	liveSuffix   = "/__ws"
)

// MatchRoute returns the key of access whose page the pages handler serves at path, a request
// target such as an http.Request's RequestURI: an escaped path with an optional query. A page's
// live connection, at the page's path followed by /__ws, matches the page. It returns
// TargetAssets for a path under /_aicoded/assets/ and TargetOther for a path that matches no
// key. The result is always a key of access or one of these constants, never text from path.
//
// Keys do not say whether a parameter takes only numbers, so a key may match a path where the
// pages handler answers 404. A caller that matches many paths against the same keys uses
// NewRoutes once instead.
func MatchRoute(access map[string]Access, path string) string {
	return NewRoutes(access).Match(path)
}

// Routes is the compiled form of the keys of an access section, safe for concurrent use.
type Routes struct {
	root routeNode
}

// NewRoutes compiles the keys of access for Match.
func NewRoutes(access map[string]Access) *Routes {
	r := &Routes{}
	for k := range access {
		r.root.add(k)
	}
	return r
}

// Match returns what MatchRoute returns for path and the keys r was compiled from.
func (r *Routes) Match(path string) string {
	u, err := url.ParseRequestURI(path)
	if err != nil {
		return TargetOther
	}
	if strings.HasPrefix(u.Path, assetsPrefix) {
		return TargetAssets
	}
	n := &r.root
	for _, seg := range routeSegments(strings.TrimSuffix(u.Path, liveSuffix)) {
		if seg == "" {
			return TargetOther
		}
		next := n.static[seg]
		if next == nil {
			next = n.param
		}
		if next == nil {
			return TargetOther
		}
		n = next
	}
	if n.key == "" {
		return TargetOther
	}
	return n.key
}

// routeNode is one folder of the access keys: its static folders by name, its parameter folder
// and the key of the page at it.
type routeNode struct {
	static map[string]*routeNode
	param  *routeNode
	key    string
}

// add puts key into the tree below n. A key with an empty segment matches no path and is left
// out; of two keys at the same folder, which differ only in parameter names, the smaller one
// stays.
func (n *routeNode) add(key string) {
	segs := routeSegments(key)
	for _, seg := range segs {
		if seg == "" {
			return
		}
	}
	for _, seg := range segs {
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
		n.key = key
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
