package reader

import "example.com/recordedcompileerror/range_channel_element/platform"

type runner interface{ Run() }

func Last() runner {
	var each runner
	for each = range platform.All() {
	}
	return each
}
