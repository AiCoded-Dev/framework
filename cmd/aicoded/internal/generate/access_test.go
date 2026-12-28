package generate

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"aicoded.dev/framework/cmd/aicoded/internal/problem"
	"aicoded.dev/framework/internal/errs"
	"aicoded.dev/framework/manifest"
)

func TestAccessMap(t *testing.T) {
	rs, err := discover(newApp(t, map[string]string{
		"pages/index.html":             `<!doctype html><html><head><ssr:access role="*"/><ssr:assets/></head><body><ssr:content default="notes"/></body></html>`,
		"pages/notes/index.html":       `<ssr:access role="editor"/><ssr:call name="count" in="int" out="int"/><p>list</p>`,
		"pages/notes/n_id/index.html":  `<ssr:access role="*" guard="true"/><ssr:call name="star" in="int" out="int"/><p>note</p>`,
		"pages/admin/index.html":       `<ssr:access role="owner,admin"/><ssr:content/>`,
		"pages/admin/s_tab/index.html": `<ssr:access role="admin" shared="true"/><p>tab</p>`,
	}), noImages)
	require.NoError(t, err)
	assert.Equal(t, map[string]accessEntry{
		"/notes":       {Require: []string{"editor"}, Calls: []string{"count"}},
		"/notes/{id}":  {Require: []string{"editor"}, Guard: true, Calls: []string{"star"}},
		"/admin/{tab}": {Require: []string{"admin|owner", "admin"}, Shared: true},
	}, accessMap(rs), "layouts with pages below are left out; the note inherits the gate's rule and not its calls")
}

func TestAccessMapShared(t *testing.T) {
	rs, err := discover(newApp(t, map[string]string{
		"pages/index.html":                        `<ssr:access role="staff"/><ssr:content/>`,
		"pages/users/s_login/index.html":          `<ssr:access role="staff" shared="true"/><ssr:content default="info"/>`,
		"pages/users/s_login/info/index.html":     `<p>info</p>`,
		"pages/users/s_login/contacts/index.html": `<ssr:access role="staff" guard="true"/>`,
		"pages/teams/n_id/index.html":             `<ssr:access role="staff" shared="true"/><ssr:content/>`,
		"pages/teams/n_id/s_tab/index.html":       `<ssr:access role="staff" guard="true"/>`,
		"pages/rooms/n_id/index.html":             `<ssr:access role="staff" guard="true"/><ssr:content/>`,
		"pages/rooms/n_id/s_tab/index.html":       `<ssr:access role="staff" guard="true"/>`,
		"pages/rooms/n_id/log/index.html":         `<p>log</p>`,
	}), noImages)
	require.NoError(t, err)
	staff := []string{"staff"}
	assert.Equal(t, map[string]accessEntry{
		"/users/{login}/info":     {Require: staff, Shared: true},
		"/users/{login}/contacts": {Require: staff, Guard: true},
		"/teams/{id}/{tab}":       {Require: staff, Guard: true},
		"/rooms/{id}/{tab}":       {Require: staff, Guard: true},
		"/rooms/{id}/log":         {Require: staff, Guard: true},
	}, accessMap(rs), "a page inherits shared from the layout at its parameter; a guard below narrows it")
}

func TestAccessMapGuardAndRepeats(t *testing.T) {
	rs, err := discover(newApp(t, map[string]string{
		"pages/a/index.html":   `<ssr:access role="x" guard="true"/><p>a</p>`,
		"pages/a/b/index.html": `<ssr:access role="x,x"/><p>b</p>`,
	}), noImages)
	require.NoError(t, err)
	assert.Equal(t, map[string]accessEntry{
		"/a":   {Require: []string{"x"}, Guard: true},
		"/a/b": {Require: []string{"x"}, Guard: true},
	}, accessMap(rs), "a gate's guard runs for the pages below it; a rule is listed once")
}

func TestAccessMapPublic(t *testing.T) {
	rs, err := discover(newApp(t, map[string]string{
		"pages/index.html":           `<!doctype html><html><head><ssr:access role="public"/><ssr:assets/></head><body><ssr:content default="book"/></body></html>`,
		"pages/book/index.html":      `<ssr:access role="public"/><ssr:call name="seats" in="int" out="int"/><p>book</p>`,
		"pages/book/n_id/index.html": `<ssr:access role="public"/><p>event</p>`,
		"pages/about/index.html":     `<p>no rule of its own</p>`,
		"pages/admin/index.html":     `<ssr:access role="staff"/><ssr:content/>`,
		"pages/admin/s_x/index.html": `<ssr:access role="*" guard="true"/><p>x</p>`,
	}), noImages)
	require.NoError(t, err)
	assert.Equal(t, map[string]accessEntry{
		"/":          {Public: true},
		"/book":      {Public: true, Calls: []string{"seats"}},
		"/book/{id}": {Public: true},
		"/about":     {Require: []string{"*"}},
		"/admin/{x}": {Require: []string{"staff"}, Guard: true},
	}, accessMap(rs), "a public layout has an entry for its own URL and adds no rule to the pages below it that are not public")
}

