package main

import (
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"aicoded.dev/framework/cmd/aicoded/internal/platform/platformtest"
)

var traceID = strings.Repeat("ab", 16)

// demoDir returns a folder that holds the permission list of demo.
func demoDir(t *testing.T) string {
	dir := t.TempDir()
	require.NoError(t, os.WriteFile(filepath.Join(dir, "aicoded.yaml"), []byte("app: demo\naudience: {internal: [everyone]}\n"), 0o600))
	return dir
}

func TestRunLogs(t *testing.T) {
	p, aicoded := signedIn(t)
	p.AddApp("demo", platformtest.Email)
	p.Telemetry("/v1/apps/demo/logs",
		map[string]any{"time": "2026-10-24T12:00:01Z", "level": "ERROR", "body": "failed\x1b[2J", "trace_id": traceID, "env": "production"},
		map[string]any{"time": "2026-10-24T12:00:00.25Z", "level": "INFO", "body": "started", "env": "production"})

	code, out, errOut := aicoded("logs", "--env", "production", "--level", "info", "--since", "2d", "--limit", "2", demoDir(t))
	require.Equal(t, 0, code, errOut)
	assert.Equal(t, "2026-10-24T12:00:00.250Z INFO  started\n2026-10-24T12:00:01.000Z ERROR failed?[2J  trace "+traceID+"\n", out,
		"oldest first, cleaned for a terminal")
	reads := p.Reads()
	require.Len(t, reads, 1)
	assert.Regexp(t, `^/v1/apps/demo/logs\?env=production&level=INFO&limit=2&since=[0-9-]+T[0-9%A.]+Z$`, reads[0])

	code, out, errOut = aicoded("logs", "--env", "preview", "--app", "demo", "--json")
	require.Equal(t, 0, code, errOut)
	assert.Equal(t, "[]\n", out)
}

func TestRunTraces(t *testing.T) {
	p, aicoded := signedIn(t)
	p.AddApp("demo", platformtest.Email)
	root := map[string]any{"time": "2026-10-24T12:00:00Z", "trace_id": traceID, "span_id": "1111111111111111", "name": "HTTP GET",
		"duration_ns": 3000000, "status": "Error", "status_message": "E-SQL-001", "env": "production"}
	child := map[string]any{"time": "2026-10-24T12:00:00.001Z", "trace_id": traceID, "span_id": "2222222222222222",
		"parent_span_id": "1111111111111111", "name": "sql.query", "duration_ns": 1500000, "status": "Ok", "env": "production"}
	p.Telemetry("/v1/apps/demo/traces/"+traceID, child, root)
	p.Telemetry("/v1/apps/demo/spans", child, root)

	code, out, errOut := aicoded("traces", "--env", "production", "--app", "demo", "--trace", traceID, "--limit", "50")
	require.Equal(t, 0, code, errOut)
	assert.Equal(t, "2026-10-24T12:00:00.000Z HTTP GET  3ms  failed: E-SQL-001\n2026-10-24T12:00:00.001Z   sql.query  1.5ms\n", out)
	code, out, errOut = aicoded("traces", "--env", "production", "--until", "2026-10-24T13:00:00+01:00", demoDir(t))
	require.Equal(t, 0, code, errOut)
	assert.Contains(t, out, "HTTP GET  3ms  failed: E-SQL-001  trace "+traceID+"\n")
	assert.Equal(t, []string{"/v1/apps/demo/traces/" + traceID + "?env=production&limit=50",
		"/v1/apps/demo/spans?env=production&until=2026-10-24T12%3A00%3A00Z"}, p.Reads())
}

func TestRunLogsRefuses(t *testing.T) {
	p, aicoded := signedIn(t)
	p.AddApp("payroll", "bo@acme.example")

	code, _, errOut := aicoded("logs", "--app", "demo")
	assert.Equal(t, 2, code)
	assert.Contains(t, errOut, "give --env preview or --env production")

	for _, tc := range []struct {
		args []string
		want string
	}{
		{[]string{"logs", "--env", "production", "--app", "demo"}, "E-PUB-019: "},
		{[]string{"logs", "--env", "production", "--app", "payroll"}, "E-PUB-005: "},
		{[]string{"logs", "--env", "staging", "--app", "payroll"}, "E-PUB-017: "},
		{[]string{"logs", "--env", "production", "--app", "demo", "--since", "yesterday"}, "E-PUB-017: --since \"yesterday\""},
		{[]string{"traces", "--env", "production", "--app", "demo", "--trace", "not-a-trace"}, "E-PUB-017: "},
	} {
		code, _, errOut := aicoded(tc.args...)
		assert.Equal(t, 1, code, tc.args)
		assert.True(t, strings.HasPrefix(errOut, tc.want), "%v: %s", tc.args, errOut)
		assert.Contains(t, errOut, "\n  fix: ")
	}
	p.AddApp("demo", platformtest.Email)
	p.RefuseTelemetry(http.StatusServiceUnavailable, "temporarily_unavailable", "E-PUB-018")
	code, _, errOut = aicoded("traces", "--env", "production", "--app", "demo")
	assert.Equal(t, 1, code)
	assert.Contains(t, errOut, "E-PUB-018: ")
	assert.Empty(t, p.Reads())
}

