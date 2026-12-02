package falsepositive

import "testing"

func TestFalsePositive(t *testing.T) {
	if got := FalsePositive(); got != 42 {
		t.Fatalf("FalsePositive() = %d, want 42", got)
	}
}
