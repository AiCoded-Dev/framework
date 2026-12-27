package lint

import (
	"go/ast"
	"go/constant"
	"go/token"
	"go/types"
	"slices"
	"strings"

	"golang.org/x/tools/go/analysis"
	"golang.org/x/tools/go/types/typeutil"
)

// identityPkg is the package of the types that auth.Viewer and auth.Visitor return.
const identityPkg = Framework + "/internal/identity"

// usedFix is the fix of E-LINT-014 for any use but a comparison.
const usedFix = "return before using viewer.Subject or viewer.Name when the viewer is not signed in: if !viewer.Authenticated() { return an error (web.Forbidden()) } earlier in the same function; the same for visitor.ID and visitor.Name"

// personField is a field of the viewer or the visitor that app code uses only after a check.
type personField struct {
	label string // what messages call it
	code  string // the rule its use without the check breaks
	check string // what must be true of the person: a method with its (), or a field
	shown bool   // whether apps show it, so that only comparisons and arguments of calls are read
}

// personFields are the fields that ownerChecks reads, by type and name.
var personFields = map[string]personField{
	"Identity.Subject": {label: "the viewer's Subject", code: "E-LINT-014", check: "Authenticated()"},
	"Identity.Name":    {label: "the viewer's Name", code: "E-LINT-014", check: "Authenticated()", shown: true},
	"Visitor.ID":       {label: "the visitor's ID", code: "E-LINT-014", check: "Authenticated()"},
	"Visitor.Name":     {label: "the visitor's Name", code: "E-LINT-014", check: "Authenticated()", shown: true},
	"Visitor.Email":    {label: "the visitor's Email", code: "E-LINT-016", check: "EmailVerified", shown: true},
}

// message returns the message for f used, as the verb how says, before its check.
func (f personField) message(how string) string {
	return f.label + " is " + how + " before " + f.check + " is checked"
}

// ownerChecks reports, with E-LINT-014, every comparison of the Subject or the Name of X, a value of
// the type auth.Viewer returns, or of the ID or the Name of X, a value of the type auth.Visitor
// returns, all empty for a person who is not signed in, with a value that is not a constant: with
// == or !=, in a switch, or with strings.EqualFold or strings.Compare, also through a conversion or
// strings.ToLower, ToUpper or TrimSpace. A comparison passes only where X.Authenticated() is true,
// on the same X:
//   - a test for the owner, == or EqualFold, in an && chain that also holds X.Authenticated(), or
//     in the body of an if whose condition is such a chain;
//   - a test for anyone else, !=, after !X.Authenticated() in an || chain;
//   - in the else of an if whose condition is an || chain with !X.Authenticated(), or after a case
//     of a switch without a tag whose expression is such a chain;
//   - after an if statement, in an enclosing block, whose condition is an || chain with
//     !X.Authenticated() and whose body ends in return or panic.
//
// strings.Compare(a, b) == 0 counts as a == b, and strings.Compare(a, b) != 0 as a != b. A !
// between the comparison and the && or || chain turns one test into the other; any other
// expression between them, such as == false or a call, leaves only the last two ways, as does
// any other use of strings.Compare.
//
// It also reports every other use of the value of a Subject or an ID: as an argument of a call,
// such as a query or a helper of the app, on the right of an assignment, in a composite literal, in
// a return, or anywhere else but a comparison with a constant, an argument of len and the left of
// =. Such a use passes only after the if statement that returns or panics, in its else or after
// its case, as above, and, in an else or a case, only when it is not assigned to a variable
// declared outside them; after the if statement, only when it is not assigned to a variable
// declared outside the function that holds the if statement. A Subject or an ID that a function
// returns, X reassigned after the check, and a test turned around by statements, are not read.
//
// Of a Name, which apps show, it reports besides its comparisons only its use as an argument of a
// call, such as a query or a helper of the app, other than of a function in nameShown; a Name
// copied to a variable first is not read.
//
// With E-LINT-016 it reports the same uses of the Email of a visitor X as of a Name, with
// X.EmailVerified in the place of X.Authenticated(). A call that also gets X.EmailVerified as an
// argument may take the Email.
func (a *app) ownerChecks(p *analysis.Pass) {
	for _, f := range p.Files {
		ast.PreorderStack(f, nil, func(n ast.Node, stack []ast.Node) bool {
			e, ok := n.(ast.Expr)
			if !ok {
				return true
			}
			for _, c := range subjectsCompared(p, e, stack) {
				if ok, _ := checked(p, c, e, stack); !ok {
					diagnose(p, e.Pos(), c.code, c.message("compared"))
					break
				}
			}
			if s := usedSubject(p, e, stack); s != nil {
				if ok, region := checked(p, comparison{subject: *s}, e, stack); !ok || escapes(p, stack, region) {
					if s.code == "E-LINT-014" {
						diagnoseFix(p, e.Pos(), s.code, s.message("used"), usedFix)
					} else {
						diagnose(p, e.Pos(), s.code, s.message("used"))
					}
				}
			}
			return true
		})
	}
}

