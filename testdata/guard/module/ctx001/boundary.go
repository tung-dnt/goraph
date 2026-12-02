package ctx001

import (
	"context"
	"time"
)

// Boundary returns the cancel function, so the caller owns calling it and vet does not follow it.
func Boundary(parent context.Context) (context.Context, context.CancelFunc) {
	return context.WithTimeout(parent, time.Second)
}
