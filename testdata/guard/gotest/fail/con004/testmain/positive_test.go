package testmain

import (
	"testing"

	"go.uber.org/goleak"
)

// TestMain checks for leaks once, after every test of the package has run.
func TestMain(m *testing.M) {
	goleak.VerifyTestMain(m)
}

func TestPositive(t *testing.T) {
	Positive()
}
