package commands

import (
	"example.com/hrm/internal/hrm/domain"
	"example.com/hrm/internal/hrm/workflows"
)

// DeductBalance implements hrm.leave.deduct-balance.
func DeductBalance(in domain.DeductInput) (domain.LeaveBalance, error) {
	_ = workflows.LifecycleDraft
	out := in.Balance
	out.AvailableDays -= in.Days
	return out, nil
}
