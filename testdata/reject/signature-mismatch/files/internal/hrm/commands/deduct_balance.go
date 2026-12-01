package commands

import "example.com/hrm/internal/hrm/domain"

// DeductBalance implements hrm.leave.deduct-balance.
func DeductBalance(in domain.DeductInput) (int, error) {
	return in.Balance.AvailableDays - in.Days, nil
}
