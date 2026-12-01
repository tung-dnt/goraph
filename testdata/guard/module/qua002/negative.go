package qua002

import "os"

// Negative returns the error.
func Negative() error {
	return os.Remove("goraph-fixture")
}
