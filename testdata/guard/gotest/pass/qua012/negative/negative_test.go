package negative

import "testing"

func TestNegative(t *testing.T) {
	if got := Negative(); got != 2 {
		t.Fatalf("Negative() = %d, want 2", got)
	}
}
