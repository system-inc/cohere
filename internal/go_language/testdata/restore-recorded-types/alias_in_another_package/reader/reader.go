package reader

import (
	"example.com/recordedtypes/alias_in_another_package/platform"
)

func Kind(value any) int {
	switch value.(type) {
	case platform.Reader:
		return 1
	case platform.Source:
		return 2
	}
	return 0
}