func TestAccessMapPublicBelowRulelessLayout(t *testing.T) {
	rs, err := discover(newApp(t, map[string]string{
		"pages/index.html":           `<!doctype html><html><head><ssr:access role="public"/><ssr:assets/></head><body><ssr:content default="ev"/></body></html>`,
		"pages/ev/index.html":        `<ssr:content default="signup"/>`,
		"pages/ev/signup/index.html": `<ssr:access role="public"/><p>signup</p>`,
		"pages/admin/index.html":     `<ssr:access role="staff"/><p>admin</p>`,
	}), noImages)
	require.NoError(t, err)
	assert.Equal(t, map[string]accessEntry{
		"/":          {Public: true},
		"/ev/signup": {Public: true},
		"/admin":     {Require: []string{"staff"}},
	}, accessMap(rs), "a layout with no rule between public rules leaves the page below public; the routecases event app pins the mux to the same keys")
}

func TestAccessMapVisitors(t *testing.T) {
	rs, err := discover(newApp(t, map[string]string{
		"pages/index.html":                     doc(`<ssr:access role="public"/><ssr:content default="prices"/>`),
		"pages/prices/index.html":              `<ssr:access role="public" visitor="optional"/>`,
		"pages/account/index.html":             `<ssr:access role="visitor"/><ssr:content default="orders"/>`,
		"pages/account/orders/index.html":      `<ssr:call name="count" in="int" out="int"/>`,
		"pages/account/orders/n_id/index.html": `<ssr:access role="visitor" guard="true"/>`,
		"pages/account/help/index.html":        `<ssr:content default="faq"/>`,
		"pages/account/help/faq/index.html":    `<p>faq</p>`,
		"pages/club/index.html":                `<ssr:access role="visitor" visitor-role="premium,basic,basic"/><ssr:content/>`,
		"pages/club/bar/index.html":            `<ssr:access role="visitor" visitor-role="adult"/>`,
		"pages/club/bar/top/index.html":        `<ssr:access role="visitor" visitor-role="adult"/>`,
		"pages/staff/index.html":               `<ssr:access role="staff"/>`,
	}), noImages)
	require.NoError(t, err)
	mine := accessEntry{Visitor: "required"}
	club := accessEntry{Visitor: "required", VisitorRoles: []string{"basic|premium"}}
	bar := accessEntry{Visitor: "required", VisitorRoles: []string{"basic|premium", "adult"}}
	assert.Equal(t, map[string]accessEntry{
		"/":                    {Public: true},
		"/prices":              {Public: true, Visitor: "optional"},
		"/account":             mine,
		"/account/orders":      {Visitor: "required", Calls: []string{"count"}},
		"/account/orders/{id}": {Visitor: "required", Guard: true},
		"/account/help":        mine,
		"/account/help/faq":    mine,
		"/club":                club,
		"/club/bar":            bar,
		"/club/bar/top":        bar,
		"/staff":               {Require: []string{"staff"}},
	}, accessMap(rs), "a visitors' layout has an entry for its own URL; a page without a rule inherits the visitors' one")

	for _, rules := range [][]string{{`role="staff"`, `role="visitor"`}, {`role="visitor"`, `role="staff"`}} {
		app, mixed := newApp(t, ruleChain(rules...)), map[string]*Route{}
		for _, p := range []string{"/", "/a"} {
			mixed[p], err = parseRoute(p, filepath.Join(app.Dir, "pages", p), noImages)
			require.NoError(t, err)
		}
		assert.False(t, onVisitorPath("/a", mixed), rules)
		assert.Equal(t, accessEntry{Require: []string{"staff"}}, accessOf(mixed["/a"], mixed), "%v: a mixed path stays the employees'", rules)
	}
}

