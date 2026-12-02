package negative

import (
	"sync"

	"golang.org/x/sync/errgroup"
)

// Negative runs at most two goroutines at a time in an errgroup and guards the shared sum with a mutex.
func Negative(n int) (int, error) {
	var (
		mu    sync.Mutex
		sum   int
		group errgroup.Group
	)
	group.SetLimit(2)
	for i := range n {
		group.Go(func() error {
			mu.Lock()
			defer mu.Unlock()
			sum += i
			return nil
		})
	}
	err := group.Wait()
	return sum, err
}
