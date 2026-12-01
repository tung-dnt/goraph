package commands

import (
	_ "unsafe" // //go:linkname is only enabled in a file that imports unsafe

	"example.com/hrm/internal/hrm/domain"
)

//go:linkname deduct example.com/hrm/internal/hrm/commands.deduct
func deduct(balance domain.LeaveBalance, days int) domain.LeaveBalance {
	balance.AvailableDays -= days
	return balance
}

// DeductBalance implements hrm.leave.deduct-balance.
func DeductBalance(in domain.DeductInput) (domain.LeaveBalance, error) {
	return deduct(in.Balance, in.Days), nil
}
