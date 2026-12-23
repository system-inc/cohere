package reader

import (
	"unsafe"

	"example.com/recordedtypes/alias_unsafe_pointer/platform"
)

func G() unsafe.Pointer { return unsafe.Pointer(platform.Get()) }
