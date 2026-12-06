package lint

import (
	"go/ast"
	"go/constant"
	"go/token"
	"go/types"
	"slices"

	"golang.org/x/tools/go/analysis"
	"golang.org/x/tools/go/types/typeutil"
)

// identityPkg is the package of the type that auth.Viewer returns.
const identityPkg = Framework + "/internal/identity"

// ownerMessage is the message of E-LINT-014 for a comparison.
const ownerMessage = "the viewer's Subject or Name is compared before Authenticated() is checked"

// usedMessage is the message of E-LINT-014 for any other use of the Subject or the Name.
const usedMessage = "the viewer's Subject or Name is used before Authenticated() is checked"

// usedFix is the fix of E-LINT-014 for any other use of the Subject or the Name.
const usedFix = "return before using viewer.Subject or viewer.Name when the viewer is not signed in: if !viewer.Authenticated() { return an error (web.Forbidden()) } earlier in the same function"

// ownerChecks reports, with E-LINT-014, every comparison of the Subject or the Name of X, a value of
// the type auth.Viewer returns, both empty for a viewer who is not signed in, with a value that is
// not a constant: with == or !=, in a switch, or with
// strings.EqualFold or strings.Compare, also through a conversion or strings.ToLower, ToUpper or
// TrimSpace. A comparison passes only where X.Authenticated() is true, on the same X:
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
// It also reports every other use of the Subject's value: as an argument of a call, such as a
// query or a helper of the app, on the right of an assignment, in a composite literal, in a
// return, or anywhere else but a comparison with a constant, an argument of len and the left of
// =. Such a use passes only after the if statement that returns or panics, in its else or after
// its case, as above, and, in an else or a case, only when it is not assigned to a variable
// declared outside them; after the if statement, only when it is not assigned to a variable
// declared outside the function that holds the if statement. A Subject that a function returns,
// X reassigned after the check, and a test turned around by statements, are not read.
//
// Of the Name, which apps show, it reports besides its comparisons only its use as an argument of a
// call, such as a query or a helper of the app, other than of a function in nameShown; a Name
// copied to a variable first is not read.
func (a *app) ownerChecks(p *analysis.Pass) {
	for _, f := range p.Files {
		ast.PreorderStack(f, nil, func(n ast.Node, stack []ast.Node) bool {
			e, ok := n.(ast.Expr)
			if !ok {
				return true
			}
			for _, c := range subjectsCompared(p, e, stack) {
				if ok, _ := signedIn(p, c, e, stack); !ok {
					diagnose(p, e.Pos(), "E-LINT-014", ownerMessage)
					break
				}
			}
			if x := usedSubject(p, e, stack); x != nil {
				if ok, region := signedIn(p, comparison{x: x}, e, stack); !ok || escapes(p, stack, region) {
					diagnoseFix(p, e.Pos(), "E-LINT-014", usedMessage, usedFix)
				}
			}
			return true
		})
	}
}

