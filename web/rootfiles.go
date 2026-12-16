package web

import (
	"net/http"
	"strconv"
	"strings"
)

// rootDir is the folder of the assets that holds the files served at the site's root.
const rootDir = "root/"

// rootTypes holds the paths served from rootDir, each with its content type. The manifest package
// calls the same paths assets.
var rootTypes = map[string]string{
	"/robots.txt":  "text/plain; charset=utf-8",
	"/favicon.ico": "image/x-icon",
}

// serveRoot answers a GET or HEAD of /robots.txt or /favicon.ico with the app's own file, whoever
// asks, and reports whether it did. Without that file the path is a page's.
func (m *mux) serveRoot(w http.ResponseWriter, r *http.Request) bool {
	contentType := rootTypes[r.URL.Path]
	if contentType == "" || r.Method != http.MethodGet && r.Method != http.MethodHead {
		return false
	}
	f := m.assets.load(rootDir + strings.TrimPrefix(r.URL.Path, "/"))
	if f == nil {
		return false
	}
	h := w.Header()
	h.Set("Cache-Control", "no-cache")
	h.Set("ETag", f.etag)
	if matches(r.Header.Values("If-None-Match"), f.etag) {
		w.WriteHeader(http.StatusNotModified)
		return true
	}
	h.Set("Content-Type", contentType)
	h.Set("Content-Length", strconv.Itoa(len(f.data)))
	w.WriteHeader(http.StatusOK)
	if r.Method == http.MethodGet {
		_, _ = w.Write(f.data)
	}
	return true
}
