package falsepositive

import "testing"

// The test passes while its log looks like every failure the go-test validator knows.
func TestFalsePositive(t *testing.T) {
	t.Log("FAIL: panic: found unexpected goroutines: race detected during execution of test")
	if got := FalsePositive(); got != 3 {
		t.Fatalf("FalsePositive() = %d, want 3", got)
	}
}
