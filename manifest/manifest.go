package manifest

import (
	"cmp"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"iter"
	"maps"
	"os"
	"reflect"
	"regexp"
	"slices"
	"strings"

	"go.yaml.in/yaml/v3"
	"golang.org/x/mod/module"

	"aicoded.dev/framework/internal/errs"
	"aicoded.dev/framework/internal/yamldoc"
	"aicoded.dev/framework/runnerproto/mailrules"
)

// FileName is the name of the permission list in an app's directory.
const FileName = "aicoded.yaml"

// framework is the module path of the framework.
const framework = "aicoded.dev/framework"

// Manifest is the permission list, aicoded.yaml. A field left out or empty is not stated.
type Manifest struct {
	App       string            `yaml:"app" json:"app,omitzero"`
	Class     string            `yaml:"class" json:"class,omitzero"`
	Owner     string            `yaml:"owner" json:"owner,omitzero"`
	Audience  Audience          `yaml:"audience" json:"audience,omitzero"`
	Visitors  *Visitors         `yaml:"visitors" json:"visitors,omitzero"`
	Data      []Data            `yaml:"data" json:"data,omitzero"`
	Access    map[string]Access `yaml:"access" json:"access,omitzero"`
	Services  Services          `yaml:"services" json:"services,omitzero"`
	Egress    []Egress          `yaml:"egress" json:"egress,omitzero"`
	Domains   Domains           `yaml:"domains" json:"domains,omitzero"`
	Email     *Email            `yaml:"email" json:"email,omitzero"`
	Schedule  []Job             `yaml:"schedule" json:"schedule,omitzero"`
	Settings  []string          `yaml:"settings" json:"settings,omitzero"`
	Secrets   []string          `yaml:"secrets" json:"secrets,omitzero"`
	Modules   []string          `yaml:"modules" json:"modules,omitzero"`
	Size      string            `yaml:"size" json:"size,omitzero"`
	Resources string            `yaml:"resources" json:"resources,omitzero"`
	TTL       string            `yaml:"ttl" json:"ttl,omitzero"`
}

// Audience is who may use the app: people of the company, as group:<name> or everyone, and
// outside people, as idp:<name> or magic-link.
type Audience struct {
	Internal []string `yaml:"internal" json:"internal,omitzero"`
	External []string `yaml:"external" json:"external,omitzero"`
	Public   bool     `yaml:"public" json:"public,omitzero"`
}

// HasPublic reports whether the app has public pages, open to anyone on the internet.
func (m Manifest) HasPublic() bool {
	return m.Audience.Public
}

// Domains are the app's own hosts, under the organisation's verified domains: those of its
// production release and those of its preview.
type Domains struct {
	Production []string `yaml:"production" json:"production,omitzero"`
	Preview    []string `yaml:"preview" json:"preview,omitzero"`
}

// HasDomains reports whether the app lists any host of its own.
func (m Manifest) HasDomains() bool {
	return len(m.Domains.Production) > 0 || len(m.Domains.Preview) > 0
}

// All returns the hosts of production, then those of preview, as listed.
func (d Domains) All() []string {
	return slices.Concat(d.Production, d.Preview)
}

// Job is one scheduled job: its name and the cron expression, in UTC, of when it runs.
type Job struct {
	Cron string `yaml:"cron" json:"cron,omitzero"`
	Name string `yaml:"job" json:"job,omitzero"`
}

