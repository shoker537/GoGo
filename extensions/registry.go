// Package extensions describes the standard Go operation behind each method.
// The target's own signature enforces element, key and ordering constraints.
package extensions

import (
	"go/types"
	"strings"
)

type Kind int

const (
	Unknown Kind = iota
	Slice
	String
	Map
	Number
)

type Result int

const (
	Value Result = iota
	Mutate
	Assign
	RemoveFirst // Find the element, then write back only on a match.
	Empty
	Blank
	MapLookup
	MapPut
	Stream
)

type Method struct {
	Target   string
	Min, Max int // -1 means variadic
	Result   Result
}

func (m Method) Function() (pkg, name string) {
	if p, n, ok := strings.Cut(m.Target, "."); ok {
		return p, n
	}
	return "", m.Target
}

var registry = map[Kind]map[string]Method{
	Slice: {
		"first":     {"stream.first", 0, 0, Stream},
		"last":      {"stream.last", 0, 0, Stream},
		"skip":      {"stream.skip", 1, 1, Stream},
		"reversed":  {"stream.reversed", 0, 0, Stream},
		"shuffled":  {"stream.shuffled", 0, 0, Stream},
		"filter":    {"stream.filter", 1, 1, Stream},
		"mapTo":     {"stream.mapTo", 1, 1, Stream},
		"limit":     {"stream.limit", 1, 1, Stream},
		"distinct":  {"stream.distinct", 0, 0, Stream},
		"sorted":    {"stream.sorted", 0, 0, Stream},
		"toSlice":   {"stream.toSlice", 0, 0, Stream},
		"reduce":    {"stream.reduce", 2, 2, Stream},
		"anyMatch":  {"stream.anyMatch", 1, 1, Stream},
		"allMatch":  {"stream.allMatch", 1, 1, Stream},
		"findFirst": {"stream.findFirst", 0, 0, Stream},
		"groupBy":   {"stream.groupBy", 1, 1, Stream},
		"add":       {"append", 0, -1, Assign},
		"len":       {"len", 0, 0, Value},
		"isEmpty":   {"len", 0, 0, Empty},
		"cap":       {"cap", 0, 0, Value},
		"clear":     {"clear", 0, 0, Mutate},
		"clone":     {"slices.Clone", 0, 0, Value},
		"contains":  {"slices.Contains", 1, 1, Value},
		"index":     {"slices.Index", 1, 1, Value},
		"sort":      {"slices.Sort", 0, 0, Mutate},
		"reverse":   {"slices.Reverse", 0, 0, Mutate},
		"delete":    {"slices.Delete", 2, 2, Assign},
		"remove":    {"slices.Index", 1, 1, RemoveFirst},
		"insert":    {"slices.Insert", 1, -1, Assign},
	},
	String: {
		"len":              {"len", 0, 0, Value},
		"isEmpty":          {"len", 0, 0, Empty},
		"isBlank":          {"strings.TrimSpace", 0, 0, Blank},
		"equalsIgnoreCase": {"strings.EqualFold", 1, 1, Value},
		"toInt":            {"strconv.Atoi", 0, 0, Value},
		"trim":             {"strings.TrimSpace", 0, 0, Value},
		"lower":            {"strings.ToLower", 0, 0, Value},
		"upper":            {"strings.ToUpper", 0, 0, Value},
		"contains":         {"strings.Contains", 1, 1, Value},
		"hasPrefix":        {"strings.HasPrefix", 1, 1, Value},
		"hasSuffix":        {"strings.HasSuffix", 1, 1, Value},
		"split":            {"strings.Split", 1, 1, Value},
		"replace":          {"strings.ReplaceAll", 2, 2, Value},
		"repeat":           {"strings.Repeat", 1, 1, Value},
		"index":            {"strings.Index", 1, 1, Value},
	},
	Map: {
		"containsKey": {"commaOk", 1, 1, MapLookup},
		"put":         {"mapAssign", 2, 2, MapPut},
		"remove":      {"delete", 1, 1, Mutate},
		"len":         {"len", 0, 0, Value},
		"delete":      {"delete", 1, 1, Mutate},
		"clear":       {"clear", 0, 0, Mutate},
		"clone":       {"maps.Clone", 0, 0, Value},
	},
	Number: {
		"toString": {"fmt.Sprint", 0, 0, Value},
	},
}

func Lookup(k Kind, name string) (Method, bool) {
	m, ok := registry[k][name]
	return m, ok
}

func Registered(name string) bool {
	for _, methods := range registry {
		if _, ok := methods[name]; ok {
			return true
		}
	}
	return false
}

func Receiver(t types.Type) Kind {
	if t == nil {
		return Unknown
	}
	if p, ok := types.Unalias(t).(*types.TypeParam); ok {
		return constraint(p.Constraint())
	}
	switch u := t.Underlying().(type) {
	case *types.Basic:
		if u.Info()&types.IsString != 0 {
			return String
		}
		if u.Info()&types.IsNumeric != 0 {
			return Number
		}
	case *types.Slice:
		return Slice
	case *types.Map:
		return Map
	}
	return Unknown
}

// A union must agree on one family. An intersection can narrow a type
// parameter through a single embedded restriction such as ~[]E.
func constraint(t types.Type) Kind {
	switch u := t.Underlying().(type) {
	case *types.Interface:
		for i := 0; i < u.NumEmbeddeds(); i++ {
			if k := constraint(u.EmbeddedType(i)); k != Unknown {
				return k
			}
		}
	case *types.Union:
		k := Unknown
		for i := 0; i < u.Len(); i++ {
			next := Receiver(u.Term(i).Type())
			if next == Unknown || i > 0 && next != k {
				return Unknown
			}
			k = next
		}
		return k
	default:
		return Receiver(t)
	}
	return Unknown
}
