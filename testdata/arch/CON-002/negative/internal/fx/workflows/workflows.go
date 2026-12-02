package workflows

// Refresh is synchronous.
func Refresh(done chan<- struct{}) { done <- struct{}{} }