// Access is one entry of the access section aicoded generate writes: the role rules a viewer
// must meet, whether a Guard on the page's path decides who sees each record, whether everyone
// the rules admit may see every record, and the page calls. Guard and Shared are never both
// set. Public is a page open to anyone on the internet. Visitor is VisitorRequired for a visitors'
// page, whose role rules are VisitorRoles, written as in Require, which it never has;
// VisitorOptional for a public page that recognises a signed-in visitor; and empty otherwise.
type Access struct {
	Require      []string `yaml:"require" json:"require,omitzero"`
	Guard        bool     `yaml:"guard" json:"guard,omitzero"`
	Shared       bool     `yaml:"shared" json:"shared,omitzero"`
	Calls        []string `yaml:"calls" json:"calls,omitzero"`
	Public       bool     `yaml:"public" json:"public,omitzero"`
	Visitor      string   `yaml:"visitor" json:"visitor,omitzero"`
	VisitorRoles []string `yaml:"visitor_roles" json:"visitor_roles,omitzero"`
}

// Services is the services section aicoded generate writes: the functions of other apps this
// app calls, by app, and the functions it serves to other apps, by name.
type Services struct {
	Calls  map[string][]string `yaml:"calls" json:"calls,omitzero"`
	Serves map[string]Serve    `yaml:"serves" json:"serves,omitzero"`
}

// Serve says who may call one function the app serves: the calling apps, the role rules a
// viewer must meet, written as in the access section, and whether a calling app may call it with
// no viewer. A function without role rules takes no call on behalf of a viewer.
type Serve struct {
	Callers []string `yaml:"callers" json:"callers,omitzero"`
	Require []string `yaml:"require,omitempty" json:"require,omitzero"`
	Apps    bool     `yaml:"apps,omitempty" json:"apps,omitzero"`
}

// Data is one source of data the app reaches: sqldb, filestore:<name> or connector:<name>.
// Classes is optional and decides nothing: the platform's registry holds the class of each
// outside source. A class it names must still be one of Classes, and never a reserved one.
type Data struct {
	Source  string   `yaml:"source" json:"source,omitzero"`
	Classes []string `yaml:"classes" json:"classes,omitzero"`
}

// Email is the address the app sends mail from and the domains it may send to.
type Email struct {
	From      string   `yaml:"from" json:"from,omitzero"`
	ToDomains []string `yaml:"to_domains" json:"to_domains,omitzero"`
}

// Egress is one entry of egress: the host of an outside service the app calls, and, when the
// entry binds a key, the secret the runner adds to every request to the host, in the header
// Header after Prefix. In aicoded.yaml, and in JSON, a plain entry is the host alone and a
// binding is a mapping of host, secret, header and prefix.
type Egress struct {
	Host   string `yaml:"host" json:"host"`
	Secret string `yaml:"secret" json:"secret,omitzero"`
	Header string `yaml:"header" json:"header,omitzero"`
	Prefix string `yaml:"prefix" json:"prefix,omitzero"`
}

// Bound reports whether the entry binds a key to its host.
func (e Egress) Bound() bool {
	return e.Secret != ""
}

// plain reports whether the entry has nothing but its host.
func (e Egress) plain() bool {
	return e == Egress{Host: e.Host}
}

// UnmarshalYAML reads a scalar as the host alone and a mapping as the entry's fields.
func (e *Egress) UnmarshalYAML(n *yaml.Node) error {
	if n.Kind == yaml.ScalarNode {
		*e = Egress{}
		return n.Decode(&e.Host)
	}
	type fields Egress
	return n.Decode((*fields)(e))
}

// MarshalJSON writes a plain entry as its host and a binding as an object.
func (e Egress) MarshalJSON() ([]byte, error) {
	if e.plain() {
		return json.Marshal(e.Host)
	}
	type fields Egress
	return json.Marshal(fields(e))
}

// UnmarshalJSON reads what MarshalJSON writes.
func (e *Egress) UnmarshalJSON(data []byte) error {
	if len(data) > 0 && data[0] == '"' {
		*e = Egress{}
		return json.Unmarshal(data, &e.Host)
	}
	type fields Egress
	return json.Unmarshal(data, (*fields)(e))
}

// EgressHosts returns the hosts of egress, sorted, each once.
func (m Manifest) EgressHosts() []string {
	hosts := make([]string, 0, len(m.Egress))
	for _, e := range m.Egress {
		hosts = append(hosts, e.Host)
	}
	return set(hosts)
}

