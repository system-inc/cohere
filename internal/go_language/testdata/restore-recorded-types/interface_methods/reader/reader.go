package reader

import (
	"example.com/recordedtypes/interface_methods/platform"
)

type T platform.I

type S struct{ T }

func (S) Is(x string) bool { return false }
