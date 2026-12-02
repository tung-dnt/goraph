package negative

// Negative starts a goroutine and waits for it to end.
func Negative() {
	stop := make(chan struct{})
	done := make(chan struct{})
	go func() {
		defer close(done)
		<-stop
	}()
	close(stop)
	<-done
}