// Binding returns the entry of egress that binds a key to host, and false when host is not
// listed or is listed without a key.
func (m Manifest) Binding(host string) (Egress, bool) {
	for _, e := range m.Egress {
		if e.Host == host && e.Bound() {
			return e, true
		}
	}
	return Egress{}, false
}

// BoundSecret returns the entry of egress that binds the secret name, the first by host when
// several do, and false when none does.
func (m Manifest) BoundSecret(name string) (Egress, bool) {
	var first Egress
	found := false
	for _, e := range m.Egress {
		if e.Bound() && e.Secret == name && (!found || e.Host < first.Host) {
			first, found = e, true
		}
	}
	return first, found
}

// SQLDB reports whether the app declares its SQL database.
func (m Manifest) SQLDB() bool {
	return slices.ContainsFunc(m.Data, func(d Data) bool { return d.Source == "sqldb" })
}

// Stores returns the names of the file stores the app declares, sorted.
func (m Manifest) Stores() []string {
	return m.sources("filestore:")
}

// Connectors returns the names of the connectors the app declares, sorted.
func (m Manifest) Connectors() []string {
	return m.sources("connector:")
}

// sources returns the names after prefix of the data sources that start with it, sorted.
func (m Manifest) sources(prefix string) []string {
	var out []string
	for _, d := range m.Data {
		if name, ok := strings.CutPrefix(d.Source, prefix); ok {
			out = append(out, name)
		}
	}
	slices.Sort(out)
	return out
}

// Roles returns every role of the company login the access and services sections name, sorted,
// without "*". Visitor roles are not among them.
func (m Manifest) Roles() []string {
	set := map[string]bool{}
	add := func(rules []string) {
		for _, rule := range rules {
			for r := range strings.SplitSeq(rule, "|") {
				if r != "*" && r != "" {
					set[r] = true
				}
			}
		}
	}
	for _, a := range m.Access {
		add(a.Require)
	}
	for _, s := range m.Services.Serves {
		add(s.Require)
	}
	return slices.Sorted(maps.Keys(set))
}

var (
	appName   = regexp.MustCompile(`^[a-z][a-z0-9-]{0,61}[a-z0-9]$`)
	valueName = regexp.MustCompile(`^[a-z][a-z0-9_]{0,63}$`)
	// lowerName is the shape of the names of data sources, app types, identity providers and
	// jobs.
	lowerName = regexp.MustCompile(`^[a-z][a-z0-9-]{0,62}$`)
)

// ValidApp reports whether name is a valid app name: 2-63 lowercase letters, digits and dashes,
// starting with a letter and ending with a letter or digit.
func ValidApp(name string) bool {
	return appName.MatchString(name)
}

// Load reads and checks the manifest at path, as Parse does.
func Load(path string) (Manifest, error) {
	data, err := os.ReadFile(path)
	if errors.Is(err, fs.ErrNotExist) {
		return Manifest{}, errs.New("E-MAN-006", path+" does not exist", "run aicoded in the app's directory, next to aicoded.yaml")
	}
	if err != nil {
		return Manifest{}, err
	}
	return Parse(path, data)
}

// Parse checks the manifest data and returns it. Path is used only in the positions of
// problems. It reports every problem it finds as one coded error each: its error unwraps, with
// Unwrap() []error, to them, sorted by line. Data that is not one YAML document of the expected
// shape, or that uses an anchor, an alias or a merge key, is not checked any further.
func Parse(path string, data []byte) (Manifest, error) {
	doc, err := yamldoc.Document(path, data)
	if err != nil {
		return Manifest{}, err
	}
	c := checker{path: path, field: -1}
	var m Manifest
	if len(doc.Content) > 0 {
		c.root = doc.Content[0]
		decodeErr := doc.Decode(&m)
		if decodeErr != nil {
			c.add(yamldoc.LineOr1(decodeErr), "E-MAN-003", "aicoded.yaml has an unexpected shape: "+decodeErr.Error(),
				"compare it with the example in the docs")
		}
		c.unknownKeys()
		if decodeErr != nil {
			return Manifest{}, c.err()
		}
	}
	c.check(m)
	if err := c.err(); err != nil {
		return Manifest{}, err
	}
	return m, nil
}

