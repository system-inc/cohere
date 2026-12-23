package reader

import (
	"example.com/recordedtypes/sent_value_destination/platform"
)

func handle(value any) { _ = value }

func Start() { platform.Queue() <- handle }
