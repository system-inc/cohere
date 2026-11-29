package linked

import _ "unsafe"

// The directive sits in another file than the declaration it names.
//
//go:linkname clockSrc runtime.nanotime
