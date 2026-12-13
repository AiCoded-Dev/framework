package platform

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"mime/multipart"
	"net/http"
	"net/textproto"
	"regexp"
	"slices"
	"strings"
	"time"
	"unicode/utf8"

	"aicoded.dev/framework/cmd/aicoded/internal/problem"
	"aicoded.dev/framework/docs"
	"aicoded.dev/framework/internal/errs"
)

// MaxBundle is the size of the largest bundle the platform takes: 32 MiB.
const MaxBundle = 32 << 20

// uploadTimeout bounds the sending of a bundle, which takes longer than other requests.
const uploadTimeout = 10 * time.Minute

// maxMeta is the size of the largest meta part of an upload the platform takes, without its
// migration: 4 KiB.
const maxMeta = 4 << 10

// maxPublish is the largest answer about a publish read from the platform, which holds its
// problems: 8 MiB.
const maxPublish = 8 << 20

var (
	// PublishID matches the id of a publish.
	PublishID = regexp.MustCompile(`^pub_[a-z2-7]{26}$`)
	commitSHA = regexp.MustCompile(`^[0-9a-f]{40}$`)
	codeName  = regexp.MustCompile(`^E-[A-Z]+-[0-9]{3}$`)
	pubCode   = regexp.MustCompile(`^E-PUB-[0-9]{3}$`)
)

// fixes are the fixes of the codes of publishing, and of E-CLI-011.
var fixes = map[string]string{
	"E-CLI-011": "run the go install command the message names",
	"E-PUB-001": "make the app's folder a git repository of its own, with git init and git commit in it",
	"E-PUB-002": "commit them, or remove them, then run aicoded publish again",
	"E-PUB-003": "leave --app out, or run aicoded publish in the folder of the app it names",
	"E-PUB-004": "fix every problem it lists, commit, then run aicoded publish again",
	"E-PUB-005": "publish under a name of your own: change app: in aicoded.yaml, or ask your administrator to transfer the app to you",
	"E-PUB-006": "publish under a new name: change app: in aicoded.yaml, or ask your administrator about the archived app",
	"E-PUB-007": "commit a change, then run aicoded publish again",
	"E-PUB-008": "publish to an app you already have, or create the new app tomorrow",
	"E-PUB-009": "remove large files from the repository and its history, or publish from a new repository that holds only the app",
	"E-PUB-010": "run aicoded publish again",
	"E-PUB-011": "commit again, even with git commit --allow-empty, then run aicoded publish; if it fails again, give your administrator the publish's id",
	"E-PUB-012": "install git 2.31 or later, and put it on PATH",
	"E-PUB-013": "copy the id from what aicoded publish or the publish tool printed",
	"E-PUB-014": "make sure git fsck finds nothing wrong in the app's repository, commit again, then run aicoded publish",
	"E-PUB-015": "ask for 7 days or less: move --since and --until closer together, and read a longer time in several reads",
	"E-PUB-016": "ask for 1000 rows or fewer, and narrow the time range with --since and --until to see the others",
	"E-PUB-017": "give the environment preview or production, times in RFC 3339, a level of DEBUG, INFO, WARN or ERROR, and a trace id of 32 of 0-9 and a-f",
	"E-PUB-018": "try again in a few minutes: the platform cannot read logs, traces and health right now",
	"E-PUB-019": "check the app's name on the app: line of its aicoded.yaml: an app is on the platform once it is published",
	"E-PUB-020": "ask for fewer rows with --limit, or for a shorter time with --since and --until",
	"E-PUB-021": "read another time with --since and --until, and give your administrator the app and the time that fails",
	"E-PUB-022": "ask for a time within the last 90 days that starts before it ends and before now: move --since and --until",
}

// Fix returns the fix of the code of publishing, or the fix on the page of the error catalogue of
// another code, or the advice to read its docs page.
func Fix(code string) string {
	if fix, ok := fixes[code]; ok {
		return fix
	}
	if fix, ok := pageFix(code); ok {
		return fix
	}
	return "read the docs page below"
}

