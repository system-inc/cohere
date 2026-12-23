package reader

import (
	"example.com/recordedcompileerror/nil_parameter/platform"
)

func Start() { platform.Registrar()(nil) }
