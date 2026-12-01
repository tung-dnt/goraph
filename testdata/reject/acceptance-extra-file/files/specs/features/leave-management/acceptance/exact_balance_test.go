package acceptance_test

import (
	"context"
	"testing"

	"example.com/hrm/internal/hrm/operations"
)

func TestApprove_ExactBalance(t *testing.T) {
	got, err := operations.Approve(context.Background(), allow{"hrm.leave.approve"}, input(10, 10))
	if err != nil {
		t.Fatalf("Approve: %v", err)
	}
	if got.AvailableDays != 0 {
		t.Fatalf("remaining balance = %d, want 0", got.AvailableDays)
	}
}
