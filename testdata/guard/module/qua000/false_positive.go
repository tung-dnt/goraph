package qua000

// FalsePositive keeps an ineffective assignment under a justified nolint directive.
func FalsePositive(in int) int {
	x := in * 2 //nolint:ineffassign // fixture: the directive must suppress the finding
	x = 3
	return x + in
}
