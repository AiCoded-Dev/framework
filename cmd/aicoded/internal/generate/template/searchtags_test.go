package template

import (
	"io"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"aicoded.dev/framework/internal/errs"
	"aicoded.dev/framework/web/render"
)

func TestSearchTags(t *testing.T) {
	for _, src := range []string{
		`<meta name="description" content="{{ d }}">`,
		`<meta property="og:title" content="{{ d }}">`,
		`<meta property="og:url" content="{{ u }}">`,
		`<meta property="og:image" content="{{ u }}">`,
		`<meta property="og:locale:alternate" content="{{ l }}" ssr:for="l in ls">`,
		`<link rel="canonical" href="{{ u }}">`,
		`<link rel="alternate" hreflang="{{ l }}" href="{{ u }}">`,
	} {
		_, err := parse(t, src)
		assert.NoError(t, err, src)
	}
}

func TestSearchTagsRefused(t *testing.T) {
	for _, src := range []string{
		`<meta http-equiv="refresh" content="{{ d }}">`,
		`<meta charset="{{ d }}">`,
		`<meta name="description" itemprop="x" content="{{ d }}">`,
		`<meta name="description" lang="pt" content="{{ d }}">`,
		`<meta name="Description" content="{{ d }}">`,
		`<meta name="{{ n }}" content="x">`,
		`<meta name="referrer" content="{{ d }}">`,
		`<meta name="viewport" content="{{ d }}">`,
		`<meta property="og:audio" content="{{ d }}">`,
		`<link rel="alternate stylesheet" href="{{ u }}">`,
		`<link rel="canonical icon" href="{{ u }}">`,
		`<link rel="stylesheet" href="{{ u }}">`,
		`<link rel="preload" href="{{ u }}">`,
		`<link rel="modulepreload" href="{{ u }}">`,
		`<link rel="alternate" type="text/css" href="{{ u }}">`,
		`<link rel="alternate" media="x" hreflang="{{ l }}" href="/a">`,
		`<link rel="{{ r }}" href="/a">`,
	} {
		_, err := parse(t, src)
		assert.Equal(t, "E-GEN-027", errs.Code(err), src)
	}
	_, err := parse(t, `<meta name="viewport" content="{{ d }}">`)
	require.ErrorContains(t, err, `the content attribute of <meta> takes a value; only content takes one, on a <meta> with no other attribute but name="description"`)
	_, err = parse(t, `<meta name="description" content="{{$ d }}">`)
	assert.Equal(t, "E-GEN-029", errs.Code(err))
}

func TestMetaEscaping(t *testing.T) {
	assert.Contains(t, code(t, `<meta property="og:description" content="{{ d }}">`), "render.Attr(w, d)")
	for _, src := range []string{`<meta property="og:url" content="{{ u }}">`, `<link rel="canonical" href="{{ u }}">`} {
		assert.Contains(t, code(t, src), "render.URL(w, u)", src)
	}
	assert.Equal(t, "a&#34;b&amp;c&lt;d\ne", written(render.Attr, "a\"b&c<d\ne"))
	for v, want := range map[string]string{
		"javascript:alert(1)": "about:invalid#aicoded-unsafe-url",
		"data:x":              "about:invalid#aicoded-unsafe-url",
		"/a":                  "/a",
		"//host/a":            "//host/a",
	} {
		assert.Equal(t, want, written(render.URL, v), v)
	}
}

func written(esc func(w io.Writer, v any) error, v string) string {
	var b strings.Builder
	_ = esc(&b, v)
	return b.String()
}
