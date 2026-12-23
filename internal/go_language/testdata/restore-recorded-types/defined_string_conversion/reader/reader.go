package reader

import (
	"example.com/recordedtypes/defined_string_conversion/platform"
)

func G() string { return string(platform.Get()) }
