package qua002

import "os"

// Boundary discards the error explicitly, which errcheck's defaults accept.
func Boundary() {
	_ = os.Remove("goraph-fixture")
}
