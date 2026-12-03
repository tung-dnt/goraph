package commands

import "example.com/hrm/internal/pay/domain"

// DeductBalance implements pay.salary.deduct-balance.
func DeductBalance(in domain.Amount) (domain.Amount, error) {
	return domain.Amount{Days: in.Days - 1}, nil
}
