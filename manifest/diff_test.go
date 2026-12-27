package manifest_test

import (
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"aicoded.dev/framework/manifest"
)

func full(t *testing.T) manifest.Manifest {
	m, err := manifest.Load(filepath.Join("testdata", "full.yaml"))
	require.NoError(t, err)
	return m
}

func TestDiffFullList(t *testing.T) {
	assert.Nil(t, manifest.Diff(full(t), full(t)))
	assert.Equal(t, []manifest.Change{
		{Field: "app", After: "room-maintenance"},
		{Field: "class", After: "internal-ops"},
		{Field: "owner", After: "group:hotel-ops-leads"},
		{Field: "audience.internal", After: "group:hotel-ops-lisbon"},
		{Field: "data", Key: "connector:m365-sharepoint", After: "present"},
		{Field: "data", Key: "filestore:invoices", After: "present"},
		{Field: "data", Key: "sqldb", After: "present"},
		{Field: "access", Key: "/rooms", After: "require hotel-ops"},
		{Field: "access", Key: "/rooms/{id}/edit", After: "require hotel-ops; guard"},
		{Field: "services.calls", Key: "inventory", After: "ReserveParts"},
		{Field: "services.serves", Key: "RoomStatus", After: "callers front-desk; require hotel-ops"},
		{Field: "egress", After: "api.partner.example"},
		{Field: "egress", Key: "api.partner.example", After: `secret partner_api_key in Authorization after "Bearer "`},
		{Field: "domains.production", After: "rooms.acme.example"},
		{Field: "domains.preview", After: "rooms-beta.acme.example"},
		{Field: "email.from", After: "ops@acme.example"},
		{Field: "email.to_domains", After: "acme.example"},
		{Field: "schedule", Key: "daily-summary", After: "0 6 * * *"},
		{Field: "settings", After: "report_day"},
		{Field: "secrets", After: "partner_api_key"},
		{Field: "size", After: "S"},
		{Field: "resources", After: "small"},
		{Field: "ttl", After: "180d"},
	}, manifest.Diff(manifest.Manifest{}, full(t)))
}

