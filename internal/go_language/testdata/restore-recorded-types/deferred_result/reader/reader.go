package reader

import (
	"example.com/recordedtypes/deferred_result/platform"
)

func Run() { defer platform.Do() }
