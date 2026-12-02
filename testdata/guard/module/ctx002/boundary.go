package ctx002

import "context"

// Boundary has no incoming context, so creating one is the only choice.
func Boundary() error {
	return work(context.Background())
}
