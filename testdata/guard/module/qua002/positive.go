package qua002

import "os"

// Positive drops the error of os.Remove.
func Positive() {
	os.Remove("goraph-fixture")
}
