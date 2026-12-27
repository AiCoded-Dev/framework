package manifest

import (
	"encoding/json"
	"errors"
	"fmt"
	"slices"
	"strings"

	"go.yaml.in/yaml/v3"
)

// What an access entry says in visitor: that the page opens only to a signed-in visitor, or that
// a public page learns who the visitor is when one is signed in.
const (
	VisitorRequired = "required"
	VisitorOptional = "optional"
)

// MaxVisitorRoles is the most roles in visitors.roles.
const MaxVisitorRoles = 20

// loginAicoded is the word in visitors.login for the platform's own login.
const loginAicoded = "aicoded"

const fixVisitorRoles = "name each visitor role once, in lower-case letters, digits and dashes, such as premium: not public or visitor, no group or role of your employees, and at most 20"

// Visitors is the visitors section: how visitors of an app with public pages sign in, and the
// visitor roles the app may give them. A visitor role is never a role of the company login.
type Visitors struct {
	Login VisitorLogin `yaml:"login" json:"login,omitzero"`
	Roles []string     `yaml:"roles" json:"roles,omitzero"`
}

// VisitorLogin is how visitors sign in: through the platform's own login, written as the word
// aicoded, or through the outside providers of a list, with the app's own keys. It is never both.
type VisitorLogin struct {
	Aicoded   bool
	Providers []string
}

// VisitorProviders returns the outside providers visitors.login may list, sorted.
func VisitorProviders() []string {
	return []string{"google"}
}

// UnmarshalYAML reads the word aicoded or a list of providers. Any other scalar gives the zero
// value, which Parse reports.
func (l *VisitorLogin) UnmarshalYAML(n *yaml.Node) error {
	*l = VisitorLogin{}
	if n.Kind == yaml.ScalarNode {
		l.Aicoded = n.Value == loginAicoded
		return nil
	}
	return n.Decode(&l.Providers)
}

// MarshalJSON writes the word aicoded or the list of providers. A login that has both is an error.
func (l VisitorLogin) MarshalJSON() ([]byte, error) {
	if l.Aicoded && len(l.Providers) > 0 {
		return nil, errors.New("visitors.login has both aicoded and outside providers")
	}
	if l.Aicoded {
		return json.Marshal(loginAicoded)
	}
	return json.Marshal(l.Providers)
}

// UnmarshalJSON reads what MarshalJSON writes and refuses any other string.
func (l *VisitorLogin) UnmarshalJSON(data []byte) error {
	*l = VisitorLogin{}
	if len(data) == 0 || data[0] != '"' {
		return json.Unmarshal(data, &l.Providers)
	}
	var word string
	if err := json.Unmarshal(data, &word); err != nil {
		return err
	}
	if word != loginAicoded {
		return fmt.Errorf("visitors.login %q is not %s or a list of providers", word, loginAicoded)
	}
	l.Aicoded = true
	return nil
}

// text returns the word aicoded, or the providers sorted and joined by ", ", or for a login that has
// both, which Parse never returns, the two joined by " and ".
func (l VisitorLogin) text() string {
	providers := strings.Join(set(l.Providers), ", ")
	switch {
	case !l.Aicoded:
		return providers
	case providers == "":
		return loginAicoded
	}
	return loginAicoded + " and " + providers
}

// AdmitsVisitor reports whether a visitor with roles meets every rule of VisitorRoles. It is
// false for an entry that is not visitor: required.
func (a Access) AdmitsVisitor(roles []string) bool {
	if a.Visitor != VisitorRequired || a.Public || len(a.Require) > 0 {
		return false
	}
	for _, rule := range a.VisitorRoles {
		if !slices.ContainsFunc(strings.Split(rule, "|"), func(r string) bool { return slices.Contains(roles, r) }) {
			return false
		}
	}
	return true
}

// checkVisitors checks the visitors section and what the access entries say about visitors. The
// shape of the sitemap's entry is checkSitemap's.
func (c *checker) checkVisitors(m Manifest) {
	used := false
	access := c.section("access")
	for i := 0; access != nil && i+1 < len(access.Content); i += 2 {
		path := access.Content[i]
		if a := m.Access[path.Value]; path.Value != SitemapPath && (a.Visitor != "" || len(a.VisitorRoles) > 0) {
			c.checkVisitorEntry(path, a, m.Visitors)
			used = used || a.Visitor != ""
		}
	}
	if m.Visitors == nil {
		return
	}
	n := c.section("visitors")
	at := c.keyLine("visitors")
	if !m.Audience.Public {
		c.add(at, "E-MAN-037", "the app has visitor login, but audience.public is not true",
			"add public: true under audience if anyone on the internet may become a visitor, or remove visitors")
	}
	if !used {
		c.add(at, "E-MAN-038", "the app has visitor login, but no page uses it",
			`remove visitors, or make a visitors' page with <ssr:access role="visitor"> and run aicoded generate`)
	}
	login := value(n, "login")
	if login != nil {
		at = login.Line
	}
	c.checkVisitorLogin(m.Visitors.Login, login, at)
	c.checkVisitorRoles(m, value(n, "roles"))
}

