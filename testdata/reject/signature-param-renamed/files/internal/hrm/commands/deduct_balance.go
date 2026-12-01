package commands

import "example.com/hrm/internal/hrm/domain"

// DeductBalance implements hrm.leave.deduct-balance.
func DeductBalance(req domain.DeductInput) (domain.LeaveBalance, error) {
	out := req.Balance
	out.AvailableDays -= req.Days
	return out, nil
}
