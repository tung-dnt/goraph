package workflows

import (
	"context"
	"sync"
	"time"
)

// Refresh starts work that outlives the call.
func Refresh(done chan<- struct{}) {
	go func() { done <- struct{}{} }()
}

// Later has the timer run the callback on a goroutine of its own.
func Later(done chan<- struct{}) {
	time.AfterFunc(time.Second, func() { done <- struct{}{} })
}

// Cancelled has the context run the callback on a goroutine of its own.
func Cancelled(ctx context.Context, done chan<- struct{}) {
	context.AfterFunc(ctx, func() { done <- struct{}{} })
}

// Fan has the group run the callback on a goroutine of its own.
func Fan(wg *sync.WaitGroup, done chan<- struct{}) {
	wg.Go(func() { done <- struct{}{} })
}
