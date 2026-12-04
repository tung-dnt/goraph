package commands

import _ "unsafe" // //go:linkname is only enabled in a file that imports unsafe

//go:linkname deduct example.com/app/internal/linkname/commands.deduct // want `ARC-021: leaf package uses //go:linkname`
func deduct(balance, days int) int
