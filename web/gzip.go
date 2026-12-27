package web

import (
	"compress/gzip"
	"io"
	"net/http"
	"strconv"
	"strings"
	"sync"
)

// minGzip is the size in bytes of the smallest body that is compressed.
const minGzip = 1024

var gzipWriters = sync.Pool{New: func() any { return gzip.NewWriter(nil) }}

// writeBody writes body as the answer to r with status, compressed when compress is set, the client
// takes gzip, the body is large enough and gzipSafe allows it.
func writeBody(w http.ResponseWriter, r *Request, status int, body []byte, compress bool) {
	if !compress || len(body) < minGzip || !acceptsGzip(r.Request) || !gzipSafe(r) {
		w.WriteHeader(status)
		_, _ = w.Write(body)
		return
	}
	w.Header().Set("Content-Encoding", "gzip")
	w.WriteHeader(status)
	zw := gzipWriters.Get().(*gzip.Writer)
	zw.Reset(w)
	_, _ = zw.Write(body)
	_ = zw.Close()
	zw.Reset(io.Discard) // the pool must not keep w
	gzipWriters.Put(zw)
}

// gzipSafe reports whether the answer to r may be compressed: another site that could make the
// visitor's browser fetch it, and measure its length, would learn what the page says to this
// visitor. A public page that never learns who the visitor is, asked for without a cookie, says
// nothing of them; any other request must come from the app's own site or straight from the visitor.
func gzipSafe(r *Request) bool {
	if r.anonymous() && len(r.Header.Values("Cookie")) == 0 {
		return true
	}
	site := r.Header.Values("Sec-Fetch-Site")
	return len(site) == 1 && (site[0] == "same-origin" || site[0] == "none")
}

// varyEncoding adds Accept-Encoding to the Vary headers of h, unless they name it or are "*".
func varyEncoding(h http.Header) {
	for _, v := range strings.Split(strings.Join(h.Values("Vary"), ","), ",") {
		if v = strings.TrimSpace(v); v == "*" || strings.EqualFold(v, "Accept-Encoding") {
			return
		}
	}
	h.Add("Vary", "Accept-Encoding")
}

func acceptsGzip(r *http.Request) bool {
	for _, part := range strings.Split(strings.Join(r.Header.Values("Accept-Encoding"), ","), ",") {
		enc, params, _ := strings.Cut(part, ";")
		if !strings.EqualFold(strings.TrimSpace(enc), "gzip") {
			continue
		}
		q, weighted := strings.CutPrefix(strings.ToLower(strings.TrimSpace(params)), "q=")
		if !weighted {
			return true
		}
		v, err := strconv.ParseFloat(q, 64)
		return err == nil && v > 0
	}
	return false
}
