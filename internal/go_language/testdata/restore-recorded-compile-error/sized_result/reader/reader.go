package reader

import (
	"unsafe"

	"example.com/recordedcompileerror/sized_result/platform"
)

const room = 8 - unsafe.Sizeof(platform.Get())

func Room() uintptr { return room }