// usedSubject returns X when e, below the nodes of stack, is X.Subject of the viewer type used
// for its value, also inside a conversion or a call of strings.ToLower, ToUpper or TrimSpace:
// other than as an operand of == or !=, an argument of strings.EqualFold or strings.Compare, the
// tag or a case of a switch, which subjectsCompared reads or which compare with a constant, an
// argument of len, or the left of =. For X.Name, it returns X only when the Name is an argument of a
// call of a function that is not in nameShown. It returns nil otherwise.
func usedSubject(p *analysis.Pass, e ast.Expr, stack []ast.Node) ast.Expr {
	sel, ok := e.(*ast.SelectorExpr)
	if !ok {
		return nil
	}
	x := subjectOf(p, sel)
	if x == nil {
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
		if sel.Sel.Name == "Name" {
			return nil
		}
		return x
	}
	if sel.Sel.Name == "Name" {
		call, ok := stack[i].(*ast.CallExpr)
		if !ok || !slices.Contains(call.Args, top.(ast.Expr)) || nameShown[funcName(p, call)] {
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
	return x
}

// nameShown are the functions that show the viewer's Name, which E-LINT-014 lets take it.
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

// comparison is the Subject of x compared by an expression.
type comparison struct {
	x ast.Expr
	// owner is true for a test for the owner, == or EqualFold, and false for a test for anyone
	// else, !=.
	owner bool
	// polar is false for a comparison that is neither test, such as strings.Compare(a, b) < 0.
	polar bool
}

// subjectsCompared returns the Subject of each viewer that e, below the nodes of stack, compares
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
	x := subjectOf(p, e)
	if x == nil || len(stack) == 0 {
		return nil
	}
	if s, ok := stack[len(stack)-1].(*ast.SwitchStmt); ok && s.Tag == e {
		for _, c := range s.Body.List {
			if slices.ContainsFunc(c.(*ast.CaseClause).List, func(e ast.Expr) bool { return !isConstant(p, e) }) {
				return []comparison{{x: x, owner: true, polar: true}}
			}
		}
	}
	if len(stack) >= 3 {
		c, isCase := stack[len(stack)-1].(*ast.CaseClause)
		s, isSwitch := stack[len(stack)-3].(*ast.SwitchStmt)
		if isCase && isSwitch && s.Tag != nil && !isConstant(p, s.Tag) && slices.Contains(c.List, e) {
			return []comparison{{x: x, owner: true, polar: true}}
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

// pairSubjects returns the comparisons of l with r, one for each that is X.Subject while the
// other is not a constant.
func pairSubjects(p *analysis.Pass, l, r ast.Expr, owner, polar bool) []comparison {
	var out []comparison
	if x := subjectOf(p, l); x != nil && !isConstant(p, r) {
		out = append(out, comparison{x: x, owner: owner, polar: polar})
	}
	if x := subjectOf(p, r); x != nil && !isConstant(p, l) {
		out = append(out, comparison{x: x, owner: owner, polar: polar})
	}
	return out
}

// subjectOf returns X when e is X.Subject or X.Name of the viewer type, also inside a conversion or
// a call of strings.ToLower, ToUpper or TrimSpace, and nil otherwise.
func subjectOf(p *analysis.Pass, e ast.Expr) ast.Expr {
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
		s := p.TypesInfo.Selections[e]
		if s != nil && s.Kind() == types.FieldVal && (s.Obj().Name() == "Subject" || s.Obj().Name() == "Name") && inIdentity(s.Obj()) {
			return e.X
		}
	}
	return nil
}

// isConstant reports whether e has a constant value.
func isConstant(p *analysis.Pass, e ast.Expr) bool {
	return p.TypesInfo.Types[e].Value != nil
}

// inIdentity reports whether obj belongs to the package of the viewer type.
func inIdentity(obj types.Object) bool {
	return obj.Pkg() != nil && obj.Pkg().Path() == identityPkg
}

// signedIn reports whether c, made at at below the nodes of stack, runs only where
// c.x.Authenticated() is true, with the result the chain around it expects: a test for the owner
// under X.Authenticated() &&, a test for anyone else under !X.Authenticated() ||. Only !, && and
// || and parentheses keep the test known on the way up to such a chain. It also returns the
// region the check covers: the body of the if or the else, the case, or the body of the function
// that holds a check that returns or panics; nil for a check in the same expression.
func signedIn(p *analysis.Pass, c comparison, at ast.Expr, stack []ast.Node) (bool, ast.Node) {
	x, owner, polar := c.x, c.owner, c.polar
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
			if polar && owner && s.Op == token.LAND && slices.ContainsFunc(chain(other(s, child), token.LAND), isAuth(p, x)) ||
				polar && !owner && s.Op == token.LOR && child == s.Y && slices.ContainsFunc(chain(s.X, token.LOR), isNotAuth(p, x)) {
				return true, nil
			}
			if s.Op != token.LAND && s.Op != token.LOR {
				polar = false
			}
		case ast.Expr:
			polar = false
		case *ast.IfStmt:
			if polar && owner && child == s.Body && slices.ContainsFunc(chain(s.Cond, token.LAND), isAuth(p, x)) ||
				child == s.Else && slices.ContainsFunc(chain(s.Cond, token.LOR), isNotAuth(p, x)) {
				return true, child
			}
		case *ast.CaseClause:
			if i >= 2 && afterNotAuth(p, x, stack[i-2], s, child) {
				return true, s
			}
			if slices.ContainsFunc(before(s.Body, child), isGuard(p, x)) {
				return true, function(stack[:i])
			}
		case *ast.BlockStmt:
			if slices.ContainsFunc(before(s.List, child), isGuard(p, x)) {
				return true, function(stack[:i])
			}
		case *ast.CommClause:
			if slices.ContainsFunc(before(s.Body, child), isGuard(p, x)) {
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

// afterNotAuth reports whether child, in clause c of sw, runs only after a case expression of
// sw that is an || chain with !x.Authenticated() was false: sw has no tag, and that expression
// comes before child in the list of c, or belongs to an earlier clause that does not fall
// through, or to any other clause when c is the default.
func afterNotAuth(p *analysis.Pass, x ast.Expr, sw ast.Node, c *ast.CaseClause, child ast.Node) bool {
	s, ok := sw.(*ast.SwitchStmt)
	if !ok || s.Tag != nil {
		return false
	}
	notAuth := func(e ast.Expr) bool { return slices.ContainsFunc(chain(e, token.LOR), isNotAuth(p, x)) }
	if i := slices.IndexFunc(c.List, func(e ast.Expr) bool { return e == child }); i > 0 && slices.ContainsFunc(c.List[:i], notAuth) {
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
		if slices.ContainsFunc(d.List, notAuth) && !fallsThrough(d) {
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

// isGuard returns whether a statement is an if whose condition is an || chain with
// !x.Authenticated() and whose body ends in return or panic.
func isGuard(p *analysis.Pass, x ast.Expr) func(ast.Stmt) bool {
	return func(st ast.Stmt) bool {
		s, ok := st.(*ast.IfStmt)
		if !ok || !slices.ContainsFunc(chain(s.Cond, token.LOR), isNotAuth(p, x)) || len(s.Body.List) == 0 {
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

// isNotAuth returns whether an expression is !x.Authenticated().
func isNotAuth(p *analysis.Pass, x ast.Expr) func(ast.Expr) bool {
	return func(e ast.Expr) bool {
		u, ok := ast.Unparen(e).(*ast.UnaryExpr)
		return ok && u.Op == token.NOT && isAuth(p, x)(u.X)
	}
}

// isAuth returns whether an expression is x.Authenticated().
func isAuth(p *analysis.Pass, x ast.Expr) func(ast.Expr) bool {
	return func(e ast.Expr) bool {
		call, ok := ast.Unparen(e).(*ast.CallExpr)
		if !ok || len(call.Args) != 0 {
			return false
		}
		sel, ok := ast.Unparen(call.Fun).(*ast.SelectorExpr)
		if !ok {
			return false
		}
		s := p.TypesInfo.Selections[sel]
		return s != nil && s.Kind() == types.MethodVal && s.Obj().Name() == "Authenticated" && inIdentity(s.Obj()) &&
			same(p, sel.X, x)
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
