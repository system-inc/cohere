package reader

import (
	"example.com/recordedcompileerror/map_key/platform"
)

func Count() int { return len(map[platform.Pair]int{}) }
