package reader

import (
	"example.com/recordedtypes/deferred_function/platform"
)

func Run() { defer platform.Start() }
