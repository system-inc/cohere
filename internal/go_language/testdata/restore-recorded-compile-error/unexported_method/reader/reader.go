package reader

import (
	"example.com/recordedcompileerror/unexported_method/platform"
)

var Held platform.Sealed = platform.Get()
