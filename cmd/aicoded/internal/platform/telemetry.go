package platform

import (
	"cmp"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"time"

	"aicoded.dev/framework/internal/errs"
	"aicoded.dev/framework/manifest"
)

// MaxRows is the most rows a read of logs or spans answers.
const MaxRows = 1000

// maxTelemetry is the largest answer of logs or spans read from the platform: 64 MiB.
const maxTelemetry = 64 << 20

// Envs are the environments of an app on the platform whose logs and traces can be read.
var Envs = []string{"preview", "production"}

// TraceID matches a trace id: 32 of 0-9 and a-f.
var TraceID = regexp.MustCompile(`^[0-9a-f]{32}$`)

var spanID = regexp.MustCompile(`^[0-9a-f]{16}$`)

// TelemetryQuery selects what Logs, Spans and Trace read of the app App, by its name, in the
// environment Env, preview or production. Since and Until bound the time read: zero for the
// platform's own, the last hour up to now; at most 7 days apart (E-PUB-015). Limit is the most
// rows, at most 1000 (E-PUB-016), or 0 for 100. Level, the lowest level shown, and Trace, a trace
// id, keep only some log lines; Trace is the trace that Trace reads.
type TelemetryQuery struct {
	App, Env     string
	Since, Until time.Time
	Level, Trace string
	Limit        int
}

// LogLine is a line of an app's log on the platform, with its text cleaned for a terminal.
type LogLine struct {
	Time       time.Time         `json:"time"`
	Level      string            `json:"level"`
	Body       string            `json:"body"`
	TraceID    string            `json:"trace_id,omitempty"`
	SpanID     string            `json:"span_id,omitempty"`
	Release    string            `json:"release"`
	Env        string            `json:"env"`
	Attributes map[string]string `json:"attributes,omitempty"`
}

// Span is a span of an app on the platform, with its text cleaned for a terminal: Time is its
// start, and DurationNS its length in nanoseconds.
type Span struct {
	Time          time.Time         `json:"time"`
	TraceID       string            `json:"trace_id"`
	SpanID        string            `json:"span_id"`
	ParentSpanID  string            `json:"parent_span_id,omitempty"`
	Name          string            `json:"name"`
	Kind          string            `json:"kind"`
	DurationNS    int64             `json:"duration_ns"`
	Status        string            `json:"status"`
	StatusMessage string            `json:"status_message,omitempty"`
	Release       string            `json:"release"`
	Env           string            `json:"env"`
	Attributes    map[string]string `json:"attributes,omitempty"`
}

// When reads the time that name, such as --since, gives in s: in RFC 3339, or a while before now,
// such as 90s, 30m, 6h or 2d. An empty s is the zero time.
func When(name, s string, now time.Time) (time.Time, error) {
	if s == "" {
		return time.Time{}, nil
	}
	if t, err := time.Parse(time.RFC3339Nano, s); err == nil {
		return t, nil
	}
	d, err := time.ParseDuration(s)
	if days, ok := strings.CutSuffix(s, "d"); ok {
		n, aerr := strconv.Atoi(days)
		d, err = time.Duration(n)*24*time.Hour, aerr
	}
	if err != nil || d < 0 {
		return time.Time{}, errs.New("E-PUB-017", fmt.Sprintf("%s %.40q is neither a time in RFC 3339 nor a while ago, such as 30m, 6h or 2d", name, s),
			Fix("E-PUB-017"))
	}
	return now.Add(-d), nil
}

// Logs returns the log lines of the app that q selects, newest first.
func (c *Client) Logs(ctx context.Context, q TelemetryQuery) ([]LogLine, error) {
	lines, err := readTelemetry[LogLine](ctx, c, q, "logs", url.PathEscape(q.App)+"/logs", true)
	return CleanLogs(lines), err
}

// CleanLogs makes the text of each line fit to print, as Logs returns it, and returns lines.
func CleanLogs(lines []LogLine) []LogLine {
	for i := range lines {
		l := &lines[i]
		l.Level, l.Body, l.Release, l.Env = clean(l.Level, 16), clean(l.Body, 16<<10), clean(l.Release, 64), clean(l.Env, 16)
		l.TraceID, l.SpanID = hexID(TraceID, l.TraceID), hexID(spanID, l.SpanID)
		l.Attributes = cleanAttributes(l.Attributes)
	}
	return lines
}

// Spans returns the spans of the app that q selects, newest first. It takes no Level or Trace.
func (c *Client) Spans(ctx context.Context, q TelemetryQuery) ([]Span, error) {
	if q.Level != "" || q.Trace != "" {
		return nil, errs.New("E-PUB-017", "a level or a trace keeps only some log lines, not spans", Fix("E-PUB-017"))
	}
	spans, err := readTelemetry[Span](ctx, c, q, "traces", url.PathEscape(q.App)+"/spans", true)
	return CleanSpans(spans), err
}

