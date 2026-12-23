package web

import (
	"context"
	"encoding/xml"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"slices"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"testing/fstest"
	"testing/synctest"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"aicoded.dev/framework/auth"
	"aicoded.dev/framework/internal/identity"
	"aicoded.dev/framework/manifest"
)

// sitemapSite serves / and /{lang} (public), /{lang}/private (signed in), /en/parishes/{slug} and
// /items/{id} (public) and the layout /admin (signed in) with /admin/users, and the sitemap fn.
func sitemapSite(fn SitemapFunc) http.Handler {
	log := &callLog{}
	routes := map[string]Route{
		"/":                   &fakeRoute{name: "root", access: Access{Public: true}, log: log, layout: true},
		"/s_lang":             &fakeRoute{name: "lang", access: Access{Public: true}, log: log},
		"/s_lang/private":     &fakeRoute{name: "private", access: Access{Roles: []string{"*"}}, log: log},
		"/en/parishes/s_slug": &fakeRoute{name: "parish", access: Access{Public: true}, log: log},
		"/items/n_id":         &fakeRoute{name: "item", access: Access{Public: true}, log: log},
		"/admin":              &fakeRoute{name: "admin", access: Access{Roles: []string{"admin"}}, log: log, layout: true, children: "/users"},
		"/admin/users":        &fakeRoute{name: "users", log: log},
	}
	return New(routes, Options{Assets: fstest.MapFS{"logo.png": {Data: []byte("png")}, "root/robots.txt": {Data: []byte("x")}}, Sitemap: fn})
}

func listing(urls []SitemapURL) SitemapFunc {
	return func(context.Context, *Request, ResponseWriter) ([]SitemapURL, error) { return urls, nil }
}

// sitemapRequest asks for target on host as the runner forwards it.
func sitemapRequest(ctx context.Context, method, host, target string) *http.Request {
	return httptest.NewRequestWithContext(withViewer(ctx, ""), method, "http://"+host+target, nil)
}

func serveSitemap(h http.Handler, r *http.Request) *httptest.ResponseRecorder {
	w := httptest.NewRecorder()
	h.ServeHTTP(w, r)
	return w
}

func getSitemapLogs(t *testing.T, host string, urls []SitemapURL) (*httptest.ResponseRecorder, string) {
	l := captureLogs(t)
	w := serveSitemap(sitemapSite(listing(urls)), sitemapRequest(t.Context(), http.MethodGet, host, "/sitemap.xml"))
	return w, l.text()
}

func getSitemap(t *testing.T, host string, urls []SitemapURL) *httptest.ResponseRecorder {
	w, _ := getSitemapLogs(t, host, urls)
	return w
}

func TestSitemap(t *testing.T) {
	w := getSitemap(t, "ptdados.casa", []SitemapURL{{
		Path:       "/en/parishes/são-joão",
		LastMod:    time.Date(2026, 12, 20, 10, 0, 0, 0, time.FixedZone("x", 3600)),
		Alternates: []SitemapAlternate{{Lang: "pt", Path: "/pt"}},
		Images:     []string{"/_aicoded/assets/logo.png"},
	}, {Path: "/items/7?tab=a&b=1"}})
	require.Equal(t, http.StatusOK, w.Code)
	assert.Equal(t, "application/xml; charset=utf-8", w.Header().Get("Content-Type"))
	assert.Equal(t, "nosniff", w.Header().Get("X-Content-Type-Options"))
	body := w.Body.String()
	assert.Contains(t, body, "<loc>https://ptdados.casa/en/parishes/s%C3%A3o-jo%C3%A3o</loc>")
	assert.Contains(t, body, "<lastmod>2026-12-20T09:00:00Z</lastmod>")
	assert.Contains(t, body, `<xhtml:link rel="alternate" hreflang="pt" href="https://ptdados.casa/pt"/>`)
	assert.Contains(t, body, "<image:loc>https://ptdados.casa/_aicoded/assets/logo.png</image:loc>")
	assert.Contains(t, body, "<loc>https://ptdados.casa/items/7?tab=a&amp;b=1</loc>")
	require.NoError(t, xml.Unmarshal(w.Body.Bytes(), new(struct {
		XMLName xml.Name `xml:"urlset"`
	})))
	assert.Equal(t, manifest.SitemapPath, sitemapPath)
}

