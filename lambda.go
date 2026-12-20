package main

import (
	"bytes"
	"fmt"
	"go/ast"
	"go/parser"
	"go/token"
	"go/types"
	"slices"
	"strings"
)

type lambda struct {
	names []string
	body  string
}

// Leave a typed-context probe in each argument slot. Untyped nil lets Go
// instantiate the callee from its receiver and other arguments first.
// Work inside out so a nested lambda is restored with its enclosing body.
func normalizeLambdas(path string, src []byte) ([]byte, map[string]lambda, error) {
	pending := make(map[string]lambda)
	prefix := "__gogoLambda"
	for bytes.Contains(src, []byte(prefix)) {
		prefix += "_"
	}
	for {
		ts := scanSyntax(path, src)
		start, arrow, bodyStart, end := -1, -1, -1, -1
		var names []string
		for i := len(ts) - 3; i >= 1; i-- {
			if !arrowAt(ts, i) {
				continue
			}
			first, params := lambdaParams(ts, i)
			if first < 1 {
				continue
			}
			stop := lambdaEnd(ts, i+2)
			if stop < 0 {
				continue
			}
			start, arrow, bodyStart, end = ts[first].offset, ts[i].offset, ts[i+2].offset, ts[stop].before
			names = params
			break
		}
		if start < 0 {
			return src, pending, nil
		}
		line := bytes.Count(src[:arrow], []byte("\n")) + 1
		if bodyStart >= end {
			return nil, nil, fmt.Errorf("%s:%d: missing lambda body", path, line)
		}
		body := strings.TrimSpace(string(src[bodyStart:end]))
		if _, err := parser.ParseExpr(body); err != nil {
			return nil, nil, fmt.Errorf("%s:%d: expected a lambda expression after ->: %w", path, line, err)
		}
		marker := fmt.Sprintf("(/*%s%d*/nil)", prefix, len(pending))
		pending[marker] = lambda{names, body}
		src = bytes.Join([][]byte{src[:start], []byte(marker), src[end:]}, nil)
	}
}

// Accept n, (x, y) and () only at the beginning of a call argument.
// In particular, "case x, y -> ..." has no enclosing argument list.
func lambdaParams(ts []syntaxToken, arrow int) (int, []string) {
	first := arrow - 1
	var names []string
	switch ts[first].kind {
	case token.IDENT:
		names = []string{ts[first].literal}
	case token.RPAREN:
		first--
		for first >= 0 && ts[first].kind != token.LPAREN {
			if ts[first].kind != token.IDENT && ts[first].kind != token.COMMA {
				return -1, nil
			}
			first--
		}
		if first < 0 {
			return -1, nil
		}
		for j := first + 1; j < arrow-1; j += 2 {
			if ts[j].kind != token.IDENT || j+1 < arrow-1 && ts[j+1].kind != token.COMMA {
				return -1, nil
			}
			names = append(names, ts[j].literal)
		}
	default:
		return -1, nil
	}
	if first < 1 || ts[first-1].kind != token.LPAREN && ts[first-1].kind != token.COMMA {
		return -1, nil
	}
	depth := 0
	for j := first - 1; j >= 0; j-- {
		switch ts[j].kind {
		case token.RPAREN, token.RBRACK, token.RBRACE:
			depth++
		case token.LPAREN, token.LBRACK, token.LBRACE:
			if depth == 0 {
				if ts[j].kind == token.LPAREN {
					return first, names
				}
				return -1, nil
			}
			depth--
		case token.SEMICOLON, token.CASE, token.DEFAULT:
			if depth == 0 {
				return -1, nil
			}
		}
	}
	return -1, nil
}

func lambdaEnd(ts []syntaxToken, first int) int {
	depth := 0
	for i := first; i < len(ts); i++ {
		switch ts[i].kind {
		case token.LPAREN, token.LBRACK, token.LBRACE:
			depth++
		case token.RPAREN, token.RBRACK, token.RBRACE:
			if depth == 0 {
				return i
			}
			depth--
		case token.SEMICOLON, token.COMMA, token.EOF:
			if depth == 0 {
				return i
			}
		}
	}
	return -1
}

func (r *rewriter) lowerLambda(expr *ast.ParenExpr, parents []ast.Node, l lambda) error {
	call, ok := parents[len(parents)-1].(*ast.CallExpr)
	if !ok {
		return fmt.Errorf("a lambda must be a direct function argument")
	}
	index := slices.Index(call.Args, ast.Expr(expr))
	t := r.pkg.TypesInfo.TypeOf(call.Fun)
	if resultHelper(call) == "OrElseGet" && index == 1 && t == nil {
		// lowerResult derives the supplier signature from the first argument.
		return nil
	}
	if sel, ok := call.Fun.(*ast.SelectorExpr); ok && isStream(sel.Sel.Name) && r.pkg.TypesInfo.Uses[sel.Sel] == nil {
		// The stream builder knows the element type after each projection.
		return nil
	}
	if t == nil || index < 0 {
		return fmt.Errorf("cannot infer lambda context")
	}
	callee, ok := t.Underlying().(*types.Signature)
	if !ok || callee.TypeParams().Len() != 0 {
		return fmt.Errorf("cannot infer lambda signature, specify the function's type arguments")
	}
	params := callee.Params()
	var expected types.Type
	if callee.Variadic() && index >= params.Len()-1 && !call.Ellipsis.IsValid() {
		tail, ok := params.At(params.Len() - 1).Type().Underlying().(*types.Slice)
		if !ok {
			return fmt.Errorf("cannot infer variadic lambda type")
		}
		expected = tail.Elem()
	} else if index < params.Len() {
		expected = params.At(index).Type()
	}
	if expected == nil {
		return fmt.Errorf("no parameter for lambda argument %d", index+1)
	}
	callback, ok := expected.Underlying().(*types.Signature)
	if !ok {
		return fmt.Errorf("argument %d requires %s, expected a function type for lambda", index+1, expected)
	}
	if callback.Params().Len() != len(l.names) {
		return fmt.Errorf("lambda expects %d parameters, got %d", callback.Params().Len(), len(l.names))
	}
	// Discard the original parameter/result names: they are not in scope
	// in the lambda and must not hide variables captured from the caller.
	var inputs, outputs []*types.Var
	for i, name := range l.names {
		if name != "_" && slices.Contains(l.names[:i], name) {
			return fmt.Errorf("duplicate lambda parameter %q", name)
		}
		inputs = append(inputs, types.NewVar(token.NoPos, r.pkg.Types, name, callback.Params().At(i).Type()))
	}
	for i := 0; i < callback.Results().Len(); i++ {
		outputs = append(outputs, types.NewVar(token.NoPos, r.pkg.Types, "", callback.Results().At(i).Type()))
	}
	sig := types.NewSignatureType(nil, nil, nil, types.NewTuple(inputs...), types.NewTuple(outputs...), callback.Variadic())
	header, err := r.visibleTypeName(sig, expr.Pos())
	if err != nil {
		return err
	}
	body := l.body
	if len(outputs) > 0 {
		body = "return " + body
	}
	r.edits = append(r.edits, edit{r.tf.Offset(expr.Pos()), r.tf.Offset(expr.End()), header + " { " + body + " }"})
	return nil
}