// usedSubject returns the subject that e, below the nodes of stack, is, when it is used for its
// value, also inside a conversion or a call of strings.ToLower, ToUpper or TrimSpace:
// other than as an operand of == or !=, an argument of strings.EqualFold or strings.Compare, the
// tag or a case of a switch, which subjectsCompared reads or which compare with a constant, an
// argument of len, or the left of =. A field that apps show counts only as an argument of a call of
// a function that is not in nameShown, and the Email not when EmailVerified of the same visitor is
// an argument too. It returns nil otherwise.
func usedSubject(p *analysis.Pass, e ast.Expr, stack []ast.Node) *subject {
	sel, ok := e.(*ast.SelectorExpr)
	if !ok {
		return nil
	}
	s := subjectOf(p, sel)
	if s == nil {
		return nil
	}
	top := ast.Node(sel)
	i := len(stack) - 1
	for ; i >= 0; i-- {
		if _, ok := stack[i].(*ast.ParenExpr); ok {
			top = stack[i]
			continue
		}
		if call, ok := stack[i].(*ast.CallExpr); ok && len(call.Args) == 1 && call.Args[0] == top && subjectOf(p, call) != nil {
			top = stack[i]
			continue
		}
		break
	}
	if i < 0 {
		if s.shown {
			return nil
		}
		return s
	}
	if s.shown {
		call, ok := stack[i].(*ast.CallExpr)
		if !ok || !slices.Contains(call.Args, top.(ast.Expr)) || nameShown[funcName(p, call)] ||
			s.check == "EmailVerified" && slices.ContainsFunc(call.Args, isCheck(p, *s)) {
			return nil
		}
	}
	switch n := stack[i].(type) {
	case *ast.BinaryExpr:
		if n.Op == token.EQL || n.Op == token.NEQ {
			return nil
		}
	case *ast.CallExpr:
		if name := funcName(p, n); name == "strings.EqualFold" || name == "strings.Compare" {
			return nil
		}
		if id, ok := ast.Unparen(n.Fun).(*ast.Ident); ok && p.TypesInfo.Uses[id] == types.Universe.Lookup("len") {
			return nil
		}
	case *ast.SwitchStmt:
		if n.Tag == top {
			return nil
		}
	case *ast.CaseClause:
		if slices.Contains(n.List, top.(ast.Expr)) {
			return nil
		}
	case *ast.AssignStmt:
		if n.Tok == token.ASSIGN && top == sel && slices.Contains(n.Lhs, ast.Expr(sel)) {
			return nil
		}
	}
	return s
}

// nameShown are the functions that show a Name or an Email, which E-LINT-014 and E-LINT-016 let
// take it.
var nameShown = map[string]bool{
	"fmt.Sprint": true, "fmt.Sprintf": true, "fmt.Sprintln": true,
	"fmt.Fprint": true, "fmt.Fprintf": true, "fmt.Fprintln": true,
	"fmt.Print": true, "fmt.Printf": true, "fmt.Println": true,
	"strings.ToUpper": true, "strings.ToLower": true, "strings.TrimSpace": true, "strings.Title": true,
	Framework + "/web.EscapeHTML": true,
}

