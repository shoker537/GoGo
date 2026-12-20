package main

import (
	"fmt"
	"go/ast"
	"go/types"
	"slices"
	"strings"

	"gogo/extensions"
)

func isStream(name string) bool {
	m, ok := extensions.Lookup(extensions.Slice, name)
	return ok && m.Result == extensions.Stream
}

type streamStage struct {
	name string
	call *ast.CallExpr
}

// Only the last call emits code. Sorting needs the entire input, and
// terminal operations produce ordinary Go values for the next rewrite pass.
func (r *rewriter) streamCall(c *ast.CallExpr, parents []ast.Node) error {
	switch c.Fun.(*ast.SelectorExpr).Sel.Name {
	case "filter", "mapTo", "distinct", "limit", "skip":
		if n := len(parents); n >= 2 {
			sel, ok := parents[n-1].(*ast.SelectorExpr)
			outer, called := parents[n-2].(*ast.CallExpr)
			if ok && called && outer.Fun == sel && sel.X == c && isStream(sel.Sel.Name) {
				return nil
			}
		}
	}
	var stages []streamStage
	var base ast.Expr = c
	info := r.pkg.TypesInfo
	for {
		call, ok := base.(*ast.CallExpr)
		if !ok {
			return nil
		}
		sel, ok := call.Fun.(*ast.SelectorExpr)
		if !ok || !isStream(sel.Sel.Name) || info.Selections[sel] != nil || info.Uses[sel.Sel] != nil {
			return nil
		}
		if len(stages) > 0 {
			switch sel.Sel.Name {
			case "filter", "mapTo", "distinct", "limit", "skip":
			default:
				return nil
			}
		}
		stages = append(stages, streamStage{sel.Sel.Name, call})
		base = sel.X
		tv := info.Types[base]
		if !tv.IsValue() || tv.Type == types.Typ[types.Invalid] {
			continue
		}
		slice, ok := tv.Type.Underlying().(*types.Slice)
		if !ok {
			return nil
		}
		obj, index, indirect := types.LookupFieldOrMethod(tv.Type, tv.Addressable(), r.pkg.Types, sel.Sel.Name)
		if obj != nil || index != nil || indirect {
			return nil
		}
		slices.Reverse(stages)
		b := streamBuilder{rewriter: r, root: c, element: slice.Elem()}
		return b.emit(base, stages)
	}
}

// Arguments live outside the loop so the receiver, function factories,
// initial accumulator and limits are evaluated once in source order.
type streamBuilder struct {
	*rewriter
	root                       *ast.CallExpr
	element                    types.Type
	params, args               []string
	setup, guard, loop, finish strings.Builder
	item, result               string
}

func (b *streamBuilder) source(e ast.Expr) string {
	return string(b.src[b.tf.Offset(e.Pos()):b.tf.Offset(e.End())])
}

func (b *streamBuilder) bind(kind, expr string) string {
	name := b.fresh("Arg")
	b.params = append(b.params, name+" "+kind)
	b.args = append(b.args, expr)
	return name
}

func (b *streamBuilder) emit(base ast.Expr, stages []streamStage) error {
	elem, err := b.visibleTypeName(b.element, base.Pos())
	if err != nil {
		return err
	}
	input := b.bind("[]"+elem, b.source(base))
	first := b.fresh("Item")
	b.item = first
	for _, stage := range stages {
		m, _ := extensions.Lookup(extensions.Slice, stage.name)
		if len(stage.call.Args) != m.Min || stage.call.Ellipsis.IsValid() {
			return fmt.Errorf("%s expects %d arguments", stage.name, m.Min)
		}
		if err := b.stage(stage); err != nil {
			return fmt.Errorf("%s: %w", stage.name, err)
		}
	}
	if b.result == "" {
		if err := b.collect(stages[len(stages)-1].name); err != nil {
			return err
		}
	}
	if len(stages) == 1 && stages[0].name == "last" {
		// A bare last() needs only the final element, even on large slices.
		if _, err := b.function("", "len", base.Pos()); err != nil {
			return err
		}
		if _, err := b.function("", "max", base.Pos()); err != nil {
			return err
		}
		input += "[max(0,len(" + input + ")-1):]"
	}
	code := fmt.Sprintf("func(%s) %s { %s for _, %s := range %s { %s %s }; %s }(%s)",
		strings.Join(b.params, ", "), b.result, b.setup.String(), first, input, b.guard.String(), b.loop.String(), b.finish.String(), strings.Join(b.args, ", "))
	b.edits = append(b.edits, edit{b.tf.Offset(b.root.Pos()), b.tf.Offset(b.root.End()), code})
	return nil
}

func (b *streamBuilder) collect(operation string) error {
	elem, err := b.visibleTypeName(b.element, b.root.Pos())
	if err != nil {
		return err
	}
	for _, builtin := range []string{"make", "append"} {
		if _, err := b.function("", builtin, b.root.Pos()); err != nil {
			return err
		}
	}
	out := b.fresh("List")
	b.result = "[]" + elem
	fmt.Fprintf(&b.setup, "%s := make(%s, 0); ", out, b.result)
	fmt.Fprintf(&b.loop, "%s = append(%s, %s); ", out, out, b.item)
	switch operation {
	case "sorted", "reversed":
		method := "Sort"
		if operation == "reversed" {
			method = "Reverse"
		}
		fn, err := b.function("slices", method, b.root.Pos())
		if err != nil {
			return err
		}
		fmt.Fprintf(&b.finish, "%s(%s); ", fn, out)
	case "shuffled":
		for _, name := range []string{"len", "int"} {
			if _, err := b.function("", name, b.root.Pos()); err != nil {
				return err
			}
		}
		shuffle, err := b.function("math/rand/v2", "Shuffle", b.root.Pos())
		if err != nil {
			return err
		}
		fmt.Fprintf(&b.finish, "%[1]s(len(%[2]s), func(i,j int){ %[2]s[i], %[2]s[j] = %[2]s[j], %[2]s[i] }); ", shuffle, out)
	}
	b.finish.WriteString("return " + out)
	return nil
}

