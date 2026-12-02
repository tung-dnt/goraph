package falsepositive

// FalsePositive writes from a goroutine and reads after the receive on done; the close orders the two accesses.
func FalsePositive() int {
	value := 0
	done := make(chan struct{})
	go func() {
		value = 42
		close(done)
	}()
	<-done
	return value
}
