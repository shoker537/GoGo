package main

import "fmt"

type Counter []int

func (c *Counter) add(v int) { *c = append(*c, v*2) }
func main() {
	c := Counter{}
	c.add(4)
	x := struct{ len func() int }{func() int { return 42 }}
	fmt.Println(c, x.len())
}
