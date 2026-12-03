package commands

import (
	"example.com/hrm/internal/hrm/domain"
	"example.com/hrm/internal/shared/days"
)

// DeductBalance implements hrm.leave.deduct-balance.
func DeductBalance(in domain.DeductInput) (domain.LeaveBalance, error) {
	out := in.Balance
	out.AvailableDays = days.Left(out.AvailableDays, in.Days)
	return out, nil
}
