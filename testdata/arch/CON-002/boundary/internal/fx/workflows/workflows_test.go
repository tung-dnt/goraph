package workflows

import (
	"testing"
	"time"
)

// Tests are not read: they may start goroutines, by go and by timer.
func TestRefresh(t *testing.T) {
	done := make(chan struct{})
	go Refresh(done)
	<-done
	time.AfterFunc(time.Nanosecond, func() { done <- struct{}{} })
	<-done
}
