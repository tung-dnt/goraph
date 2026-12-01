package commands

import (
	"example.com/hrm/internal/hrm/domain"
	"example.com/hrm/internal/hrm/operations"
)

// DeductBalance implements hrm.leave.deduct-balance.
func DeductBalance(in domain.DeductInput) (domain.LeaveBalance, error) {
	_ = operations.Approve
	out := in.Balance
	out.AvailableDays -= in.Days
	return out, nil
}
