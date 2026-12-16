package csv

import (
	"bytes"
	"context"
	"encoding/csv"
	"regexp"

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
	file := bytes.NewBufferString(byteOrderMark)
	if err := csv.NewWriter(file).WriteAll(rows); err != nil {
		return err
	}
	return web.Download("signups.csv", file.Bytes())
}

// byteOrderMark starts the file, so that Excel reads it as UTF-8 and shows accents as typed.
const byteOrderMark = "\ufeff"

// formula matches what makes a spreadsheet run a cell, its first sign, wherever a cell can start in a
// text: at the start, and after a ";", a tab or a line end, where a spreadsheet may split the file.
var formula = regexp.MustCompile(`((?:^|[;\t\r\n])[\s"]*)([=+\-@])`)

// typed returns the text s, which a visitor typed, with a "'" before each sign that a spreadsheet
// would run.
func typed(s string) string { return formula.ReplaceAllString(s, "$1'$2") }
