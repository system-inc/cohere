package reader

import "example.com/recordedcompileerror/range_function_yield/platform"

func Last() int {
	var each int
	for each = range platform.All() {
	}
	return each
}
