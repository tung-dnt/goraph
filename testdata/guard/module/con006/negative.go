package con006

// Negative takes the Counter by pointer.
func Negative(c *Counter) int {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.n
}
