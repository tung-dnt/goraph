package commands

import (
	"time"

	"example.com/hrm/internal/hrm/domain"
)

// DeductBalance implements hrm.leave.deduct-balance.
func DeductBalance(in domain.DeductInput) (domain.LeaveBalance, error) {
	out := in.Balance
	done := make(chan struct{})
	time.AfterFunc(0, func() {
		out.AvailableDays -= in.Days
		close(done)
	})
	<-done
	return out, nil
}
