package commands

// remaining is unexported, so no leaf must declare it, but no leaf in the IR owns this file either.
func remaining(available, days int) int { return available - days }
