package commands

import "example.com/hrm/internal/hrm/domain"

// DeductBalance implements hrm.leave.deduct-balance.
func DeductBalance(in domain.DeductInput) (domain.LeaveBalance, error) {
	// TODO: round half days
	out := in.Balance
	out.AvailableDays -= in.Days
	return out, nil
}