// known reports whether code, from an answer of the platform, is a code of publishing or one with
// a page in the framework's error catalogue, such as E-MIG-001.
func known(code string) bool {
	_, ok := pageFix(code)
	return pubCode.MatchString(code) || ok
}

// pageFix returns the fix on the page of the error catalogue of code, and whether it has a page.
func pageFix(code string) (string, bool) {
	if !codeName.MatchString(code) {
		return "", false
	}
	page, err := fs.ReadFile(docs.FS, "errors/"+code+".md")
	if err != nil {
		return "", false
	}
	for line := range strings.Lines(string(page)) {
		if fix, ok := strings.CutPrefix(line, "**Fix:** "); ok {
			return strings.TrimSuffix(strings.TrimSpace(fix), "."), true
		}
	}
	return "read the docs page below", true
}

// ErrBaseChanged is the error of CreatePublish when another publish of the app changed its base
// after App returned it: the bundle must be made again from the new base.
var ErrBaseChanged = errs.New("E-PUB-010", "another publish of the app changed the commit whose history the platform holds while this one was sent",
	Fix("E-PUB-010"))

// App is an app of the builder's organisation.
type App struct {
	Name     string
	Archived bool
	// Base is the commit whose history the platform holds, which a publish need not send again,
	// or "".
	Base string
	// Last is the app's latest publish, or nil.
	Last *Last
}

// Last is an app's latest publish.
type Last struct{ ID, SHA, Status string }

// Upload is a commit of an app to publish, with the git bundle that carries it.
type Upload struct {
	App, SHA, Summary string
	// Migration is the app's schema-change draft, .aicoded/migration.sql, or "" when it has
	// none.
	Migration string
	// Release asks for the release at once, once the publish passed, skipping its owner's
	// preview; without it the platform holds the publish for the preview until its owner asks.
	Release bool
	Bundle  []byte
}

// Created is the platform's answer to an upload.
type Created struct {
	ID         string
	CreatedApp bool
}

// Publish is a publish as the platform reports it, with its text cleaned for a terminal.
type Publish struct {
	ID      string `json:"id"`
	App     string `json:"app"`
	SHA     string `json:"sha"`
	Summary string `json:"summary"`
	// Status is queued, running, passed, failed, refused or error.
	Status string `json:"status"`
	// Reason says why the publish was refused or ended in error.
	Reason  string    `json:"reason,omitempty"`
	Created time.Time `json:"created"`
	Ended   time.Time `json:"ended,omitzero"`
	// Parent is the publish whose history this one's bundle continues.
	Parent           *Parent `json:"parent,omitempty"`
	HistoryRewritten bool    `json:"history_rewritten"`
	// Checks is "all" when every security check ran, the simulated attacks (L7) included,
	// "all-but-l7" when every one but the simulated attacks ran, and "partial" when some of them
	// did not.
	Checks   string            `json:"checks"`
	Steps    []Step            `json:"steps"`
	Problems []problem.Problem `json:"problems"`
	// Notes are findings in the shape of problems that do not stop the publish. A platform that
	// sends none leaves them empty.
	Notes []problem.Problem `json:"notes"`
	// Record is the number of the publish's change record, once it is written.
	Record int64 `json:"record,omitempty"`
	// Release is the platform's decision on releasing a publish that passed, once it is made.
	Release *Release `json:"release,omitempty"`
	// Declined is the decline of the publish's approval card, which is final, or nil.
	Declined *Declined `json:"declined,omitempty"`
}

// Declined is an approver's decline of a publish's approval card.
type Declined struct {
	// By is the approver's email.
	By     string    `json:"by"`
	Reason string    `json:"reason"`
	At     time.Time `json:"at"`
}