// escapes reports whether the innermost statement of stack assigns a value to, or sends it on,
// something that is not a variable declared in region, or a field or element of one, or what it
// points to: a variable declared outside region, or a part of one, or a channel. A nil region holds
// nothing.
func escapes(p *analysis.Pass, stack []ast.Node, region ast.Node) bool {
	for i := len(stack) - 1; i >= 0; i-- {
		switch s := stack[i].(type) {
		case *ast.AssignStmt:
			return slices.ContainsFunc(s.Lhs, func(l ast.Expr) bool { return !declaredIn(p, l, region) })
		case *ast.SendStmt:
			return true
		case ast.Stmt:
			return false
		}
	}
	return false
}

// declaredIn reports whether e is _, or a variable declared in region, or a field or element of
// one, or what it points to.
func declaredIn(p *analysis.Pass, e ast.Expr, region ast.Node) bool {
	for {
		switch x := ast.Unparen(e).(type) {
		case *ast.SelectorExpr:
			e = x.X
			continue
		case *ast.IndexExpr:
			e = x.X
			continue
		case *ast.IndexListExpr:
			e = x.X
			continue
		case *ast.StarExpr:
			e = x.X
			continue
		}
		break
	}
	id, ok := ast.Unparen(e).(*ast.Ident)
	if !ok {
		return false
	}
	if id.Name == "_" {
		return true
	}
	obj := p.TypesInfo.ObjectOf(id)
	return obj != nil && region != nil && region.Pos() <= obj.Pos() && obj.Pos() < region.End()
}

// subject is a field of personFields read from x.
type subject struct {
	personField
	x ast.Expr
}

// comparison is a subject compared by an expression.
type comparison struct {
	subject
	// owner is true for a test for the owner, == or EqualFold, and false for a test for anyone
	// else, !=.
	owner bool
	// polar is false for a comparison that is neither test, such as strings.Compare(a, b) < 0.
	polar bool
}

// subjectsCompared returns each subject that e, below the nodes of stack, compares
// with a value that is not a constant: as an operand of == or != or an argument of
// strings.EqualFold or strings.Compare, as the tag of a switch with a case that is not a
// constant, or as a case of a switch whose tag is not a constant.
func subjectsCompared(p *analysis.Pass, e ast.Expr, stack []ast.Node) []comparison {
	switch e := e.(type) {
	case *ast.BinaryExpr:
		if call := compareWithZero(p, e); call != nil {
			return pairSubjects(p, call.Args[0], call.Args[1], e.Op == token.EQL, true)
		}
		if e.Op == token.EQL || e.Op == token.NEQ {
			return pairSubjects(p, e.X, e.Y, e.Op == token.EQL, true)
		}
	case *ast.CallExpr:
		switch funcName(p, e) {
		case "strings.EqualFold":
			return pairSubjects(p, e.Args[0], e.Args[1], true, true)
		case "strings.Compare":
			if b, ok := aboveParens(stack).(*ast.BinaryExpr); ok && compareWithZero(p, b) == e {
				return nil
			}
			return pairSubjects(p, e.Args[0], e.Args[1], false, false)
		}
	}
	s := subjectOf(p, e)
	if s == nil || len(stack) == 0 {
		return nil
	}
	if sw, ok := stack[len(stack)-1].(*ast.SwitchStmt); ok && sw.Tag == e {
		for _, c := range sw.Body.List {
			if slices.ContainsFunc(c.(*ast.CaseClause).List, func(e ast.Expr) bool { return !isConstant(p, e) }) {
				return []comparison{{subject: *s, owner: true, polar: true}}
			}
		}
	}
	if len(stack) >= 3 {
		c, isCase := stack[len(stack)-1].(*ast.CaseClause)
		sw, isSwitch := stack[len(stack)-3].(*ast.SwitchStmt)
		if isCase && isSwitch && sw.Tag != nil && !isConstant(p, sw.Tag) && slices.Contains(c.List, e) {
			return []comparison{{subject: *s, owner: true, polar: true}}
		}
	}
	return nil
}