func TestRunHealth(t *testing.T) {
	p, aicoded := signedIn(t)
	p.AddApp("demo", platformtest.Email)
	p.Health("demo", map[string]any{"step_seconds": 60,
		"series": []map[string]any{{"at": "2026-10-24T12:00:00Z", "per_second": 2.5, "p50_ms": 12, "p95_ms": 80.26, "p99_ms": 140,
			"failed_share": 0.0126, "client_4xx_share": 0.03}, {"at": "2026-10-24T12:01:00Z", "per_second": 0, "p50_ms": nil,
			"p95_ms": nil, "p99_ms": nil, "failed_share": 0, "client_4xx_share": 0}, {"at": "2026-10-24T12:02:00Z", "per_second": 0.5,
			"p50_ms": nil, "p95_ms": nil, "p99_ms": nil, "failed_share": 0, "client_4xx_share": 0}},
		"targets": []map[string]any{{"kind": "route", "target": "/rooms/{id}", "requests": 150, "p95_ms": 80.26, "failed_share": 0.0126},
			{"kind": "outbound", "target": "api.example.com", "requests": 4, "p95_ms": 0, "failed_share": 0.25}},
		"not_recorded": 3})

	code, out, errOut := aicoded("health", "--since", "3m", demoDir(t))
	require.Equal(t, 0, code, errOut)
	assert.Equal(t, `Health of demo in production from 2026-10-24 12:00 to 12:03 UTC, by the minute:
time              requests/s  p50 ms  p95 ms  p99 ms  failed  client errors (4xx)
2026-10-24 12:00  2.50        12.0    80.3    140.0   1.3%    3.0%
2026-10-24 12:02  0.50        —       —       —       0.0%    0.0%
Steps without requests are left out.

kind             target           requests  p95 ms  failed
page             /rooms/{id}      150       80.3    1.3%
outside service  api.example.com  4         —       25.0%

3 requests were not recorded.
`, out)
	reads := p.Reads()
	require.Len(t, reads, 1)
	assert.Regexp(t, `^/v1/apps/demo/health\?env=production&from=[0-9-]+T[0-9%A.]+Z$`, reads[0])

	code, _, errOut = aicoded("health", "--env", "preview", "--app", "payroll-x", "--json")
	assert.Equal(t, 1, code)
	assert.Contains(t, errOut, "E-PUB-019: ")
	p.Health("demo", nil)
	code, out, errOut = aicoded("health", "--env", "preview", "--app", "demo", "--until", "2026-10-24T13:00:00+01:00", "--json")
	require.Equal(t, 0, code, errOut)
	assert.JSONEq(t, `{"step_seconds": 60, "series": [], "targets": [], "not_recorded": 0}`, out)
	code, out, errOut = aicoded("health", "--env", "preview", "--app", "demo")
	require.Equal(t, 0, code, errOut)
	assert.Equal(t, "No requests to demo in preview in this time.\n", out)
	assert.Equal(t, "/v1/apps/demo/health?env=preview&to=2026-10-24T12%3A00%3A00Z", p.Reads()[1])
}

func TestRunHealthRefuses(t *testing.T) {
	p, aicoded := signedIn(t)
	p.AddApp("payroll", "bo@acme.example")
	p.AddApp("demo", platformtest.Email)
	for _, tc := range []struct {
		args []string
		want string
	}{
		{[]string{"health", "--app", "payroll"}, "E-PUB-005: "},
		{[]string{"health", "--env", "staging", "--app", "demo"}, "E-PUB-017: "},
		{[]string{"health", "--app", "demo", "--since", "yesterday"}, "E-PUB-017: --since \"yesterday\""},
	} {
		code, _, errOut := aicoded(tc.args...)
		assert.Equal(t, 1, code, tc.args)
		assert.True(t, strings.HasPrefix(errOut, tc.want), "%v: %s", tc.args, errOut)
		assert.Contains(t, errOut, "\n  fix: ")
	}
	_, _, errOut := aicoded("health", "--app", "demo", "--until", "tomorrow")
	assert.Contains(t, errOut, "\n  fix: give the environment preview or production, --since and --until as a while ago")
	assert.Contains(t, errOut, "and the app's name as on the app: line of its aicoded.yaml")
	_, _, errOut = aicoded("logs", "--env", "production", "--app", "demo", "--until", "tomorrow")
	assert.Contains(t, errOut, "\n  fix: give the environment preview or production, times in RFC 3339, a level")
	p.RefuseTelemetry(http.StatusNotImplemented, "not_implemented", "E-REL-011")
	code, _, errOut := aicoded("health", "--app", "demo")
	assert.Equal(t, 1, code)
	assert.Contains(t, errOut, "E-REL-011: refused as the test asked\n  fix: read the app's logs instead")
	p.RefuseTelemetry(http.StatusBadRequest, "invalid_request", "E-PUB-022")
	code, _, errOut = aicoded("health", "--app", "demo", "--since", "100d")
	assert.Equal(t, 1, code)
	assert.Contains(t, errOut, "E-PUB-022: ")
	assert.Empty(t, p.Reads())
}
