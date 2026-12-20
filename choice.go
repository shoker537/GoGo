package main

import (
	"fmt"
	"go/ast"
	"go/token"
	"go/types"
	"strings"
)

// The temporary call is never executed. A typed function literal keeps
// evaluation inside the original expression and evaluates only one branch.
func (r *rewriter) lowerChoice(c *ast.CallExpr) error {
	if len(c.Args) != 2 && len(c.Args) != 3 {
		return fmt.Errorf("invalid conditional expression")
	}
	info := r.pkg.TypesInfo
	off := r.tf.Offset
	part := func(i int) string {
		e := c.Args[i]
		return string(r.src[off(e.Pos()):off(e.End())])
	}
	// A boolean comparison already has exactly the result of the common
	// "condition ? true : false" pattern. Respect shadowed constants.
	if len(c.Args) == 3 {
		yes, yesOK := c.Args[1].(*ast.Ident)
		no, noOK := c.Args[2].(*ast.Ident)
		condition := info.TypeOf(c.Args[0])
		if yesOK && noOK && info.Uses[yes] == types.Universe.Lookup("true") &&
			info.Uses[no] == types.Universe.Lookup("false") &&
			(condition == types.Typ[types.Bool] || condition == types.Typ[types.UntypedBool]) {
			r.replaceExpression(c, "("+part(0)+")")
			return nil
		}
	}
	var result types.Type
	var body string
	if len(c.Args) == 2 {
		t := info.TypeOf(c.Args[0])
		if t == nil || t == types.Typ[types.Invalid] {
			return fmt.Errorf("cannot infer pointer type for ?:")
		}
		ptr, ok := t.Underlying().(*types.Pointer)
		if !ok {
			return fmt.Errorf("left operand of ?: must be a pointer, got %s", t)
		}
		if r.visible("nil", c.Pos()) != types.Universe.Lookup("nil") {
			return fmt.Errorf("?: requires the predeclared nil")
		}
		result = ptr.Elem()
		tmp := r.fresh("Pointer")
		body = fmt.Sprintf("if %s := %s; %s != nil { return *%s }; return %s", tmp, part(0), tmp, tmp, part(1))
	} else {
		a, b := info.TypeOf(c.Args[1]), info.TypeOf(c.Args[2])
		result = choiceType(a, b)
		if result == nil {
			return fmt.Errorf("cannot infer a common type for conditional branches (%v and %v), use explicit conversions", a, b)
		}
		body = fmt.Sprintf("if (%s) { return %s }; return %s", part(0), part(1), part(2))
	}
	if result == nil || result == types.Typ[types.Invalid] {
		return fmt.Errorf("cannot infer conditional result type")
	}
	name, err := r.visibleTypeName(result, c.Pos())
	if err != nil {
		return err
	}
	r.replaceExpression(c, "func() "+name+" { "+body+" }()")
	return nil
}

func (r *rewriter) replaceExpression(c *ast.CallExpr, text string) {
	start, end := r.tf.Offset(c.Pos()), r.tf.Offset(c.End())
	if n := strings.Count(string(r.src[start:end]), "\n") - strings.Count(text, "\n"); n > 0 {
		text = "/*" + strings.Repeat("\n", n) + "*/" + text
	}
	r.edits = append(r.edits, edit{start, end, text})
}

func choiceType(a, b types.Type) types.Type {
	if a == nil || b == nil || a == types.Typ[types.Invalid] || b == types.Typ[types.Invalid] {
		return nil
	}
	if _, ok := a.(*types.Tuple); ok {
		return nil
	}
	if _, ok := b.(*types.Tuple); ok {
		return nil
	}
	untyped := func(t types.Type) bool { x, ok := t.(*types.Basic); return ok && x.Info()&types.IsUntyped != 0 }
	if untyped(a) && untyped(b) {
		if a == types.Typ[types.UntypedNil] || b == types.Typ[types.UntypedNil] {
			return nil
		}
		x, y := a.(*types.Basic), b.(*types.Basic)
		if x.Info()&types.IsNumeric != 0 && y.Info()&types.IsNumeric != 0 {
			return types.Default(types.Typ[max(x.Kind(), y.Kind())])
		}
		if types.Identical(a, b) {
			return types.Default(a)
		}
		return nil
	}
	if !untyped(b) && types.AssignableTo(a, b) {
		return b
	}
	if !untyped(a) && types.AssignableTo(b, a) {
		return a
	}
	return nil
}

// Reuse visible package aliases. Never silently bind a generated type to
// a different declaration shadowing its original name.
func (r *rewriter) visibleTypeName(t types.Type, pos token.Pos) (string, error) {
	var err error
	name := types.TypeString(t, func(pkg *types.Package) string {
		if pkg == r.pkg.Types {
			return ""
		}
		for _, spec := range r.file.Imports {
			obj := r.pkg.TypesInfo.PkgNameOf(spec)
			if obj == nil || obj.Imported() != pkg || obj.Name() == "_" {
				continue
			}
			if obj.Name() == "." {
				return ""
			}
			if r.visible(obj.Name(), pos) == obj {
				return obj.Name()
			}
		}
		err = fmt.Errorf("inferred type needs a visible import of %q", pkg.Path())
		return ""
	})
	if err != nil {
		return "", err
	}
	resolved, e := types.Eval(r.pkg.Fset, r.pkg.Types, pos, name)
	if e != nil || !resolved.IsType() || !types.Identical(resolved.Type, t) {
		return "", fmt.Errorf("inferred type %s is shadowed or unavailable here", name)
	}
	return name, nil
}
