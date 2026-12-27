package generate

import (
	"bytes"
	"fmt"
	"maps"
	"reflect"
	"slices"
	"strings"

	"go.yaml.in/yaml/v3"

	"aicoded.dev/framework/internal/errs"
	"aicoded.dev/framework/internal/yamldoc"
	"aicoded.dev/framework/manifest"
)

// manifestFile is the app's permission list.
const manifestFile = "aicoded.yaml"

// accessMarker is the comment the generator writes above the access section.
const accessMarker = "# access is written by aicoded generate from <ssr:access>; do not edit it"

// accessEntry is what the permission list says about one page. Visitor is "",
// manifest.VisitorRequired or manifest.VisitorOptional.
type accessEntry struct {
	Require      []string
	Guard        bool
	Shared       bool
	Calls        []string
	Public       bool
	Visitor      string
	VisitorRoles []string
}

// accessMap returns the access entry of every page, keyed by URL pattern. A layout with pages
// below it only redirects and has no entry, unless its path is public or for visitors: opening it
// must not ask for the company login.
func accessMap(routes []*Route) map[string]accessEntry {
	byPath := routeIndex(routes)
	out := map[string]accessEntry{}
	for _, r := range routes {
		if !redirects(r, byPath) || onPublicPath(r.Path, byPath) || onVisitorPath(r.Path, byPath) {
			out[pattern(r.Path)] = accessOf(r, byPath)
		}
	}
	return out
}

// routeIndex returns routes by path.
func routeIndex(routes []*Route) map[string]*Route {
	byPath := make(map[string]*Route, len(routes))
	for _, r := range routes {
		byPath[r.Path] = r
	}
	return byPath
}

// redirects reports whether r is a layout with pages below it, which only redirects to one of
// them.
func redirects(r *Route, byPath map[string]*Route) bool {
	return r.Template.GetContentNode() != nil && hasPagesBelow(r.Path, byPath)
}

// accessOf returns the access entry of the route r. On a public path it is public and has no
// rules, and says when the page learns who the visitor is. Otherwise every rule on the path but
// "*", role="public" and role="visitor" without visitor roles is listed, root first, each as its
// roles joined by "|": in visitor_roles on a visitors' path, and in require elsewhere. Guard tells
// whether a Guard runs on the path; shared tells whether the nearest template from the route's own
// up to its deepest parameter folder that declares guard="true" or shared="true" declares
// shared="true". calls names the calls of the routes that render the page.
func accessOf(r *Route, byPath map[string]*Route) accessEntry {
	var e accessEntry
	segs := segments(r.Path)
	e.Public = onPublicPath(r.Path, byPath)
	visitors := onVisitorPath(r.Path, byPath)
	switch {
	case e.Public && r.Template.Access().VisitorOptional:
		e.Visitor = manifest.VisitorOptional
	case visitors:
		e.Visitor = manifest.VisitorRequired
	}
	if !e.Public {
		for i := 0; i <= len(segs); i++ {
			x := byPath["/"+strings.Join(segs[:i], "/")]
			if x == nil || x.Template.Access() == nil {
				continue
			}
			a := x.Template.Access()
			e.Guard = e.Guard || a.Guard
			rules, roles := &e.Require, a.Roles
			if visitors {
				rules, roles = &e.VisitorRoles, a.VisitorRoles
			}
			if len(roles) == 0 || slices.Contains(roles, "*") {
				continue
			}
			rule := strings.Join(slices.Compact(slices.Sorted(slices.Values(roles))), "|")
			if !slices.Contains(*rules, rule) {
				*rules = append(*rules, rule)
			}
		}
		if !visitors && len(e.Require) == 0 {
			e.Require = []string{"*"}
		}
		e.Shared = shared(segs, byPath)
	}
	calls := map[string]bool{}
	for _, x := range chain(r.Path, byPath) {
		for _, c := range x.Template.Calls() {
			calls[c.Name] = true
		}
	}
	if len(calls) > 0 {
		e.Calls = slices.Sorted(maps.Keys(calls))
	}
	return e
}