func TestAccessSectionVisitors(t *testing.T) {
	section, err := accessSection(map[string]accessEntry{
		"/club":   {Visitor: "required", VisitorRoles: []string{"basic|premium", "adult"}, Guard: true},
		"/prices": {Public: true, Visitor: "optional"},
	})
	require.NoError(t, err)
	assert.Equal(t, accessMarker+`
access:
  "/club":
    visitor: required
    visitor_roles: ["basic|premium", "adult"]
    guard: true
  "/prices":
    public: true
    visitor: optional
`, string(section))
}

func TestAccessSectionIsSpliced(t *testing.T) {
	section, err := accessSection(map[string]accessEntry{
		"/":           {Require: []string{"*"}},
		"/book":       {Public: true, Calls: []string{"seats"}},
		"/notes/{id}": {Require: []string{"editor"}, Guard: true, Calls: []string{"star"}},
		"/tags/{tag}": {Require: []string{"editor"}, Shared: true, Calls: []string{"count"}},
	})
	require.NoError(t, err)
	// If yaml.v3 spaces this differently, fix the expectation, never the marker line.
	assert.Equal(t, `# access is written by aicoded generate from <ssr:access>; do not edit it
access:
  "/":
    require: ["*"]
  "/book":
    public: true
    calls: ["seats"]
  "/notes/{id}":
    require: ["editor"]
    guard: true
    calls: ["star"]
  "/tags/{tag}":
    require: ["editor"]
    shared: true
    calls: ["count"]
`, string(section))

	before := "# notes app\napp: notes # the name\naccess:\n  \"/old\":\n    require: [\"x\"]\n\n# secrets below\nsecrets: [api_key]\n"
	got, err := withAccess([]byte(before), section)
	require.NoError(t, err)
	assert.Equal(t, "# notes app\napp: notes # the name\n"+string(section)+"\n# secrets below\nsecrets: [api_key]\n", string(got))

	again, err := withAccess(got, section)
	require.NoError(t, err)
	assert.Equal(t, string(got), string(again), "a second run changes nothing")

	empty, err := accessSection(map[string]accessEntry{})
	require.NoError(t, err)
	assert.Equal(t, accessMarker+"\naccess: {}\n", string(empty))
	changed, err := withAccess(got, empty)
	require.NoError(t, err)
	assert.Equal(t, "# notes app\napp: notes # the name\n"+string(empty)+"\n# secrets below\nsecrets: [api_key]\n", string(changed))

	appended, err := withAccess([]byte("app: notes\nsecrets: [api_key]"), section)
	require.NoError(t, err)
	assert.Equal(t, "app: notes\nsecrets: [api_key]\n"+string(section), string(appended))
}

func TestWithAccessRefuses(t *testing.T) {
	section, err := accessSection(map[string]accessEntry{"/": {Require: []string{"*"}}})
	require.NoError(t, err)
	const oneDoc = "one YAML document"
	for name, c := range map[string]struct{ data, pos, fix string }{
		"invalid YAML":                   {"app: [x\n", "aicoded.yaml:1", "fix the YAML syntax"},
		"a list":                         {"- app\n", "aicoded.yaml:1", oneDoc},
		"flow style":                     {"{app: x, access: {}}\n", "aicoded.yaml:1", oneDoc},
		"indented keys":                  {"  app: x\n  access: {}\n  secrets: [a]\n", "aicoded.yaml:2", oneDoc},
		"two documents":                  {"app: x\n---\napp: y\n", "aicoded.yaml:2", "remove the --- line"},
		"access twice":                   {"access: {}\napp: x\naccess: {}\n", "aicoded.yaml:3", oneDoc},
		"access continued at column one": {"access: [a,\nb]\napp: x\n", "aicoded.yaml:1", oneDoc},
		"lines broken by CR":             {"app: x\rowner: y\raccess: {}\r", "aicoded.yaml:3", oneDoc},
		"lines broken by NEL":            {"app: x\u0085access: {}\n", "aicoded.yaml:2", oneDoc},
	} {
		_, err := withAccess([]byte(c.data), section)
		var e *errs.Error
		if assert.ErrorAs(t, err, &e, name) {
			assert.Equal(t, "E-MAN-003", e.Code, name)
			assert.Equal(t, c.pos, e.Pos, name)
			assert.Contains(t, e.Fix, c.fix, name)
		}
	}
}

func TestGenerateWritesAccess(t *testing.T) {
	dir := copyApp(t, "app")
	manifest := filepath.Join(dir, "aicoded.yaml")
	before, err := os.ReadFile(manifest)
	require.NoError(t, err)
	require.NoError(t, Generate(dir))
	after, err := os.ReadFile(manifest)
	require.NoError(t, err)
	assert.Contains(t, string(after), string(before), "everything else stays as it was")
	assert.Contains(t, string(after), "\naccess:\n")

	info, err := os.Stat(manifest)
	require.NoError(t, err)
	require.NoError(t, Generate(dir))
	again, err := os.Stat(manifest)
	require.NoError(t, err)
	assert.Equal(t, info.ModTime(), again.ModTime(), "an unchanged section is not rewritten")
}

