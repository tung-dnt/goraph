package negative

import (
	"testing"

	"go.uber.org/goleak"
)

func TestNegative(t *testing.T) {
	defer goleak.VerifyNone(t)
	Negative()
}
