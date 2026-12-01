package con006

import "sync"

// Counter holds a lock.
type Counter struct {
	mu sync.Mutex
	n  int
}

// Positive copies the lock by taking Counter by value.
func Positive(c Counter) int {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.n
}