// Trace returns the spans of the trace q.Trace of the app, newest first: at most q.Limit, or 1000
// when it is 0. It takes no Level.
func (c *Client) Trace(ctx context.Context, q TelemetryQuery) ([]Span, error) {
	if !TraceID.MatchString(q.Trace) {
		return nil, errs.New("E-PUB-017", "a trace id is 32 of 0-9 and a-f", Fix("E-PUB-017"))
	}
	if q.Level != "" {
		return nil, errs.New("E-PUB-017", "a level keeps only some log lines, not the spans of a trace", Fix("E-PUB-017"))
	}
	spans, err := readTelemetry[Span](ctx, c, q, "traces", url.PathEscape(q.App)+"/traces/"+q.Trace, false)
	return CleanSpans(spans), err
}

// CleanSpans makes the text of each span fit to print, as Spans returns it, and returns out.
func CleanSpans(out []Span) []Span {
	for i := range out {
		s := &out[i]
		s.TraceID, s.SpanID, s.ParentSpanID = hexID(TraceID, s.TraceID), hexID(spanID, s.SpanID), hexID(spanID, s.ParentSpanID)
		s.Name, s.Kind, s.Status, s.StatusMessage = clean(s.Name, 300), clean(s.Kind, 32), clean(s.Status, 32), clean(s.StatusMessage, 1000)
		s.Release, s.Env = clean(s.Release, 64), clean(s.Env, 16)
		s.Attributes = cleanAttributes(s.Attributes)
	}
	return out
}

// readTelemetry reads the list of T at /v1/apps/<path> for q; filters is whether the path takes
// q's level and trace. what names what is read, for errors.
func readTelemetry[T any](ctx context.Context, c *Client, q TelemetryQuery, what, path string, filters bool) ([]T, error) {
	v := url.Values{}
	if !q.Since.IsZero() {
		v.Set("since", q.Since.UTC().Format(time.RFC3339Nano))
	}
	if !q.Until.IsZero() {
		v.Set("until", q.Until.UTC().Format(time.RFC3339Nano))
	}
	if filters && q.Level != "" {
		v.Set("level", q.Level)
	}
	if filters && q.Trace != "" {
		v.Set("trace", q.Trace)
	}
	if q.Limit != 0 {
		v.Set("limit", strconv.Itoa(q.Limit))
	}
	answer, err := c.readApp(ctx, q.App, q.Env, what, path, v)
	if err != nil {
		return nil, err
	}
	var out []T
	if err := json.Unmarshal(answer, &out); err != nil {
		return nil, errors.New("the platform's answer about the " + what + " of " + q.App + " is not valid")
	}
	if out == nil {
		out = []T{}
	}
	return out, nil
}

// noApp is how the platform describes an app it does not have.
const noApp = "your organisation has no app of that name"

// readApp reads /v1/apps/<path>, of the app app in the environment env, with the query v, and
// returns the platform's answer. what names what is read, for errors.
func (c *Client) readApp(ctx context.Context, app, env, what, path string, v url.Values) ([]byte, error) {
	if !manifest.ValidApp(app) {
		return nil, errs.New("E-PUB-017", "an app's name is 2 to 63 lowercase letters, digits and dashes, starting with a letter",
			Fix("E-PUB-017"))
	}
	if !slices.Contains(Envs, env) {
		return nil, errs.New("E-PUB-017", "the environment is preview or production", Fix("E-PUB-017"))
	}
	v.Set("env", env)
	status, answer, err := c.call(ctx, c.HTTP, http.MethodGet, "/v1/apps/"+path+"?"+v.Encode(), "", nil, maxTelemetry)
	if err != nil {
		return nil, err
	}
	e := parseError(answer)
	switch {
	case status == http.StatusOK:
		return answer, nil
	case status == http.StatusForbidden && (e.Code == "" || e.Code == "E-PUB-005"):
		return nil, errs.New("E-PUB-005", "the platform refused to show the "+what+" of "+app+": "+clean(cmp.Or(e.Description,
			"the app belongs to another builder"), 300), "read the "+what+" of an app you own: ask its owner, or your administrator to transfer it to you")
	case known(e.Code):
		return nil, refusal(e, e.Code, "the platform refused to show the "+what+" of "+app)
	case status == http.StatusNotFound && e.Error == "not_found" && e.Description == noApp:
		return nil, refusal(e, "E-PUB-019", "your organisation has no app "+app+" on the platform")
	case status == http.StatusServiceUnavailable:
		return nil, refusal(e, "E-PUB-018", "the platform cannot read the "+what+" right now")
	default:
		return nil, unexpected(status, answer)
	}
}

