package reader

import (
	"example.com/recordedcompileerror/literal_element/platform"
)

func handle(value any) { _ = value }

func Start() { platform.Handlers{handle}.Run() }