func TestSitemapNamespacesOnlyWhenUsed(t *testing.T) {
	body := getSitemap(t, "ptdados.casa", []SitemapURL{{Path: "/pt/"}}).Body.String()
	assert.Contains(t, body, "<loc>https://ptdados.casa/pt/</loc>")
	assert.NotContains(t, body, "xmlns:xhtml")
	assert.NotContains(t, body, "xmlns:image")
	assert.NotContains(t, body, "lastmod")
}

func TestSitemapLanguages(t *testing.T) {
	for _, lang := range []string{"x-default", "en-GB", "pt"} {
		w := getSitemap(t, "ptdados.casa", []SitemapURL{{Path: "/pt", Alternates: []SitemapAlternate{{Lang: lang, Path: "/de"}}}})
		assert.Equal(t, http.StatusOK, w.Code, lang)
	}
}

func TestSitemapRefused(t *testing.T) {
	for _, p := range []string{
		"/admin", "/admin/users", "/pt/private", "/en/parishes", "/items/abc", "/sitemap.xml",
		"/en/parishes/../../admin/users", "/en/parishes/%2e%2e/x", "/en/parishes/a%2Fb", "/en/parishes/a%5Cb",
		`/en\x`, "//evil.example/x", "/en//parishes/a", "/en/parishes/a#x", "/en/parishes/a\x01", "en/parishes/a",
		"/items/7?a b", `/items/7?a"`, "/en/parishes/a%2fb", "/en/parishes/a%5cb", "/pt//", "/__ws", "/%5F%5Fws",
	} {
		w, logs := getSitemapLogs(t, "ptdados.casa", []SitemapURL{{Path: "/pt"}, {Path: p}})
		assert.Equal(t, http.StatusInternalServerError, w.Code, p)
		assert.Contains(t, logs, "E-WEB-013", p)
		assert.Contains(t, logs, "entry 1 path", p)
		assert.NotContains(t, logs, strings.TrimPrefix(p, "/"), p)
	}
}

func TestSitemapFieldsRefused(t *testing.T) {
	logo := "/_aicoded/assets/logo.png"
	for _, c := range []struct {
		at string
		u  SitemapURL
	}{
		{"entry 0 image 0", SitemapURL{Path: "/pt", Images: []string{"/admin"}}},
		{"entry 0 image 1", SitemapURL{Path: "/pt", Images: []string{logo, "/_aicoded/assets/none.png"}}},
		{"entry 0 image 0", SitemapURL{Path: "/pt", Images: []string{"/_aicoded/assets/root/robots.txt"}}},
		{"entry 0 image 1000", SitemapURL{Path: "/pt", Images: slices.Repeat([]string{logo}, 1001)}},
		{"entry 0 alternate 0", SitemapURL{Path: "/pt", Alternates: []SitemapAlternate{{Lang: "english", Path: "/en"}}}},
		{"entry 0 alternate 1", SitemapURL{Path: "/pt", Alternates: []SitemapAlternate{{Lang: "pt", Path: "/pt"}, {Lang: "e", Path: "/en"}}}},
		{"entry 0 alternate 0", SitemapURL{Path: "/pt", Alternates: []SitemapAlternate{{Lang: "pt_PT", Path: "/pt"}}}},
		{"entry 0 alternate 0", SitemapURL{Path: "/pt", Alternates: []SitemapAlternate{{Lang: "pt", Path: "/admin"}}}},
	} {
		w, logs := getSitemapLogs(t, "ptdados.casa", []SitemapURL{c.u})
		assert.Equal(t, http.StatusInternalServerError, w.Code, c.at)
		assert.Contains(t, logs, "E-WEB-013", c.at)
		assert.Contains(t, logs, `"`+c.at+`"`, c.at)
	}
}

func TestSitemapBounds(t *testing.T) {
	urls := make([]SitemapURL, 50_000)
	for i := range urls {
		urls[i].Path = "/items/" + strconv.Itoa(i)
	}
	assert.Equal(t, http.StatusOK, getSitemap(t, "ptdados.casa", urls).Code)

	w, logs := getSitemapLogs(t, "ptdados.casa", append(urls, SitemapURL{Path: "/pt"}))
	assert.Equal(t, http.StatusInternalServerError, w.Code)
	assert.Contains(t, logs, "E-WEB-014")

	images := slices.Repeat([]string{"/_aicoded/assets/logo.png"}, 1000)
	w, logs = getSitemapLogs(t, "ptdados.casa", slices.Repeat([]SitemapURL{{Path: "/pt", Images: images}}, 600))
	assert.Equal(t, http.StatusInternalServerError, w.Code)
	assert.Contains(t, logs, "E-WEB-014")
	assert.NotContains(t, w.Body.String(), "urlset")
}