// onPublicPath reports whether the path to the route at p is public: the route's own rule is
// role="public", and so is every rule above it.
func onPublicPath(p string, byPath map[string]*Route) bool {
	if a := byPath[p].Template.Access(); a == nil || !a.Public {
		return false
	}
	segs := segments(p)
	for i := range segs {
		if x := byPath["/"+strings.Join(segs[:i], "/")]; x != nil && x.Template.Access() != nil && !x.Template.Access().Public {
			return false
		}
	}
	return true
}

// onVisitorPath reports whether the path to the route at p is for visitors: every rule on it is
// role="public" or role="visitor", and at least one is role="visitor".
func onVisitorPath(p string, byPath map[string]*Route) bool {
	segs := segments(p)
	visitor := false
	for i := 0; i <= len(segs); i++ {
		x := byPath["/"+strings.Join(segs[:i], "/")]
		if x == nil || x.Template.Access() == nil {
			continue
		}
		a := x.Template.Access()
		if !a.Public && !a.Visitor {
			return false
		}
		visitor = visitor || a.Visitor
	}
	return visitor
}

// shared reports whether the nearest template from the route at segs up to its deepest
// parameter folder that says whose records the route shows declares shared="true".
func shared(segs []string, byPath map[string]*Route) bool {
	param := deepestParam(segs)
	if param < 0 {
		return false
	}
	for i := len(segs); i > param; i-- {
		if x := byPath["/"+strings.Join(segs[:i], "/")]; x != nil && declares(x) {
			return x.Template.Access().Shared
		}
	}
	return false
}

// pattern returns the URL pattern of the route at p: /notes/n_id becomes /notes/{id}.
func pattern(p string) string {
	segs := segments(p)
	for i, s := range segs {
		if isParam(s) {
			segs[i] = "{" + s[2:] + "}"
		}
	}
	return "/" + strings.Join(segs, "/")
}

// accessSection renders the access section of the permission list, marker comment included.
func accessSection(m map[string]accessEntry) ([]byte, error) {
	body := &yaml.Node{Kind: yaml.MappingNode}
	for _, k := range slices.Sorted(maps.Keys(m)) {
		e := m[k]
		v := &yaml.Node{Kind: yaml.MappingNode}
		if e.Public {
			v.Content = append(v.Content, plain("public"), yes())
		}
		if e.Visitor != "" {
			v.Content = append(v.Content, plain("visitor"), plain(e.Visitor))
		}
		if len(e.VisitorRoles) > 0 {
			v.Content = append(v.Content, plain("visitor_roles"), list(e.VisitorRoles))
		}
		if !e.Public && e.Visitor == "" {
			v.Content = append(v.Content, plain("require"), list(e.Require))
		}
		if e.Guard {
			v.Content = append(v.Content, plain("guard"), yes())
		}
		if e.Shared {
			v.Content = append(v.Content, plain("shared"), yes())
		}
		if len(e.Calls) > 0 {
			v.Content = append(v.Content, plain("calls"), list(e.Calls))
		}
		body.Content = append(body.Content, quoted(k), v)
	}
	return encodeSection("access", accessMarker, body)
}

// encodeSection renders the top-level key with the value body and the marker comment above it.
// An empty mapping is written as {}.
func encodeSection(key, marker string, body *yaml.Node) ([]byte, error) {
	if len(body.Content) == 0 {
		body.Style = yaml.FlowStyle
	}
	k := plain(key)
	k.HeadComment = marker
	var b bytes.Buffer
	enc := yaml.NewEncoder(&b)
	enc.SetIndent(2)
	if err := enc.Encode(&yaml.Node{Kind: yaml.MappingNode, Content: []*yaml.Node{k, body}}); err != nil {
		return nil, err
	}
	if err := enc.Close(); err != nil {
		return nil, err
	}
	return b.Bytes(), nil
}

func plain(s string) *yaml.Node { return &yaml.Node{Kind: yaml.ScalarNode, Value: s} }

func quoted(s string) *yaml.Node {
	return &yaml.Node{Kind: yaml.ScalarNode, Value: s, Style: yaml.DoubleQuotedStyle}
}

func yes() *yaml.Node { return &yaml.Node{Kind: yaml.ScalarNode, Tag: "!!bool", Value: "true"} }

