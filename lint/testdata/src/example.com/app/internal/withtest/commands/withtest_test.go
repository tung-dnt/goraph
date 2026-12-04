package commands

import "testing"

var fixture = 1

func init() {}

func TestOne(t *testing.T) {
	if One() != fixture {
		t.Fatal("one")
	}
}
