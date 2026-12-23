package adamic

import "slices"

// copyUsed is every use of one function or const: whether one renders it, whether one is of another kind, and the
// names of the consts it is handed on to.
type copyUsed struct {
	rendered bool
	other    bool
	into     []string
}

// add adds one use, a repeated one changing nothing.
func (used *copyUsed) add(way copyUseWay, into string) {
	switch way {
	case copyUseRendered:
		used.rendered = true
	case copyUseHandedOn:
		if !slices.Contains(used.into, into) {
			used.into = append(used.into, into)
		}
	default:
		used.other = true
	}
}
