package commands

import "example.com/hrm/internal/hrm/domain"

type balance struct{ days int }

func (b *balance) init(days int) { b.days = days }

// DeductBalance implements hrm.leave.deduct-balance.
func DeductBalance(in domain.DeductInput) (domain.LeaveBalance, error) {
	var b balance
	b.init(in.Balance.AvailableDays)
	out := in.Balance
	out.AvailableDays = b.days - in.Days
	return out, nil
}
