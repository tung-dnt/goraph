package ctx002

import "context"

// Negative passes on the context it received.
func Negative(ctx context.Context) error {
	return work(ctx)
}
