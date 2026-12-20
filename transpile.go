package main

import (
	"bytes"
	"fmt"
	"go/ast"
	"go/token"
	"go/types"
	"os"
	"slices"
	"strconv"
	"strings"

	"gogo/extensions"

	"golang.org/x/tools/go/packages"
)

// Reload after each set of disjoint edits. A changed call may restore type
// inference in another file, a downstream package or the next chain link.
func transform(cfg *packages.Config, patterns []string, root string, ov *overlay) error {
	files, err := candidates(*cfg, patterns, root, ov)
	if err != nil || len(files) == 0 {
		return err
	}
	for {
		pkgs, err := packages.Load(cfg, patterns...)
		if err != nil {
			return fmt.Errorf("package loading failed (check SDK and GOTOOLCHAIN): %w", err)
		}
		next := map[string][]byte{}
		seen := map[string]bool{}
		var problem error
		packages.Visit(pkgs, nil, func(p *packages.Package) {
			if p.TypesInfo == nil || p.Types == nil || p.Module != nil && !p.Module.Main {
				return
			}
			for _, f := range p.Syntax {
				tf := p.Fset.File(f.Pos())
				path := tf.Name()
				if seen[path] || !files[path] || !slices.Contains(p.GoFiles, path) {
					continue
				}
				seen[path] = true
				if ast.IsGenerated(f) {
					continue
				}
				r := rewriter{pkg: p, file: f, tf: tf, choice: ov.choices[path], imports: map[string]string{}, used: map[string]bool{}}
				src, overlaid := ov.sources[path]
				if !overlaid {
					src, err = os.ReadFile(path)
					if err != nil {
						problem = err
						return
					}
				}
				if len(src) != tf.Size() {
					problem = fmt.Errorf("%s changed during analysis", path)
					return
				}
				r.src = src
				r.lambdas = ov.lambdas[path]
				out, e := r.rewrite()
				if e != nil && problem == nil {
					problem = e
				}
				if out != nil {
					next[path] = out
				}
			}
		})
		if len(next) == 0 {
			return problem
		}
		for path, b := range next {
			ov.sources[path] = b
			ov.changed[path] = true
		}
	}
}

type edit struct {
	start, end int
	text       string
}
type rewriter struct {
	pkg     *packages.Package
	file    *ast.File
	tf      *token.File
	src     []byte
	choice  string
	lambdas map[string]lambda
	used    map[string]bool
	imports map[string]string
	added   []string
	edits   []edit
}

func (r *rewriter) rewrite() ([]byte, error) {
	for id := range ast.Preorder(r.file) {
		if n, ok := id.(*ast.Ident); ok {
			r.used[n.Name] = true
		}
	}
	for _, spec := range r.file.Imports {
		if obj := r.pkg.TypesInfo.PkgNameOf(spec); obj != nil {
			r.used[obj.Name()] = true
		}
	}
	var problem error
	// Postorder guarantees that a replacement never encloses a pending edit.
	var stack []ast.Node
	ast.Inspect(r.file, func(n ast.Node) bool {
		if n != nil {
			stack = append(stack, n)
			return true
		}
		last := len(stack) - 1
		node := stack[last]
		stack = stack[:last]
		if l := len(r.edits); l > 0 && r.edits[l-1].end > r.tf.Offset(node.Pos()) {
			return true
		}
		var err error
		switch n := node.(type) {
		case *ast.ParenExpr:
			if len(r.lambdas) > 0 {
				if l, ok := r.lambdas[string(r.src[r.tf.Offset(n.Pos()):r.tf.Offset(n.End())])]; ok {
					err = r.lowerLambda(n, stack, l)
				}
			}
		case *ast.CallExpr:
			err = r.call(n, stack)
		case *ast.ReturnStmt:
			err = r.lowerReturn(n, stack)
		}
		if err != nil && problem == nil {
			problem = fmt.Errorf("%s: %w", r.tf.Position(node.Pos()), err)
		}
		return true
	})
	if len(r.edits) == 0 {
		return nil, problem
	}
	var buf bytes.Buffer
	prev := 0
	if len(r.added) > 0 {
		prev = r.tf.Offset(r.file.Name.End())
		buf.Write(r.src[:prev])
		for _, p := range r.added {
			fmt.Fprintf(&buf, "; import %s %q", r.imports[p], p)
		}
	}
	for _, e := range r.edits {
		buf.Write(r.src[prev:e.start])
		buf.WriteString(e.text)
		prev = e.end
	}
	buf.Write(r.src[prev:])
	return buf.Bytes(), problem
}