// Health is the health of an app on the platform over a time range, as the platform answers it:
// a point per step of StepSeconds, oldest first; the totals of each page and outside service; and
// NotRecorded, the requests the platform could not record in the range, nil when it no longer
// knows. Calls of a page made in its live connection are not requests of their own.
type Health struct {
	StepSeconds int            `json:"step_seconds"`
	Series      []HealthPoint  `json:"series"`
	Targets     []HealthTarget `json:"targets"`
	NotRecorded *uint64        `json:"not_recorded"`
}

// HealthPoint is the requests to an app in one step from At, every request but its calls to
// outside services, with a live connection counted and never timed: their number per second; the
// median, 95th and 99th percentile of their latency in milliseconds, nil when none was timed; and
// the shares of them that failed and that the app refused as the client's error (4xx).
type HealthPoint struct {
	At             time.Time `json:"at"`
	PerSecond      float64   `json:"per_second"`
	P50Ms          *float64  `json:"p50_ms"`
	P95Ms          *float64  `json:"p95_ms"`
	P99Ms          *float64  `json:"p99_ms"`
	FailedShare    float64   `json:"failed_share"`
	Client4xxShare float64   `json:"client_4xx_share"`
}

// The kinds of a HealthTarget: a page or path of the app, and an outside service it calls.
const (
	TargetRoute    = "route"
	TargetOutbound = "outbound"
)

// HealthTarget is the totals of a page or outside service over the range: its number of requests,
// the 95th percentile of their latency in milliseconds, 0 when none was timed, and the share of
// them that failed. Target is the page as the permission list's access section names it, assets
// or other, or the outside service as its egress entry names it.
type HealthTarget struct {
	Kind        string  `json:"kind"`
	Target      string  `json:"target"`
	Requests    uint64  `json:"requests"`
	P95Ms       float64 `json:"p95_ms"`
	FailedShare float64 `json:"failed_share"`
}

// Shown is the target's kind as people see it: page, outside service, or other for a kind this
// version does not know.
func (t HealthTarget) Shown() string {
	switch t.Kind {
	case TargetRoute:
		return "page"
	case TargetOutbound:
		return "outside service"
	}
	return "other"
}

// HealthError returns err, an error of a read of health, with the fix of health for the codes whose
// fix names other reads.
func HealthError(err error) error {
	e := (*errs.Error)(nil)
	if !errors.As(err, &e) {
		return err
	}
	switch e.Code {
	case "E-PUB-017":
		e.Fix = "give the environment preview or production, --since and --until as a while ago, such as 30m, 6h or 2d, or a time in RFC 3339, " +
			"and the app's name as on the app: line of its aicoded.yaml"
	case "E-PUB-020":
		e.Fix = "ask for a shorter time with --since and --until"
	case "E-REL-011":
		e.Fix = "read the app's logs instead, with aicoded logs or the logs tool: health is not available In your own cloud yet"
	}
	return err
}

// Health returns the health of the app in the environment env, preview or production, from from
// to to: zero for the platform's own, the hour up to now.
func (c *Client) Health(ctx context.Context, app, env string, from, to time.Time) (Health, error) {
	v := url.Values{}
	if !from.IsZero() {
		v.Set("from", from.UTC().Format(time.RFC3339Nano))
	}
	if !to.IsZero() {
		v.Set("to", to.UTC().Format(time.RFC3339Nano))
	}
	answer, err := c.readApp(ctx, app, env, "health", url.PathEscape(app)+"/health", v)
	if err != nil {
		return Health{}, HealthError(err)
	}
	var h Health
	if err := json.Unmarshal(answer, &h); err != nil {
		return Health{}, errors.New("the platform's answer about the health of " + app + " is not valid")
	}
	if h.Series == nil {
		h.Series = []HealthPoint{}
	}
	if h.Targets == nil {
		h.Targets = []HealthTarget{}
	}
	for i := range h.Targets {
		t := &h.Targets[i]
		t.Kind, t.Target = clean(t.Kind, 32), clean(t.Target, 300)
	}
	return h, nil
}

// hexID returns s when it matches id, and "" otherwise.
func hexID(id *regexp.Regexp, s string) string {
	if id.MatchString(s) {
		return s
	}
	return ""
}

// cleanAttributes returns the attributes with their keys and values fit to print.
func cleanAttributes(attrs map[string]string) map[string]string {
	if len(attrs) == 0 {
		return nil
	}
	out := make(map[string]string, len(attrs))
	for k, v := range attrs {
		out[clean(k, 128)] = clean(v, 1000)
	}
	return out
}
