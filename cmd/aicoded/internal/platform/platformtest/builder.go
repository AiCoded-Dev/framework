package platformtest

import (
	"bytes"
	"crypto/rand"
	"encoding/base32"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"regexp"
	"slices"
	"strings"
	"testing"
	"time"
	"unicode"

	"aicoded.dev/framework/cmd/aicoded/internal/platform"
	"aicoded.dev/framework/migrate"
)

// maxBundle is the size of the largest bundle the platform takes.
const maxBundle = 32 << 20

// maxMeta is the size of the largest meta part of an upload the platform takes: 4 KiB, and the
// JSON of a draft of 64 KiB.
const maxMeta = 4<<10 + 6*64<<10

var (
	appName   = regexp.MustCompile(`^[a-z][a-z0-9-]{0,61}[a-z0-9]$`)
	commitSHA = regexp.MustCompile(`^[0-9a-f]{40}$`)
)

// Publish is a publish as /v1/publishes/get answers it.
type Publish struct {
	ID               string    `json:"id"`
	App              string    `json:"app"`
	SHA              string    `json:"sha"`
	Summary          string    `json:"summary"`
	Status           string    `json:"status"`
	Reason           string    `json:"reason,omitempty"`
	Created          string    `json:"created"`
	Ended            string    `json:"ended,omitempty"`
	Parent           *Parent   `json:"parent,omitempty"`
	HistoryRewritten bool      `json:"history_rewritten"`
	Checks           string    `json:"checks"`
	Steps            []Step    `json:"steps"`
	Problems         []Problem `json:"problems"`
	// Notes are left out when empty, as an older platform does.
	Notes    []Problem `json:"notes,omitempty"`
	Record   int       `json:"record,omitempty"`
	Release  *Release  `json:"release,omitempty"`
	Declined *Declined `json:"declined,omitempty"`
}

// Declined is the approver's decline of a publish's approval card.
type Declined struct {
	By     string `json:"by"`
	Reason string `json:"reason"`
	At     string `json:"at"`
}

// Release is the decision on releasing a publish and what became of it.
type Release struct {
	Tier    string    `json:"tier"`
	AppType string    `json:"app_type"`
	Reasons []Problem `json:"reasons"`
	State   string    `json:"state"`
	Reason  string    `json:"reason,omitempty"`
	Live    bool      `json:"live"`
	URL     string    `json:"url,omitempty"`
	// Replaced is the older publish this one superseded while it was in ReplacedState, waiting or
	// due.
	Replaced      string `json:"replaced,omitempty"`
	ReplacedState string `json:"replaced_state,omitempty"`
}

// Live is the decision on releasing a publish of app that is Pre-approved and live, at the
// address of app in production.
func Live(app string) *Release {
	return &Release{Tier: "R1", AppType: "internal-tool@builtin", Reasons: []Problem{}, State: "released", Live: true,
		URL: "https://" + app + "." + Org + ".apps.aicoded.cloud/"}
}

// Parent is the publish before another.
type Parent struct {
	ID  string `json:"id"`
	SHA string `json:"sha"`
}

// Step is a step of the delivery pipeline and its outcome.
type Step struct {
	Name    string `json:"name"`
	Outcome string `json:"outcome"`
}

// Problem is a problem the delivery pipeline found.
type Problem struct {
	Code    string `json:"code"`
	Pos     string `json:"pos"`
	Message string `json:"message"`
	Fix     string `json:"fix"`
	Docs    string `json:"docs"`
}

// Steps returns the four steps, each with its outcome.
func Steps(checkout, modules, check, tests string) []Step {
	return []Step{{"checkout", checkout}, {"modules", modules}, {"check", check}, {"tests", tests}}
}

// Passed is the answer about a publish that passed.
func Passed() Publish {
	return Publish{Status: "passed", Checks: "partial", Steps: Steps("passed", "passed", "passed", "passed"), Record: 1}
}

// Failed is the answer about a publish that failed with n problems, each with a message of size
// letters.
func Failed(n, size int) Publish {
	problems := make([]Problem, n)
	for i := range problems {
		problems[i] = Problem{Code: "E-CHK-004", Pos: fmt.Sprintf("demo_test.go:%d", i+1), Message: strings.Repeat("x", size),
			Fix: "fix the code or the test until go test passes"}
	}
	return Publish{Status: "failed", Checks: "partial", Steps: Steps("passed", "passed", "passed", "failed"), Problems: problems}
}

// Upload is a publish the fake took.
type Upload struct {
	App, SHA, Summary, Migration string
	// MigrationSent is whether the upload's meta held the key migration.
	MigrationSent bool
	// Release is the upload's key release, or nil when its meta did not hold it.
	Release *bool
	Bundle  []byte
}

