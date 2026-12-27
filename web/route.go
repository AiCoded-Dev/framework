package web

import (
	"context"
	"fmt"
	"io"
	"reflect"
	"slices"

	"aicoded.dev/framework/internal/errs"
)

// Access is a route's <ssr:access> rule. With Roles the viewer needs one of them; the role "*"
// admits every viewer the company login lets into the app.
type Access struct {
	Roles []string
	// Public is role="public": the route is open to anyone on the internet.
	Public bool
	// Visitor is role="visitor": the route is only for visitors signed in through visitor login,
	// and with VisitorRoles for those who have one of these visitor roles. VisitorRoles without
	// Visitor makes the route an employees' one that admits no one.
	Visitor      bool
	VisitorRoles []string
	// VisitorOptional is visitor="optional" on a public page: it learns who the visitor is when one
	// is signed in.
	VisitorOptional bool
}

func (a Access) ruled() bool {
	return len(a.Roles) > 0 || a.Public || a.Visitor || len(a.VisitorRoles) > 0
}

// allows reports whether the rule admits whoever r is served to. A Visitor rule admits no one on an
// employees' path, whose requests have no visitor.
func (a Access) allows(r *Request) bool {
	switch {
	case a.Visitor:
		return r.visitor.Authenticated() &&
			(len(a.VisitorRoles) == 0 || slices.ContainsFunc(a.VisitorRoles, r.visitor.HasRole))
	case len(a.VisitorRoles) > 0:
		return false
	case len(a.Roles) > 0:
		return slices.ContainsFunc(a.Roles, func(role string) bool { return role == "*" || r.viewer.HasRole(role) })
	}
	return a.Public
}

// pathKind says whom the pages of a path are for, and so whose identity a request to it carries.
type pathKind int

const (
	// kindEmployees is a path for viewers signed in through the company login.
	kindEmployees pathKind = iota
	// kindVisitors is a path for visitors signed in through visitor login.
	kindVisitors
	// kindOptional is a path open to anyone, whose page learns who a signed-in visitor is.
	kindOptional
	// kindPublic is a path served as no one: a public page, the sitemap or no page at all.
	kindPublic
)

// kindOf returns the kind of a path with the routes on it.
func kindOf(routes []Route) pathKind {
	kind := kindEmployees
	if len(routes) > 0 {
		switch a := routes[len(routes)-1].Access(); {
		case a.Public && a.VisitorOptional:
			kind = kindOptional
		case a.Public:
			kind = kindPublic
		}
	}
	for _, rt := range routes {
		a := rt.Access()
		if len(a.Roles) > 0 || len(a.VisitorRoles) > 0 && !a.Visitor {
			return kindEmployees
		}
		if a.Visitor {
			kind = kindVisitors
		}
	}
	return kind
}

// Route is the code aicoded generate writes for one folder under pages/. Apps do not implement it.
type Route interface {
	// Access returns the route's own <ssr:access> rule; the zero Access means it has none.
	Access() Access
	// Layout reports whether the route's template has <ssr:content/>, so that the routes below
	// it render inside it. A route with routes below it that is not a layout is a gate: its
	// access rule and Guard apply to every route below it, and it renders only as its own page.
	Layout() bool
	// NewState returns the route's part of one request.
	NewState() RouteState
}

// RouteState is one route's part of a request. The framework calls Guard for every route on
// the path, root first, and then InitForms, SubmitForm, Data and Write for the routes that
// render the page: the layouts on the path and the page itself. Generated states embed Frame.
type RouteState interface {
	Guard(ctx context.Context, r *Request) error
	InitForms(ctx context.Context, r *Request, w ResponseWriter) error
	// SubmitForm validates and processes the posted form id if this route renders it, and
	// reports whether it does.
	SubmitForm(ctx context.Context, r *Request, w ResponseWriter, id string) (bool, error)
	Data(ctx context.Context, r *Request, w ResponseWriter) error
	DefaultRoute(ctx context.Context, r *Request) (string, error)
	Write(w io.Writer) error
	frame() *Frame
}

// CheckNoGuard panics with E-WEB-007 when dp, the data provider of the route at path, has a
// method named Guard, of any signature, its own or one from an embedded type, while the
// route's <ssr:access> has no guard="true", so the framework would never call it. Generated
// NewRoute calls it; apps do not.
//
// Generated code only.
func CheckNoGuard(dp any, path string) {
	t := reflect.TypeOf(dp)
	if t == nil {
		return
	}
	_, own := t.MethodByName("Guard")
	_, onPointer := reflect.PointerTo(t).MethodByName("Guard")
	if own || onPointer {
		panic(errs.New("E-WEB-007",
			fmt.Sprintf(`%T of %s has a Guard method, but the route has no <ssr:access> with guard="true", so Guard is never called`, dp, path),
			`add guard="true" to this route's <ssr:access>, or remove the Guard method`))
	}
}

// Frame joins a route's state to the route rendered inside it. Generated states embed it.
type Frame struct {
	child  RouteState
	assets []string
}

func (f *Frame) frame() *Frame { return f }

// SetAssets sets the tags <ssr:assets/> writes for this route.
func (f *Frame) SetAssets(tags []string) { f.assets = tags }

// WriteChild writes the route below this one, where <ssr:content/> stands.
func (f *Frame) WriteChild(w io.Writer) error {
	if f.child == nil {
		return nil
	}
	return f.child.Write(w)
}

// WriteAssets writes the asset tags of this route and of every route below it, each once.
func (f *Frame) WriteAssets(w io.Writer) error {
	seen := map[string]bool{}
	for fr := f; fr != nil; {
		for _, tag := range fr.assets {
			if seen[tag] {
				continue
			}
			seen[tag] = true
			if _, err := io.WriteString(w, tag); err != nil {
				return err
			}
		}
		if fr.child == nil {
			break
		}
		fr = fr.child.frame()
	}
	return nil
}
