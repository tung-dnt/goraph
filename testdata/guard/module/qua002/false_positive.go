package qua002

import "fmt"

// FalsePositive prints; errcheck excludes fmt printing by default.
func FalsePositive() {
	fmt.Println("goraph")
}
