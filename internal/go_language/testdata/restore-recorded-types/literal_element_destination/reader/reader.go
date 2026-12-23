package reader

import (
	"example.com/recordedtypes/literal_element_destination/platform"
)

func handle(value any) { _ = value }

func Start() { platform.Handlers{handle}.Run() }
