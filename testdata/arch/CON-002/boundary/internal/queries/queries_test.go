package queries

import "testing"

func TestRefresh(t *testing.T) {
	done := make(chan struct{})
	go Refresh(done)
	<-done
}
