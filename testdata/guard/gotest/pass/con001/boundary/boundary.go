package boundary

// Safe is the only function the tests of this package call.
func Safe() int { return 1 }

// Boundary writes a counter from two goroutines with no synchronization, but no test calls it:
// go test -race reports only the code that a test runs.
func Boundary() int {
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
