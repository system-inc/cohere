package reader

import (
	"example.com/recordedtypes/constraint_string_conversion/platform"
)

type C platform.C

func G[T C](x T) string { return string(x) }
