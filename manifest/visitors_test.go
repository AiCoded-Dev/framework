package manifest_test

import (
	"encoding/json"
	"fmt"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"aicoded.dev/framework/internal/errs"
	"aicoded.dev/framework/manifest"
)

const visitors = `app: a1
audience:
  internal: [group:site-admins]
  public: true
visitors:
  login: aicoded
  roles: [premium]
access:
  "/": {public: true}
  "/prices": {public: true, visitor: optional}
  "/requests": {visitor: required}
  "/requests/{id}": {visitor: required, guard: true}
  "/premium": {visitor: required, visitor_roles: [premium]}
  "/admin": {require: [site-admins]}
secrets: []
`

func TestVisitors(t *testing.T) {
	m := load(t, visitors)
	assert.Equal(t, &manifest.Visitors{Login: manifest.VisitorLogin{Aicoded: true}, Roles: []string{"premium"}}, m.Visitors)
	assert.Equal(t, manifest.Access{Public: true, Visitor: manifest.VisitorOptional}, m.Access["/prices"])
	assert.Equal(t, manifest.Access{Visitor: manifest.VisitorRequired, VisitorRoles: []string{"premium"}}, m.Access["/premium"])
	assert.Equal(t, []string{"site-admins"}, m.Roles(), "a visitor role is no role of the company login")

	m = load(t, strings.Replace(visitors, "login: aicoded", "login: [google]", 1))
	assert.Equal(t, manifest.VisitorLogin{Providers: []string{"google"}}, m.Visitors.Login)
}

func TestVisitorsOnly(t *testing.T) {
	m := load(t, a1("audience: {public: true}\nvisitors: {login: aicoded}\naccess: {/: {visitor: required}}"))
	assert.Equal(t, manifest.VisitorRequired, m.Access["/"].Visitor)
}

func TestVisitorErrors(t *testing.T) {
	const (
		public = "audience: {public: true, internal: [group:staff]}\n"
		page   = public + "access: {/: {visitor: required}, /admin: {require: [\"boss|clerk\"]}}\nvisitors:\n"
		entry  = public + "visitors: {login: aicoded, roles: [premium]}\naccess:\n  /: {visitor: required}\n  /x: "
	)
	many := make([]string, manifest.MaxVisitorRoles+1)
	for i := range many {
		many[i] = fmt.Sprintf("r%d", i)
	}
	assert.Len(t, load(t, a1(page+"  login: aicoded\n  roles: ["+strings.Join(many[1:], ", ")+"]")).Visitors.Roles, manifest.MaxVisitorRoles)

	for _, c := range []struct{ src, want string }{
		{page + "  login: aicoded\n  role: [x]", "6 E-MAN-014"},
		{page + "  roles: []", "4 E-MAN-035"},
		{page + "  login:", "5 E-MAN-035"},
		{page + "  login: []", "5 E-MAN-035"},
		{page + "  login: google", "5 E-MAN-035"},
		{page + "  login: Aicoded", "5 E-MAN-035"},
		{page + "  login: [aicoded]", "5 E-MAN-035"},
		{page + "  login:\n    - google\n    - aicoded", "7 E-MAN-035"},
		{page + "  login:\n    - google\n    - google", "7 E-MAN-035"},
		{page + "  login:\n    - google\n    - facebook", "7 E-MAN-035"},

		{page + "  login: aicoded\n  roles: [Premium]", "6 E-MAN-036"},
		{page + "  login: aicoded\n  roles: ['*']", "6 E-MAN-036"},
		{page + "  login: aicoded\n  roles:\n    - a\n    - a", "8 E-MAN-036"},
		{page + "  login: aicoded\n  roles: [public]", "6 E-MAN-036"},
		{page + "  login: aicoded\n  roles: [visitor]", "6 E-MAN-036"},
		{page + "  login: aicoded\n  roles: [staff]", "6 E-MAN-036"},
		{page + "  login: aicoded\n  roles: [clerk]", "6 E-MAN-036"},
		{page + "  login: aicoded\n  roles: [" + strings.Join(many, ", ") + "]", "6 E-MAN-036"},

		{"audience: {internal: [everyone]}\nvisitors: {login: aicoded}\naccess: {/: {visitor: required}}", "3 E-MAN-037"},
		{public + "visitors: {login: aicoded}\naccess: {/: {public: true}}", "3 E-MAN-038"},

		{public + "access:\n  /: {visitor: required}", "4 E-MAN-039"},
		{public + "access:\n  /: {public: true, visitor: optional}", "4 E-MAN-039"},
		{entry + "{visitor: required, visitor_roles: [premium, 'premium|gold']}", "6 E-MAN-039"},
		{entry + "{visitor: required, visitor_roles: ['']}", "6 E-MAN-039"},

		{entry + "{visitor: maybe}", "6 E-MAN-040"},
		{entry + "{visitor: required, require: [staff]}", "6 E-MAN-040"},
		{entry + "{visitor: required, public: true}", "6 E-MAN-040"},
		{entry + "{visitor: optional}", "6 E-MAN-040"},
		{entry + "{public: true, visitor: optional, visitor_roles: [premium]}", "6 E-MAN-040"},
		{entry + "{require: [staff], visitor_roles: [premium]}", "6 E-MAN-040"},

		{entry + "{visitor: required, guard: true, shared: true}", "6 E-MAN-023"},
		{entry + "{visitor: required}\n  /sitemap.xml: {visitor: required}", "7 E-MAN-028"},
		{"audience: {public: true}\nvisitors: {login: aicoded}\naccess:\n  /: {visitor: required}\n  /admin: {require: [staff]}", "6 E-MAN-033"},
		{"audience: {public: true, external: [magic-link]}\nvisitors: {login: aicoded}\naccess: {/: {visitor: required}}", "2 E-MAN-030"},
		{"audience: {public: true}\nvisitors: {login: aicoded}\naccess: {/: {visitor: required}}\ndata: [{source: connector:crm}]", "5 E-MAN-031"},
		{"audience: {public: true}\nvisitors: {login: aicoded}\naccess: {/: {visitor: required}}\nservices: {calls: {billing: [Pay]}}", "5 E-MAN-032"},
	} {
		assert.Equal(t, []string{"aicoded.yaml:" + c.want}, problems(t, a1(c.src)), c.src)
	}

	assert.Equal(t, []string{"aicoded.yaml:6 E-MAN-036", "aicoded.yaml:6 E-MAN-036"},
		problems(t, a1(page+"  login: aicoded\n  roles: ["+strings.Join(many[1:], ", ")+", Premium]")), "one role too many, and its own problem")

	_, err := manifest.Parse(manifest.FileName, []byte(a1(page+"  login: [facebook]")))
	require.ErrorContains(t, err, `visitors.login lists "facebook", which is not supported: the supported providers are google`)
	_, err = manifest.Parse(manifest.FileName, []byte(a1(public+"access: {/: {visitor: required}}")))
	assert.ErrorContains(t, err, "if visitor is a role of your employees, rename it")
}