func (r *rewriter) fresh(base string) string {
	for i := 0; ; i++ {
		n := "__gogo" + base + strconv.Itoa(i)
		if !r.used[n] && r.pkg.Types.Scope().Lookup(n) == nil {
			r.used[n] = true
			return n
		}
	}
}
func (r *rewriter) visible(name string, pos token.Pos) types.Object {
	scope := r.pkg.Types.Scope().Innermost(pos)
	if scope == nil {
		return nil
	}
	_, obj := scope.LookupParent(name, pos)
	return obj
}

func (r *rewriter) function(pkg, name string, pos token.Pos) (string, error) {
	if pkg == "" {
		if r.visible(name, pos) != types.Universe.Lookup(name) {
			return "", fmt.Errorf("builtin %s is shadowed, rename the conflicting declaration", name)
		}
		return name, nil
	}
	if alias := r.imports[pkg]; alias != "" {
		return alias + "." + name, nil
	}
	for _, spec := range r.file.Imports {
		obj := r.pkg.TypesInfo.PkgNameOf(spec)
		if obj == nil || obj.Imported().Path() != pkg {
			continue
		}
		if obj.Name() == "." {
			if r.visible(name, pos) == obj.Imported().Scope().Lookup(name) {
				return name, nil
			}
		} else if obj.Name() != "_" && r.visible(obj.Name(), pos) == obj {
			return obj.Name() + "." + name, nil
		}
	}
	alias := r.fresh(strings.ReplaceAll(pkg, "/", "_"))
	r.imports[pkg] = alias
	r.added = append(r.added, pkg)
	return alias + "." + name, nil
}

func (r *rewriter) call(c *ast.CallExpr, parents []ast.Node) error {
	if id, ok := c.Fun.(*ast.Ident); ok && r.choice != "" && id.Name == r.choice {
		return r.lowerChoice(c)
	}
	if isTry(c) {
		return r.lowerTry(c, parents)
	}
	if name := resultHelper(c); name != "" {
		return r.lowerResult(c, name)
	}
	sel, ok := c.Fun.(*ast.SelectorExpr)
	if !ok {
		return nil
	}
	info := r.pkg.TypesInfo
	if isStream(sel.Sel.Name) && info.Selections[sel] == nil && info.Uses[sel.Sel] == nil {
		return r.streamCall(c, parents)
	}
	tv := info.Types[sel.X]
	if !tv.IsValue() || info.Selections[sel] != nil || info.Uses[sel.Sel] != nil {
		return nil
	}
	k := extensions.Receiver(tv.Type)
	m, ok := extensions.Lookup(k, sel.Sel.Name)
	if !ok {
		return nil
	}
	obj, index, indirect := types.LookupFieldOrMethod(tv.Type, tv.Addressable(), r.pkg.Types, sel.Sel.Name)
	if obj != nil || index != nil || indirect {
		return nil
	}
	if len(c.Args) < m.Min || m.Max >= 0 && (len(c.Args) > m.Max || c.Ellipsis.IsValid()) {
		return fmt.Errorf("invalid arguments for extension %s (target %s)", sel.Sel.Name, m.Target)
	}
	off := r.tf.Offset
	start, end := off(c.Pos()), off(c.End())
	recv := string(r.src[start:off(sel.X.End())])
	if m.Result == extensions.MapLookup || m.Result == extensions.MapPut {
		return r.mapCall(c, parents, recv, m.Result)
	}
	args := string(r.src[off(c.Lparen)+1 : off(c.Rparen)])
	if len(c.Args) > 0 {
		args = ", " + args
	} else if strings.Contains(args, "\n") {
		// The newly inserted receiver needs a trailing comma before a newline.
		args = "," + args
	}
	pkg, name := m.Function()
	prefix := ""
	suffix := ""
	switch m.Result {
	case extensions.Empty:
		prefix, suffix = "(", " == 0)"
	case extensions.Blank:
		prefix, suffix = "(", ` == "")`
	}
	if m.Result == extensions.Assign || m.Result == extensions.RemoveFirst {
		stmt, ok := parents[len(parents)-1].(*ast.ExprStmt)
		if !ok || stmt.X != c {
			return fmt.Errorf("extension %s requires a standalone statement", sel.Sel.Name)
		}
		if !tv.Assignable() {
			return fmt.Errorf("extension %s requires an assignable slice receiver", sel.Sel.Name)
		}
		_, simple := sel.X.(*ast.Ident)
		if !simple || m.Result == extensions.RemoveFirst {
			switch parents[len(parents)-2].(type) {
			case *ast.BlockStmt, *ast.CaseClause, *ast.CommClause, *ast.LabeledStmt:
			default:
				return fmt.Errorf("use %s in a separate statement outside the control-flow header", sel.Sel.Name)
			}
			prefix, suffix = "{ ", " }"
		}
		if !simple {
			var err error
			prefix, recv, err = r.location(sel.X, recv, tv)
			if err != nil {
				return err
			}
		}
		if m.Result == extensions.Assign {
			prefix += recv + " = "
		} else {
			// Snapshot the slice before evaluating the argument. A missing
			// value must not write back (especially for a missing map key).
			del, err := r.function("slices", "Delete", c.Pos())
			if err != nil {
				return err
			}
			items, i := r.fresh("Items"), r.fresh("Index")
			prefix += items + " := " + recv + "; if " + i + " := "
			suffix = fmt.Sprintf("; %s >= 0 { %s = %s(%s, %s, %s+1) } }", i, recv, del, items, i, i)
			recv = items
		}
	}
	if k == extensions.String && pkg != "" && !types.AssignableTo(tv.Type, types.Typ[types.String]) {
		cast, err := r.function("", "string", c.Pos())
		if err != nil {
			return err
		}
		recv = cast + "(" + recv + ")"
	}
	fn, err := r.function(pkg, name, c.Pos())
	if err != nil {
		return err
	}
	text := prefix + fn + "(" + recv + args + ")" + suffix
	// Keep following diagnostics on the same physical lines even when a
	// selector was split across several lines.
	if d := bytes.Count(r.src[start:end], []byte("\n")) - strings.Count(text, "\n"); d > 0 {
		text = prefix + fn + "(" + strings.Repeat("\n", d) + recv + args + ")" + suffix
	}
	r.edits = append(r.edits, edit{start, end, text})
	return nil
}

