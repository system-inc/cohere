package reader

import (
	"example.com/recordedtypes/pointer_methods/platform"
)

type Held struct{ handle *platform.Handle }

func (held Held) Set() bool { return held.handle != nil }
