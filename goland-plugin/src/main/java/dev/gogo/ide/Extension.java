package dev.gogo.ide;

import com.goide.psi.GoArgumentList;
import java.util.List;
import java.util.Set;
import java.util.stream.Collectors;

record Extension(Family family, String name, String parameters, String result, String target) {
    enum Family { SLICE, STRING, MAP, NUMBER }

    static final List<Extension> ALL = List.of(
        new Extension(Family.SLICE, "first", "", "(E, bool)", "stream.first"),
        new Extension(Family.SLICE, "last", "", "(E, bool)", "stream.last"),
        new Extension(Family.SLICE, "skip", "n int", "[]E", "stream.skip"),
        new Extension(Family.SLICE, "reversed", "", "[]E", "stream.reversed"),
        new Extension(Family.SLICE, "shuffled", "", "[]E", "stream.shuffled"),
        new Extension(Family.SLICE, "filter", "predicate func(E) bool", "[]E", "stream.filter"),
        new Extension(Family.SLICE, "mapTo", "mapper func(E) R", "[]R", "stream.mapTo"),
        new Extension(Family.SLICE, "limit", "n int", "[]E", "stream.limit"),
        new Extension(Family.SLICE, "distinct", "", "[]E", "stream.distinct"),
        new Extension(Family.SLICE, "sorted", "", "[]E", "stream.sorted"),
        new Extension(Family.SLICE, "toSlice", "", "[]E", "stream.toSlice"),
        new Extension(Family.SLICE, "reduce", "initial A, combine func(A, E) A", "A", "stream.reduce"),
        new Extension(Family.SLICE, "anyMatch", "predicate func(E) bool", "bool", "stream.anyMatch"),
        new Extension(Family.SLICE, "allMatch", "predicate func(E) bool", "bool", "stream.allMatch"),
        new Extension(Family.SLICE, "findFirst", "", "(E, bool)", "stream.findFirst"),
        new Extension(Family.SLICE, "groupBy", "key func(E) K", "map[K][]E", "stream.groupBy"),
        new Extension(Family.SLICE, "add", "values ...E", "", "append"),
        new Extension(Family.SLICE, "len", "", "int", "len"),
        new Extension(Family.SLICE, "isEmpty", "", "bool", "len"),
        new Extension(Family.SLICE, "cap", "", "int", "cap"),
        new Extension(Family.SLICE, "clear", "", "", "clear"),
        new Extension(Family.SLICE, "clone", "", "S", "slices.Clone"),
        new Extension(Family.SLICE, "contains", "value E", "bool", "slices.Contains"),
        new Extension(Family.SLICE, "index", "value E", "int", "slices.Index"),
        new Extension(Family.SLICE, "sort", "", "", "slices.Sort"),
        new Extension(Family.SLICE, "reverse", "", "", "slices.Reverse"),
        new Extension(Family.SLICE, "delete", "start, end int", "", "slices.Delete"),
        new Extension(Family.SLICE, "remove", "value E", "", "slices.Index"),
        new Extension(Family.SLICE, "insert", "index int, values ...E", "", "slices.Insert"),
        new Extension(Family.STRING, "len", "", "int", "len"),
        new Extension(Family.STRING, "isEmpty", "", "bool", "len"),
        new Extension(Family.STRING, "isBlank", "", "bool", "strings.TrimSpace"),
        new Extension(Family.STRING, "equalsIgnoreCase", "other string", "bool", "strings.EqualFold"),
        new Extension(Family.STRING, "toInt", "", "(int, error)", "strconv.Atoi"),
        new Extension(Family.STRING, "trim", "", "string", "strings.TrimSpace"),
        new Extension(Family.STRING, "lower", "", "string", "strings.ToLower"),
        new Extension(Family.STRING, "upper", "", "string", "strings.ToUpper"),
        new Extension(Family.STRING, "contains", "value string", "bool", "strings.Contains"),
        new Extension(Family.STRING, "hasPrefix", "prefix string", "bool", "strings.HasPrefix"),
        new Extension(Family.STRING, "hasSuffix", "suffix string", "bool", "strings.HasSuffix"),
        new Extension(Family.STRING, "split", "separator string", "[]string", "strings.Split"),
        new Extension(Family.STRING, "replace", "old, new string", "string", "strings.ReplaceAll"),
        new Extension(Family.STRING, "repeat", "count int", "string", "strings.Repeat"),
        new Extension(Family.STRING, "index", "value string", "int", "strings.Index"),
        new Extension(Family.MAP, "len", "", "int", "len"),
        new Extension(Family.MAP, "containsKey", "key K", "bool", "commaOk"),
        new Extension(Family.MAP, "put", "key K, value V", "", "mapAssign"),
        new Extension(Family.MAP, "remove", "key K", "", "delete"),
        new Extension(Family.MAP, "delete", "key K", "", "delete"),
        new Extension(Family.MAP, "clear", "", "", "clear"),
        new Extension(Family.MAP, "clone", "", "M", "maps.Clone"),
        new Extension(Family.NUMBER, "toString", "", "string", "fmt.Sprint")
    );

    private static final Set<String> NAMES = ALL.stream().map(Extension::name).collect(Collectors.toUnmodifiableSet());

    static boolean isCandidate(String name) {
        return "Try".equals(name) || ResultHelper.named(name) != null || NAMES.contains(name);
    }

    boolean writesBack() {
        return family == Family.SLICE && switch (name) {
            case "add", "delete", "insert", "remove" -> true;
            default -> false;
        };
    }

    String hint() {
        return switch (name) {
            case "remove" -> family == Family.SLICE ? "Remove the first match using slices.Index and slices.Delete" : "delete";
            case "isEmpty" -> "len(receiver) == 0";
            case "isBlank" -> "strings.TrimSpace(receiver) == \"\"";
            case "containsKey" -> "_, ok := m[key]";
            case "put" -> "m[key] = value";
            default -> target;
        };
    }

    boolean accepts(GoArgumentList args) {
        int count = args.getExpressionList().size();
        if (name.equals("add") || name.equals("insert")) {
            int required = name.equals("insert") ? 1 : 0;
            return args.getTripleDot() == null ? count >= required : count == required + 1;
        }
        int expected = parameters.isEmpty() ? 0 : parameters.contains(",") ? 2 : 1;
        return args.getTripleDot() == null && count == expected;
    }
}
