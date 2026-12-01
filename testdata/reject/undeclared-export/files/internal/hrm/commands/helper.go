package commands

// Remaining is not declared by any leaf in the IR.
func Remaining(available, days int) int { return available - days }
