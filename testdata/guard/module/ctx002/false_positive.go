package ctx002

import "context"

// FalsePositive derives the callee's context from the one it received.
func FalsePositive(ctx context.Context) error {
	child, cancel := context.WithCancel(ctx)
	defer cancel()
	return work(child)
}
