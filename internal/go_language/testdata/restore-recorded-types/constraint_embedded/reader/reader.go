package reader

import (
	"example.com/recordedtypes/constraint_embedded/platform"
)

type Bits platform.Bits

func Shift[Value Bits](value Value) Value { return value << 20 }
