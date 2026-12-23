package reader

import (
	"example.com/recordedtypes/asserted_operand_staticcheck/platform"
)

type closer interface{ Close() error }

func Can(s platform.Source) bool {
	_, ok := s.(closer)
	return ok
}
