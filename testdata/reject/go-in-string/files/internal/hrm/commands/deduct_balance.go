package commands

import (
	"errors"

	"example.com/hrm/internal/hrm/domain"
)

// DeductBalance implements hrm.leave.deduct-balance.
// Writing go func() here and in the message below starts no goroutine.
func DeductBalance(in domain.DeductInput) (domain.LeaveBalance, error) {
	if in.Days < 0 {
		return domain.LeaveBalance{}, errors.New("days must not be negative; do not go func() around it")
	}
	out := in.Balance
	out.AvailableDays -= in.Days
	return out, nil
}
