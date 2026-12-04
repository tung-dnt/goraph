package queries

import "example.com/hrm/internal/pay/domain"

// BalanceOf implements pay.salary.balance-of.
func BalanceOf(in domain.Amount) (domain.Amount, error) {
	return in, nil
}