func TestAdmitsVisitor(t *testing.T) {
	page := manifest.Access{Visitor: manifest.VisitorRequired, VisitorRoles: []string{"a|b", "c"}}
	assert.True(t, page.AdmitsVisitor([]string{"b", "c"}))
	assert.False(t, page.AdmitsVisitor([]string{"a"}))
	assert.False(t, page.AdmitsVisitor(nil))
	assert.True(t, manifest.Access{Visitor: manifest.VisitorRequired}.AdmitsVisitor(nil))

	for _, a := range []manifest.Access{
		{},
		{Public: true},
		{Public: true, Visitor: manifest.VisitorOptional},
		{Public: true, Visitor: manifest.VisitorRequired},
		{Require: []string{"a"}},
		{Require: []string{"a"}, Visitor: manifest.VisitorRequired},
	} {
		assert.False(t, a.AdmitsVisitor([]string{"a"}), a)
	}
}

func TestVisitorLoginJSON(t *testing.T) {
	for text, login := range map[string]manifest.VisitorLogin{
		`"aicoded"`:  {Aicoded: true},
		`["google"]`: {Providers: []string{"google"}},
	} {
		b, err := json.Marshal(login)
		require.NoError(t, err)
		assert.JSONEq(t, text, string(b))
		got := manifest.VisitorLogin{Aicoded: true, Providers: []string{"old"}}
		require.NoError(t, json.Unmarshal([]byte(text), &got))
		assert.Equal(t, login, got)
	}
	_, err := json.Marshal(manifest.VisitorLogin{Aicoded: true, Providers: []string{"google"}})
	require.ErrorContains(t, err, "both aicoded and outside providers")
	for _, text := range []string{`"google"`, `""`, `{}`, `true`} {
		assert.Error(t, json.Unmarshal([]byte(text), new(manifest.VisitorLogin)), text)
	}
}

// An app whose employees have a role called visitor is told to rename it before it is told how to
// open the page to visitors.
func TestVisitorEntryFixRenamesFirst(t *testing.T) {
	_, err := manifest.Parse(manifest.FileName, []byte("app: site\naudience: {internal: [everyone]}\naccess:\n  /: {visitor: required}\n"))
	var e *errs.Error
	require.ErrorAs(t, err, &e)
	assert.Equal(t, "E-MAN-039", e.Code)
	rename, add, found := strings.Cut(e.Fix, "add visitors:")
	require.True(t, found, e.Fix)
	assert.Contains(t, rename, "if visitor is a role of your employees, rename it")
	assert.Contains(t, add, "login: aicoded")
}
