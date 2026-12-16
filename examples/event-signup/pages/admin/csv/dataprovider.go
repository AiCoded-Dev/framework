package csv

import (
	"bytes"
	"context"
	"encoding/csv"
	"strings"

	"aicoded.dev/framework/web"

	"event-signup/deps"
)

var _ RouteDataProvider = &DP{}

// DP provides the sign-ups as a file, to organisers only, as the list at /admin.
type DP struct{ d *deps.Deps }

// NewDP returns the page's data provider.
func NewDP(d *deps.Deps) *DP { return &DP{d: d} }

// Data ends the request with every sign-up as signups.csv.
func (p *DP) Data(ctx context.Context, _ *web.Request, _ web.ResponseWriter, _ *RouteData) error {
	signups, err := p.d.Signups(ctx)
	if err != nil {
		return err
	}
	rows := [][]string{{"Name", "Email address", "Session", "Signed up"}}
	for _, s := range signups {
		rows = append(rows, []string{typed(s.Name), typed(s.Email), s.Session.Label(), s.Created.Format("2006-01-02 15:04 UTC")})
	}
	var file bytes.Buffer
	if err := csv.NewWriter(&file).WriteAll(rows); err != nil {
		return err
	}
	return web.Download("signups.csv", file.Bytes())
}

// typed returns the text s, which a visitor typed, as a cell that a spreadsheet does not run as a
// formula.
func typed(s string) string {
	if s != "" && strings.Contains("=+-@", s[:1]) {
		return "'" + s
	}
	return s
}
