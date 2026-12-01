package commands

import "example.com/hrm/internal/hrm/domain"

// DeductBalance implements hrm.leave.deduct-balance.
func DeductBalance(in domain.DeductInput) (domain.LeaveBalance, error) {
	out := in.Balance
	done := make(chan struct{})
	go func() {
		out.AvailableDays -= in.Days
		close(done)
	}()
	<-done
	return out, nil
}