func TestDiff(t *testing.T) {
	parse := func(src string) manifest.Manifest {
		m, err := manifest.Parse(manifest.FileName, []byte(a1(src)))
		require.NoError(t, err, src)
		return m
	}
	for name, c := range map[string]struct {
		before, after string
		want          []manifest.Change
	}{
		"a new order":         {"settings: [a, b]", "settings: [b, a]", nil},
		"a repeated class":    {"data: [{source: sqldb, classes: [internal, internal]}]", "data: [{source: sqldb, classes: [internal]}]", nil},
		"empty is not stated": {"", "audience: {internal: [everyone], external: []}\negress: []\naccess: {}\nservices: {calls: {inventory: []}}", nil},
		"a host":              {"", "egress: [api.partner.example]", []manifest.Change{{Field: "egress", After: "api.partner.example"}}},
		"a bound host": {"secrets: [k]", "egress: [{host: a.example, secret: k, header: Authorization, prefix: 'Bearer '}]\nsecrets: [k]", []manifest.Change{
			{Field: "egress", After: "a.example"},
			{Field: "egress", Key: "a.example", After: `secret k in Authorization after "Bearer "`},
		}},
		"a plain host becomes bound": {"egress: [a.example]\nsecrets: [k]", "egress: [{host: a.example, secret: k, header: X-Key}]\nsecrets: [k]",
			[]manifest.Change{{Field: "egress", Key: "a.example", After: "secret k in X-Key"}}},
		"a binding changes": {"egress: [{host: a.example, secret: k, header: X-Key}]\nsecrets: [k, j]", "egress: [{host: a.example, secret: j, header: X-Key}]\nsecrets: [k, j]",
			[]manifest.Change{{Field: "egress", Key: "a.example", Before: "secret k in X-Key", After: "secret j in X-Key"}}},
		"a binding removed": {"egress: [b.example, {host: a.example, secret: k, header: X-Key}]\nsecrets: [k]", "egress: [a.example]\nsecrets: [k]", []manifest.Change{
			{Field: "egress", Before: "b.example"},
			{Field: "egress", Key: "a.example", Before: "secret k in X-Key"},
		}},
		"a bound host removed": {"egress: [{host: a.example, secret: k, header: X-Key}]\nsecrets: [k]", "secrets: [k]", []manifest.Change{
			{Field: "egress", Before: "a.example"},
			{Field: "egress", Key: "a.example", Before: "secret k in X-Key"},
		}},
		"bindings in a new order": {"egress: [{host: b.example, secret: k, header: X-Key}, {host: a.example, secret: k, header: X-Key}]\nsecrets: [k]",
			"egress: [{header: X-Key, secret: k, host: a.example}, {host: b.example, secret: k, header: X-Key}]\nsecrets: [k]", nil},
		"a guard": {`access: {"/rooms/{id}": {require: [staff]}}`, `access: {"/rooms/{id}": {require: [staff], guard: true}}`,
			[]manifest.Change{{Field: "access", Key: "/rooms/{id}", Before: "require staff", After: "require staff; guard"}}},
		"shared becomes a guard": {`access: {"/rooms/{id}": {require: [staff], shared: true, calls: [Star]}}`,
			`access: {"/rooms/{id}": {require: [staff], guard: true, calls: [Star]}}`,
			[]manifest.Change{{Field: "access", Key: "/rooms/{id}", Before: "require staff; shared; calls Star", After: "require staff; guard; calls Star"}}},
		"a cron": {"schedule: [{cron: '0 6 * * *', job: daily}]", "schedule: [{cron: '0 7 * * *', job: daily}]",
			[]manifest.Change{{Field: "schedule", Key: "daily", Before: "0 6 * * *", After: "0 7 * * *"}}},
		"a data class":     {"data: [{source: sqldb, classes: [internal]}]", "data: [{source: sqldb, classes: [internal, personal]}]", nil},
		"classes removed":  {"data: [{source: sqldb, classes: [internal]}]", "data: [{source: sqldb}]", nil},
		"a source":         {"data: [{source: sqldb}]", "data: [{source: sqldb}, {source: connector:crm}]", []manifest.Change{{Field: "data", Key: "connector:crm", After: "present"}}},
		"a source removed": {"data: [{source: sqldb}]", "", []manifest.Change{{Field: "data", Key: "sqldb", Before: "present"}}},
		"a classed source": {"", "data: [{source: sqldb, classes: [internal]}]", []manifest.Change{{Field: "data", Key: "sqldb", After: "present"}}},
		"no email": {"email: {from: ops@acme.example, to_domains: [partner.example, acme.example]}", "", []manifest.Change{
			{Field: "email.from", Before: "ops@acme.example"},
			{Field: "email.to_domains", Before: "acme.example"},
			{Field: "email.to_domains", Before: "partner.example"},
		}},
		"a called function": {"services: {calls: {inventory: [ReserveParts]}}", "services: {calls: {inventory: [ReserveParts, Count]}}",
			[]manifest.Change{{Field: "services.calls", Key: "inventory", After: "Count"}}},
		"a size": {"size: S", "size: M", []manifest.Change{{Field: "size", Before: "S", After: "M"}}},
		"entries removed": {"services: {calls: {billing: [Pay]}}\nschedule: [{cron: '0 6 * * *', job: daily}]",
			"audience: {internal: [everyone], external: [magic-link]}\nmodules: [golang.org/x/text]", []manifest.Change{
				{Field: "audience.external", After: "magic-link"},
				{Field: "services.calls", Key: "billing", Before: "Pay"},
				{Field: "schedule", Key: "daily", Before: "0 6 * * *"},
				{Field: "modules", After: "golang.org/x/text"},
			}},
		"removals first": {"settings: [c, e, a]", "settings: [e, d, b]", []manifest.Change{
			{Field: "settings", Before: "a"}, {Field: "settings", Before: "c"},
			{Field: "settings", After: "b"}, {Field: "settings", After: "d"},
		}},
		"calls and apps": {"", `access: {"/": {require: [staff, admin], calls: [Save, Load]}}` + "\n" +
			"services: {serves: {Get: {callers: [shop, billing], require: [staff, admin]}, Ping: {callers: [shop], apps: true}}}",
			[]manifest.Change{
				{Field: "access", Key: "/", After: "require staff, admin; calls Save, Load"},
				{Field: "services.serves", Key: "Get", After: "callers billing, shop; require admin, staff"},
				{Field: "services.serves", Key: "Ping", After: "callers shop; apps"},
			}},
	} {
		assert.Equal(t, c.want, manifest.Diff(parse(c.before), parse(c.after)), name)
	}
}

