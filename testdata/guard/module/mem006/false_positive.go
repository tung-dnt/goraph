package mem006

import (
	"net/http"
	"net/http/httptest"
)

// FalsePositive reads a recorded response; its body is memory, not a connection.
func FalsePositive() int {
	rec := httptest.NewRecorder()
	rec.WriteHeader(http.StatusNoContent)
	return rec.Result().StatusCode
}
