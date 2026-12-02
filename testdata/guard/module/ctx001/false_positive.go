package ctx001

import "context"

// FalsePositive keeps the cancel function for Stop, which counts as a use.
type FalsePositive struct{ cancel context.CancelFunc }

// Start stores the cancel function.
func (f *FalsePositive) Start(parent context.Context) context.Context {
	ctx, cancel := context.WithCancel(parent)
	f.cancel = cancel
	return ctx
}

// Stop calls the cancel function that Start stored.
func (f *FalsePositive) Stop() { f.cancel() }
