package reader

import (
	"example.com/recordedtypes/alias_comparison/platform"
)

func G() bool { return platform.Get() < 0 }