// Release is the decision on releasing a publish to production and what became of it.
type Release struct {
	// Tier is R1 (Pre-approved), R2 (Needs approval) or R3 (Not allowed).
	Tier string `json:"tier"`
	// AppType is the app type that decided, as <name>@<version>, such as internal-tool@builtin.
	AppType string `json:"app_type"`
	// Reasons say why the publish needs approval, empty for R1.
	Reasons []problem.Problem `json:"reasons"`
	// State is held (held for its owner's preview until the owner asks for its release), due,
	// waiting, released, failed (its newest release failed where the app runs), replaced (its
	// release went live and a newer release has since), refused or superseded.
	State string `json:"state"`
	// Reason says why the release was refused or failed, or why a due release waits.
	Reason string `json:"reason,omitempty"`
	// Live is whether the release went live.
	Live bool `json:"live"`
	// URL is the address viewers open, https://<host>/, present while the release is live. An
	// older platform leaves it out.
	URL string `json:"url,omitempty"`
	// Replaced is the older publish of the app that this one superseded while it was waiting for
	// approval or going live, as ReplacedState says, or "".
	Replaced      string `json:"replaced,omitempty"`
	ReplacedState string `json:"replaced_state,omitempty"`
}

// Parent is the publish before another.
type Parent struct {
	ID  string `json:"id"`
	SHA string `json:"sha"`
}

// Step is a step of the delivery pipeline, such as check, and its outcome: passed, failed,
// skipped or error.
type Step struct {
	Name    string `json:"name"`
	Outcome string `json:"outcome"`
}

// statuses maps the status of a publish to whether the publish has ended.
var statuses = map[string]bool{"queued": false, "running": false, "passed": true, "failed": true, "refused": true, "error": true}

// Done reports whether the publish has ended.
func (p Publish) Done() bool { return statuses[p.Status] }

// App returns the app of the builder's organisation named name; found is false when there is
// none. Another builder's app is E-PUB-005, and an app the builder owns that is archived may be
// E-PUB-006, as the platform's answer says.
func (c *Client) App(ctx context.Context, name string) (app App, found bool, err error) {
	body, err := json.Marshal(map[string]string{"name": name})
	if err != nil {
		return App{}, false, err
	}
	status, answer, err := c.call(ctx, c.HTTP, http.MethodPost, "/v1/apps/get", "application/json", body, maxAnswer)
	if err != nil {
		return App{}, false, err
	}
	e := parseError(answer)
	switch {
	case status == http.StatusOK:
	case known(e.Code):
		return App{}, false, refusal(e, e.Code, "the platform refused the app "+name)
	case status == http.StatusNotFound && e.Error == "not_found":
		return App{}, false, nil
	case status == http.StatusForbidden && e.Error == "insufficient_scope":
		return App{}, false, refusal(e, "E-PUB-005", "the app "+name+" belongs to another builder")
	default:
		return App{}, false, unexpected(status, answer)
	}
	var a struct {
		Name     string `json:"name"`
		Archived bool   `json:"archived"`
		Base     string `json:"base"`
		Last     *Last  `json:"last"`
	}
	if json.Unmarshal(answer, &a) != nil || a.Name != name || a.Base != "" && !commitSHA.MatchString(a.Base) ||
		a.Last != nil && (!PublishID.MatchString(a.Last.ID) || !commitSHA.MatchString(a.Last.SHA)) {
		return App{}, false, errors.New("the platform's answer about the app " + name + " is not valid")
	}
	if a.Last != nil {
		a.Last.Status = clean(a.Last.Status, 32)
	}
	return App{Name: a.Name, Archived: a.Archived, Base: a.Base, Last: a.Last}, true, nil
}