func TestSitemapCaching(t *testing.T) {
	urls := make([]SitemapURL, 40)
	for i := range urls {
		urls[i].Path = "/items/" + strconv.Itoa(i)
	}
	h := sitemapSite(func(_ context.Context, _ *Request, w ResponseWriter) ([]SitemapURL, error) {
		w.Header().Set("ETag", "v1")
		w.Header().Set("Cache-Control", "public, max-age=60")
		w.Header().Set("Set-Cookie", "__Host-s=1; Path=/; Secure")
		w.Header().Set("X-Other", "1")
		return urls, nil
	})
	get := func(header ...string) *httptest.ResponseRecorder {
		r := sitemapRequest(t.Context(), http.MethodGet, "ptdados.casa", "/sitemap.xml")
		for i := 0; i+1 < len(header); i += 2 {
			r.Header.Set(header[i], header[i+1])
		}
		w := serveSitemap(h, r)
		assert.Empty(t, w.Header().Values("Set-Cookie"))
		assert.Empty(t, w.Header().Values("X-Other"))
		return w
	}
	w := get()
	require.Equal(t, http.StatusOK, w.Code)
	assert.Equal(t, "public, max-age=60", w.Header().Get("Cache-Control"))
	etag := w.Header().Get("ETag")
	assert.Regexp(t, `^W/"[0-9a-f]{16}"$`, etag)

	w = get("If-None-Match", etag)
	assert.Equal(t, http.StatusNotModified, w.Code)
	assert.Empty(t, w.Body.String())

	w = get("Accept-Encoding", "gzip")
	assert.Greater(t, len(get().Body.String()), 2048)
	assert.Equal(t, "gzip", w.Header().Get("Content-Encoding"))
	assert.Contains(t, w.Header().Values("Vary"), "Accept-Encoding")

	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		h.ServeHTTP(w, r.WithContext(withViewer(r.Context(), "")))
	}))
	defer srv.Close()
	r, err := http.NewRequestWithContext(t.Context(), http.MethodHead, srv.URL+"/sitemap.xml", nil)
	require.NoError(t, err)
	resp, err := srv.Client().Do(r)
	require.NoError(t, err)
	defer resp.Body.Close()
	body, err := io.ReadAll(resp.Body)
	require.NoError(t, err)
	assert.Equal(t, http.StatusOK, resp.StatusCode)
	assert.Equal(t, "application/xml; charset=utf-8", resp.Header.Get("Content-Type"))
	assert.NotEmpty(t, resp.Header.Get("ETag"))
	assert.Empty(t, resp.Header.Values("Set-Cookie"))
	assert.Empty(t, body)

	assert.Equal(t, "no-store", getSitemap(t, "ptdados.casa", urls).Header().Get("Cache-Control"))
}

func TestSitemapAsNoOne(t *testing.T) {
	var viewer auth.Identity
	var seen *http.Request
	token := "unset"
	h := sitemapSite(func(ctx context.Context, r *Request, _ ResponseWriter) ([]SitemapURL, error) {
		viewer, token, seen = auth.Viewer(ctx), identity.Token(ctx), r.Request
		return nil, nil
	})
	r := request(http.MethodGet, "/sitemap.xml?x=1", "alice", nil, "admin")
	for k, v := range map[string]string{"Cookie": "__Host-s=1", "Authorization": "Bearer t", "X-Custom": "1", "X-Forwarded-Proto": "http"} {
		r.Header.Set(k, v)
	}
	assert.Equal(t, http.StatusOK, serveSitemap(h, withToken(r)).Code)
	assert.False(t, viewer.Authenticated())
	assert.Empty(t, token)
	assert.Equal(t, http.Header{"X-Forwarded-Proto": {"http"}}, seen.Header)
	assert.Empty(t, seen.URL.RawQuery)
	assert.Equal(t, "/sitemap.xml", seen.RequestURI)
	assert.Equal(t, "site.test", seen.Host)
}

