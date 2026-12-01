package con006

import "sync"

// FalsePositive declares and uses a lock in place; nothing is copied.
func FalsePositive() int {
	var mu sync.Mutex
	mu.Lock()
	defer mu.Unlock()
	return 1
}
