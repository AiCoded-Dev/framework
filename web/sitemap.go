package web

import (
	"bytes"
	"context"
	"encoding/xml"
	"errors"
	"log/slog"
	"net/http"
	"net/url"
	"regexp"
	"runtime/debug"
	"slices"
	"strconv"
	"strings"
	"sync"
	"time"
	"unicode"

	"aicoded.dev/framework/internal/errs"
	"aicoded.dev/framework/internal/identity"
	"aicoded.dev/framework/internal/redact"
	"aicoded.dev/framework/internal/runner"
)

const (
	// sitemapPath is manifest.SitemapPath.
	sitemapPath      = "/sitemap.xml"
	sitemapSegment   = "sitemap.xml"
	maxSitemapURLs   = 50_000
	maxSitemapBytes  = 52_428_800
	maxSitemapImages = 1_000
	// sitemapTime bounds one build of the sitemap.
	sitemapTime = 2 * time.Minute
	// maxSitemapBuilds bounds the builds that run at once, one per release, scheme and host.
	maxSitemapBuilds = 8
)

var (
	errSitemapEntry = errs.New("E-WEB-013",
		"a sitemap entry has a path that is not of a public page, a language tag that is not one, or more than 1,000 images",
		`list paths of public pages, and for images also of the app's assets, that start with a single "/" and have no "#", "\", "//", "." or ".." segment, or escaped "/", "\" or "."; tags such as "pt", "en-GB" or "x-default"; at most 1,000 images per page`)
	errSitemapSize = errs.New("E-WEB-014", "the sitemap is larger than search engines read",
		"list at most 50,000 pages in at most 52,428,800 bytes of XML: leave out the pages that matter least")

	errSitemapSlow = Error(http.StatusServiceUnavailable, "This page took too long. Try again later.")
	errSitemapBusy = Error(http.StatusServiceUnavailable, "This page is busy. Try again later.")

	langTag = regexp.MustCompile(`^(x-default|[A-Za-z]{2,3}(-[A-Za-z0-9]{1,8})*)$`)
)

// SitemapURL is one page of a sitemap.
type SitemapURL struct {
	Path       string             // the page's path, with an optional query
	LastMod    time.Time          // when it last changed; zero leaves it out
	Alternates []SitemapAlternate // the same page in other languages
	Images     []string           // paths of images on the page, at most 1,000
}

// SitemapAlternate is a page in another language.
type SitemapAlternate struct {
	Lang string // a language tag such as "pt" or "en-GB", or "x-default"
	Path string
}

// SitemapFunc lists the public pages that search engines should read, served at /sitemap.xml to
// anyone on the internet. It is the Sitemap method of the root page's data provider, which
// aicoded generate passes in Options.
//
// It returns paths, not addresses: each goes out as an address on the host the request came to,
// with its query as written. Every path must be that of a public page, and an image's path may
// also be a file of the app's assets; any other, a language tag that is not one, or more than
// 1,000 images on a page is E-WEB-013. More than 50,000 pages or 52,428,800 bytes of XML is
// E-WEB-014. Either answers 500, with no sitemap.
//
// It runs with no viewer, even when one is signed in, and with a request that has the sitemap's path
// and host but no query, body or header of the visitor. It runs once at a time per release, scheme
// and host, the host in lower case, for at most 2 minutes: a request that comes while it runs waits
// for it and gets the same answer, or 503 once the 2 minutes are over. At most 8 such builds run at
// once, and a request that would start another gets 503. Only the ETag and Cache-Control it sets on
// w reach the answer, as on a public page; nothing is kept after it ends.
type SitemapFunc func(ctx context.Context, r *Request, w ResponseWriter) ([]SitemapURL, error)

// sitemapBuild is one run of the sitemap hook, whose result every request that comes while it runs
// shares. expired closes at the build's deadline, or once the hook has returned and done is closed.
type sitemapBuild struct {
	done    chan struct{}
	expired <-chan struct{}
	header  http.Header
	body    []byte
	err     error
}

// sitemapBuilds holds the builds that run, by release, scheme and host.
type sitemapBuilds struct {
	mu   sync.Mutex
	runs map[string]*sitemapBuild
}

// underSitemap reports whether the decoded path p has sitemap.xml as its first segment.
func underSitemap(p string) bool {
	segs := segments(p)
	return len(segs) > 0 && segs[0] == sitemapSegment
}

