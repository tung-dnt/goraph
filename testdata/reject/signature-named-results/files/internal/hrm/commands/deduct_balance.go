package commands

import "example.com/hrm/internal/hrm/domain"

// DeductBalance implements hrm.leave.deduct-balance.
func DeductBalance(in domain.DeductInput) (out domain.LeaveBalance, err error) {
	out = in.Balance
	out.AvailableDays -= in.Days
	return out, nil
}
