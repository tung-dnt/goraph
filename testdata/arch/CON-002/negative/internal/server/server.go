package server

import (
	"context"
	"sync"
	"time"
)

// Start runs work in the background by every means, which the server layer may.
func Start(ctx context.Context, wg *sync.WaitGroup, done chan<- struct{}) {
	go func() { done <- struct{}{} }()
	time.AfterFunc(time.Second, func() { done <- struct{}{} })
	context.AfterFunc(ctx, func() { done <- struct{}{} })
	wg.Go(func() { done <- struct{}{} })
}
