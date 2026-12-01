package commands

import "example.com/hrm/internal/hrm/domain"

// DeductBalance implements hrm.leave.deduct-balance.
func DeductBalance(in domain.DeductInput) (domain.LeaveBalance, error) {
	var out domain.LeaveBalance
	out.EmployeeID = in.Balance.EmployeeID
	out.AvailableDays = in.Balance.AvailableDays - in.Days
	return out, nil
}
