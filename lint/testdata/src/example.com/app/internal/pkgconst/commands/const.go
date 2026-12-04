package commands

const (
	minDays = 1
	maxDays = 365
)

func InRange(days int) bool { return days >= minDays && days <= maxDays }
