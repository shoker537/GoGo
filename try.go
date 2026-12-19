package main

import (
	"fmt"
	"go/ast"
	"go/token"
	"go/types"
	"strings"
)

func isTry(c *ast.CallExpr) bool {
	id, ok := c.Fun.(*ast.Ident)
	return ok && id.Name == "Try"
}

func (r *rewriter) lowerTry(c *ast.CallExpr, parents []ast.Node) error {
	info := r.pkg.TypesInfo
	if info.Uses[c.Fun.(*ast.Ident)] != nil || r.visible("Try", c.Pos()) != nil {
		return nil
	}
	if len(c.Args) != 1 || c.Ellipsis.IsValid() {
		return fmt.Errorf("Try expects one call ending in error")
	}
	inner, ok := ast.Unparen(c.Args[0]).(*ast.CallExpr)
	if !ok {
		return fmt.Errorf("Try expects a function call")
	}
	t := info.TypeOf(inner)
	if t == nil || t == types.Typ[types.Invalid] {
		return fmt.Errorf("cannot resolve the result of the call inside Try")
	}
	count := 0
	last := t
	if tuple, ok := t.(*types.Tuple); ok {
		if tuple.Len() == 0 {
			return fmt.Errorf("Try requires a call returning an error")
		}
		count = tuple.Len() - 1
		last = tuple.At(count).Type()
	}
	errType := types.Universe.Lookup("error").Type()
	if !types.Identical(last, errType) {
		return fmt.Errorf("Try requires error as the final call result, got %s", last)
	}
	if len(parents) < 2 {
		return fmt.Errorf("Try requires a function body")
	}
	stmt := parents[len(parents)-1]
	switch parents[len(parents)-2].(type) {
	case *ast.BlockStmt, *ast.CaseClause, *ast.CommClause:
	default:
		return fmt.Errorf("use Try in a separate assignment or statement")
	}
	var lhs []string
	var op token.Token
	switch s := stmt.(type) {
	case *ast.AssignStmt:
		if len(s.Rhs) != 1 || s.Rhs[0] != c || (s.Tok != token.DEFINE && s.Tok != token.ASSIGN) || len(s.Lhs) != count {
			return fmt.Errorf("Try requires exactly %d destination variables", count)
		}
		op = s.Tok
		for _, expr := range s.Lhs {
			id, ok := expr.(*ast.Ident)
			if !ok {
				return fmt.Errorf("Try destinations must be identifiers")
			}
			lhs = append(lhs, id.Name)
		}
	case *ast.ExprStmt:
		if s.X != c || count != 0 {
			return fmt.Errorf("assign the %d value results of Try", count)
		}
	default:
		return fmt.Errorf("Try must be the sole right-hand side of an assignment or an error-only statement")
	}
	if r.visible("nil", c.Pos()) != types.Universe.Lookup("nil") {
		return fmt.Errorf("Try requires the predeclared nil, rename the shadowing identifier")
	}
	errName := r.fresh("Err")
	failure, err := r.tryFailure(parents, c.Pos(), errName)
	if err != nil {
		return err
	}
	// Bind fresh variables directly when the error branch only uses constants,
	// nil and the generated error. Otherwise delay writes until after the check
	// to preserve existing variables and avoid shadowing result types.
	direct := op == token.DEFINE && strings.HasPrefix(failure, "return ")
	if direct {
		for _, expr := range stmt.(*ast.AssignStmt).Lhs {
			id := expr.(*ast.Ident)
			if id.Name == "nil" || id.Name == "false" || id.Name == "_" || info.Defs[id] == nil {
				direct = false
				break
			}
		}
	}
	targets := lhs
	if !direct {
		targets = make([]string, count)
		for i := range targets {
			targets[i] = r.fresh("Value")
		}
	}
	off := r.tf.Offset
	start, end := off(stmt.Pos()), off(stmt.End())
	call := string(r.src[off(inner.Pos()):off(inner.End())])
	code := strings.Join(append(targets, errName), ", ") + " := " + call + "; if " + errName + " != nil { " + failure + " }"
	if !direct && count > 0 {
		code += "; " + strings.Join(lhs, ", ") + " " + op.String() + " " + strings.Join(targets, ", ")
	}
	if op != token.DEFINE {
		code = "{ " + code + " }"
	}
	if lines := strings.Count(string(r.src[start:end]), "\n") - strings.Count(code, "\n"); lines > 0 {
		code = "/*" + strings.Repeat("\n", lines) + "*/" + code
	}
	r.edits = append(r.edits, edit{start, end, code})
	return nil
}

func (r *rewriter) tryFailure(parents []ast.Node, pos token.Pos, errName string) (string, error) {
	results := resultTypes(enclosingResults(parents))
	if len(results) == 0 || !types.Identical(r.pkg.TypesInfo.TypeOf(results[len(results)-1]), types.Universe.Lookup("error").Type()) {
		return "", fmt.Errorf("Try requires error as the enclosing function's last result")
	}
	decls, values, err := r.zeroValues(results[:len(results)-1], pos)
	if err != nil {
		return "", err
	}
	return decls + "return " + strings.Join(append(values, errName), ", "), nil
}