// builder is the state of the fake builder API.
type builder struct {
	apps     []*fakeApp
	pubs     []*fakePublish
	answers  []Publish
	refused  *refusal
	rejected int
	newApps  int
	uploads  []Upload
	requests map[string]int
	// orgs holds, by path, the organisation of the token of each request to the builder API it
	// let through.
	orgs map[string][]string
	// telemetry holds the rows each telemetry path answers, reads the queries it got, and
	// telemetryRefusal the refusal of every read, when set.
	telemetry        map[string][]map[string]any
	reads            []string
	telemetryRefusal *refusal
	// health holds the health each app's read of health answers, by the app's name.
	health map[string]any
	// migrations holds the steps /v1/apps/migrations answers for each app.
	migrations map[string][]migrate.Step
	// previews holds each app's preview by the app's name; previewRefusal refuses the next start
	// of a preview, when set, and resetNext makes the next start report that it reset the data.
	previews       map[string]*fakePreview
	previewRefusal *refusal
	resetNext      bool
	// releases are the answers about a publish whose release was asked for, as answers are, and
	// releaseRefusal refuses the next request of a release, when set.
	releases       []*Release
	releaseRefusal *refusal
	// old makes the fake a platform from before publishes were held, which refuses the key
	// release.
	old bool
	// files are the apps' uploads of data files.
	files fileUploads
}

// fakePreview is an app's preview: the publish it runs, and since when and until when.
type fakePreview struct {
	publish          string
	started, expires time.Time
	ended            bool
	// trouble is why the preview cannot run its publish, or "".
	trouble string
}

type fakeApp struct {
	id       int
	name     string
	owner    string
	archived bool
	base     string
	stale    []string
	created  time.Time
}

type fakePublish struct {
	id, sha, summary string
	app              *fakeApp
	created          time.Time
	gets             int
	// held is whether the publish is held for its owner's preview once it passed, until its
	// release is asked for, and releaseGets counts the gets since.
	held, requested bool
	releaseGets     int
}

type refusal struct {
	status                       int
	errorCode, code, description string
}

// uploadMeta is the meta part of an upload.
type uploadMeta struct {
	App       string  `json:"app"`
	SHA       string  `json:"sha"`
	Summary   string  `json:"summary"`
	Migration *string `json:"migration"`
	Release   *bool   `json:"release"`
}

func newBuilder() builder {
	return builder{newApps: 10, answers: []Publish{Passed()}, requests: map[string]int{}, orgs: map[string][]string{}, telemetry: map[string][]map[string]any{},
		health: map[string]any{}, migrations: map[string][]migrate.Step{}, previews: map[string]*fakePreview{}, files: fileUploads{dropPart: -1}}
}

// SignIn keeps a sign-in to Org at the fake in the test's home, as aicoded login does.
func (p *Platform) SignIn(t testing.TB) {
	t.Helper()
	p.SignInOrg(t, Org)
}

// SignInOrg keeps a sign-in to the organisation org at the fake in the test's home, next to the
// others, as aicoded login does.
func (p *Platform) SignInOrg(t testing.TB, org string) {
	t.Helper()
	p.mu.Lock()
	access, refresh := p.issue(org)
	expires := p.access[access].expires
	p.mu.Unlock()
	if err := platform.Save(p.URL, platform.Credentials{Org: org, AccessToken: access, RefreshToken: refresh, Expires: expires}); err != nil {
		t.Fatal(err)
	}
}

// AddApp adds the app name, which the person with the email owner owns.
func (p *Platform) AddApp(name, owner string) {
	p.mu.Lock()
	defer p.mu.Unlock()
	p.apps = append(p.apps, &fakeApp{id: len(p.apps) + 1, name: name, owner: owner, created: time.Now()})
}

// Archive archives the app name.
func (p *Platform) Archive(name string) {
	p.mu.Lock()
	defer p.mu.Unlock()
	p.app(name).archived = true
}

// StaleBase makes the next answers of /v1/apps/get about the app name give the bases, one
// each, in place of its base.
func (p *Platform) StaleBase(name string, bases ...string) {
	p.mu.Lock()
	defer p.mu.Unlock()
	p.app(name).stale = bases
}

// NewAppLimit sets how many apps a person may create a day; 10 by default.
func (p *Platform) NewAppLimit(n int) {
	p.mu.Lock()
	defer p.mu.Unlock()
	p.newApps = n
}

// Answers sets the answers of /v1/publishes/get: about each publish, the first get gets the
// first answer, the next the next, and the last answer repeats. Each answer gets the publish's
// id, app, commit, summary and time. By default every publish has Passed.
func (p *Platform) Answers(answers ...Publish) {
	p.mu.Lock()
	defer p.mu.Unlock()
	p.answers = answers
}

