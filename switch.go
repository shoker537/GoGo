package main

import (
	"bytes"
	"fmt"
	"go/ast"
	"go/parser"
	"go/scanner"
	"go/token"
)

// lowerSwitches replaces each arrow with a colon and a space. Keeping the
// byte width unchanged preserves offsets for later edits and diagnostics.
// The scanner ignores comments and treats quoted text as a single token.
func lowerSwitches(path string, src []byte) ([]byte, *ast.File, error) {
	set := token.NewFileSet()
	file := set.AddFile(path, -1, len(src))
	var scan scanner.Scanner
	scan.Init(file, src, nil, 0)
	var out []byte
	var arrows []int
	previous := -1
	for {
		pos, kind, _ := scan.Scan()
		if kind == token.EOF {
			break
		}
		offset := file.Offset(pos)
		if kind == token.GTR && offset == previous+1 && previous >= 0 {
			if out == nil {
				out = bytes.Clone(src)
			}
			out[previous], out[offset] = ':', ' '
			arrows = append(arrows, previous)
		}
		previous = -1
		if kind == token.SUB {
			previous = offset
		}
	}
	if out == nil {
		return nil, nil, nil
	}

	// An arbitrary arrow can otherwise turn into a valid label, slice range
	// or keyed literal. Only accept separators owned by Go switch clauses.
	parsed := token.NewFileSet()
	f, err := parser.ParseFile(parsed, path, out, sourceMode)
	if err != nil {
		return nil, nil, err
	}
	clauses := make(map[int]*ast.CaseClause)
	for n := range ast.Preorder(f) {
		if clause, ok := n.(*ast.CaseClause); ok {
			clauses[parsed.PositionFor(clause.Colon, false).Offset] = clause
		}
	}
	for _, offset := range arrows {
		clause := clauses[offset]
		if clause == nil {
			return nil, nil, fmt.Errorf("%s: -> is only valid after a switch case or default", file.Position(file.Pos(offset)))
		}
		if len(clause.Body) == 0 {
			return nil, nil, fmt.Errorf("%s: expected a statement or {} after ->", file.Position(file.Pos(offset)))
		}
	}
	return out, f, nil
}
