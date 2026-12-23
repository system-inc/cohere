package reader

import (
	"example.com/recordedcompileerror/nil_sent/platform"
)

func Start() { platform.Queue() <- nil }
