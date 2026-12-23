package reader

import (
	"example.com/recordedtypes/range_element_wrapper/platform"
)

type Logger interface {
	Logf(format string, arguments ...any)
}

func Report() {
	var logger Logger
	for _, logger = range platform.Items() {
		logger.Logf("%d", "text")
	}
}
