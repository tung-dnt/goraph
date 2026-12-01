package commands

import (
	"testing"

	"example.com/hrm/internal/hrm/domain"
)

// Remaining is exported on purpose: a test file may declare any name, and it is not an orphaned implementation.
func Remaining(available, days int) int { return available - days }

func TestX(t *testing.T) {
	in := domain.DeductInput{Balance: domain.LeaveBalance{EmployeeID: "e1", AvailableDays: 10}, Days: 3}
	got, err := DeductBalance(in)
	if err != nil || got.AvailableDays != Remaining(10, 3) {
		t.Fatalf("DeductBalance = %+v, %v", got, err)
	}
}
