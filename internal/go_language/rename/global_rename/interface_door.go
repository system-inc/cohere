package global_rename

import "go/types"

// interfaceDoor is one place a value of a type goes where its names can be read as the program runs: it becomes an
// interface, or its type becomes a type argument.
type interfaceDoor struct {
	goType types.Type
	// where is the place, relative to the root, and how what happens there, for a reason to say.
	where string
	how   string
	// spelled is goType in words, which orders the doors of one place.
	spelled string
}
