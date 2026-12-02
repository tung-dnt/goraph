package server

import "example.com/fx/internal/queries"

// Start runs the refresh in the background, which the server may.
func Start(done chan<- struct{}) {
	go queries.Refresh(done)
}
