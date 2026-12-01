package commands

import (
	"errors"

	"example.com/hrm/internal/hrm/domain"
)

const (
	minDays = 1
	maxDays = 365
)

// DeductBalance implements hrm.leave.deduct-balance.
func DeductBalance(in domain.DeductInput) (domain.LeaveBalance, error) {
	if in.Days < minDays || in.Days > maxDays {
		return domain.LeaveBalance{}, errors.New("days out of range")
	}
	out := in.Balance
	out.AvailableDays -= in.Days
	return out, nil
}