// CreatePublish sends the upload to the delivery pipeline and returns the new publish. The first
// publish of a name creates the app. A bundle whose prerequisite is no longer the app's base is
// ErrBaseChanged; the other refusals have the code the platform gives, E-PUB-005 to E-PUB-010.
// Its meta holds the key migration only with a draft, and always the key release, so that a
// platform that does not hold publishes refuses the upload rather than release it.
func (c *Client) CreatePublish(ctx context.Context, u Upload) (Created, error) {
	fields := map[string]any{"app": u.App, "sha": u.SHA, "summary": u.Summary, "release": u.Release}
	short, err := encodeMeta(fields)
	if err != nil {
		return Created{}, err
	}
	if len(short) > maxMeta {
		return Created{}, errors.New("the summary of the publish is too long for the platform")
	}
	meta := short
	if u.Migration != "" {
		fields["migration"] = u.Migration
		if meta, err = encodeMeta(fields); err != nil {
			return Created{}, err
		}
	}
	var body bytes.Buffer
	mw := multipart.NewWriter(&body)
	for _, p := range []struct {
		disposition, contentType string
		data                     []byte
	}{
		{`form-data; name="meta"`, "application/json", meta},
		{`form-data; name="bundle"; filename="app.bundle"`, "application/octet-stream", u.Bundle},
	} {
		w, err := mw.CreatePart(textproto.MIMEHeader{"Content-Disposition": {p.disposition}, "Content-Type": {p.contentType}})
		if err != nil {
			return Created{}, err
		}
		if _, err := w.Write(p.data); err != nil {
			return Created{}, err
		}
	}
	if err := mw.Close(); err != nil {
		return Created{}, err
	}
	upload := *c.HTTP
	upload.Timeout = uploadTimeout
	status, answer, err := c.call(ctx, &upload, http.MethodPost, "/v1/publishes/create", mw.FormDataContentType(), body.Bytes(), maxAnswer)
	if err != nil {
		return Created{}, err
	}
	e := parseError(answer)
	switch {
	case status == http.StatusCreated:
	case status == http.StatusConflict && e.Error == "base_changed":
		return Created{}, ErrBaseChanged
	case status == http.StatusBadRequest && e.Error == "invalid_request" && e.Description == oldMeta:
		return Created{}, errs.New("E-CLI-010", "the platform at "+c.address+" is older than this aicoded: it does not hold publishes for their owner's preview",
			"use the aicoded version the platform's docs name, or wait for the platform update")
	case known(e.Code):
		return Created{}, refusal(e, e.Code, "the platform refused the publish")
	case status == http.StatusForbidden:
		return Created{}, refusal(e, "E-PUB-005", "the app "+u.App+" belongs to another builder")
	case status == http.StatusRequestEntityTooLarge:
		return Created{}, refusal(e, "E-PUB-009", "the bundle of "+u.App+" is larger than the platform takes")
	default:
		return Created{}, unexpected(status, answer)
	}
	var a struct {
		ID         string `json:"id"`
		CreatedApp bool   `json:"created_app"`
	}
	if json.Unmarshal(answer, &a) != nil || !PublishID.MatchString(a.ID) {
		return Created{}, errors.New("the platform's answer to the publish is not valid")
	}
	return Created{ID: a.ID, CreatedApp: a.CreatedApp}, nil
}

// oldMeta is how a platform from before publishes were held refuses the key release of an
// upload's meta.
const oldMeta = "meta is not a JSON object of app, sha, summary and migration"

// encodeMeta returns the JSON of meta, with no escapes for HTML.
func encodeMeta(meta map[string]any) ([]byte, error) {
	var b bytes.Buffer
	enc := json.NewEncoder(&b)
	enc.SetEscapeHTML(false)
	err := enc.Encode(meta)
	return b.Bytes(), err
}

// Publish returns the publish id, which must match PublishID. It reads an answer of up to 8 MiB,
// since a publish may have many problems. An id the platform does not know is E-PUB-013, and a
// publish of an app the builder does not own E-PUB-005, as the platform's answer says.
func (c *Client) Publish(ctx context.Context, id string) (Publish, error) {
	return c.publishCall(ctx, "/v1/publishes/get", id, "the platform refused to show the publish "+id)
}

// Release asks the platform to release the publish id, which is held for its preview, and
// returns the publish after the request: the platform decides again against the app's type, and
// the publish goes live by itself, waits for an approver, or is refused. A request made again
// returns the publish as it is. A publish that is not held, as one published with release or one
// that has not passed its checks, is E-REL-037, and one that a newer publish of the app
// superseded E-REL-038; an id the platform does not know is E-PUB-013, and a publish of an
// app the builder does not own E-PUB-005, as the platform's answer says.
func (c *Client) Release(ctx context.Context, id string) (Publish, error) {
	return c.publishCall(ctx, "/v1/publishes/release", id, "the platform refused to release the publish "+id)
}