func TestSitemapDeadline(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		release := make(chan struct{})
		var calls atomic.Int32
		h := sitemapSite(func(context.Context, *Request, ResponseWriter) ([]SitemapURL, error) {
			calls.Add(1)
			<-release
			return nil, nil
		})
		get := func() *httptest.ResponseRecorder {
			return serveSitemap(h, sitemapRequest(context.Background(), http.MethodGet, "ptdados.casa", "/sitemap.xml"))
		}
		ws := make([]*httptest.ResponseRecorder, 2)
		var wg sync.WaitGroup
		for i := range ws {
			wg.Go(func() { ws[i] = get() })
		}
		wg.Wait()
		for _, w := range append(ws, get()) {
			assert.Equal(t, http.StatusServiceUnavailable, w.Code)
			assert.Equal(t, "no-store", w.Header().Get("Cache-Control"))
		}
		assert.EqualValues(t, 1, calls.Load(), "requests before and past the deadline join the build that still runs")
		close(release)
		synctest.Wait()
		assert.Equal(t, http.StatusOK, get().Code)
		assert.EqualValues(t, 2, calls.Load())
	})
}

func TestSitemapFailures(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		l := captureLogs(t)
		release := make(chan struct{})
		var calls atomic.Int32
		h := sitemapSite(func(_ context.Context, _ *Request, w ResponseWriter) ([]SitemapURL, error) {
			w.Header().Set("ETag", "v1")
			w.Header().Set("Cache-Control", "public, max-age=60")
			<-release
			switch calls.Add(1) {
			case 1:
				return nil, errors.New("db down")
			case 2:
				panic("boom")
			}
			return nil, nil
		})
		get := func() *httptest.ResponseRecorder {
			return serveSitemap(h, sitemapRequest(context.Background(), http.MethodGet, "ptdados.casa", "/sitemap.xml"))
		}
		ws := make([]*httptest.ResponseRecorder, 3)
		var wg sync.WaitGroup
		for i := range ws {
			wg.Go(func() { ws[i] = get() })
		}
		synctest.Wait()
		close(release)
		wg.Wait()
		for _, w := range append(ws, get()) {
			assert.Equal(t, http.StatusInternalServerError, w.Code)
			assert.Equal(t, "no-store", w.Header().Get("Cache-Control"))
			assert.Empty(t, w.Header().Values("ETag"))
		}
		assert.Equal(t, 1, strings.Count(l.text(), `msg="request failed"`), "one failed build is logged once")
		assert.Contains(t, l.text(), `msg="panic serving request"`)
		assert.Equal(t, http.StatusOK, get().Code)
	})
}

func TestSitemapOneBuild(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		release := make(chan struct{})
		var calls atomic.Int32
		h := sitemapSite(func(ctx context.Context, _ *Request, _ ResponseWriter) ([]SitemapURL, error) {
			calls.Add(1)
			<-release
			return []SitemapURL{{Path: "/pt"}}, ctx.Err()
		})
		get := func(ctx context.Context, host string) *httptest.ResponseRecorder {
			return serveSitemap(h, sitemapRequest(ctx, http.MethodGet, host, "/sitemap.xml"))
		}

		gone, cancel := context.WithCancel(context.Background())
		left := make(chan *httptest.ResponseRecorder)
		go func() { left <- get(gone, "ptdados.casa") }()
		synctest.Wait()
		cancel()
		assert.Empty(t, (<-left).Body.String(), "a request that went away leaves the build running")

		ws := make([]*httptest.ResponseRecorder, 51)
		var wg sync.WaitGroup
		for i := range ws {
			host := "ptdados.casa"
			switch i {
			case 1:
				host = "PTDADOS.CASA"
			case len(ws) - 1:
				host = "www.ptdados.casa"
			}
			wg.Go(func() { ws[i] = get(context.Background(), host) })
		}
		synctest.Wait()
		assert.EqualValues(t, 2, calls.Load())
		close(release)
		wg.Wait()
		for _, w := range ws {
			require.Equal(t, http.StatusOK, w.Code)
		}
		for _, w := range ws[1 : len(ws)-1] {
			assert.Equal(t, ws[0].Body.String(), w.Body.String())
		}

		assert.Equal(t, http.StatusOK, get(context.Background(), "ptdados.casa").Code)
		assert.EqualValues(t, 3, calls.Load())
	})
}

