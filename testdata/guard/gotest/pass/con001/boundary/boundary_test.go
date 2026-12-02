package boundary

import "testing"

func TestSafe(t *testing.T) {
	if Safe() != 1 {
		t.Fatal("Safe() != 1")
	}
}