func list(items []string) *yaml.Node {
	n := &yaml.Node{Kind: yaml.SequenceNode, Style: yaml.FlowStyle}
	for _, s := range items {
		n.Content = append(n.Content, quoted(s))
	}
	return n
}

// withAccess returns the permission list data with its access section replaced by section.
func withAccess(data, section []byte) ([]byte, error) {
	return withSection(data, "access", accessMarker, section)
}

// withSection returns the permission list data with its section under key replaced by section,
// or with section appended when it has none. The section runs from marker, the comment right
// above the key, or from the key itself up to the next line that starts at the left margin and is
// not a comment; comments and blank lines right before that line belong to what follows. Every
// other byte stays as it was. It refuses data it cannot change that way: the result must be one
// YAML document that says what data says, except that its section under key says what section
// says.
func withSection(data []byte, key, marker string, section []byte) ([]byte, error) {
	before, top, err := parseManifest(data)
	if err != nil {
		return nil, err
	}
	at := -1
	for i := 0; top != nil && i+1 < len(top.Content); i += 2 {
		if top.Content[i].Value == key {
			at = top.Content[i].Line - 1
		}
	}
	var out []byte
	if at < 0 {
		out = bytes.Clone(data)
		if len(out) > 0 && out[len(out)-1] != '\n' {
			out = append(out, '\n')
		}
		out = append(out, section...)
	} else {
		lines := bytes.SplitAfter(data, []byte("\n"))
		if len(lines[len(lines)-1]) == 0 {
			lines = lines[:len(lines)-1]
		}
		if at >= len(lines) {
			return nil, manifestError(at+1, `aicoded.yaml breaks lines with a lone carriage return or a Unicode line separator; end every line with \n`)
		}
		start, end := at, len(lines)
		if start > 0 && string(bytes.TrimRight(lines[start-1], "\r\n")) == marker {
			start--
		}
		for i := at + 1; i < len(lines); i++ {
			if l := lines[i]; !blankOrComment(l) && l[0] != ' ' && l[0] != '\t' {
				end = i
				break
			}
		}
		for end > at+1 && blankOrComment(lines[end-1]) {
			end--
		}
		out = slices.Concat(slices.Concat(lines[:start]...), section, slices.Concat(lines[end:]...))
	}
	want, _, err := parseManifest(section)
	if err != nil {
		return nil, err
	}
	after, _, err := parseManifest(out)
	if err != nil || !reflect.DeepEqual(after[key], want[key]) || !sameExcept(before, after, key) {
		return nil, manifestError(at+1, "aicoded generate cannot replace the "+key+" section of aicoded.yaml without changing the rest of it")
	}
	return out, nil
}

// sameExcept reports whether a and b hold the same values under every key but key.
func sameExcept(a, b map[string]any, key string) bool {
	a, b = maps.Clone(a), maps.Clone(b)
	delete(a, key)
	delete(b, key)
	return len(a) == 0 && len(b) == 0 || reflect.DeepEqual(a, b)
}

// blankOrComment reports whether line holds only white space or a comment that starts it.
func blankOrComment(line []byte) bool {
	t := bytes.TrimRight(line, " \t\r\n")
	return len(t) == 0 || t[0] == '#'
}

// parseManifest parses the permission list data, which must be one YAML document holding a
// mapping, or nothing. It returns the mapping's values and its node, which is nil when there is
// none.
func parseManifest(data []byte) (map[string]any, *yaml.Node, error) {
	doc, err := yamldoc.Document(manifestFile, data)
	if err != nil || doc.Kind == 0 {
		return nil, nil, err
	}
	var m map[string]any
	if err := doc.Decode(&m); err != nil {
		return nil, nil, manifestError(yamldoc.LineOr1(err), "aicoded.yaml has an unexpected shape: "+err.Error())
	}
	if len(doc.Content) == 0 || doc.Content[0].Kind != yaml.MappingNode {
		return m, nil, nil
	}
	return m, doc.Content[0], nil
}

// manifestError reports that aicoded.yaml cannot take the generated sections.
func manifestError(line int, msg string) error {
	return errs.At(fmt.Sprintf("%s:%d", manifestFile, max(line, 1)), "E-MAN-003", msg,
		"keep aicoded.yaml one YAML document in block style, with every top-level key at the start of a line and one access and one services section")
}
