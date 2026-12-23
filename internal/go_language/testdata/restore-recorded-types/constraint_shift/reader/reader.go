package reader

import (
	"example.com/recordedtypes/constraint_shift/platform"
)

type C platform.C

func G[T C](x T) T { return x << 20 }
