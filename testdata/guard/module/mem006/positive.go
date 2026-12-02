package mem006

import "net/http"

// Positive never closes the response body.
func Positive(url string) (int, error) {
	resp, err := http.Get(url)
	if err != nil {
		return 0, err
	}
	return resp.StatusCode, nil
}
