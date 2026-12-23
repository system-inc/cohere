package reader

import (
	"example.com/recordedtypes/alias_of_alias/platform"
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
