package commands

var calls int // want `CON-008: leaf package declares package-level variables`

var ( // want `CON-008: leaf package declares package-level variables`
	a int
	b int
)

func Deduct() int {
	calls++
	return calls + a + b
}
