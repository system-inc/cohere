package intermediate_representation

import "go/types"

// A type for representing a canonized list of types: the canonizer keeps one for each spelling.
type typeList []types.Type

// spelled is whether list is ts, each type spelled the same.
func (list *typeList) spelled(ts []types.Type) bool {
	if list == nil {
		return len(ts) == 0
	}
	length := len(*list)
	if len(ts) != length {
		return false
	}
	for index, left := range *list {
		right := ts[index]
		if !sameSpelling(left, right) {
			return false
		}
	}
	return true
}
