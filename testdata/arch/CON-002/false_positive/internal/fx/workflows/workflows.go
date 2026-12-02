package workflows

import "time"

// timer is a type of the module that has the names of the standard library's, and runs its callback at once.
type timer struct{}

// AfterFunc is not time.AfterFunc: it starts nothing.
func (timer) AfterFunc(_ time.Duration, f func()) { f() }

// WaitGroup is not sync.WaitGroup.
type WaitGroup struct{}

// Go is not sync.WaitGroup.Go: it starts nothing.
func (WaitGroup) Go(f func()) { f() }

// Refresh would go func() {}() in the background, but does not.
func Refresh() string {
	goroutine := "go func() {}()"
	timer{}.AfterFunc(time.Second, func() {})
	WaitGroup{}.Go(func() {})
	return goroutine
}