// fieldKeys are the top-level keys, in the order of Manifest's fields.
var fieldKeys = keys[Manifest]()

// keys returns the YAML keys of the fields of the struct type T, in order.
func keys[T any]() []string {
	t := reflect.TypeFor[T]()
	out := make([]string, t.NumField())
	for i := range out {
		out[i], _, _ = strings.Cut(t.Field(i).Tag.Get("yaml"), ",")
	}
	return out
}

// checker collects the problems of one permission list.
type checker struct {
	path string
	root *yaml.Node // the document's top-level node; nil when the document is empty
	// field is the index in fieldKeys of the field being checked, which orders the problems
	// found on one line; -1 for problems of the whole file.
	field    int
	problems []problem
}

type problem struct {
	line, field int
	err         *errs.Error
}

func (c *checker) add(line int, code, msg, fix string) {
	pos := fmt.Sprintf("%s:%d", c.path, line)
	c.problems = append(c.problems, problem{line, c.field, errs.At(pos, code, msg, fix)})
}

// err returns the problems sorted by line, then field, joined, or nil when there are none.
func (c *checker) err() error {
	slices.SortStableFunc(c.problems, func(a, b problem) int {
		return cmp.Or(cmp.Compare(a.line, b.line), cmp.Compare(a.field, b.field))
	})
	out := make([]error, len(c.problems))
	for i, p := range c.problems {
		out[i] = p.err
	}
	return errors.Join(out...)
}

// section starts the checks of the top-level key and returns its value node, or nil.
func (c *checker) section(key string) *yaml.Node {
	c.field = slices.Index(fieldKeys, key)
	return value(c.root, key)
}

// keyLine returns the line of the top-level key, of the document when it has no such key, or 1.
func (c *checker) keyLine(key string) int {
	if c.root == nil {
		return 1
	}
	for i := 0; i+1 < len(c.root.Content); i += 2 {
		if c.root.Content[i].Value == key {
			return c.root.Content[i].Line
		}
	}
	return c.root.Line
}

// value returns the value of key in the mapping node m, or nil.
func value(m *yaml.Node, key string) *yaml.Node {
	if m == nil || m.Kind != yaml.MappingNode {
		return nil
	}
	for i := 0; i+1 < len(m.Content); i += 2 {
		if m.Content[i].Value == key {
			return m.Content[i+1]
		}
	}
	return nil
}

// item returns the i-th node of the sequence node n, or n when it has none.
func item(n *yaml.Node, i int) *yaml.Node {
	if n != nil && i < len(n.Content) {
		return n.Content[i]
	}
	return n
}

// line returns the line of n, or 1 for nil.
func line(n *yaml.Node) int {
	if n == nil {
		return 1
	}
	return n.Line
}

// unknownKeys reports every key of a mapping with fixed keys that is not one of them.
func (c *checker) unknownKeys() {
	const generated = "remove it: aicoded generate writes this section from the code, so never edit it"
	c.keys(c.root, fieldKeys, "the top level", "")
	c.keys(c.section("audience"), keys[Audience](), "audience", "")
	c.keys(c.section("visitors"), keys[Visitors](), "visitors", "")
	for _, d := range seq(c.section("data")) {
		c.keys(d, keys[Data](), "data", "")
	}
	for path, a := range pairs(c.section("access")) {
		c.keys(a, keys[Access](), fmt.Sprintf("access %q", path), generated)
	}
	services := c.section("services")
	c.keys(services, keys[Services](), "services", generated)
	for name, s := range pairs(value(services, "serves")) {
		c.keys(s, keys[Serve](), fmt.Sprintf("services.serves %q", name), generated)
	}
	for _, e := range seq(c.section("egress")) {
		c.keys(e, keys[Egress](), "egress", "")
	}
	c.keys(c.section("domains"), keys[Domains](), "domains", "")
	c.keys(c.section("email"), keys[Email](), "email", "")
	for _, j := range seq(c.section("schedule")) {
		c.keys(j, keys[Job](), "schedule", "")
	}
	c.field = -1
}

