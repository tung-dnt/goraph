package acceptance_test

import (
	"context"
	"errors"
	"testing"

	"example.com/hrm/internal/hrm/domain"
	"example.com/hrm/internal/hrm/operations"
)

type allow struct{ granted string }

func (a allow) Require(_ context.Context, permission string) error {
	if permission != a.granted {
		return errors.New("forbidden")
	}
	return nil
}

func input(requested, available int) domain.ApproveInput {
	return domain.ApproveInput{
		Request: domain.LeaveRequest{ID: "r1", EmployeeID: "e1", RequestedDays: requested, Status: "pending"},
		Balance: domain.LeaveBalance{EmployeeID: "e1", AvailableDays: available},
	}
}

func TestApprove_ValidApproval(t *testing.T) {
	got, err := operations.Approve(context.Background(), allow{"hrm.leave.approve"}, input(3, 10))
	if err != nil {
		t.Fatalf("Approve: %v", err)
	}
	if got.AvailableDays != 7 {
		t.Fatalf("remaining balance = %d, want 7", got.AvailableDays)
	}
}

func TestApprove_InsufficientBalance(t *testing.T) {
	in := input(3, 2)
	got, err := operations.Approve(context.Background(), allow{"hrm.leave.approve"}, in)
	if !errors.Is(err, domain.ErrInsufficientBalance) {
		t.Fatalf("err = %v, want ErrInsufficientBalance", err)
	}
	if got != (domain.LeaveBalance{}) || in.Balance.AvailableDays != 2 {
		t.Fatalf("balance changed: got %+v, input %+v", got, in.Balance)
	}
}

func TestApprove_Unauthorized(t *testing.T) {
	if _, err := operations.Approve(context.Background(), allow{"other"}, input(3, 10)); err == nil {
		t.Fatal("Approve without permission succeeded")
	}
}