// serveSitemap answers a request for /sitemap.xml as no one, with the build that runs for the
// release, scheme and host, or a new one.
func (m *mux) serveSitemap(w http.ResponseWriter, hr *http.Request, s *runner.Session) {
	hr = hr.WithContext(identity.WithToken(identity.With(hr.Context(), identity.Identity{}), ""))
	r := &Request{Request: hr, session: s, public: true}
	h := w.Header()
	switch {
	case hr.Method != http.MethodGet && hr.Method != http.MethodHead:
		h.Set("Allow", "GET, HEAD")
		m.fail(w, r, Error(http.StatusMethodNotAllowed, "This page does not take this kind of request."))
		return
	case !absHost.MatchString(hr.Host):
		m.fail(w, r, errAbsHost)
		return
	}
	b := m.sitemapBuild(r)
	if b == nil {
		m.fail(w, r, errSitemapBusy)
		return
	}
	select {
	case <-b.done:
	case <-hr.Context().Done():
		return
	case <-b.expired:
		select {
		case <-b.done:
		default:
			m.fail(w, r, errSitemapSlow)
			return
		}
	}
	if b.err != nil {
		m.fail(w, r, b.err)
		return
	}
	h.Del("Cache-Control") // so that cache sees only the hook's own
	for _, k := range []string{"Etag", "Cache-Control"} {
		if v := b.header.Values(k); len(v) > 0 {
			h[k] = slices.Clone(v)
		}
	}
	if m.notModified(w, r) {
		return
	}
	setHeaders(h)
	varyEncoding(h)
	h.Set("Content-Type", "application/xml; charset=utf-8")
	writeBody(w, r, http.StatusOK, b.body, true)
}

// sitemapBuild returns the build that runs for r's release, scheme and host, or starts one, or nil
// when maxSitemapBuilds run already. A build has sitemapTime and outlives r, whose client may go
// away while other requests wait for it; it stays in the map until the hook returns, so a hook that
// ignores its deadline still runs once at a time.
func (m *mux) sitemapBuild(r *Request) *sitemapBuild {
	key := r.session.Version + "\x00" + scheme(r) + "\x00" + strings.ToLower(r.Host)
	s := &m.sitemaps
	s.mu.Lock()
	defer s.mu.Unlock()
	if b := s.runs[key]; b != nil {
		return b
	}
	if len(s.runs) >= maxSitemapBuilds {
		return nil
	}
	ctx, cancel := context.WithTimeout(context.WithoutCancel(r.Context()), sitemapTime)
	b := &sitemapBuild{done: make(chan struct{}), expired: ctx.Done(), header: http.Header{}}
	br := hookRequest(ctx, r)
	s.runs[key] = b
	go func() {
		defer func() {
			s.mu.Lock()
			delete(s.runs, key)
			s.mu.Unlock()
			close(b.done)
			cancel()
		}()
		m.runSitemap(ctx, br, b)
	}()
	return b
}

// hookRequest returns the request the sitemap hook gets: r's host in lower case and the sitemap's
// path, with no query, body or header of the client but X-Forwarded-Proto, which web.AbsURL reads.
func hookRequest(ctx context.Context, r *Request) *Request {
	h := http.Header{}
	if v := r.Header.Values("X-Forwarded-Proto"); len(v) > 0 {
		h["X-Forwarded-Proto"] = slices.Clone(v)
	}
	u := &url.URL{Path: sitemapPath}
	hr := (&http.Request{
		Method: http.MethodGet, URL: u, Proto: r.Proto, ProtoMajor: r.ProtoMajor, ProtoMinor: r.ProtoMinor,
		Header: h, Body: http.NoBody, Host: strings.ToLower(r.Host), RequestURI: u.RequestURI(),
	}).WithContext(ctx)
	return &Request{Request: hr, session: r.session, public: true}
}

// runSitemap runs the hook with r into b, and logs once what fails, so that every waiting request
// gets an error meant for the visitor.
func (m *mux) runSitemap(ctx context.Context, r *Request, b *sitemapBuild) {
	defer func() {
		if v := recover(); v != nil {
			slog.ErrorContext(ctx, "panic serving request", "value", redact.ValueFor(ctx, v), "stack", string(debug.Stack()))
			b.err = errSomething
		}
	}()
	urls, err := m.sitemap(ctx, r, headerWriter{h: b.header})
	if err != nil {
		if rd := (*redirect)(nil); errors.As(err, &rd) {
			err = errCallRedirect
		}
		status, message := outcome(ctx, err)
		b.err = &HTTPError{Status: status, Message: message}
		return
	}
	body, at, err := m.sitemapXML(r, urls)
	if err != nil {
		attrs := []any{"err", err}
		if at != "" {
			attrs = append(attrs, "at", at)
		}
		slog.ErrorContext(ctx, "sitemap refused", attrs...)
		b.err = errSomething
		return
	}
	b.body = body
}

// sitemapWriter collects a sitemap, and fails with E-WEB-014 at its bound instead of growing.
type sitemapWriter struct {
	b   bytes.Buffer
	err error
}

func (w *sitemapWriter) Write(p []byte) (int, error) {
	if w.err == nil && w.b.Len()+len(p) > maxSitemapBytes {
		w.err = errSitemapSize
	}
	if w.err != nil {
		return 0, w.err
	}
	return w.b.Write(p)
}

func (w *sitemapWriter) str(s string)  { _, _ = w.Write([]byte(s)) }
func (w *sitemapWriter) text(s string) { _ = xml.EscapeText(w, []byte(s)) }

