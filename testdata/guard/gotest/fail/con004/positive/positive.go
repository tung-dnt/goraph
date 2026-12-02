package positive

// Positive starts a goroutine that never ends.
func Positive() {
	block := make(chan struct{})
	go func() {
		<-block
	}()
}
