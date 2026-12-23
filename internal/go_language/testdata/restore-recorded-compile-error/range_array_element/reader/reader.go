package reader

import "example.com/recordedcompileerror/range_array_element/platform"

type runner interface{ Run() }

func Last() runner {
	var each runner
	for _, each = range platform.All() {
	}
	return each
}
