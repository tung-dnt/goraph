package commands

import (
	"strings"

	"example.com/hrm/internal/hrm/domain"
)

// DeductBalance implements hrm.leave.deduct-balance.
func DeductBalance(in domain.DeductInput) (domain.LeaveBalance, error) {
	out := in.Balance
	out.EmployeeID = strings.TrimSpace(out.EmployeeID)
	out.AvailableDays -= in.Days
	return out, nil
}
