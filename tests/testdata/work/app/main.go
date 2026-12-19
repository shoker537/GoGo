package main

import (
	"fmt"
	text "strings"

	"example.org/lib"
)

func main() {
	counts := make(map[string]int)
	counts.put("key", 0)
	fmt.Println(counts.containsKey("key"), counts.containsKey("missing"))
	counts.remove("key")
	numeric, err := " 42 ".trim().toInt()
	fmt.Println(counts.containsKey("key"), numeric.toString(), err)
	fmt.Println([]int{}.isEmpty(), "".isEmpty(), " \t".isBlank(), "Go".equalsIgnoreCase("go"))
	words := lib.Words(" Go LANG ")
	fmt.Println(words, words.contains("go"), words.index("lang"))
	s := "  Test ".trim().upper().replace("T", "t").repeat(2)
	fmt.Println(s, s.len(), s.hasPrefix("t"), s.hasSuffix("t"), s.contains("ES"), s.index("E"), text.ToLower(s))
	a := extend(alias{1, 2})
	a.add(4, 5)
	a.add([]int{6}...)
	a.delete(1, 3)
	a.sort()
	b := a.clone()
	b.reverse()
	fmt.Println(a, b, b.len(), b.cap() >= b.len())
	b.clear()
	fmt.Println(b)
	n := 0
	index := func() int { n++; return 0 }
	rows := []numbers{a}
	rows[index()].add(7)
	m := map[int]numbers{0: rows[0]}
	m[index()].insert(0, 1)
	copyMap := m.clone()
	m.delete(0)
	fmt.Println(n, m.len(), copyMap[0])
	copyMap[index()].remove(3)
	copyMap[1].remove(9)
	words.add("go")
	words.remove("go")
	fmt.Println(n, copyMap.len(), copyMap[0], words)
	copyMap.clear()
	slices, strings, maps := 1, 2, 3
	fmt.Println(copyMap.len(), slices, strings, maps, "hi".upper())
}