// RejectTokens answers the next n requests to the builder API with 401 invalid_token, as the
// platform does for a token it does not accept, such as one sent from a computer whose clock is
// off.
func (p *Platform) RejectTokens(n int) {
	p.mu.Lock()
	defer p.mu.Unlock()
	p.rejected = n
}

// RefuseUpload refuses the next upload, once it is read, with status, the error errorCode and,
// unless it is "", the framework's code.
func (p *Platform) RefuseUpload(status int, errorCode, code string) {
	p.mu.Lock()
	defer p.mu.Unlock()
	p.refused = &refusal{status, errorCode, code, "refused as the test asked"}
}

// Telemetry makes the read of path, such as /v1/apps/demo/logs, answer the rows whose env is the
// query's, whatever the rest of its query.
func (p *Platform) Telemetry(path string, rows ...map[string]any) {
	p.mu.Lock()
	defer p.mu.Unlock()
	p.telemetry[path] = rows
}

// Health makes the read of the health of the app name answer h, in either environment and over
// any range. Without it, or with h nil, a read answers no requests.
func (p *Platform) Health(name string, h map[string]any) {
	p.mu.Lock()
	defer p.mu.Unlock()
	if h == nil {
		delete(p.health, name)
		return
	}
	p.health[name] = h
}

// RefuseTelemetry makes every read of telemetry answer status, the error errorCode and the
// framework's code, or, with status 0, answer again.
func (p *Platform) RefuseTelemetry(status int, errorCode, code string) {
	p.mu.Lock()
	defer p.mu.Unlock()
	p.telemetryRefusal = nil
	if status != 0 {
		p.telemetryRefusal = &refusal{status, errorCode, code, "refused as the test asked"}
	}
}

// SetMigrations makes /v1/apps/migrations answer steps about the app name, as they are, from now
// on.
func (p *Platform) SetMigrations(name string, steps ...migrate.Step) {
	p.mu.Lock()
	defer p.mu.Unlock()
	p.migrations[name] = steps
}

// AddPublish adds a publish of a new commit of the app name, as if it had been uploaded with
// release, and returns its id. Hold holds it.
func (p *Platform) AddPublish(name string) string {
	p.mu.Lock()
	defer p.mu.Unlock()
	b := make([]byte, 20)
	_, _ = rand.Read(b)
	pub := &fakePublish{id: publishID(), sha: fmt.Sprintf("%x", b), summary: "Change", app: p.app(name), created: time.Now()}
	p.pubs = append(p.pubs, pub)
	return pub.id
}

// Hold makes the publish id held for its owner's preview once it passed, as a publish sent
// without release is.
func (p *Platform) Hold(id string) {
	p.mu.Lock()
	defer p.mu.Unlock()
	for _, pub := range p.pubs {
		if pub.id == id {
			pub.held = true
		}
	}
}

// Old makes the fake a platform from before publishes were held: it refuses an upload whose meta
// holds the key release, as an unknown key.
func (p *Platform) Old() {
	p.mu.Lock()
	defer p.mu.Unlock()
	p.old = true
}

// ReleaseAnswers sets the decision on releasing a publish, held for its preview, whose release
// was asked for: the first get after the request gets the first, and the last repeats. By default
// the release is Live.
func (p *Platform) ReleaseAnswers(releases ...*Release) {
	p.mu.Lock()
	defer p.mu.Unlock()
	p.releases = releases
}

// RefuseRelease refuses the next request of a release with status, the error errorCode, the
// framework's code and the description.
func (p *Platform) RefuseRelease(status int, errorCode, code, description string) {
	p.mu.Lock()
	defer p.mu.Unlock()
	p.releaseRefusal = &refusal{status, errorCode, code, description}
}

// RefusePreview refuses the next start of a preview with status, the error errorCode, the
// framework's code and the description.
func (p *Platform) RefusePreview(status int, errorCode, code, description string) {
	p.mu.Lock()
	defer p.mu.Unlock()
	p.previewRefusal = &refusal{status, errorCode, code, description}
}

// ResetPreviewData makes the next start of a preview report that it reset the preview's data.
func (p *Platform) ResetPreviewData() {
	p.mu.Lock()
	defer p.mu.Unlock()
	p.resetNext = true
}

// Preview returns the publish the preview of the app name runs, and whether one runs.
func (p *Platform) Preview(name string) (string, bool) {
	p.mu.Lock()
	defer p.mu.Unlock()
	pv := p.previews[name]
	if pv == nil || pv.ended {
		return "", false
	}
	return pv.publish, true
}

// PreviewTrouble makes the running preview of the app name report trouble as why it cannot run
// its publish, until the next start of a preview.
func (p *Platform) PreviewTrouble(name, trouble string) {
	p.mu.Lock()
	defer p.mu.Unlock()
	p.previews[name].trouble = trouble
}

