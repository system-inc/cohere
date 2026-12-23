package reader

import (
	"example.com/recordedtypes/pointer_receiver/platform"
)

func Text(h *platform.Holder) string { return string(h.Bytes()) }