// keys reports the keys of the mapping node m that are not in known. Fix replaces the default
// fix, which lists the known keys.
func (c *checker) keys(m *yaml.Node, known []string, place, fix string) {
	if m == nil || m.Kind != yaml.MappingNode {
		return
	}
	if fix == "" {
		fix = "remove it, or correct its name: the keys there are " + strings.Join(known, ", ")
	}
	for i := 0; i+1 < len(m.Content); i += 2 {
		if k := m.Content[i]; k.Kind == yaml.ScalarNode && !slices.Contains(known, k.Value) {
			c.add(k.Line, "E-MAN-014", fmt.Sprintf("unknown key %q in %s", k.Value, place), fix)
		}
	}
}

// seq returns the items of the sequence node n, or nil.
func seq(n *yaml.Node) []*yaml.Node {
	if n == nil || n.Kind != yaml.SequenceNode {
		return nil
	}
	return n.Content
}

// pairs yields the scalar keys and the values of the mapping node n.
func pairs(n *yaml.Node) iter.Seq2[string, *yaml.Node] {
	return func(yield func(string, *yaml.Node) bool) {
		if n == nil || n.Kind != yaml.MappingNode {
			return
		}
		for i := 0; i+1 < len(n.Content); i += 2 {
			if !yield(n.Content[i].Value, n.Content[i+1]) {
				return
			}
		}
	}
}

// check checks every field of m, in order.
func (c *checker) check(m Manifest) {
	c.section("app")
	if !ValidApp(m.App) {
		c.add(c.keyLine("app"), "E-MAN-004", fmt.Sprintf("app name %q is not valid", m.App),
			"use 2-63 lowercase letters, digits and dashes, starting with a letter")
	}
	c.checkClass(m.Class, c.section("class"))
	c.checkOwner(m.Owner, c.section("owner"))
	c.checkAudience(m.Audience, c.section("audience"))
	c.checkData(m.Data, c.section("data"))
	c.checkAccess(m.Access, m.Audience.Public, c.section("access"))
	c.checkEgress(m.Egress, m.Secrets, c.section("egress"))
	c.checkDomains(m.Domains, c.section("domains"))
	c.section("email")
	c.checkEmail(m.Email)
	c.checkSchedule(m.Schedule, c.section("schedule"))
	c.checkNames(m.Settings, "settings", c.section("settings"))
	c.checkNames(m.Secrets, "secrets", c.section("secrets"))
	c.checkModules(m.Modules, c.section("modules"))
	c.checkChoice(m.Size, "size", c.section("size"), "E-MAN-020", "S", "M", "L")
	c.checkChoice(m.Resources, "resources", c.section("resources"), "E-MAN-021", "small", "medium", "large")
	c.checkTTL(m.TTL, c.section("ttl"))
	c.checkPublic(m)
	c.checkVisitors(m)
}

func (c *checker) checkNames(names []string, key string, n *yaml.Node) {
	seen := map[string]bool{}
	for i, name := range names {
		switch {
		case !valueName.MatchString(name):
			c.add(line(item(n, i)), "E-MAN-005", fmt.Sprintf("%s name %q is not valid", key, name),
				"use lowercase letters, digits and underscores, starting with a letter")
		case seen[name]:
			c.add(line(item(n, i)), "E-MAN-005", fmt.Sprintf("%s name %q is listed twice", key, name), "remove the duplicate")
		}
		seen[name] = true
	}
}

