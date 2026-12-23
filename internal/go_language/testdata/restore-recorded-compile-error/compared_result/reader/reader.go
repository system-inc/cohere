package reader

import (
	"example.com/recordedcompileerror/compared_result/platform"
)

func Same() bool { return platform.Get() == platform.Get() }