// Reads returns the reads of telemetry the fake answered, each its path and query, oldest first.
func (p *Platform) Reads() []string {
	p.mu.Lock()
	defer p.mu.Unlock()
	return slices.Clone(p.reads)
}

// Uploads returns the publishes the fake took, oldest first.
func (p *Platform) Uploads() []Upload {
	p.mu.Lock()
	defer p.mu.Unlock()
	return slices.Clone(p.uploads)
}

// Requests returns how many requests the builder API path, such as /v1/publishes/create, got.
func (p *Platform) Requests(path string) int {
	p.mu.Lock()
	defer p.mu.Unlock()
	return p.requests[path]
}

// Orgs returns the organisation of the token of each request to the builder API path, such as
// /v1/apps/migrations, that its token let through, oldest first.
func (p *Platform) Orgs(path string) []string {
	p.mu.Lock()
	defer p.mu.Unlock()
	return slices.Clone(p.orgs[path])
}

// scopes returns the scopes of a token issued now. The caller holds p.mu.
func (p *Platform) scopes() []string {
	scopes := []string{"app:create"}
	for _, a := range p.apps {
		if a.owner == Email && !a.archived {
			scopes = append(scopes, fmt.Sprintf("app:%d:release:request", a.id), fmt.Sprintf("app:%d:status", a.id),
				fmt.Sprintf("app:%d:logs", a.id), fmt.Sprintf("app:%d:preview", a.id), fmt.Sprintf("app:%d:files", a.id))
		}
	}
	return scopes
}

// app returns the app name, or nil. The caller holds p.mu.
func (p *Platform) app(name string) *fakeApp {
	for _, a := range p.apps {
		if a.name == name {
			return a
		}
	}
	return nil
}

// answer returns the answer about pub; next moves it on to the next answer. The caller holds
// p.mu.
func (p *Platform) answer(pub *fakePublish, next bool) Publish {
	out := p.answers[min(pub.gets, len(p.answers)-1)]
	if next {
		pub.gets++
	}
	out.ID, out.App, out.SHA, out.Summary = pub.id, pub.app.name, pub.sha, pub.summary
	if pub.held && out.Status == "passed" && out.Declined == nil {
		out.Release = p.held(pub, out.Release, next)
		if !pub.requested {
			out.Notes = append(slices.Clone(out.Notes), Problem{Code: "E-REL-039",
				Message: "held for its owner's preview: it does not go live and has no approval card until its owner asks for its release",
				Fix:     "its owner asks for its release: aicoded release " + pub.id + " (aicoded v0.13.0 or newer) or the Release button on the app's Production page"})
		}
	}
	out.Created = pub.created.UTC().Format(time.RFC3339)
	if out.Steps == nil {
		out.Steps = []Step{}
	}
	if out.Problems == nil {
		out.Problems = []Problem{}
	}
	return out
}

// held returns the decision on releasing pub, a publish that passed and is held for its preview:
// release, or an R1 one, held, until its release is asked for, then the answers of
// ReleaseAnswers. next moves them on. The caller holds p.mu.
func (p *Platform) held(pub *fakePublish, release *Release, next bool) *Release {
	if pub.requested {
		r := Live(pub.app.name)
		if len(p.releases) > 0 {
			r = p.releases[min(pub.releaseGets, len(p.releases)-1)]
		}
		if next {
			pub.releaseGets++
		}
		return r
	}
	r := Release{Tier: "R1", AppType: "internal-tool@builtin", Reasons: []Problem{}}
	if release != nil {
		r = *release
	}
	r.State, r.Reason, r.Live, r.URL = "held", "", false, ""
	return &r
}

// builderCall checks the access token of a request to the builder API, counts the request and
// reads its JSON body into in, refusing unknown fields. It answers the request and returns
// false when it is refused. The caller holds p.mu.
func (p *Platform) builderCall(w http.ResponseWriter, r *http.Request, in any) (session, bool) {
	p.requests[r.URL.Path]++
	if p.rejected > 0 {
		p.rejected--
		oauthError(w, http.StatusUnauthorized, "invalid_token", "the token is not valid yet")
		return session{}, false
	}
	s, ok := p.session(w, r)
	if !ok {
		return session{}, false
	}
	if !slices.Contains(s.scopes, "app:create") {
		apiError(w, http.StatusForbidden, "insufficient_scope", "", "the token lacks the scope app:create")
		return session{}, false
	}
	p.orgs[r.URL.Path] = append(p.orgs[r.URL.Path], s.org)
	if in == nil {
		return s, true
	}
	dec := json.NewDecoder(http.MaxBytesReader(w, r.Body, 64<<10))
	dec.DisallowUnknownFields()
	if dec.Decode(in) != nil || dec.Decode(&struct{}{}) != io.EOF {
		apiError(w, http.StatusBadRequest, "invalid_request", "", "the body is not valid")
		return session{}, false
	}
	return s, true
}

