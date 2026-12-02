package queries

// Refresh starts work that outlives the call.
func Refresh(done chan<- struct{}) {
	go func() { done <- struct{}{} }()
}
