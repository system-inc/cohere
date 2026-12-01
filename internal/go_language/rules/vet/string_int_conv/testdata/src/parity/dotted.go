package parity

// This file dot-imports fmt, so the fmt fixes call Sprintf unqualified, except where a local Sprintf shadows it, and
// fmt is imported by name.

import . "fmt"

func dotted(number int) {
	_ = Sprint(number)
	_ = string(number)
	_ = Text(number)
}

func dottedShadowed(number int) {
	Sprintf := number
	_ = string(Sprintf)
}