func (p *Platform) getApp(w http.ResponseWriter, r *http.Request) {
	p.mu.Lock()
	defer p.mu.Unlock()
	var in struct {
		Name string `json:"name"`
	}
	s, ok := p.builderCall(w, r, &in)
	if !ok {
		return
	}
	a := p.app(in.Name)
	switch {
	case a == nil:
		apiError(w, http.StatusNotFound, "not_found", "", "no app has that name")
		return
	case !may(s, a, "status"):
		notYours(w, a)
		return
	}
	base := a.base
	if len(a.stale) > 0 {
		base, a.stale = a.stale[0], a.stale[1:]
	}
	var last any
	for _, pub := range p.pubs {
		if pub.app == a {
			last = map[string]string{"id": pub.id, "sha": pub.sha, "status": p.answer(pub, false).Status}
		}
	}
	writeJSON(w, http.StatusOK, map[string]any{"id": a.id, "name": a.name, "archived": a.archived, "base": base, "last": last})
}

func (p *Platform) getPublish(w http.ResponseWriter, r *http.Request) {
	p.mu.Lock()
	defer p.mu.Unlock()
	var in struct {
		ID string `json:"id"`
	}
	s, ok := p.builderCall(w, r, &in)
	if !ok {
		return
	}
	for _, pub := range p.pubs {
		if pub.id != in.ID {
			continue
		}
		if !may(s, pub.app, "status") {
			notYours(w, pub.app)
			return
		}
		writeJSON(w, http.StatusOK, p.answer(pub, true))
		return
	}
	apiError(w, http.StatusNotFound, "not_found", "E-PUB-013", "no publish has that id")
}

// getMigrations answers as the platform does about the migrations of an app the token carries the
// status scope of.
func (p *Platform) getMigrations(w http.ResponseWriter, r *http.Request) {
	p.mu.Lock()
	defer p.mu.Unlock()
	var in struct {
		App string `json:"app"`
	}
	s, ok := p.builderCall(w, r, &in)
	if !ok {
		return
	}
	a := p.app(in.App)
	switch {
	case a == nil:
		apiError(w, http.StatusNotFound, "not_found", "E-PUB-019", "your organisation has no app of that name")
	case !may(s, a, "status"):
		notYours(w, a)
	default:
		steps := p.migrations[a.name]
		if steps == nil {
			steps = []migrate.Step{}
		}
		writeJSON(w, http.StatusOK, map[string]any{"steps": steps})
	}
}

// readTelemetry answers a read of an app's logs, spans, trace or health as the platform does: the app must be
// one the token carries the logs scope of, and env preview or production.
func (p *Platform) readTelemetry(w http.ResponseWriter, r *http.Request) {
	p.mu.Lock()
	defer p.mu.Unlock()
	s, ok := p.builderCall(w, r, nil)
	if !ok {
		return
	}
	a := p.app(r.PathValue("app"))
	switch env := r.URL.Query().Get("env"); {
	case a == nil:
		apiError(w, http.StatusNotFound, "not_found", "E-PUB-019", "your organisation has no app of that name")
	case !may(s, a, "logs"):
		apiError(w, http.StatusForbidden, "insufficient_scope", "E-PUB-005", "the app belongs to another builder, or your sign-in does not carry it yet")
	case env != "preview" && env != "production":
		apiError(w, http.StatusBadRequest, "invalid_request", "E-PUB-017", "env must be preview or production")
	case p.telemetryRefusal != nil:
		apiError(w, p.telemetryRefusal.status, p.telemetryRefusal.errorCode, p.telemetryRefusal.code, p.telemetryRefusal.description)
	case strings.HasSuffix(r.URL.Path, "/health"):
		p.reads = append(p.reads, r.URL.RequestURI())
		h, ok := p.health[a.name]
		if !ok {
			h = map[string]any{"step_seconds": 60, "series": []any{}, "targets": []any{}, "not_recorded": 0}
		}
		writeJSON(w, http.StatusOK, h)
	default:
		p.reads = append(p.reads, r.URL.RequestURI())
		rows := []map[string]any{}
		for _, row := range p.telemetry[r.URL.Path] {
			if row["env"] == env {
				rows = append(rows, row)
			}
		}
		writeJSON(w, http.StatusOK, rows)
	}
}

// previewHost is the host of the preview of the app name.
func previewHost(name string) string { return name + "." + Org + ".preview.aicoded.cloud" }

