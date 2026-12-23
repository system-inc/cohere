package reader

import (
	"unsafe"

	"example.com/recordedtypes/selected_operand/platform"
)

func G() unsafe.Pointer { return unsafe.Pointer(platform.Get().Data) }
