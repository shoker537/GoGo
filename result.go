package main

import (
	"fmt"
	"go/ast"
	"go/types"
)

func resultHelper(c *ast.CallExpr) string {
	if id, ok := c.Fun.(*ast.Ident); ok {
		switch id.Name {
		case "Must", "OrElse", "OrElseGet":
			return id.Name
		}
	}
	return ""
}

// Keep the multi-result call in its own assignment. Go cannot pass
// multiple results alongside a second argument to a normal function.
func (r *rewriter) lowerResult(c *ast.CallExpr, name string) error {
	info := r.pkg.TypesInfo
	if info.Uses[c.Fun.(*ast.Ident)] != nil || r.visible(name, c.Pos()) != nil {
		return nil
	}
	count := 2
	if name == "Must" {
		count = 1
	}
	if len(c.Args) != count || c.Ellipsis.IsValid() {
		return fmt.Errorf("%s expects %d argument(s)", name, count)
	}
	inner, ok := ast.Unparen(c.Args[0]).(*ast.CallExpr)
	if !ok {
		return fmt.Errorf("%s expects a call as its first argument", name)
	}
	pair, ok := info.TypeOf(inner).(*types.Tuple)
	if !ok || pair.Len() != 2 || !types.Identical(pair.At(1).Type(), types.Universe.Lookup("error").Type()) {
		return fmt.Errorf("%s requires a call returning (T, error)", name)
	}
	result, err := r.visibleTypeName(pair.At(0).Type(), c.Pos())
	if err != nil {
		return err
	}
	if _, err = r.function("", "nil", c.Pos()); err != nil {
		return err
	}
	source := func(e ast.Expr) string { return string(r.src[r.tf.Offset(e.Pos()):r.tf.Offset(e.End())]) }
	value, failure := r.fresh("Value"), r.fresh("Err")
	setup := fmt.Sprintf("%s, %s := %s; ", value, failure, source(inner))
	var action string
	if name == "Must" {
		if _, err = r.function("", "panic", c.Pos()); err != nil {
			return err
		}
		action = "panic(" + failure + ")"
	} else {
		fallback := source(c.Args[1])
		if name == "OrElseGet" {
			if l, ok := r.lambdas[fallback]; ok {
				if len(l.names) != 0 {
					return fmt.Errorf("OrElseGet expects a zero-argument fallback")
				}
				fallback = "func() " + result + " { return " + l.body + " }"
			}
			fn := r.fresh("Fallback")
			action = "var " + fn + " func() " + result + " = " + fallback + "; return " + fn + "()"
		} else {
			tmp := r.fresh("Default")
			setup += "var " + tmp + " " + result + " = " + fallback + "; "
			action = "return " + tmp
		}
	}
	r.replaceExpression(c, fmt.Sprintf("func() %s { %s if %s != nil { %s }; return %s }()", result, setup, failure, action, value))
	return nil
}
