package commands

import (
	"context"

	"example.com/hrm/internal/external/db"
	"example.com/hrm/internal/hrm/domain"
)

// DeductBalance implements hrm.leave.deduct-balance.
func DeductBalance(ctx context.Context, q *db.Queries, in domain.DeductInput) (domain.LeaveBalance, error) {
	taken, err := q.LeaveTaken(ctx, in.Balance.EmployeeID)
	if err != nil {
		return domain.LeaveBalance{}, err
	}
	out := in.Balance
	out.AvailableDays -= in.Days + taken
	return out, nil
}
