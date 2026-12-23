package reader

import (
	"example.com/recordedtypes/hidden_lock/platform"
)

func Copy(held platform.Held) int { return held.Count }
