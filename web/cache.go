package web

import (
	"cmp"
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"net/http"
	"strings"
)

// devVersion is the version of every app that aicoded dev runs.
const devVersion = "dev"

// newBoot returns a random value that names one start of the app.
func newBoot() string {
	b := make([]byte, 8)
	_, _ = rand.Read(b)
	return hex.EncodeToString(b)
}

// uncached forbids every cache to keep the answer and drops the caching headers a hook set.
func uncached(h http.Header) {
	h.Set("Cache-Control", "no-store")
	h.Del("ETag")
	h.Del("Last-Modified")
	h.Del("Expires")
}

// cacheable reports whether the answer with the headers h may keep the caching headers the app
// set: it answers a GET or HEAD of a public page that never learns who the visitor is, and sets no
// cookie.
func cacheable(h http.Header, r *Request) bool {
	return r.anonymous() && (r.Method == http.MethodGet || r.Method == http.MethodHead) && len(h.Values("Set-Cookie")) == 0
}

// cache settles the caching headers of a page once its hooks have run, and reports whether the
// browser already holds this page. The ETag also covers the release, whose assets the page names.
func (m *mux) cache(h http.Header, r *Request) (notModified bool) {
	value, control := h.Get("ETag"), h.Get("Cache-Control")
	if !cacheable(h, r) || value == "" && control == "" {
		uncached(h)
		return false
	}
	if value == "" {
		h.Del("ETag")
		return false
	}
	h.Set("Cache-Control", cmp.Or(control, "no-cache"))
	version := r.session.Version
	if version == devVersion {
		version = m.boot
	}
	sum := sha256.Sum256([]byte(version + "\x00" + value))
	etag := `W/"` + hex.EncodeToString(sum[:8]) + `"`
	h.Set("ETag", etag)
	return matches(r.Header.Values("If-None-Match"), etag)
}

// matches reports whether the If-None-Match headers name etag, by weak comparison.
func matches(ifNoneMatch []string, etag string) bool {
	etag = strings.TrimPrefix(etag, "W/")
	for _, v := range strings.Split(strings.Join(ifNoneMatch, ","), ",") {
		v = strings.TrimSpace(v)
		if v == "*" || strings.TrimPrefix(v, "W/") == etag {
			return true
		}
	}
	return false
}
