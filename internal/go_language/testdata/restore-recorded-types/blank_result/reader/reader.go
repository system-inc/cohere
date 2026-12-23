package reader

import (
	"example.com/recordedtypes/blank_result/platform"
)

func Run() int {
	value, _ := platform.Pair()
	return value
}
