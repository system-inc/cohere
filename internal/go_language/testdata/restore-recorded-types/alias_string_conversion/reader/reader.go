package reader

import (
	"example.com/recordedtypes/alias_string_conversion/platform"
)

func G() string { return string(platform.Get()) }