// startPreview starts the preview of a publish as the platform does: the publish must be of an
// app the token carries the preview scope of, and have passed and not been declined. A start
// while the app's preview runs replaces its publish and keeps its times.
func (p *Platform) startPreview(w http.ResponseWriter, r *http.Request) {
	p.mu.Lock()
	defer p.mu.Unlock()
	var in struct {
		Publish string `json:"publish"`
	}
	s, ok := p.builderCall(w, r, &in)
	if !ok {
		return
	}
	i := slices.IndexFunc(p.pubs, func(pub *fakePublish) bool { return pub.id == in.Publish })
	if i < 0 {
		apiError(w, http.StatusNotFound, "not_found", "E-PUB-013", "no publish has that id")
		return
	}
	pub := p.pubs[i]
	a := pub.app
	answer := p.answer(pub, false)
	switch f := p.previewRefusal; {
	case !may(s, a, "preview"):
		notYours(w, a)
		return
	case answer.Status != "passed" || answer.Declined != nil:
		apiError(w, http.StatusConflict, "conflict", "E-REL-029", "the publish "+pub.id+" did not pass its checks")
		return
	case f != nil:
		p.previewRefusal = nil
		apiError(w, f.status, f.errorCode, f.code, f.description)
		return
	}
	pv := p.previews[a.name]
	if pv == nil || pv.ended {
		now := time.Now().UTC().Truncate(time.Second)
		pv = &fakePreview{started: now, expires: now.Add(336 * time.Hour)}
		p.previews[a.name] = pv
	}
	pv.publish, pv.trouble = pub.id, ""
	reset := p.resetNext
	p.resetNext = false
	writeJSON(w, http.StatusCreated, map[string]any{"app": a.name, "host": previewHost(a.name), "url": "https://" + previewHost(a.name) + "/",
		"publish": pub.id, "started": pv.started.Format(time.RFC3339), "expires": pv.expires.Format(time.RFC3339), "reset": reset})
}

// previewApp reads the app of a request about its preview and returns the app and its preview,
// or nil. It answers the request and returns false when the app is unknown or the token does not
// carry its preview scope.
func (p *Platform) previewApp(w http.ResponseWriter, r *http.Request) (*fakeApp, *fakePreview, bool) {
	var in struct {
		App string `json:"app"`
	}
	s, ok := p.builderCall(w, r, &in)
	if !ok {
		return nil, nil, false
	}
	a := p.app(in.App)
	switch {
	case a == nil:
		apiError(w, http.StatusNotFound, "not_found", "E-PUB-019", "your organisation has no app of that name")
		return nil, nil, false
	case !may(s, a, "preview"):
		notYours(w, a)
		return nil, nil, false
	}
	return a, p.previews[a.name], true
}

// getPreview answers the state of an app's preview as the platform does.
func (p *Platform) getPreview(w http.ResponseWriter, r *http.Request) {
	p.mu.Lock()
	defer p.mu.Unlock()
	a, pv, ok := p.previewApp(w, r)
	switch {
	case !ok:
	case pv == nil:
		writeJSON(w, http.StatusOK, map[string]any{"state": "none"})
	default:
		state := "running"
		if pv.ended {
			state = "ended"
		}
		answer := map[string]any{"state": state, "publish": pv.publish, "host": previewHost(a.name),
			"url": "https://" + previewHost(a.name) + "/", "started": pv.started.Format(time.RFC3339), "expires": pv.expires.Format(time.RFC3339)}
		if pv.trouble != "" {
			answer["trouble"] = pv.trouble
		}
		writeJSON(w, http.StatusOK, answer)
	}
}

// endPreview ends an app's preview as the platform does: 204, or 404 with no code when no
// preview of the app runs.
func (p *Platform) endPreview(w http.ResponseWriter, r *http.Request) {
	p.mu.Lock()
	defer p.mu.Unlock()
	_, pv, ok := p.previewApp(w, r)
	switch {
	case !ok:
	case pv == nil || pv.ended:
		apiError(w, http.StatusNotFound, "not_found", "", "no preview of the app is running")
	default:
		pv.ended = true
		w.WriteHeader(http.StatusNoContent)
	}
}