// sitemapXML writes the sitemap of urls. It returns E-WEB-013, E-WEB-014, or E-WEB-012 for a host
// that is no host name, and for E-WEB-013 where in urls it failed, such as "entry 3 image 0".
func (m *mux) sitemapXML(r *Request, urls []SitemapURL) (body []byte, at string, err error) {
	if len(urls) > maxSitemapURLs {
		return nil, "", errSitemapSize
	}
	w := &sitemapWriter{}
	w.str(`<?xml version="1.0" encoding="UTF-8"?>` + "\n" + `<urlset xmlns="http://www.sitemaps.org/schemas/sitemap/0.9"`)
	if slices.ContainsFunc(urls, func(u SitemapURL) bool { return len(u.Alternates) > 0 }) {
		w.str(` xmlns:xhtml="http://www.w3.org/1999/xhtml"`)
	}
	if slices.ContainsFunc(urls, func(u SitemapURL) bool { return len(u.Images) > 0 }) {
		w.str(` xmlns:image="http://www.google.com/schemas/sitemap-image/1.1"`)
	}
	w.str(">\n")
	for i, u := range urls {
		entry := "entry " + strconv.Itoa(i)
		loc, err := m.sitemapAddr(r, u.Path, false)
		if err != nil {
			return nil, entry + " path", err
		}
		w.str("<url><loc>")
		w.text(loc)
		w.str("</loc>")
		if !u.LastMod.IsZero() {
			w.str("<lastmod>")
			w.text(u.LastMod.UTC().Format(time.RFC3339))
			w.str("</lastmod>")
		}
		for j, a := range u.Alternates {
			href, err := m.sitemapAddr(r, a.Path, false)
			if err == nil && !langTag.MatchString(a.Lang) {
				err = errSitemapEntry
			}
			if err != nil {
				return nil, entry + " alternate " + strconv.Itoa(j), err
			}
			w.str(`<xhtml:link rel="alternate" hreflang="`)
			w.text(a.Lang)
			w.str(`" href="`)
			w.text(href)
			w.str(`"/>`)
		}
		if len(u.Images) > maxSitemapImages {
			return nil, entry + " image " + strconv.Itoa(maxSitemapImages), errSitemapEntry
		}
		for j, p := range u.Images {
			loc, err := m.sitemapAddr(r, p, true)
			if err != nil {
				return nil, entry + " image " + strconv.Itoa(j), err
			}
			w.str("<image:image><image:loc>")
			w.text(loc)
			w.str("</image:loc></image:image>")
		}
		w.str("</url>\n")
		if w.err != nil {
			return nil, "", w.err
		}
	}
	w.str("</urlset>\n")
	if w.err != nil {
		return nil, "", w.err
	}
	return w.b.Bytes(), "", nil
}

// sitemapAddr returns the address of p, a path in a sitemap, which must be that of a public page,
// or for an image also of a file of the app's assets, and not of a live connection; any other path
// is E-WEB-013.
func (m *mux) sitemapAddr(r *Request, p string, image bool) (string, error) {
	raw, query, hasQuery := strings.Cut(p, "?")
	if !sitemapRawPath(raw) || !sitemapQuery(query) {
		return "", errSitemapEntry
	}
	u, err := url.ParseRequestURI(p)
	if err != nil || strings.HasSuffix(strings.TrimSuffix(u.Path, "/"), liveSuffix) ||
		!m.publicPage(u.Path) && (!image || !m.isAsset(u.Path)) {
		return "", errSitemapEntry
	}
	target := u.EscapedPath()
	if hasQuery {
		target += "?" + query
	}
	return AbsURL(r, target)
}

// sitemapRawPath reports whether p, a path as written, starts with one "/" and can lead a crawler
// nowhere else: it has no "#", "\", control character, escaped "/", "\" or ".", empty segment but a
// last one, and no "." or ".." segment.
func sitemapRawPath(p string) bool {
	if p == "" || p[0] != '/' || strings.ContainsAny(p, `#\`) {
		return false
	}
	upper := strings.ToUpper(p)
	if strings.Contains(upper, "%2F") || strings.Contains(upper, "%5C") || strings.Contains(upper, "%2E") {
		return false
	}
	if strings.ContainsFunc(p, unicode.IsControl) {
		return false
	}
	segs := strings.Split(p[1:], "/")
	for i, seg := range segs {
		if seg == "" && i < len(segs)-1 || seg == "." || seg == ".." {
			return false
		}
	}
	return true
}

// sitemapQuery reports whether q, a query as written, holds only printable ASCII but space, "#",
// `"`, "<", ">", "\" and "`".
func sitemapQuery(q string) bool {
	for i := 0; i < len(q); i++ {
		if c := q[i]; c <= ' ' || c >= 0x7f || strings.IndexByte("#\"<>\\`", c) >= 0 {
			return false
		}
	}
	return true
}

// publicPage reports whether the decoded path p is a public page's, and not the sitemap's.
func (m *mux) publicPage(p string) bool {
	if underSitemap(p) {
		return false
	}
	routes, _, _, ok := m.match(p)
	return ok && publicPath(routes)
}

// isAsset reports whether the decoded path p names a file of the app's assets.
func (m *mux) isAsset(p string) bool {
	name, ok := strings.CutPrefix(p, assetsPrefix)
	return ok && !strings.HasPrefix(name, rootDir) && m.assets.load(name) != nil
}
