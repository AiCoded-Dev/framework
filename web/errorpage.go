package web

import (
	"bytes"
	"context"
	"errors"
	"io"
	"log/slog"
	"net/http"
	"path"
	"runtime/debug"
	"time"

	"aicoded.dev/framework/internal/errs"
	"aicoded.dev/framework/internal/redact"
)

// errorPageTime bounds the Data and the template of the app's error page together.
const errorPageTime = 2 * time.Second

var errErrorPage = errs.New("E-WEB-011", "the app's error page could not be shown",
	"make Data in errorpage/dataprovider.go return nil within 2 seconds, and keep what can fail out of errorpage/index.html")

// Failure is what an error page shows: the error that ended the request of a page.
type Failure struct {
	// Status is the answer's status, from 400 to 599.
	Status int
	// Title is the status in words, such as "Not Found", or "" for a status that has none.
	Title string
	// Message is the message of the [Error] that ended the request, or the framework's own. It is
	// "Something went wrong." for any other error, whose text only the log holds.
	Message string
	// Path is the path the request asked for, cleaned, so that it starts with exactly one "/".
	Path string
}

// ErrorPage is the code aicoded generate writes for the folder errorpage/. Apps do not implement it.
type ErrorPage interface{ NewState() ErrorState }

// ErrorState is the error page's part of one answer. Generated states embed Frame.
type ErrorState interface {
	// Data gets the request without its body and its form. Its viewer is that of the page that
	// failed: no one on a public page, and the signed-in one after a 403. With Write it has
	// 2 seconds, and an error, a panic or more time is E-WEB-011, with the built-in error page.
	Data(ctx context.Context, r *Request, f Failure) error
	Write(w io.Writer) error
}

// fail answers the request of a page that a check or a hook ended with err, as the function fail
// does, but on the app's error page when the app has one and it works.
func (m *mux) fail(w http.ResponseWriter, r *Request, err error) {
	if redirected(w, r.Request, err) {
		return
	}
	status, message := outcome(r.Context(), err)
	if m.errorPage == nil {
		builtinPage(w, status, message)
		return
	}
	body, ok := m.renderError(r, Failure{
		Status: status, Title: http.StatusText(status), Message: message, Path: path.Join("/", r.URL.Path),
	})
	if !ok {
		builtinPage(w, status, message)
		return
	}
	h := w.Header()
	setHeaders(h)
	uncached(h)
	varyEncoding(h)
	h.Set("Content-Type", "text/html; charset=utf-8")
	writeBody(w, r, status, body, true)
}

// rendered is the markup of an error page or, when reason is set, the log attributes that say why
// there is none.
type rendered struct {
	body   []byte
	reason []any
}

// renderError returns the app's error page for f, the failure of r. When it fails, it logs
// E-WEB-011, unless the visitor went away first.
func (m *mux) renderError(r *Request, f Failure) (body []byte, ok bool) {
	ctx, cancel := context.WithTimeout(r.Context(), errorPageTime)
	defer cancel()
	// A hook that outlives its time shares nothing with the server, which goes on with the request.
	hr := r.Clone(ctx)
	hr.Body, hr.ContentLength = http.NoBody, 0
	hr.Form, hr.PostForm, hr.MultipartForm = nil, nil, nil
	er := &Request{Request: hr, params: r.params, session: r.session, viewer: r.viewer, public: r.public}

	done := make(chan rendered, 1)
	go func() {
		defer func() {
			if v := recover(); v != nil {
				done <- rendered{reason: []any{"value", redact.ValueFor(ctx, v), "stack", string(debug.Stack())}}
			}
		}()
		s := m.errorPage.NewState()
		var b bytes.Buffer
		err := s.Data(ctx, er, f)
		if err == nil {
			err = s.Write(&b)
		}
		if err != nil {
			done <- rendered{reason: []any{"reason", redact.For(ctx, err)}}
			return
		}
		done <- rendered{body: b.Bytes()}
	}()

	var p rendered
	select {
	case p = <-done:
	case <-ctx.Done():
		p.reason = []any{"reason", redact.For(ctx, ctx.Err())}
	}
	if p.reason == nil {
		return p.body, true
	}
	if r.Context().Err() == nil {
		slog.ErrorContext(ctx, "error page failed", append([]any{"err", errErrorPage}, p.reason...)...)
	}
	return nil, false
}

// recoverPage, deferred, answers a panic of a page with 500 on the app's error page, and logs it.
func (m *mux) recoverPage(w http.ResponseWriter, r *Request) {
	v := recover()
	if v == nil {
		return
	}
	if err, ok := v.(error); ok && errors.Is(err, http.ErrAbortHandler) {
		panic(v)
	}
	slog.ErrorContext(r.Context(), "panic serving request", "value", redact.ValueFor(r.Context(), v), "stack", string(debug.Stack()))
	m.fail(w, r, errSomething)
}