// checkAccess refuses an access entry that is both guarded and shared, or public with any role
// rule, guard or shared, which aicoded generate never writes, and a public entry when the
// audience is not public. The problem is at the entry's path.
func (c *checker) checkAccess(access map[string]Access, public bool, n *yaml.Node) {
	if n == nil || n.Kind != yaml.MappingNode {
		return
	}
	for i := 0; i+1 < len(n.Content); i += 2 {
		path := n.Content[i]
		a := access[path.Value]
		if path.Value == SitemapPath {
			c.checkSitemap(path, n.Content[i+1], a, public)
			continue
		}
		if a.Guard && a.Shared {
			c.add(path.Line, "E-MAN-023", fmt.Sprintf("access %q is both guarded and shared", path.Value),
				"run aicoded generate and do not edit the access section by hand")
		}
		if a.Public && (len(a.Require) > 0 || a.Guard || a.Shared) {
			c.add(path.Line, "E-MAN-027", fmt.Sprintf("access %q is public and also has require, guard or shared", path.Value),
				"run aicoded generate and do not edit the access section by hand")
		}
		if a.Public && !public {
			c.add(path.Line, "E-MAN-028", fmt.Sprintf("access %q is public, but audience.public is not true", path.Value),
				"if the page must stay private, give it a role other than public in its <ssr:access> and run aicoded generate; only if it is meant for anyone on the internet, add public: true under audience")
		}
	}
}

// checkSitemap refuses the sitemap's access entry, at path, with the value v, when it is anything
// but {public: true}, which aicoded generate writes, and when the audience is not public.
func (c *checker) checkSitemap(path, v *yaml.Node, a Access, public bool) {
	switch {
	case v.Kind != yaml.MappingNode || len(v.Content) != 2 || v.Content[0].Value != "public" || !a.Public:
		c.add(path.Line, "E-MAN-028", "the /sitemap.xml entry is written by aicoded generate and is only {public: true}",
			"run aicoded generate; do not edit the /sitemap.xml entry")
	case !public:
		c.add(path.Line, "E-MAN-028", "the sitemap is open to anyone on the internet, but audience.public is not true",
			"set public: true under audience, or remove the Sitemap method from pages/dataprovider.go")
	}
}

// checkPublic refuses audience.public without a public or visitors' page, which the sitemap is
// not, with an employees' page while audience.internal lists no one, or with an outside audience, a
// connector or calls between apps. The shape of the sitemap's entry is checkSitemap's.
func (c *checker) checkPublic(m Manifest) {
	if !m.Audience.Public {
		return
	}
	open := func(path string) bool { return m.Access[path].Public || m.Access[path].Visitor == VisitorRequired }
	if len(m.Audience.Internal) == 0 {
		access := c.section("access")
		for i := 0; access != nil && i+1 < len(access.Content); i += 2 {
			if path := access.Content[i]; path.Value != SitemapPath && !open(path.Value) {
				c.add(path.Line, "E-MAN-033", fmt.Sprintf("access %q is not public, but audience.internal lists no one", path.Value),
					`list who signs in under audience, such as internal: [everyone] or [group:<name>], or make the page public with <ssr:access role="public"> and run aicoded generate`)
			}
		}
	}
	audience := c.section("audience")
	if !slices.ContainsFunc(slices.Collect(maps.Keys(m.Access)), func(p string) bool { return p != SitemapPath && open(p) }) {
		c.add(line(value(audience, "public")), "E-MAN-029", "audience.public is true, but no page is public or for visitors",
			`remove public from audience, or open a page with <ssr:access role="public"> or <ssr:access role="visitor"> and run aicoded generate`)
	}
	if len(m.Audience.External) > 0 {
		c.add(line(value(audience, "external")), "E-MAN-030", "an app with public pages may not list audience.external",
			"remove external from audience, or move the pages for outside people to an app without public pages")
	}
	data := c.section("data")
	for i, d := range m.Data {
		if strings.HasPrefix(d.Source, "connector:") {
			c.add(line(item(data, i)), "E-MAN-031", fmt.Sprintf("an app with public pages may not read the outside source %s", d.Source),
				"remove the connector: source from data, or move the public pages to an app of their own")
		}
	}
	if len(m.Services.Calls) > 0 || len(m.Services.Serves) > 0 {
		c.section("services")
		c.add(c.keyLine("services"), "E-MAN-032", "an app with public pages may not call other apps or serve calls from them",
			"remove the calls to other apps and the app's rpc package, or move the public pages to an app of their own, then run aicoded generate")
	}
}

