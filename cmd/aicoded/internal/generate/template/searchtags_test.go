package template

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"aicoded.dev/framework/internal/errs"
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
		`<meta name="description" property="og:url" content="{{ u }}">`,
		`<meta name="og:title" content="{{ d }}">`,
		`<meta content="{{ d }}">`,
		`<link href="{{ u }}">`,
		`<link rel="Canonical" href="{{ u }}">`,
		`<link rel=" canonical" href="{{ u }}">`,
	} {
		_, err := parse(t, src)
		assert.Equal(t, "E-GEN-027", errs.Code(err), src)
	}
	_, err := parse(t, `<meta name="viewport" content="{{ d }}">`)
	require.ErrorContains(t, err, `the content attribute of <meta> takes a value; only content takes one, on a <meta> with no other attribute but name="description"`)
	require.ErrorContains(t, err, `fix: put the value in content of <meta property="og:title">`)
	_, err = parse(t, `<script src="{{ d }}"></script>`)
	require.ErrorContains(t, err, "fix: use a fixed value for this attribute\n")
	_, err = parse(t, `<meta name="description" content="{{$ d }}">`)
	assert.Equal(t, "E-GEN-029", errs.Code(err))
}

func TestSearchTagEscapers(t *testing.T) {
	for _, p := range []string{"og:url", "og:image", "twitter:image"} {
		src := `<meta property="` + p + `" content="{{ v }}">`
		assert.Contains(t, code(t, src), "render.URL(w, v)", src)
	}
	for _, p := range []string{"og:title", "og:description", "og:type", "og:locale", "og:locale:alternate",
		"og:site_name", "og:image:alt", "og:image:width", "og:image:height", "twitter:card", "twitter:title",
		"twitter:description", "twitter:image:alt"} {
		src := `<meta property="` + p + `" content="{{ v }}">`
		assert.Contains(t, code(t, src), "render.Attr(w, v)", src)
	}
	for _, n := range []string{"description", "robots"} {
		src := `<meta name="` + n + `" content="{{ v }}">`
		assert.Contains(t, code(t, src), "render.Attr(w, v)", src)
	}
	out := code(t, `<link rel="alternate" hreflang="{{ l }}" href="{{ u }}">`)
	assert.Contains(t, out, "render.Attr(w, l)")
	assert.Contains(t, out, "render.URL(w, u)")
	assert.Contains(t, code(t, `<link rel="canonical" href="{{ u }}">`), "render.URL(w, u)")
}