// funcName returns the full name of the function that call calls, or "".
func funcName(p *analysis.Pass, call *ast.CallExpr) string {
	if fn, ok := typeutil.Callee(p.TypesInfo, call).(*types.Func); ok {
		return fn.FullName()
	}
	return ""
}

// aboveParens returns the last node of stack that is not a parenthesis, or nil.
func aboveParens(stack []ast.Node) ast.Node {
	for i := len(stack) - 1; i >= 0; i-- {
		if _, ok := stack[i].(*ast.ParenExpr); !ok {
			return stack[i]
		}
	}
	return nil
}

// compareWithZero returns the call of strings.Compare that b, an == or != with the constant 0,
// tests, or nil.
func compareWithZero(p *analysis.Pass, b *ast.BinaryExpr) *ast.CallExpr {
	if b.Op != token.EQL && b.Op != token.NEQ {
		return nil
	}
	for _, pair := range [][2]ast.Expr{{b.X, b.Y}, {b.Y, b.X}} {
		call, ok := ast.Unparen(pair[0]).(*ast.CallExpr)
		v := p.TypesInfo.Types[pair[1]].Value
		if ok && funcName(p, call) == "strings.Compare" && v != nil && v.Kind() == constant.Int && constant.Sign(v) == 0 {
			return call
		}
	}
	return nil
}

// pairSubjects returns the comparisons of l with r, one for each that is a subject while the other
// is not a constant.
func pairSubjects(p *analysis.Pass, l, r ast.Expr, owner, polar bool) []comparison {
	var out []comparison
	if s := subjectOf(p, l); s != nil && !isConstant(p, r) {
		out = append(out, comparison{subject: *s, owner: owner, polar: polar})
	}
	if s := subjectOf(p, r); s != nil && !isConstant(p, l) {
		out = append(out, comparison{subject: *s, owner: owner, polar: polar})
	}
	return out
}

// subjectOf returns the subject that e is, also inside a conversion or a call of strings.ToLower,
// ToUpper or TrimSpace, and nil otherwise.
func subjectOf(p *analysis.Pass, e ast.Expr) *subject {
	switch e := ast.Unparen(e).(type) {
	case *ast.CallExpr:
		if len(e.Args) != 1 {
			return nil
		}
		switch {
		case p.TypesInfo.Types[e.Fun].IsType(),
			slices.Contains([]string{"strings.ToLower", "strings.ToUpper", "strings.TrimSpace"}, funcName(p, e)):
			return subjectOf(p, e.Args[0])
		}
	case *ast.SelectorExpr:
		if s := p.TypesInfo.Selections[e]; s != nil && s.Kind() == types.FieldVal && inIdentity(s.Obj()) {
			if f, ok := personFields[owningType(s.Obj())+"."+s.Obj().Name()]; ok {
				return &subject{f, e.X}
			}
		}
	}
	return nil
}

// owningType returns the name of the struct type of the package of field that declares it, or "".
func owningType(field types.Object) string {
	scope := field.Pkg().Scope()
	for _, name := range scope.Names() {
		st, ok := scope.Lookup(name).Type().Underlying().(*types.Struct)
		if !ok {
			continue
		}
		for f := range st.Fields() {
			if f == field {
				return name
			}
		}
	}
	return ""
}

// isConstant reports whether e has a constant value.
func isConstant(p *analysis.Pass, e ast.Expr) bool {
	return p.TypesInfo.Types[e].Value != nil
}

// inIdentity reports whether obj belongs to identityPkg.
func inIdentity(obj types.Object) bool {
	return obj.Pkg() != nil && obj.Pkg().Path() == identityPkg
}

