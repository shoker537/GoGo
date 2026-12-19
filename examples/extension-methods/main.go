package main

import "fmt"

func main() {
	numbers := []int{1, 2, 3}
	numbers.add(4)
	numbers.add(5, 6)
	fmt.Println(numbers)
	fmt.Println(" GoGo ".trim().lower(), numbers.contains(5))
	counts := map[string]int{"go": 2}
	fmt.Println(counts.clone().len())
}
