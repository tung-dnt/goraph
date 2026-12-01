package qua000

// Positive overwrites a value before reading it (ineffassign, mapped to QUA-000).
func Positive(in int) int {
	x := in * 2
	x = 3
	return x + in
}