// checked reports whether c, made at at below the nodes of stack, runs only where the check of c is
// true, with the result the chain around it expects: a test for the owner under the check &&, a
// test for anyone else under !check ||. Only !, && and
// || and parentheses keep the test known on the way up to such a chain. It also returns the
// region the check covers: the body of the if or the else, the case, or the body of the function
// that holds a check that returns or panics; nil for a check in the same expression.
func checked(p *analysis.Pass, c comparison, at ast.Expr, stack []ast.Node) (bool, ast.Node) {
	owner, polar := c.owner, c.polar
	child := ast.Node(at)
	for i := len(stack) - 1; i >= 0; i-- {
		switch s := stack[i].(type) {
		case *ast.ParenExpr:
		case *ast.UnaryExpr:
			if s.Op == token.NOT {
				owner = !owner
			} else {
				polar = false
			}
		case *ast.BinaryExpr:
			if polar && owner && s.Op == token.LAND && slices.ContainsFunc(chain(other(s, child), token.LAND), isCheck(p, c.subject)) ||
				polar && !owner && s.Op == token.LOR && child == s.Y && slices.ContainsFunc(chain(s.X, token.LOR), isNotCheck(p, c.subject)) {
				return true, nil
			}
			if s.Op != token.LAND && s.Op != token.LOR {
				polar = false
			}
		case ast.Expr:
			polar = false
		case *ast.IfStmt:
			if polar && owner && child == s.Body && slices.ContainsFunc(chain(s.Cond, token.LAND), isCheck(p, c.subject)) ||
				child == s.Else && slices.ContainsFunc(chain(s.Cond, token.LOR), isNotCheck(p, c.subject)) {
				return true, child
			}
		case *ast.CaseClause:
			if i >= 2 && afterNotCheck(p, c.subject, stack[i-2], s, child) {
				return true, s
			}
			if slices.ContainsFunc(before(s.Body, child), isGuard(p, c.subject)) {
				return true, function(stack[:i])
			}
		case *ast.BlockStmt:
			if slices.ContainsFunc(before(s.List, child), isGuard(p, c.subject)) {
				return true, function(stack[:i])
			}
		case *ast.CommClause:
			if slices.ContainsFunc(before(s.Body, child), isGuard(p, c.subject)) {
				return true, function(stack[:i])
			}
		}
		child = stack[i]
	}
	return false, nil
}

// function returns the innermost function declaration or literal of stack, or nil.
func function(stack []ast.Node) ast.Node {
	for i := len(stack) - 1; i >= 0; i-- {
		switch stack[i].(type) {
		case *ast.FuncDecl, *ast.FuncLit:
			return stack[i]
		}
	}
	return nil
}

// other returns the operand of b that is not child.
func other(b *ast.BinaryExpr, child ast.Node) ast.Expr {
	if child == b.X {
		return b.Y
	}
	return b.X
}

// afterNotCheck reports whether child, in clause c of sw, runs only after a case expression of
// sw that is an || chain with the check of sub negated was false: sw has no tag, and that expression
// comes before child in the list of c, or belongs to an earlier clause that does not fall
// through, or to any other clause when c is the default.
func afterNotCheck(p *analysis.Pass, sub subject, sw ast.Node, c *ast.CaseClause, child ast.Node) bool {
	s, ok := sw.(*ast.SwitchStmt)
	if !ok || s.Tag != nil {
		return false
	}
	negated := func(e ast.Expr) bool { return slices.ContainsFunc(chain(e, token.LOR), isNotCheck(p, sub)) }
	if i := slices.IndexFunc(c.List, func(e ast.Expr) bool { return e == child }); i > 0 && slices.ContainsFunc(c.List[:i], negated) {
		return true
	}
	for _, st := range s.Body.List {
		d := st.(*ast.CaseClause)
		if d == c {
			if c.List != nil {
				return false
			}
			continue
		}
		if slices.ContainsFunc(d.List, negated) && !fallsThrough(d) {
			return true
		}
	}
	return false
}

// fallsThrough reports whether the body of c ends in fallthrough.
func fallsThrough(c *ast.CaseClause) bool {
	if len(c.Body) == 0 {
		return false
	}
	b, ok := c.Body[len(c.Body)-1].(*ast.BranchStmt)
	return ok && b.Tok == token.FALLTHROUGH
}

