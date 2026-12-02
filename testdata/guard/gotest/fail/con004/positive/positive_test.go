package positive

import (
	"testing"

	"go.uber.org/goleak"
)

func TestPositive(t *testing.T) {
	defer goleak.VerifyNone(t)
	Positive()
}
