package reader

import (
	"example.com/recordedcompileerror/range_yield_result/platform"
)

func Count() int {
	count := 0
	for range platform.Items() {
		count++
	}
	return count
}
