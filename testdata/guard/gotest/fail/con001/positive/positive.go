package positive

// Positive writes a counter from two goroutines with no synchronization.
func Positive() int {
	counter := 0
	done := make(chan struct{})
	for range 2 {
		go func() {
			counter++
			done <- struct{}{}
		}()
	}
	<-done
	<-done
	return counter
}
