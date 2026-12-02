package ctx001

import (
	"context"
	"time"
)

// Negative defers the cancel function.
func Negative(parent context.Context) error {
	ctx, cancel := context.WithTimeout(parent, time.Second)
	defer cancel()
	<-ctx.Done()
	return ctx.Err()
}
