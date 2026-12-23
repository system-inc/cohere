package reader

import (
	"example.com/recordedtypes/alias_shift/platform"
)

func G() uint64 { return uint64(platform.Get() << 40) }
