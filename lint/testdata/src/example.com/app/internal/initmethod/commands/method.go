package commands

type balance struct{ days int }

func (b *balance) init(days int) { b.days = days }

func Deduct(days int) int {
	var b balance
	b.init(days)
	return b.days
}