// checkVisitorEntry checks the visitor and visitor_roles of a, the access entry at path.
func (c *checker) checkVisitorEntry(path *yaml.Node, a Access, v *Visitors) {
	problem := ""
	switch {
	case a.Visitor != "" && a.Visitor != VisitorRequired && a.Visitor != VisitorOptional:
		problem = fmt.Sprintf("has visitor %q, which is not required or optional", a.Visitor)
	case a.Visitor == VisitorRequired && (a.Public || len(a.Require) > 0):
		problem = "is a visitors' page and also has require or public"
	case a.Visitor == VisitorOptional && !a.Public:
		problem = "has visitor: optional, but is not public"
	case len(a.VisitorRoles) > 0 && a.Visitor != VisitorRequired:
		problem = "has visitor_roles, but is not a visitors' page"
	}
	if problem != "" {
		c.add(path.Line, "E-MAN-040", fmt.Sprintf("access %q %s", path.Value, problem),
			"run aicoded generate and do not edit the access section by hand")
	}
	if v == nil {
		if a.Visitor != "" {
			c.add(path.Line, "E-MAN-039", fmt.Sprintf("access %q is for visitors, but the app has no visitors section", path.Value),
				"if visitor is a role of your employees, rename it in <ssr:access> and in the company login, as the name is now reserved, and run aicoded generate; if the page is meant for visitors, add visitors: {login: aicoded}")
		}
		return
	}
	for _, rule := range a.VisitorRoles {
		for role := range strings.SplitSeq(rule, "|") {
			if !slices.Contains(v.Roles, role) {
				c.add(path.Line, "E-MAN-039", fmt.Sprintf("access %q asks for the visitor role %q, which visitors.roles does not declare", path.Value, role),
					"add the role to roles under visitors, or correct its name in <ssr:access> and run aicoded generate")
			}
		}
	}
}

// checkVisitorLogin checks visitors.login, whose node n is nil when it is missing. At is the line
// of a problem with the login as a whole.
func (c *checker) checkVisitorLogin(l VisitorLogin, n *yaml.Node, at int) {
	fail := func(at int, msg string) {
		c.add(at, "E-MAN-035", msg, "write login: aicoded, or a list of outside providers, each once, such as login: [google]")
	}
	switch {
	case l.Aicoded:
		return
	case n == nil || n.ShortTag() == "!!null":
		fail(at, "visitors has no login")
	case n.Kind == yaml.ScalarNode:
		fail(at, fmt.Sprintf("visitors.login %q is not aicoded or a list of providers", n.Value))
	case len(l.Providers) == 0:
		fail(at, "visitors.login lists no provider")
	}
	for i, p := range l.Providers {
		at := line(item(n, i))
		switch {
		case p == loginAicoded:
			fail(at, "visitors.login lists aicoded, which stands alone and never in a list")
		case !slices.Contains(VisitorProviders(), p):
			fail(at, fmt.Sprintf("visitors.login lists %q, which is not supported: the supported providers are %s", p, strings.Join(VisitorProviders(), ", ")))
		case slices.Contains(l.Providers[:i], p):
			fail(at, fmt.Sprintf("visitors.login lists %q twice", p))
		}
	}
}

// checkVisitorRoles checks visitors.roles, whose node is n.
func (c *checker) checkVisitorRoles(m Manifest, n *yaml.Node) {
	employees := m.Roles()
	for i, r := range m.Visitors.Roles {
		if i == MaxVisitorRoles {
			c.add(line(item(n, i)), "E-MAN-036", fmt.Sprintf("visitors.roles lists more than %d roles", MaxVisitorRoles), fixVisitorRoles)
		}
		problem := ""
		switch {
		case !lowerName.MatchString(r):
			problem = "is not a valid role name"
		case r == "public" || r == "visitor":
			problem = "is a reserved name"
		case slices.Contains(m.Visitors.Roles[:i], r):
			problem = "is listed twice"
		case slices.Contains(m.Audience.Internal, "group:"+r):
			problem = "is also a group in audience.internal"
		case slices.Contains(employees, r):
			problem = "is also a role of the company login"
		}
		if problem != "" {
			c.add(line(item(n, i)), "E-MAN-036", fmt.Sprintf("visitors.roles entry %q %s", r, problem), fixVisitorRoles)
		}
	}
}
