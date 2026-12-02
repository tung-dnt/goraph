package mem006

import "net/http"

// Boundary returns the response, so the caller owns the body and bodyclose does not follow it.
func Boundary(url string) (*http.Response, error) {
	return http.Get(url)
}