// before returns the statements of list before child, or none when child is not in list.
func before(list []ast.Stmt, child ast.Node) []ast.Stmt {
	i := slices.IndexFunc(list, func(s ast.Stmt) bool { return s == child })
	if i < 0 {
		return nil
	}
	return list[:i]
}

// chain returns the operands of e, an op chain, and e itself when it is not one.
func chain(e ast.Expr, op token.Token) []ast.Expr {
	if b, ok := ast.Unparen(e).(*ast.BinaryExpr); ok && b.Op == op {
		return append(chain(b.X, op), chain(b.Y, op)...)
	}
	return []ast.Expr{e}
}

// isGuard returns whether a statement is an if whose condition is an || chain with the
// check of sub negated and whose body ends in return or panic.
func isGuard(p *analysis.Pass, sub subject) func(ast.Stmt) bool {
	return func(st ast.Stmt) bool {
		s, ok := st.(*ast.IfStmt)
		if !ok || !slices.ContainsFunc(chain(s.Cond, token.LOR), isNotCheck(p, sub)) || len(s.Body.List) == 0 {
			return false
		}
		switch last := s.Body.List[len(s.Body.List)-1].(type) {
		case *ast.ReturnStmt:
			return true
		case *ast.ExprStmt:
			call, ok := ast.Unparen(last.X).(*ast.CallExpr)
			if !ok {
				return false
			}
			id, ok := ast.Unparen(call.Fun).(*ast.Ident)
			return ok && p.TypesInfo.Uses[id] == types.Universe.Lookup("panic")
		}
		return false
	}
}

// isNotCheck returns whether an expression is the check of s negated.
func isNotCheck(p *analysis.Pass, s subject) func(ast.Expr) bool {
	return func(e ast.Expr) bool {
		u, ok := ast.Unparen(e).(*ast.UnaryExpr)
		return ok && u.Op == token.NOT && isCheck(p, s)(u.X)
	}
}

// isCheck returns whether an expression is the check of s on s.x.
func isCheck(p *analysis.Pass, s subject) func(ast.Expr) bool {
	name, method := strings.CutSuffix(s.check, "()")
	return func(e ast.Expr) bool {
		e = ast.Unparen(e)
		if method {
			call, ok := e.(*ast.CallExpr)
			if !ok || len(call.Args) != 0 {
				return false
			}
			e = ast.Unparen(call.Fun)
		}
		sel, ok := e.(*ast.SelectorExpr)
		if !ok {
			return false
		}
		found := p.TypesInfo.Selections[sel]
		return found != nil && found.Obj().Name() == name && inIdentity(found.Obj()) && same(p, sel.X, s.x)
	}
}

// same reports whether a and b are the same expression over the same variables and functions:
// identifiers, selectors, dereferences, addresses and calls.
func same(p *analysis.Pass, a, b ast.Expr) bool {
	a, b = ast.Unparen(a), ast.Unparen(b)
	switch a := a.(type) {
	case *ast.Ident:
		b, ok := b.(*ast.Ident)
		return ok && p.TypesInfo.ObjectOf(a) != nil && p.TypesInfo.ObjectOf(a) == p.TypesInfo.ObjectOf(b)
	case *ast.SelectorExpr:
		b, ok := b.(*ast.SelectorExpr)
		return ok && same(p, a.Sel, b.Sel) && same(p, a.X, b.X)
	case *ast.StarExpr:
		b, ok := b.(*ast.StarExpr)
		return ok && same(p, a.X, b.X)
	case *ast.UnaryExpr:
		b, ok := b.(*ast.UnaryExpr)
		return ok && a.Op == b.Op && same(p, a.X, b.X)
	case *ast.CallExpr:
		b, ok := b.(*ast.CallExpr)
		if !ok || len(a.Args) != len(b.Args) || a.Ellipsis.IsValid() != b.Ellipsis.IsValid() || !same(p, a.Fun, b.Fun) {
			return false
		}
		for i := range a.Args {
			if !same(p, a.Args[i], b.Args[i]) {
				return false
			}
		}
		return true
	}
	return false
}
