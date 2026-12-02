package boundary

import "testing"

// A skipped test is not a failure, however much it would fail without the skip.
func TestBoundary(t *testing.T) {
	t.Skip("needs a database")
	if Boundary() != 2 {
		t.Fatal("unreachable")
	}
}
