// Package days is a helper the domains share.
package days

// Left is what remains of available after taking taken.
func Left(available, taken int) int { return available - taken }
