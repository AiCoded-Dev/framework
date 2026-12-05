package lint

import (
	"go/ast"
	"go/token"
	"go/types"
	"slices"

	"golang.org/x/tools/go/analysis"
	"golang.org/x/tools/go/types/typeutil"
)

// identityPkg is the package of the type that auth.Viewer returns.
const identityPkg = Framework + "/internal/identity"

// ownerMessage is the message of E-LINT-014.
const ownerMessage = "the viewer's Subject is compared before Authenticated() is checked"

// ownerChecks reports, with E-LINT-014, every comparison of the Subject of X, a value of the type
// auth.Viewer returns, with a value that is not a constant: with == or !=, as the tag of a switch,
// or with strings.EqualFold or strings.Compare. A comparison passes only where X.Authenticated()
// is true, on the same X:
//   - in an && chain that also holds X.Authenticated();
//   - after !X.Authenticated() in an || chain, or after a case of a switch without a tag whose
//     expression is such a chain;
//   - in the body of an if whose condition is an && chain with X.Authenticated(), or in the else
//     of one whose condition is an || chain with !X.Authenticated();
//   - after an if statement, in an enclosing block, whose condition is an || chain with
//     !X.Authenticated() and whose body ends in return or panic.
//
// A Subject copied into a variable, and X reassigned after the check, are not read.
func (a *app) ownerChecks(p *analysis.Pass) {
	for _, f := range p.Files {
		ast.PreorderStack(f, nil, func(n ast.Node, stack []ast.Node) bool {
			at, compared := subjectsCompared(p, n)
			if len(compared) == 0 {
				return true
			}
			if at != n {
				stack = append(stack[:len(stack):len(stack)], n)
			}
			for _, x := range compared {
				if !signedIn(p, x, at, stack) {
					diagnose(p, at.Pos(), "E-LINT-014", ownerMessage)
					break
				}
			}
			return true
		})
	}
}

// subjectsCompared returns the X of each X.Subject that n compares with a value that is not a
// constant, and the expression of n from which to look for the check: n itself, or the tag of a
// switch.
func subjectsCompared(p *analysis.Pass, n ast.Node) (ast.Expr, []ast.Expr) {
	switch n := n.(type) {
	case *ast.BinaryExpr:
		if n.Op == token.EQL || n.Op == token.NEQ {
			return n, pairSubjects(p, n.X, n.Y)
		}
	case *ast.CallExpr:
		fn, _ := typeutil.Callee(p.TypesInfo, n).(*types.Func)
		if fn != nil && (fn.FullName() == "strings.EqualFold" || fn.FullName() == "strings.Compare") && len(n.Args) == 2 {
			return n, pairSubjects(p, n.Args[0], n.Args[1])
		}
	case *ast.SwitchStmt:
		x := subjectOf(p, n.Tag)
		if x == nil {
			return nil, nil
		}
		for _, c := range n.Body.List {
			if slices.ContainsFunc(c.(*ast.CaseClause).List, func(e ast.Expr) bool { return !isConstant(p, e) }) {
				return n.Tag, []ast.Expr{x}
			}
		}
	}
	return nil, nil
}

// pairSubjects returns the X of l or r when it is X.Subject and the other is not a constant.
func pairSubjects(p *analysis.Pass, l, r ast.Expr) []ast.Expr {
	var out []ast.Expr
	if x := subjectOf(p, l); x != nil && !isConstant(p, r) {
		out = append(out, x)
	}
	if x := subjectOf(p, r); x != nil && !isConstant(p, l) {
		out = append(out, x)
	}
	return out
}

// subjectOf returns X when e is X.Subject of the viewer type, and nil otherwise.
func subjectOf(p *analysis.Pass, e ast.Expr) ast.Expr {
	sel, ok := ast.Unparen(e).(*ast.SelectorExpr)
	if !ok {
		return nil
	}
	s := p.TypesInfo.Selections[sel]
	if s == nil || s.Kind() != types.FieldVal || s.Obj().Name() != "Subject" || !inIdentity(s.Obj()) {
		return nil
	}
	return sel.X
}

// isConstant reports whether e has a constant value.
func isConstant(p *analysis.Pass, e ast.Expr) bool {
	return p.TypesInfo.Types[e].Value != nil
}

// inIdentity reports whether obj belongs to the package of the viewer type.
func inIdentity(obj types.Object) bool {
	return obj.Pkg() != nil && obj.Pkg().Path() == identityPkg
}

// signedIn reports whether at, below the nodes of stack, runs only where x.Authenticated() is
// true.
func signedIn(p *analysis.Pass, x, at ast.Expr, stack []ast.Node) bool {
	child := ast.Node(at)
	for i := len(stack) - 1; i >= 0; i-- {
		switch s := stack[i].(type) {
		case *ast.BinaryExpr:
			if s.Op == token.LAND && slices.ContainsFunc(chain(other(s, child), token.LAND), isAuth(p, x)) ||
				s.Op == token.LOR && child == s.Y && slices.ContainsFunc(chain(s.X, token.LOR), isNotAuth(p, x)) {
				return true
			}
		case *ast.IfStmt:
			if child == s.Body && slices.ContainsFunc(chain(s.Cond, token.LAND), isAuth(p, x)) ||
				child == s.Else && slices.ContainsFunc(chain(s.Cond, token.LOR), isNotAuth(p, x)) {
				return true
			}
		case *ast.CaseClause:
			if i >= 2 && afterNotAuth(p, x, stack[i-2], s, child) {
				return true
			}
			if slices.ContainsFunc(before(s.Body, child), isGuard(p, x)) {
				return true
			}
		case *ast.BlockStmt:
			if slices.ContainsFunc(before(s.List, child), isGuard(p, x)) {
				return true
			}
		case *ast.CommClause:
			if slices.ContainsFunc(before(s.Body, child), isGuard(p, x)) {
				return true
			}
		}
		child = stack[i]
	}
	return false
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
