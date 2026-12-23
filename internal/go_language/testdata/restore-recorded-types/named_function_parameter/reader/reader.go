package reader

import (
	"example.com/recordedtypes/named_function_parameter/platform"
)

func handle(value any) { _ = value }

func Start() { platform.Registrar()(handle) }
