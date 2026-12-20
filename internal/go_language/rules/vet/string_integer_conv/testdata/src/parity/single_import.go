package parity

// This file imports one package, not in a group, so the fmt fixes add a declaration of their own before it.

import "os"

func singleImport(number int) {
	_ = os.Args
	_ = string(number)
	_ = Text(number)
}