func (b *streamBuilder) stage(s streamStage) error {
	pos := s.call.Pos()
	elem, err := b.visibleTypeName(b.element, pos)
	if err != nil {
		return err
	}
	args := s.call.Args
	switch s.name {
	case "sorted", "toSlice", "reversed", "shuffled":
		return nil
	case "limit", "skip":
		if _, err := b.function("", "int", pos); err != nil {
			return err
		}
		count := b.bind("int", b.source(args[0]))
		if s.name == "skip" {
			fmt.Fprintf(&b.loop, "if %s > 0 { %s--; continue }; ", count, count)
			return nil
		}
		fmt.Fprintf(&b.guard, "if %s <= 0 { break }; ", count)
		b.loop.WriteString(count + "--; ")
	case "distinct":
		if !types.Comparable(b.element) {
			return fmt.Errorf("%s is not comparable", elem)
		}
		seen, ok := b.fresh("Seen"), b.fresh("Found")
		fmt.Fprintf(&b.setup, "%s := map[%s]struct{}{}; ", seen, elem)
		fmt.Fprintf(&b.loop, "if _, %s := %s[%s]; %s { continue }; %s[%s] = struct{}{}; ", ok, seen, b.item, ok, seen, b.item)
	case "filter", "anyMatch", "allMatch":
		fn, _, err := b.callback(args[0], []types.Type{b.element}, types.Typ[types.Bool])
		if err != nil {
			return err
		}
		test := fn + "(" + b.item + ")"
		if s.name == "filter" {
			fmt.Fprintf(&b.loop, "if !%s { continue }; ", test)
			return nil
		}
		b.result = "bool"
		yes, no := "true", "false"
		if s.name == "allMatch" {
			test = "!" + test
			yes, no = no, yes
		}
		for _, name := range []string{yes, no} {
			if _, err := b.function("", name, pos); err != nil {
				return err
			}
		}
		fmt.Fprintf(&b.loop, "if %s { return %s }; ", test, yes)
		b.finish.WriteString("return " + no)
	case "mapTo", "groupBy":
		fn, out, err := b.callback(args[0], []types.Type{b.element}, nil)
		if err != nil {
			return err
		}
		value := b.fresh("Value")
		fmt.Fprintf(&b.loop, "%s := %s(%s); ", value, fn, b.item)
		if s.name == "mapTo" {
			b.item, b.element = value, out
			return nil
		}
		if !types.Comparable(out) {
			return fmt.Errorf("group key %s is not comparable", out)
		}
		key, err := b.visibleTypeName(out, pos)
		if err != nil {
			return err
		}
		if _, err := b.function("", "append", pos); err != nil {
			return err
		}
		groups := b.fresh("Groups")
		b.result = "map[" + key + "][]" + elem
		fmt.Fprintf(&b.setup, "%s := %s{}; ", groups, b.result)
		fmt.Fprintf(&b.loop, "%s[%s] = append(%s[%s], %s); ", groups, value, groups, value, b.item)
		b.finish.WriteString("return " + groups)
	case "reduce":
		accType := types.Default(b.pkg.TypesInfo.TypeOf(args[0]))
		if sig, ok := streamSignature(b.pkg.TypesInfo.TypeOf(args[1])); ok && sig.Results().Len() == 1 {
			accType = sig.Results().At(0).Type()
		}
		if accType == nil {
			return fmt.Errorf("cannot infer accumulator type")
		}
		b.result, err = b.visibleTypeName(accType, pos)
		if err != nil {
			return err
		}
		acc := b.bind(b.result, b.source(args[0]))
		fn, _, err := b.callback(args[1], []types.Type{accType, b.element}, accType)
		if err != nil {
			return err
		}
		fmt.Fprintf(&b.loop, "%s = %s(%s, %s); ", acc, fn, acc, b.item)
		b.finish.WriteString("return " + acc)
	case "findFirst", "first", "last":
		for _, name := range []string{"bool", "true", "false"} {
			if _, err := b.function("", name, pos); err != nil {
				return err
			}
		}
		b.result = "(" + elem + ", bool)"
		zero := b.fresh("Zero")
		if s.name == "last" {
			found := b.fresh("Found")
			fmt.Fprintf(&b.setup, "var %s %s; %s := false; ", zero, elem, found)
			fmt.Fprintf(&b.loop, "%s, %s = %s, true; ", zero, found, b.item)
			fmt.Fprintf(&b.finish, "return %s, %s", zero, found)
			return nil
		}
		fmt.Fprintf(&b.loop, "return %s, true; ", b.item)
		fmt.Fprintf(&b.finish, "var %s %s; return %s, false", zero, elem, zero)
	}
	return nil
}
