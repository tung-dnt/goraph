package commands

import "example.com/hrm/internal/hrm/domain"

var calls int

// DeductBalance implements hrm.leave.deduct-balance.
func DeductBalance(in domain.DeductInput) (domain.LeaveBalance, error) {
	calls++
	out := in.Balance
	out.AvailableDays -= in.Days
	return out, nil
}
