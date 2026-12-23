package reader

import "example.com/recordedcompileerror/range_map_key/platform"

type runner interface{ Run() }

func Last() runner {
	var each runner
	for each = range platform.All() {
	}
	return each
}
