package negative

import "testing"

func TestNegative(t *testing.T) {
	got, err := Negative(10)
	if err != nil || got != 45 {
		t.Fatalf("Negative(10) = %d, %v, want 45, nil", got, err)
	}
}
