package web

import (
	"net/http"
	"strconv"
	"time"

	"aicoded.dev/framework/internal/identity"
	"aicoded.dev/framework/internal/runner"
	"aicoded.dev/framework/runnerproto"
)

// Request is a request as the hooks of a page see it.
type Request struct {
	*http.Request
	params  map[string]string
	session *runner.Session
	kind    pathKind
	// viewer is signed in only on an employees' path, visitor only on a visitors' or optional one.
	viewer  identity.Identity
	visitor identity.Visitor
	token   string
}

// with returns a request like r, with the same identity, for the hooks that get hr.
func (r *Request) with(hr *http.Request) *Request {
	return &Request{Request: hr, params: r.params, session: r.session, kind: r.kind, viewer: r.viewer, visitor: r.visitor}
}

// signedIn returns the id of the visitor or the viewer the request is served to, "" for no one, and
// the label of the form tokens bound to it.
func (r *Request) signedIn() (label csrfLabel, id string) {
	if r.visitor.Authenticated() {
		return visitorForms, r.visitor.ID
	}
	return viewerForms, r.viewer.Subject
}

// needsMark reports whether a form post or a live connection needs the runner's same-origin mark.
func (r *Request) needsMark() bool { return r.kind != kindEmployees }

// needsFormToken reports whether a posted form must carry the token of whoever is signed in.
func (r *Request) needsFormToken() bool {
	return r.kind == kindEmployees || r.kind == kindVisitors || r.visitor.Authenticated()
}

// anonymous reports whether the answer is the same for everyone, so that it may keep its caching
// headers and be compressed when no cookie came with the request.
func (r *Request) anonymous() bool { return r.kind == kindPublic }

// unmarked reports whether the request needs the runner's same-origin mark and has none.
func (r *Request) unmarked() bool {
	return r.needsMark() && r.Header.Get(runnerproto.SameOriginHeader) != runnerproto.SameOriginValue
}

// URLParam returns the part of the URL that the folder s_name or n_name matched, or "".
func (r *Request) URLParam(name string) string { return r.params[name] }

// URLParamInt returns the number the folder n_name matched. It returns 0 when the path has no
// such parameter or its value is not a number.
func (r *Request) URLParamInt(name string) int64 {
	n, err := strconv.ParseInt(r.params[name], 10, 64)
	if err != nil {
		return 0
	}
	return n
}

// CSRFToken returns the token the forms on this page carry, bound to the signed-in viewer or
// visitor, or "" when no one is signed in. Generated code writes it.
//
// Generated code only.
func (r *Request) CSRFToken() string {
	label, id := r.signedIn()
	if id == "" {
		return ""
	}
	if r.token == "" {
		r.token = mintCSRF(r.session.CSRFKey, label, r.session.App, id, time.Now())
	}
	return r.token
}

// ResponseWriter lets hooks set response headers; the framework writes the page. Set a cookie
// with w.Header().Add("Set-Cookie", c.String()). On a live connection, Data gets a
// ResponseWriter whose headers are never sent.
type ResponseWriter interface {
	Header() http.Header
}

type headerWriter struct{ h http.Header }

func (w headerWriter) Header() http.Header { return w.h }