func TestDiffPublic(t *testing.T) {
	before := manifest.Manifest{Access: map[string]manifest.Access{"/": {Require: []string{"a"}}}}
	after := manifest.Manifest{Audience: manifest.Audience{Public: true}, Access: map[string]manifest.Access{"/": {Public: true}}}
	assert.Equal(t, []manifest.Change{
		{Field: "audience.public", After: "true"},
		{Field: "access", Key: "/", Before: "require a", After: "public"},
	}, manifest.Diff(before, after))
	assert.Equal(t, []manifest.Change{
		{Field: "audience.public", Before: "true"},
		{Field: "access", Key: "/", Before: "public", After: "require a"},
	}, manifest.Diff(after, before))
}

func TestDiffDomains(t *testing.T) {
	before := manifest.Manifest{Domains: manifest.Domains{Production: []string{"ptdados.casa"}, Preview: []string{"beta.ptdados.casa"}}}
	after := manifest.Manifest{Domains: manifest.Domains{Production: []string{"ptdados.casa", "www.ptdados.casa"}}}
	assert.Equal(t, []manifest.Change{
		{Field: "domains.production", After: "www.ptdados.casa"},
		{Field: "domains.preview", Before: "beta.ptdados.casa"},
	}, manifest.Diff(before, after))
	assert.Equal(t, []manifest.Change{
		{Field: "domains.production", Before: "www.ptdados.casa"},
		{Field: "domains.preview", After: "beta.ptdados.casa"},
	}, manifest.Diff(after, before))
}

func TestDiffVisitors(t *testing.T) {
	list := func(login manifest.VisitorLogin, roles ...string) manifest.Manifest {
		return manifest.Manifest{Visitors: &manifest.Visitors{Login: login, Roles: roles}}
	}
	aicoded := list(manifest.VisitorLogin{Aicoded: true}, "a", "b")
	google := list(manifest.VisitorLogin{Providers: []string{"google"}}, "c", "b")
	assert.Equal(t, []manifest.Change{
		{Field: "visitors.login", After: "aicoded"},
		{Field: "visitors.roles", After: "a"},
		{Field: "visitors.roles", After: "b"},
	}, manifest.Diff(manifest.Manifest{}, aicoded))
	assert.Equal(t, []manifest.Change{
		{Field: "visitors.login", Before: "aicoded", After: "google"},
		{Field: "visitors.roles", Before: "a"},
		{Field: "visitors.roles", After: "c"},
	}, manifest.Diff(aicoded, google))
	assert.Equal(t, []manifest.Change{{Field: "visitors.login", After: "github, google"}},
		manifest.Diff(manifest.Manifest{}, list(manifest.VisitorLogin{Providers: []string{"google", "github"}})))
	both := list(manifest.VisitorLogin{Aicoded: true, Providers: []string{"google"}}, "a", "b")
	assert.Equal(t, []manifest.Change{{Field: "visitors.login", Before: "aicoded", After: "aicoded and google"}},
		manifest.Diff(aicoded, both), "a login that Parse never returns hides nothing")

	assert.Equal(t, []manifest.Change{
		{Field: "access", Key: "/a", After: "visitor"},
		{Field: "access", Key: "/b", After: "visitor; roles a|b, c; guard"},
		{Field: "access", Key: "/c", After: "public; visitor optional"},
		{Field: "access", Key: "/d", After: "visitor; shared; calls Get"},
	}, manifest.Diff(manifest.Manifest{}, manifest.Manifest{Access: map[string]manifest.Access{
		"/a": {Visitor: manifest.VisitorRequired},
		"/b": {Visitor: manifest.VisitorRequired, VisitorRoles: []string{"a|b", "c"}, Guard: true},
		"/c": {Public: true, Visitor: manifest.VisitorOptional},
		"/d": {Visitor: manifest.VisitorRequired, Shared: true, Calls: []string{"Get"}},
	}}))
}

// An entry the checks refuse still shows every field it states.
func TestDiffRefusedAccess(t *testing.T) {
	assert.Equal(t, []manifest.Change{
		{Field: "access", Key: "/a", After: "visitor optional"},
		{Field: "access", Key: "/b", After: "visitor maybe; roles a"},
		{Field: "access", Key: "/c", After: "require staff; visitor"},
		{Field: "access", Key: "/d", After: "public; require staff; visitor; guard"},
		{Field: "access", Key: "/e", After: "require "},
	}, manifest.Diff(manifest.Manifest{}, manifest.Manifest{Access: map[string]manifest.Access{
		"/a": {Visitor: manifest.VisitorOptional},
		"/b": {Visitor: "maybe", VisitorRoles: []string{"a"}},
		"/c": {Visitor: manifest.VisitorRequired, Require: []string{"staff"}},
		"/d": {Public: true, Visitor: manifest.VisitorRequired, Require: []string{"staff"}, Guard: true},
		"/e": {},
	}}))
}
