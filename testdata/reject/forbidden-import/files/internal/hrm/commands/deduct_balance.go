package commands

import (
	"net/http"

	"example.com/hrm/internal/hrm/domain"
)

// DeductBalance implements hrm.leave.deduct-balance.
func DeductBalance(in domain.DeductInput) (domain.LeaveBalance, error) {
	_ = http.StatusOK
	out := in.Balance
	out.AvailableDays -= in.Days
	return out, nil
}
