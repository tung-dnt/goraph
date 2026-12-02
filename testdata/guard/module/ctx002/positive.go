package ctx002

import "context"

func work(ctx context.Context) error { return ctx.Err() }

// Positive receives a context but starts its callee with a new one.
func Positive(ctx context.Context) error {
	_ = ctx
	return work(context.Background())
}
