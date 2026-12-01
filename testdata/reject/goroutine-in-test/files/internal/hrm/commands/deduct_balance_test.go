package commands

import (
	"testing"

	"example.com/hrm/internal/hrm/domain"
)

func TestDeductBalanceConcurrently(t *testing.T) {
	in := domain.DeductInput{Balance: domain.LeaveBalance{EmployeeID: "e1", AvailableDays: 10}, Days: 3}
	done := make(chan int)
	go func() {
		got, _ := DeductBalance(in)
		done <- got.AvailableDays
	}()
	if got := <-done; got != 7 {
		t.Fatalf("AvailableDays = %d, want 7", got)
	}
}
