package falsepositive

import (
	"testing"

	"go.uber.org/goleak"
)

func TestFalsePositive(t *testing.T) {
	defer goleak.VerifyNone(t)
	FalsePositive()
}