func TestGenerateOpensPublicPages(t *testing.T) {
	app := newApp(t, map[string]string{
		"aicoded.yaml":     "app: site\naudience: {public: true}\n",
		"pages/index.html": doc(`<ssr:access role="public"/>`),
	})
	require.NoError(t, Generate(app.Dir), "the permission list is checked as it will be written")
	after, err := os.ReadFile(filepath.Join(app.Dir, "aicoded.yaml"))
	require.NoError(t, err)
	assert.Contains(t, string(after), "access:\n  \"/\":\n    public: true\n")
}

func TestGenerateRefusesPublicPageInClosedApp(t *testing.T) {
	app := newApp(t, map[string]string{
		"aicoded.yaml":     "app: site\naudience: {internal: [everyone]}\n",
		"pages/index.html": doc(`<ssr:access role="public"/>`),
	})
	before := listTree(t, app.Dir)
	_, err := Run(app.Dir, Options{})
	assert.Equal(t, "E-MAN-028", errs.Code(err))
	assert.Equal(t, before, listTree(t, app.Dir), "nothing is written")
	var e *errs.Error
	require.ErrorAs(t, err, &e)
	assert.Equal(t, "pages/index.html:1", e.Pos, "the error points at the page's <ssr:access>, not at a line aicoded.yaml does not have yet")
}

func TestGenerateRefusesPublicPageInServingApp(t *testing.T) {
	app := newApp(t, map[string]string{
		"aicoded.yaml":     "app: site\naudience: {public: true}\n",
		"pages/index.html": doc(`<ssr:access role="public"/>`),
		"rpc/rpc.go":       billingRPC,
	})
	before := listTree(t, app.Dir)
	_, err := Run(app.Dir, Options{})
	var e *errs.Error
	require.ErrorAs(t, err, &e)
	assert.Equal(t, "E-MAN-032 "+filepath.Join(app.Dir, "aicoded.yaml")+":2", e.Code+" "+e.Pos)
	assert.Equal(t, before, listTree(t, app.Dir), "nothing is written")
}

func TestPlannedErrorsPointAtLinesOnDisk(t *testing.T) {
	app := newApp(t, map[string]string{
		"aicoded.yaml":           "app: site\naudience: {internal: [everyone]}\naccess:\n  \"/a\": {require: [staff]}\negress: [\"not a host\"]\n",
		"pages/index.html":       doc(`<ssr:access role="*"/><ssr:content default="a"/>`),
		"pages/a/index.html":     `<ssr:access role="staff"/><p>a</p>`,
		"pages/a/b/c/index.html": `<ssr:access role="staff"/><p>c</p>`,
	})
	_, err := Manifest(app.Dir)
	var e *errs.Error
	require.ErrorAs(t, err, &e)
	assert.Contains(t, e.Msg, "not a host")
	assert.Equal(t, filepath.Join(app.Dir, "aicoded.yaml")+":5", e.Pos, "egress is on line 5 on disk, wherever the new access section moves it")
}