// publishCall posts {id} to path, which answers the publish id, and returns the publish. A
// refusal with a known code has that code, and refused when the platform gives no description.
func (c *Client) publishCall(ctx context.Context, path, id, refused string) (Publish, error) {
	body, err := json.Marshal(map[string]string{"id": id})
	if err != nil {
		return Publish{}, err
	}
	status, answer, err := c.call(ctx, c.HTTP, http.MethodPost, path, "application/json", body, maxPublish)
	if err != nil {
		return Publish{}, err
	}
	e := parseError(answer)
	switch {
	case status == http.StatusOK:
	case known(e.Code):
		return Publish{}, refusal(e, e.Code, refused)
	case status == http.StatusNotFound && e.Error == "not_found":
		return Publish{}, refusal(e, "E-PUB-013", "the platform knows no publish "+id)
	case status == http.StatusForbidden:
		return Publish{}, refusal(e, "E-PUB-005", "the publish "+id+" is of another builder's app")
	default:
		return Publish{}, unexpected(status, answer)
	}
	var p Publish
	if json.Unmarshal(answer, &p) != nil || p.ID != id || !p.valid() {
		return Publish{}, errors.New("the platform's answer about the publish " + id + " is not valid")
	}
	p.clean()
	return p, nil
}

// valid reports whether the ids, commits, status and address of p are well formed, the publish a
// release replaced included, and whether only a live release has an address.
func (p *Publish) valid() bool {
	_, known := statuses[p.Status]
	return known && commitSHA.MatchString(p.SHA) &&
		(p.Parent == nil || PublishID.MatchString(p.Parent.ID) && commitSHA.MatchString(p.Parent.SHA)) &&
		(p.Release == nil || (p.Release.URL == "" || p.Release.Live && address(p.Release.URL)) && p.Release.validReplaced())
}

// validReplaced reports whether r names no publish it replaced and no state of one, or a publish
// id and the state it was in, waiting or due.
func (r *Release) validReplaced() bool {
	if r.Replaced == "" {
		return r.ReplacedState == ""
	}
	return PublishID.MatchString(r.Replaced) && (r.ReplacedState == "waiting" || r.ReplacedState == "due")
}

// address reports whether s is the address of an app: https://, a host name and /, with no port,
// user info, path, query or fragment.
func address(s string) bool {
	host, https := strings.CutPrefix(s, "https://")
	host, slash := strings.CutSuffix(host, "/")
	return https && slash && len(host) <= 253 && hostName.MatchString(host)
}

// heldNote is the code of the note on a publish held for its owner's preview, for clients that do
// not know the held state.
const heldNote = "E-REL-039"

// clean makes every text of p fit to print, gives every problem and note the docs link of its
// code, and drops the note E-REL-039 of a publish whose release state says it is held already.
func (p *Publish) clean() {
	p.App, p.Summary, p.Reason, p.Checks = clean(p.App, 63), clean(p.Summary, 1000), clean(p.Reason, 500), clean(p.Checks, 64)
	steps := make([]Step, 0, len(p.Steps))
	for _, s := range p.Steps {
		steps = append(steps, Step{Name: clean(s.Name, 32), Outcome: clean(s.Outcome, 32)})
	}
	p.Steps = steps
	p.Problems, p.Notes = cleanProblems(p.Problems), cleanProblems(p.Notes)
	if p.Release != nil && p.Release.State == "held" {
		p.Notes = slices.DeleteFunc(p.Notes, func(q problem.Problem) bool { return q.Code == heldNote })
	}
	p.Record = max(p.Record, 0)
	if r := p.Release; r != nil {
		r.Tier, r.AppType, r.State, r.Reason = clean(r.Tier, 8), clean(r.AppType, 128), clean(r.State, 32), clean(r.Reason, 500)
		r.Reasons = cleanProblems(r.Reasons)
	}
	if d := p.Declined; d != nil {
		d.By, d.Reason = clean(d.By, 254), cleanLines(d.Reason, 1000)
		if d.By == "" {
			d.By = "an approver"
		}
	}
}

