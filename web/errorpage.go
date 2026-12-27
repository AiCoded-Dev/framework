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
	"sync"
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
	// Path is the path the request asked for, decoded and cleaned, so that it starts with exactly
	// one "/". It is text to show: a link made of it leads elsewhere on the site when the path held
	// an escaped ?, # or %.
	Path string
}

// ErrorPage is the code aicoded generate writes for the folder errorpage/. Apps do not implement it.
type ErrorPage interface{ NewState() ErrorState }

// ErrorState is the error page's part of one answer. Generated states embed Frame.
type ErrorState interface {
	// Data gets the request without its body and its form. There is no viewer on a public or
	// visitors' page and on a path that matches no page, even for an employee who is signed in; on an
	// employees' page it is the signed-in one, also after a 403. A signed-in visitor is there only
	// where the page itself would see one. With Write it has 2 seconds, and an error, a panic or
	// more time is E-WEB-011, with the built-in error page.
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

// renderError returns the app's error page for f, the failure of r. When it fails, it logs
// E-WEB-011 once, unless it failed only because the visitor went away.
func (m *mux) renderError(r *Request, f Failure) (body []byte, ok bool) {
	visitor := r.Context()
	ctx, cancel := context.WithTimeout(visitor, errorPageTime)
	defer cancel()
	// A hook that outlives its time shares nothing with the server, which goes on with the request.
	hr := r.Clone(ctx)
	hr.Body, hr.ContentLength = http.NoBody, 0
	hr.Form, hr.PostForm, hr.MultipartForm = nil, nil, nil
	er := r.with(hr)

	var once sync.Once
	failed := func(reason ...any) {
		once.Do(func() { slog.ErrorContext(ctx, "error page failed", append([]any{"err", errErrorPage}, reason...)...) })
	}
	endedWith := func(err error) {
		if visitor.Err() == nil || !errors.Is(err, context.Canceled) {
			failed("reason", redact.For(ctx, err))
		}
	}
	type rendered struct {
		body []byte
		ok   bool
	}
	done := make(chan rendered, 1)
	go func() {
		defer func() {
			if v := recover(); v != nil {
				failed("value", redact.ValueFor(ctx, v), "stack", string(debug.Stack()))
				done <- rendered{}
			}
		}()
		s := m.errorPage.NewState()
		var b bytes.Buffer
		err := s.Data(ctx, er, f)
		if err == nil {
			err = s.Write(&b)
		}
		if err != nil {
			endedWith(err)
		}
		done <- rendered{b.Bytes(), err == nil}
	}()
	select {
	case p := <-done:
		return p.body, p.ok
	case <-ctx.Done():
		endedWith(ctx.Err())
		return nil, false
	}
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
