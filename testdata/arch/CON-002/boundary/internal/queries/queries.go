package queries

// Refresh is synchronous.
func Refresh(done chan<- struct{}) { done <- struct{}{} }
