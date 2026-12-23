package reader

import "example.com/recordedcompileerror/range_map_value/platform"

type runner interface{ Run() }

func Last() runner {
	var each runner
	for _, each = range platform.All() {
	}
	return each
}
