package main

import (
	"fmt"
	"go/ast"
	"go/parser"
	"go/token"
	"go/types"
	"strings"
)

func streamSignature(t types.Type) (*types.Signature, bool) {
	if t == nil {
		return nil, false
	}
	sig, ok := t.Underlying().(*types.Signature)
	return sig, ok
}

// The parameter types come from the pipeline. A projection's result
// comes from its declared signature or the type of its lambda body.
func (b *streamBuilder) callback(arg ast.Expr, inputs []types.Type, output types.Type) (string, types.Type, error) {
	source := b.source(arg)
	l, short := b.lambdas[source]
	if short && len(l.names) != len(inputs) {
		return "", nil, fmt.Errorf("expected %d lambda parameters", len(inputs))
	}
	params := make([]string, len(inputs))
	for i, t := range inputs {
		name, err := b.visibleTypeName(t, arg.Pos())
		if err != nil {
			return "", nil, err
		}
		params[i] = name
	}
	signature := "func(" + strings.Join(params, ", ") + ") "
	header := ""
	if short {
		for i, n := range l.names {
			params[i] = n + " " + params[i]
		}
		header = "func(" + strings.Join(params, ", ") + ") "
	}
	if output == nil {
		if short {
			t, err := b.lambdaResult(header, l.body, arg.Pos())
			if err != nil {
				return "", nil, fmt.Errorf("cannot infer lambda result, use an explicit Go function: %w", err)
			}
			output = t
		} else {
			sig, ok := streamSignature(b.pkg.TypesInfo.TypeOf(arg))
			if !ok || sig.Results().Len() != 1 {
				return "", nil, fmt.Errorf("expected a function with one result")
			}
			output = sig.Results().At(0).Type()
		}
	}
	result, err := b.visibleTypeName(output, arg.Pos())
	if err != nil {
		return "", nil, err
	}
	if short {
		source = header + result + " { return " + l.body + " }"
	}
	return b.bind(signature+result, source), output, nil
}

// Type-check a temporary function at the original call site. The blank
// assignment gives constants their default Go type without executing code.
func (b *streamBuilder) lambdaResult(header, body string, pos token.Pos) (types.Type, error) {
	expr, err := parser.ParseExprFrom(b.pkg.Fset, "", header+"{ _ = "+body+" }", 0)
	if err != nil {
		return nil, err
	}
	rhs := expr.(*ast.FuncLit).Body.List[0].(*ast.AssignStmt).Rhs[0]
	info := &types.Info{Types: make(map[ast.Expr]types.TypeAndValue)}
	if err := types.CheckExpr(b.pkg.Fset, b.pkg.Types, pos, expr, info); err != nil {
		return nil, err
	}
	t := info.TypeOf(rhs)
	if t == nil || t == types.Typ[types.UntypedNil] {
		return nil, fmt.Errorf("missing result type")
	}
	return types.Default(t), nil
}
