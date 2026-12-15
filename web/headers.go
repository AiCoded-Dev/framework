package web

import "net/http"

const csp = "default-src 'self'; script-src 'self'; style-src 'self'; img-src 'self' data:; font-src 'self'; " +
	"connect-src 'self'; object-src 'none'; base-uri 'none'; frame-ancestors 'none'; form-action 'self'"

// setHeaders sets the security headers every response carries, replacing any a hook set, and drops
// a hook's Content-Encoding and Content-Length, which say nothing true of what the framework writes.
func setHeaders(h http.Header) {
	h.Del("Content-Encoding")
	h.Del("Content-Length")
	h.Set("Content-Security-Policy", csp)
	h.Set("X-Content-Type-Options", "nosniff")
	h.Set("Referrer-Policy", "same-origin")
	h.Set("Cross-Origin-Opener-Policy", "same-origin")
	h.Set("Cross-Origin-Resource-Policy", "same-origin")
}
