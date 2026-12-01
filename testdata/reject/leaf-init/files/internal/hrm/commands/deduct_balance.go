package commands

import "example.com/hrm/internal/hrm/domain"

func init() {}

// DeductBalance implements hrm.leave.deduct-balance.
func DeductBalance(in domain.DeductInput) (domain.LeaveBalance, error) {
	out := in.Balance
	out.AvailableDays -= in.Days
	return out, nil
}
