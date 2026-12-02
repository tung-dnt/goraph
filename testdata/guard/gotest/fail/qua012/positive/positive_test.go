package positive

import "testing"

func TestPositive(t *testing.T) {
	if got := Positive(); got != 2 {
		t.Fatalf("Positive() = %d, want 2", got)
	}
}