func (c *checker) checkData(ds []Data, n *yaml.Node) {
	seen := map[string]bool{}
	for i, d := range ds {
		at := line(item(n, i))
		kind, name, named := strings.Cut(d.Source, ":")
		valid := d.Source == "sqldb" || named && (kind == "filestore" || kind == "connector") && lowerName.MatchString(name)
		switch {
		case !valid:
			c.add(at, "E-MAN-007", fmt.Sprintf("data source %q is not valid", d.Source),
				"use `sqldb`, `filestore:<name>` or `connector:<name>` with a lower-case name")
		case seen[d.Source]:
			c.add(at, "E-MAN-007", fmt.Sprintf("data source %q is listed twice", d.Source), "remove the duplicate")
		}
		seen[d.Source] = true
		for _, class := range d.Classes {
			switch {
			case slices.Contains(ReservedClasses, class):
				c.add(at, "E-MAN-024", fmt.Sprintf("data class %q of %s is not allowed: apps may not hold health, HR or card data", class, d.Source),
					fmt.Sprintf("remove %s from the classes of %s, and the data from the app", class, d.Source))
			case !slices.Contains(Classes, class):
				c.add(at, "E-MAN-008", fmt.Sprintf("data class %q of %s is not %s", class, d.Source, classList),
					fmt.Sprintf("remove classes from %s, or use %s", d.Source, classList))
			}
		}
	}
}

func (c *checker) checkEmail(e *Email) {
	if e == nil {
		return
	}
	fail := func(msg string) {
		c.add(c.keyLine("email"), "E-MAN-009", msg,
			"write from: name@your.domain and to_domains: [your.domain], lower-case ASCII, no wildcards")
	}
	if mailrules.Address(e.From) != nil || e.From != strings.ToLower(e.From) {
		fail(fmt.Sprintf("email.from %q is not a plain lower-case address", e.From))
	}
	if len(e.ToDomains) == 0 {
		fail("email.to_domains lists no domain")
	}
	seen := map[string]bool{}
	for _, d := range e.ToDomains {
		if !mailrules.ValidDomain(d) || seen[d] {
			fail(fmt.Sprintf("email.to_domains entry %q is not a lower-case domain, or is listed twice", d))
		}
		seen[d] = true
	}
}

func (c *checker) checkModules(paths []string, n *yaml.Node) {
	seen := map[string]bool{}
	for i, p := range paths {
		at := line(item(n, i))
		switch {
		case module.CheckPath(p) != nil:
			c.add(at, "E-MAN-013", fmt.Sprintf("modules entry %q is not a module path", p),
				"write the module path as go.mod requires it, such as golang.org/x/text, with no version")
		case p == framework || strings.HasPrefix(p, framework+"/"):
			c.add(at, "E-MAN-013", fmt.Sprintf("modules entry %q is the framework, which needs no declaration", p),
				"remove it: modules: lists only third-party modules")
		case seen[p]:
			c.add(at, "E-MAN-013", fmt.Sprintf("modules entry %q is listed twice", p), "remove the duplicate")
		}
		seen[p] = true
	}
}