// cleanProblems returns the problems with every text fit to print and the docs link of each code.
func cleanProblems(qs []problem.Problem) []problem.Problem {
	out := make([]problem.Problem, 0, len(qs))
	for _, q := range qs {
		c := problem.Problem{Pos: clean(q.Pos, 300), Message: cleanLines(q.Message, 4000), Fix: clean(q.Fix, 500)}
		if codeName.MatchString(q.Code) {
			c.Code, c.Docs = q.Code, errs.DocsBase+q.Code
		}
		out = append(out, c)
	}
	return out
}

// call sends a request of method with body, of type contentType, or none when it is nil, to the
// builder API at path with hc and the access token of the sign-in, and returns the answer's status and body, of at most limit bytes. When the
// platform does not accept the token, as when this computer's clock is off, or refuses it for want
// of a scope, call refreshes the sign-in once, which also brings the scopes of the apps the
// builder owns now, and posts again. A token the platform still does not accept is E-CLI-004, and
// an aicoded the platform no longer accepts, which it answers 426, E-CLI-011.
func (c *Client) call(ctx context.Context, hc *http.Client, method, path, contentType string, body []byte, limit int64) (int, []byte, error) {
	status, _, answer, err := c.callHeader(ctx, hc, method, path, contentType, body, limit, nil)
	return status, answer, err
}

// callHeader is call that also sends the header extra and returns the answer's header.
func (c *Client) callHeader(ctx context.Context, hc *http.Client, method, path, contentType string, body []byte, limit int64,
	extra http.Header) (int, http.Header, []byte, error) {
	tok, err := c.Token(ctx)
	if err != nil {
		return 0, nil, nil, err
	}
	for refreshed := false; ; refreshed = true {
		var r io.Reader
		if body != nil {
			r = bytes.NewReader(body)
		}
		req, err := http.NewRequestWithContext(ctx, method, c.address+path, r)
		if err != nil {
			return 0, nil, nil, err
		}
		for k, v := range extra {
			req.Header[k] = v
		}
		req.Header.Set("Authorization", "Bearer "+tok)
		if body != nil {
			req.Header.Set("Content-Type", contentType)
		}
		req.Header.Set("Accept", "application/json")
		answer, status, header, err := sendHeader(hc, req, limit)
		switch {
		case err != nil:
			return 0, nil, nil, err
		case status == http.StatusUpgradeRequired:
			return 0, nil, nil, refusal(parseError(answer), "E-CLI-011", outdatedMsg)
		case status == http.StatusUnauthorized && refreshed:
			return 0, nil, nil, signedOut(c.where(c.org) + " no longer accepts your sign-in")
		case status == http.StatusUnauthorized:
		case status != http.StatusForbidden || refreshed || parseError(answer).Error != "insufficient_scope":
			return status, header, answer, nil
		}
		if tok, err = c.Refresh(ctx, tok); err != nil {
			return 0, nil, nil, err
		}
	}
}

// apiError is the answer of the builder API to a request it refused.
type apiError struct {
	Error       string `json:"error"`
	Description string `json:"error_description"`
	Code        string `json:"code"`
}

func parseError(body []byte) apiError {
	var e apiError
	_ = json.Unmarshal(body, &e)
	return e
}

// refusal returns the error of a refusal with code, and e's description, or else msg.
func refusal(e apiError, code, msg string) error {
	if e.Description != "" {
		msg = clean(e.Description, 300)
	}
	return errs.New(code, msg, Fix(code))
}

// unexpected is the error of an answer the builder API does not give.
func unexpected(status int, body []byte) error {
	return fmt.Errorf("the platform answered %d%s", status, reason(body))
}

// cleanLines is clean for text of several lines: it keeps the line breaks and cleans each line.
func cleanLines(s string, limit int) string {
	if utf8.RuneCountInString(s) > limit {
		s = string([]rune(s)[:limit]) + "..."
	}
	lines := strings.Split(s, "\n")
	for i, l := range lines {
		lines[i] = clean(strings.TrimSuffix(l, "\r"), limit)
	}
	return strings.Join(lines, "\n")
}
