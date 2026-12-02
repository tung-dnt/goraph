package positive

import "testing"

func TestPositive(t *testing.T) {
	if Positive() < 1 {
		t.Fatal("the counter did not move")
	}
}
