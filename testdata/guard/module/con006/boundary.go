package con006

import "sync"

// Shared holds a pointer to a lock, so copying Shared does not copy the lock.
type Shared struct {
	mu *sync.Mutex
	n  int
}

// Boundary copies a value whose lock is behind a pointer.
func Boundary(s Shared) int {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.n
}