// release asks for the release of a publish held for its preview as the platform does: the
// publish must be of an app that is not archived and that the token carries the release:request
// scope of, be its app's newest (E-REL-038), and be held, not published with release, and have
// passed (E-REL-037). It answers the publish after the request; a request made again answers the
// publish as it is.
func (p *Platform) release(w http.ResponseWriter, r *http.Request) {
	p.mu.Lock()
	defer p.mu.Unlock()
	var in struct {
		ID string `json:"id"`
	}
	s, ok := p.builderCall(w, r, &in)
	if !ok {
		return
	}
	i := slices.IndexFunc(p.pubs, func(pub *fakePublish) bool { return pub.id == in.ID })
	if i < 0 {
		apiError(w, http.StatusNotFound, "not_found", "E-PUB-013", "no publish has that id")
		return
	}
	pub := p.pubs[i]
	newer := slices.ContainsFunc(p.pubs[i+1:], func(later *fakePublish) bool { return later.app == pub.app })
	answer := p.answer(pub, false)
	switch f := p.releaseRefusal; {
	case pub.app.archived || !may(s, pub.app, "release:request"):
		notYours(w, pub.app)
	case f != nil:
		p.releaseRefusal = nil
		apiError(w, f.status, f.errorCode, f.code, f.description)
	case newer:
		apiError(w, http.StatusConflict, "conflict", "E-REL-038", "publish "+pub.id+" was superseded by a newer publish of the app, and only the app's newest publish is released")
	case pub.requested:
		writeJSON(w, http.StatusOK, answer)
	case !pub.held:
		apiError(w, http.StatusConflict, "conflict", "E-REL-037", "publish "+pub.id+" is not held for its owner's preview: it was published with --release, so its release was asked for at once")
	case answer.Release == nil || answer.Release.State != "held":
		apiError(w, http.StatusConflict, "conflict", "E-REL-037", "publish "+pub.id+" is not held for its owner's preview: it has not passed its checks")
	default:
		pub.requested = true
		writeJSON(w, http.StatusOK, p.answer(pub, false))
	}
}

// may reports whether the session may use the app with the scope app:<id>:<scope>: the person owns
// it, and the token holds the scope.
func may(s session, a *fakeApp, scope string) bool {
	return a.owner == Email && slices.Contains(s.scopes, fmt.Sprintf("app:%d:%s", a.id, scope))
}

// notYours answers as the platform does for an app the token may not use: E-PUB-006 when the
// person owns the app and it is archived, and E-PUB-005 otherwise.
func notYours(w http.ResponseWriter, a *fakeApp) {
	if a.owner == Email && a.archived {
		apiError(w, http.StatusForbidden, "insufficient_scope", "E-PUB-006", "the app is archived and takes no more publishes")
		return
	}
	apiError(w, http.StatusForbidden, "insufficient_scope", "E-PUB-005", "the app belongs to another builder, or your sign-in does not carry it yet")
}

// createPublish takes a publish as the platform does: the parts meta, then bundle, and nothing
// else; a v2 bundle with one ref, the claimed commit, and no prerequisite or the app's base; and
// the refusals of the builder API, in the platform's order. The publish it takes is its app's
// base at once, as if the worker had verified its bundle.
func (p *Platform) createPublish(w http.ResponseWriter, r *http.Request) {
	p.mu.Lock()
	defer p.mu.Unlock()
	s, ok := p.builderCall(w, r, nil)
	if !ok {
		return
	}
	r.Body = http.MaxBytesReader(w, r.Body, maxBundle+maxMeta+64<<10)
	var meta uploadMeta
	bundle, err := readUpload(r, &meta)
	var tooLarge *http.MaxBytesError
	switch f := p.refused; {
	case errors.As(err, &tooLarge) || len(bundle) > maxBundle:
		apiError(w, http.StatusRequestEntityTooLarge, "too_large", "E-PUB-009", "the upload is larger than 32 MiB and 64 KiB")
		return
	case err != nil:
		apiError(w, http.StatusBadRequest, "invalid_request", "", err.Error())
		return
	case p.old && meta.Release != nil:
		apiError(w, http.StatusBadRequest, "invalid_request", "", "meta is not a JSON object of app, sha, summary and migration")
		return
	case f != nil:
		p.refused = nil
		apiError(w, f.status, f.errorCode, f.code, f.description)
		return
	}
	prerequisites, refs, ok := bundleHeader(bundle)
	if !ok {
		apiError(w, http.StatusBadRequest, "invalid_request", "E-PUB-010", "the bundle's header is not a v2 git bundle's")
		return
	}
	a := p.app(meta.App)
	created := a == nil
	switch {
	case !created && a.owner == Email && a.archived:
		apiError(w, http.StatusConflict, "conflict", "E-PUB-006", "the app is archived and takes no more publishes")
		return
	case !created && !may(s, a, "release:request"):
		apiError(w, http.StatusForbidden, "insufficient_scope", "E-PUB-005", "the app belongs to another builder, or your sign-in does not carry it yet")
		return
	case len(refs) != 1 || refs[0] != meta.SHA || len(prerequisites) > 1:
		apiError(w, http.StatusBadRequest, "invalid_request", "E-PUB-010", "the bundle must have exactly one ref, at the commit given in meta, and one prerequisite at most")
		return
	case created && p.createdToday() >= p.newApps:
		apiError(w, http.StatusTooManyRequests, "too_many_requests", "E-PUB-008", "you created 10 apps in the last 24 hours")
		return
	case created:
		a = &fakeApp{id: len(p.apps) + 1, name: meta.App, owner: Email, created: time.Now()}
	case slices.ContainsFunc(p.pubs, func(pub *fakePublish) bool { return pub.app == a && pub.sha == meta.SHA }):
		apiError(w, http.StatusConflict, "conflict", "E-PUB-007", "this commit is already published to the app: publish a new commit")
		return
	}
	if len(prerequisites) == 1 && prerequisites[0] != a.base {
		apiError(w, http.StatusConflict, "base_changed", "E-PUB-010", "the bundle's prerequisite is not the app's base: get the base again")
		return
	}
	if created {
		p.apps = append(p.apps, a)
	}
	pub := &fakePublish{id: publishID(), sha: meta.SHA, summary: meta.Summary, app: a, created: time.Now(),
		held: !p.old && (meta.Release == nil || !*meta.Release)}
	p.pubs = append(p.pubs, pub)
	u := Upload{App: meta.App, SHA: meta.SHA, Summary: meta.Summary, MigrationSent: meta.Migration != nil, Release: meta.Release, Bundle: bundle}
	if meta.Migration != nil {
		u.Migration = *meta.Migration
	}
	p.uploads = append(p.uploads, u)
	a.base = meta.SHA
	writeJSON(w, http.StatusCreated, map[string]any{"id": pub.id, "app_id": a.id, "created_app": created})
}

