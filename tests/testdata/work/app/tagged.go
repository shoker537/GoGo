//go:build integration

package main

type numbers []int
type alias = numbers

func extend[S ~[]int](s S) S {
	s.insert(0, 3)
	return s
}
