package reader

import (
	"encoding/json"

	"example.com/recordedtypes/alias_unmarshal/platform"
)

func G(b []byte) error { return json.Unmarshal(b, platform.Get()) }
