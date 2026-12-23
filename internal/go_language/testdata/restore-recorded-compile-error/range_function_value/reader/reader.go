package reader

import "example.com/recordedcompileerror/range_function_value/platform"

type runner interface{ Run() }

func Last() runner {
	var each runner
	for each = range platform.All() {
	}
	return each
}