// Map indexing has no function equivalent. Keep both operands in place
// and use the comma-ok form so a stored zero value still counts as present.
func (r *rewriter) mapCall(c *ast.CallExpr, parents []ast.Node, recv string, result extensions.Result) error {
	off := r.tf.Offset
	arg := func(i int) string {
		return string(r.src[off(c.Args[i].Pos()):off(c.Args[i].End())])
	}
	index := recv + "[" + arg(0) + "]"
	var text string
	if result == extensions.MapPut {
		if _, ok := parents[len(parents)-1].(*ast.ExprStmt); !ok {
			return fmt.Errorf("extension put requires a standalone statement")
		}
		text = index + " = " + arg(1)
	} else {
		if _, err := r.function("", "bool", c.Pos()); err != nil {
			return err
		}
		ok := r.fresh("Present")
		text = "func() bool { _, " + ok + " := " + index + "; return " + ok + " }()"
	}
	start, end := off(c.Pos()), off(c.End())
	if lines := bytes.Count(r.src[start:end], []byte("\n")) - strings.Count(text, "\n"); lines > 0 {
		text = "/*" + strings.Repeat("\n", lines) + "*/" + text
	}
	r.edits = append(r.edits, edit{start, end, text})
	return nil
}

// Capture the destination before evaluating arguments. Map elements cannot
// be addressed, so capture the map and key independently.
func (r *rewriter) location(x ast.Expr, src string, tv types.TypeAndValue) (string, string, error) {
	tmp := r.fresh("Dst")
	if tv.Addressable() {
		return "{ " + tmp + " := &(" + src + "); ", "*" + tmp, nil
	}
	idx, ok := ast.Unparen(x).(*ast.IndexExpr)
	if !ok {
		return "", "", fmt.Errorf("unsupported assignment destination")
	}
	part := func(e ast.Expr) string { return string(r.src[r.tf.Offset(e.Pos()):r.tf.Offset(e.End())]) }
	key := part(idx.Index)
	init := "{ " + tmp + " := " + part(idx.X) + "; "
	if v := r.pkg.TypesInfo.Types[idx.Index]; v.Value == nil && !v.IsNil() {
		n := r.fresh("Key")
		init += n + " := " + key + "; "
		key = n
	}
	dst := tmp + "[" + key + "]"
	return init, dst, nil
}