func TestLoadManifestBeforeRun(t *testing.T) {
	const site = "app: site\naudience: {public: true}\nvisitors: {login: aicoded}\n"
	const visitors, broken = `<ssr:access role="visitor"/>`, `<ssr:access role="visitor"/>{{ 1 + }}`
	for name, c := range map[string]struct {
		list, page, rpc string
		access          map[string]manifest.Access
		code, pos       string
	}{
		"as Run writes it":            {list: site, page: visitors, access: map[string]manifest.Access{"/": {Visitor: "required"}}},
		"an rpc folder":               {list: site, page: visitors, rpc: "package rpc\n", access: map[string]manifest.Access{"/": {Visitor: "required"}}},
		"a broken template":           {list: site, page: broken, access: map[string]manifest.Access{}},
		"a broken template, old list": {list: "app: site\naudience: {internal: [everyone]}\naccess: {/: {public: true}}\n", page: broken, access: map[string]manifest.Access{}},
		"a broken template and list":  {list: site + "size: XL\n", page: broken, code: "E-MAN-020", pos: "aicoded.yaml:4"},
		"a list that is not YAML":     {list: site + "a: b: c\n", page: visitors, code: "E-MAN-003", pos: "aicoded.yaml:4"},
		"no page is open":             {list: "app: site\naudience: {internal: [everyone], public: true}\n", page: `<ssr:access role="*"/>`, code: "E-MAN-029", pos: "aicoded.yaml:2"},
		"functions served to apps":    {list: "app: site\naudience: {public: true}\n", page: `<ssr:access role="public"/>`, rpc: billingRPC, code: "E-MAN-032", pos: "aicoded.yaml:2"},
		"no visitor login":            {list: "app: site\naudience: {public: true}\n", page: visitors, code: "E-MAN-039", pos: "pages/index.html:1"},
	} {
		files := map[string]string{"aicoded.yaml": c.list, "pages/index.html": doc(c.page)}
		if c.rpc != "" {
			files["rpc/rpc.go"] = c.rpc
		}
		app := newApp(t, files)
		m, err := LoadManifest(app.Dir)
		if c.code != "" {
			var e *errs.Error
			if assert.ErrorAs(t, err, &e, name) {
				assert.Equal(t, c.code+" "+filepath.Join(app.Dir, c.pos), e.Code+" "+e.Pos, name)
			}
			continue
		}
		require.NoError(t, err, name)
		assert.Equal(t, "site", m.App, name)
		assert.Equal(t, c.access, m.Access, name)
	}
}

func TestGenerateKeepsModules(t *testing.T) {
	dir := copyApp(t, "app")
	manifest := filepath.Join(dir, "aicoded.yaml")
	modules := "# third-party modules, by hand\nmodules:\n  - golang.org/x/text # collation\n  - github.com/google/uuid\n"
	require.NoError(t, os.WriteFile(manifest, []byte("app: app\naudience: {internal: [everyone]}\n"+modules+"access: {}\n"), 0o600))
	require.NoError(t, Generate(dir))
	after, err := os.ReadFile(manifest)
	require.NoError(t, err)
	assert.Contains(t, string(after), "app: app\naudience: {internal: [everyone]}\n"+modules+accessMarker+"\naccess:\n", "modules: stays byte for byte")
}

func TestGenerateWithoutManifest(t *testing.T) {
	dir := copyApp(t, "app")
	require.NoError(t, os.Remove(filepath.Join(dir, "aicoded.yaml")))
	require.NoError(t, Generate(dir))
	assert.NoFileExists(t, filepath.Join(dir, "aicoded.yaml"))
}

func TestGenerateRefusesManifestItCannotSplice(t *testing.T) {
	dir := copyApp(t, "app")
	manifest := filepath.Join(dir, "aicoded.yaml")
	require.NoError(t, os.WriteFile(manifest, []byte("{app: app}\n"), 0o600))
	assert.Equal(t, "E-MAN-003", errs.Code(Generate(dir)))
	assert.NoFileExists(t, filepath.Join(dir, "pages", "handler_gen.go"), "nothing is written")
	data, err := os.ReadFile(manifest)
	require.NoError(t, err)
	assert.Equal(t, "{app: app}\n", string(data))
}

func TestParseManifestRefusesAnchors(t *testing.T) {
	_, _, err := parseManifest([]byte("app: app\nsettings: &s [x]\nsecrets: *s\nemail:\n  <<: {from: a@acme.example}\n"))
	var got []string
	for _, p := range problem.From("app", err) {
		got = append(got, p.Pos+" "+p.Code+" "+p.Message)
	}
	const msg = " E-MAN-003 aicoded.yaml uses an anchor, alias or merge key"
	assert.Equal(t, []string{"aicoded.yaml:2" + msg, "aicoded.yaml:3" + msg, "aicoded.yaml:5" + msg}, got)
}

func TestParseManifestRefusesAliasBomb(t *testing.T) {
	var b strings.Builder
	b.WriteString("app: app\na0: &a0 [x, x, x, x, x, x, x, x, x, x]\n")
	for i := 1; i < 10; i++ {
		fmt.Fprintf(&b, "a%d: &a%d [%s]\n", i, i, strings.Repeat(fmt.Sprintf("*a%d, ", i-1), 9)+fmt.Sprintf("*a%d", i-1))
	}
	start := time.Now()
	_, _, err := parseManifest([]byte(b.String()))
	assert.Less(t, time.Since(start), time.Second)
	var e *errs.Error
	require.ErrorAs(t, err, &e)
	assert.Equal(t, "aicoded.yaml:2 E-MAN-003 aicoded.yaml uses an anchor, alias or merge key", e.Pos+" "+e.Code+" "+e.Msg)
}
