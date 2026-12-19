package main

import (
	"fmt"
	"go/ast"
	"go/token"
	"go/types"
	"strings"
)

func enclosingResults(parents []ast.Node) *ast.FieldList {
	for i := len(parents) - 1; i >= 0; i-- {
		switch n := parents[i].(type) {
		case *ast.FuncDecl:
			return n.Type.Results
		case *ast.FuncLit:
			return n.Type.Results
		}
	}
	return nil
}

// This syntactic filter is shared with discovery. A single expression may
// still supply the entire result list, which requires type information.
func partialResults(stmt *ast.ReturnStmt, parents []ast.Node) *ast.FieldList {
	fields := enclosingResults(parents)
	if fields == nil || len(stmt.Results) >= fields.NumFields() {
		return nil
	}
	if len(stmt.Results) == 0 && len(fields.List[0].Names) > 0 {
		// Bare returns read named results, including changes made earlier.
		return nil
	}
	return fields
}

func resultTypes(fields *ast.FieldList) []ast.Expr {
	if fields == nil {
		return nil
	}
	results := make([]ast.Expr, 0, fields.NumFields())
	for _, field := range fields.List {
		for range max(1, len(field.Names)) {
			results = append(results, field.Type)
		}
	}
	return results
}

func (r *rewriter) lowerReturn(stmt *ast.ReturnStmt, parents []ast.Node) error {
	fields := partialResults(stmt, parents)
	if fields == nil {
		return nil
	}
	count := len(stmt.Results)
	off := r.tf.Offset
	start, end := off(stmt.Pos()), off(stmt.End())
	var prefix string
	provided := string(r.src[start+len("return") : end])
	if count == 1 {
		// Do not guess the arity of unresolved calls. A later pass may resolve
		// them after Try or an extension elsewhere in the package is lowered.
		t := r.pkg.TypesInfo.TypeOf(stmt.Results[0])
		if t == nil || t == types.Typ[types.Invalid] {
			return nil
		}
		if tuple, ok := t.(*types.Tuple); ok {
			count = tuple.Len()
			if count == 0 || count >= fields.NumFields() {
				return nil
			}
			// Go only permits a multi-result call as the sole return expression.
			// Bind once before appending the remaining zero values.
			names := make([]string, count)
			for i := range names {
				names[i] = r.fresh("Result")
			}
			vars := strings.Join(names, ", ")
			prefix = vars + " := " + provided + "; "
			provided = " " + vars
		}
	}
	decls, zeros, err := r.zeroValues(resultTypes(fields)[count:], stmt.Pos())
	if err != nil {
		return err
	}
	if count > 0 {
		provided += ","
	}
	code := "return" + provided + " " + strings.Join(zeros, ", ")
	if prefix != "" || decls != "" {
		code = "{ " + prefix + decls + code + " }"
	}
	r.edits = append(r.edits, edit{start, end, code})
	return nil
}

// Use declared types for structs, arrays and type parameters. The caller
// scopes the declarations to the generated branch or return block.
func (r *rewriter) zeroValues(results []ast.Expr, pos token.Pos) (string, []string, error) {
	info := r.pkg.TypesInfo
	var decls strings.Builder
	var values []string
	for _, expr := range results {
		t := info.TypeOf(expr)
		if t == nil || t == types.Typ[types.Invalid] {
			return "", nil, fmt.Errorf("cannot resolve omitted result type")
		}
		if types.AssignableTo(types.Typ[types.UntypedNil], t) && r.visible("nil", pos) == types.Universe.Lookup("nil") {
			values = append(values, "nil")
			continue
		}
		if basic, ok := t.Underlying().(*types.Basic); ok {
			switch {
			case basic.Info()&types.IsNumeric != 0:
				values = append(values, "0")
				continue
			case basic.Info()&types.IsString != 0:
				values = append(values, `""`)
				continue
			case basic.Info()&types.IsBoolean != 0 && r.visible("false", pos) == types.Universe.Lookup("false"):
				values = append(values, "false")
				continue
			}
		}
		// A copied type expression must bind to the same objects at the call site.
		for node := range ast.Preorder(expr) {
			id, ok := node.(*ast.Ident)
			if !ok {
				continue
			}
			obj := info.Uses[id]
			if obj == nil || obj.Parent() == nil {
				continue
			}
			if obj.Pkg() != nil && obj.Pkg() != r.pkg.Types && obj.Exported() && r.visible(id.Name, id.Pos()) != obj {
				continue
			}
			if r.visible(id.Name, pos) != obj {
				return "", nil, fmt.Errorf("cannot construct zero value for %s because %s is shadowed", t, id.Name)
			}
		}
		name := r.fresh("Zero")
		fmt.Fprintf(&decls, "var %s %s; ", name, r.src[r.tf.Offset(expr.Pos()):r.tf.Offset(expr.End())])
		values = append(values, name)
	}
	return decls.String(), values, nil
}
