// Package found_nested is found_one in a module nested in the tree, so it is a package only a load from that
// module's root reads.
package found_nested

// First is whether held is set, spelled as S1008 finds.
func First(held bool) bool {
	if held {
		return true
	}
	return false
}

// Second is whether held is set, spelled as S1008 finds.
func Second(held bool) bool {
	if held {
		return true
	}
	return false
}

// Third is whether held is set, spelled as S1008 finds.
func Third(held bool) bool {
	if held {
		return true
	}
	return false
}

// Fourth is whether held is set, spelled as S1008 finds.
func Fourth(held bool) bool {
	if held {
		return true
	}
	return false
}
