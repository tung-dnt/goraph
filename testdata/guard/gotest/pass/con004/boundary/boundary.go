package boundary

// Boundary starts a goroutine that never ends, but the tests of this package do not call goleak,
// so nothing checks for it.
func Boundary() {
	block := make(chan struct{})
	go func() {
		<-block
	}()
}