// readUpload reads the parts of an upload: meta, a JSON object of at most maxMeta bytes that it decodes
// into meta, refusing unknown fields, then bundle, which it returns, cut after 32 MiB and a byte.
func readUpload(r *http.Request, meta *uploadMeta) ([]byte, error) {
	mr, err := r.MultipartReader()
	if err != nil {
		return nil, err
	}
	part, err := mr.NextPart()
	if err != nil || part.FormName() != "meta" {
		return nil, errors.New("the first part is not meta")
	}
	b, err := io.ReadAll(io.LimitReader(part, maxMeta+1))
	if err != nil || len(b) > maxMeta {
		return nil, errors.New("meta is larger than the platform takes")
	}
	dec := json.NewDecoder(bytes.NewReader(b))
	dec.DisallowUnknownFields()
	if err := dec.Decode(meta); err != nil {
		return nil, fmt.Errorf("meta is not valid: %w", err)
	}
	if !appName.MatchString(meta.App) || !commitSHA.MatchString(meta.SHA) || len([]rune(meta.Summary)) > 1000 ||
		strings.ContainsFunc(meta.Summary, unicode.IsControl) || meta.Migration != nil && len(*meta.Migration) > 64<<10 {
		return nil, errors.New("meta is not valid")
	}
	part, err = mr.NextPart()
	if err != nil || part.FormName() != "bundle" {
		return nil, errors.New("the second part is not bundle")
	}
	bundle, err := io.ReadAll(io.LimitReader(part, maxBundle+1))
	if err != nil || len(bundle) > maxBundle {
		return bundle, err
	}
	if _, err := mr.NextPart(); err != io.EOF {
		return nil, errors.New("there is a part after bundle")
	}
	return bundle, nil
}

// createdToday returns how many apps the person created in the last 24 hours. The caller holds
// p.mu.
func (p *Platform) createdToday() int {
	n := 0
	for _, a := range p.apps {
		if a.owner == Email && time.Since(a.created) < 24*time.Hour {
			n++
		}
	}
	return n
}

// bundleHeader returns the prerequisites and the commits of the refs of a v2 git bundle whose
// header, of at most 16 lines, ends with a blank line followed by a pack.
func bundleHeader(b []byte) (prerequisites, refs []string, ok bool) {
	rest, ok := bytes.CutPrefix(b, []byte("# v2 git bundle\n"))
	for n := 0; ok; n++ {
		var line []byte
		line, rest, ok = bytes.Cut(rest, []byte("\n"))
		switch {
		case !ok || n == 16:
			return nil, nil, false
		case len(line) == 0:
			return prerequisites, refs, bytes.HasPrefix(rest, []byte("PACK"))
		case line[0] == '-':
			sha, _, _ := strings.Cut(string(line[1:]), " ")
			prerequisites = append(prerequisites, sha)
			ok = commitSHA.MatchString(sha)
		default:
			sha, name, _ := strings.Cut(string(line), " ")
			refs = append(refs, sha)
			ok = commitSHA.MatchString(sha) && name != ""
		}
	}
	return nil, nil, false
}

func publishID() string {
	b := make([]byte, 16)
	_, _ = rand.Read(b)
	return "pub_" + strings.ToLower(base32.StdEncoding.WithPadding(base32.NoPadding).EncodeToString(b))
}

// apiError answers with the error errorCode of the builder API, with the framework's code unless
// it is "".
func apiError(w http.ResponseWriter, status int, errorCode, code, description string) {
	body := map[string]string{"error": errorCode, "error_description": description}
	if code != "" {
		body["code"] = code
	}
	writeJSON(w, status, body)
}
