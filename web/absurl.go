package web

import (
	"regexp"

	"aicoded.dev/framework/internal/errs"
)

var (
	absHost = regexp.MustCompile(`^[A-Za-z0-9.-]+(:[0-9]{1,5})?$`)

	errAbsPath = errs.New("E-WEB-012", "web.AbsURL got a path that is not a path on this site",
		`pass a path that starts with a single "/" and has no "\", control character or "%" that is not an escape, such as "/en/parishes"`)
	errAbsHost = errs.New("E-WEB-012", "web.AbsURL got a request whose host is not a host name",
		"call web.AbsURL with the request of a hook, which the runner or aicoded dev forwarded")
)

// AbsURL returns the absolute address of path on the host the request came to, such as
// https://ptdados.casa/en/parishes. path starts with one "/".
//
// The scheme is https, or http when the request's X-Forwarded-Proto is exactly "http", as under
// aicoded dev. A path that web.Redirect refuses, such as one that does not start with one "/" or
// holds a "\" or a control character, and a request whose host is not a host name with an optional
// port, are E-WEB-012.
func AbsURL(r *Request, path string) (string, error) {
	if !localPath(path) {
		return "", errAbsPath
	}
	if !absHost.MatchString(r.Host) {
		return "", errAbsHost
	}
	return scheme(r) + "://" + r.Host + path, nil
}

// scheme returns the scheme of the addresses web.AbsURL writes for r.
func scheme(r *Request) string {
	if r.Header.Get("X-Forwarded-Proto") == "http" {
		return "http"
	}
	return "https"
}
