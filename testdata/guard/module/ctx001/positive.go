package ctx001

import (
	"context"
	"time"
)

// Positive discards the cancel function.
func Positive(parent context.Context) context.Context {
	ctx, _ := context.WithTimeout(parent, time.Second)
	return ctx
}