func TestSitemapBuildCap(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		release := make(chan struct{})
		var calls atomic.Int32
		h := sitemapSite(func(context.Context, *Request, ResponseWriter) ([]SitemapURL, error) {
			calls.Add(1)
			<-release
			return nil, nil
		})
		get := func(host, proto string) *httptest.ResponseRecorder {
			r := sitemapRequest(context.Background(), http.MethodGet, host, "/sitemap.xml")
			r.Header.Set("X-Forwarded-Proto", proto)
			return serveSitemap(h, r)
		}
		ws := make([]*httptest.ResponseRecorder, maxSitemapBuilds+1)
		var wg sync.WaitGroup
		for i := range maxSitemapBuilds {
			host, proto := "h"+strconv.Itoa(i)+".example", "https"
			if i == maxSitemapBuilds-1 {
				host, proto = "h0.example", "http"
			}
			wg.Go(func() { ws[i] = get(host, proto) })
		}
		synctest.Wait()
		w := get("h9.example", "https")
		assert.Equal(t, http.StatusServiceUnavailable, w.Code)
		assert.Equal(t, "no-store", w.Header().Get("Cache-Control"))
		wg.Go(func() { ws[maxSitemapBuilds] = get("H1.EXAMPLE", "https") })
		synctest.Wait()
		assert.EqualValues(t, maxSitemapBuilds, calls.Load())
		close(release)
		wg.Wait()
		for _, w := range ws {
			assert.Equal(t, http.StatusOK, w.Code)
		}
	})
}

func TestSitemapEdges(t *testing.T) {
	h := sitemapSite(listing(nil))
	w := serveSitemap(h, sitemapRequest(t.Context(), http.MethodPost, "ptdados.casa", "/sitemap.xml"))
	assert.Equal(t, http.StatusMethodNotAllowed, w.Code)
	assert.Equal(t, "GET, HEAD", w.Header().Get("Allow"))

	l := captureLogs(t)
	w = serveSitemap(h, httptest.NewRequestWithContext(t.Context(), http.MethodGet, "/sitemap.xml", nil))
	assert.Equal(t, http.StatusInternalServerError, w.Code)
	assert.Contains(t, l.text(), "E-WEB-001")

	ran := false
	r := sitemapRequest(t.Context(), http.MethodGet, "ptdados.casa", "/sitemap.xml")
	r.Host = "ptdados.casa/x"
	w = serveSitemap(sitemapSite(func(context.Context, *Request, ResponseWriter) ([]SitemapURL, error) { ran = true; return nil, nil }), r)
	assert.Equal(t, http.StatusInternalServerError, w.Code)
	assert.Contains(t, l.text(), "E-WEB-012")
	assert.False(t, ran)

	for code, err := range map[string]error{"404": NotFound(), "E-WEB-005": Redirect("/pt"), "E-WEB-010": Download("a.csv", nil)} {
		failing := sitemapSite(func(context.Context, *Request, ResponseWriter) ([]SitemapURL, error) { return nil, err })
		w = serveSitemap(failing, sitemapRequest(t.Context(), http.MethodGet, "ptdados.casa", "/sitemap.xml"))
		if code == "404" {
			assert.Equal(t, http.StatusNotFound, w.Code)
			continue
		}
		assert.Equal(t, http.StatusInternalServerError, w.Code, code)
		assert.Contains(t, l.text(), code)
	}

	for p, page := range map[string]string{"/sitemap.xml/": "<root><lang></lang></root>", "/sitemap.xml/private": "<root><private></private></root>", "/sitemap.xml/x": ""} {
		r := request(http.MethodGet, p, "alice", nil)
		assert.Equal(t, http.StatusNotFound, serveSitemap(h, r).Code, p)
		if page != "" {
			assert.Equal(t, page, serveSitemap(sitemapSite(nil), r).Body.String(), p)
		}
	}
	w = serveSitemap(sitemapSite(nil), sitemapRequest(t.Context(), http.MethodGet, "ptdados.casa", "/sitemap.xml"))
	assert.Equal(t, "<root><lang></lang></root>", w.Body.String())
}
