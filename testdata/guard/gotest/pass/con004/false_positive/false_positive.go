package falsepositive

import "time"

// FalsePositive returns while its goroutine is still ending; goleak retries before it reports.
func FalsePositive() {
	go func() {
		time.Sleep(20 * time.Millisecond)
	}()
}
