package adamic

// numberPair is a member of a group, both by number.
type numberPair struct {
	group  uint32
	member uint32
}

// numberGroups is lists of numbers, one for each group, in one slice: group's list is members from starts[group] to
// starts[group+1]. It is made once every pair is known, so nothing in it grows.
type numberGroups struct {
	starts  []uint32
	members []uint32
}

// groupNumbers is pairs by their groups, of which there are count, each group's members in the order of pairs.
func groupNumbers(pairs []numberPair, count int) numberGroups {
	groups := numberGroups{starts: make([]uint32, count+1), members: make([]uint32, len(pairs))}
	for _, pair := range pairs {
		groups.starts[pair.group]++
	}
	// Each start is first where its group ends, and moves back by one for each member placed, last to first.
	end := uint32(0)
	for group := range groups.starts {
		end += groups.starts[group]
		groups.starts[group] = end
	}
	for index := len(pairs) - 1; index >= 0; index-- {
		pair := pairs[index]
		groups.starts[pair.group]--
		groups.members[groups.starts[pair.group]] = pair.member
	}
	return groups
}

// of is one group's members.
func (groups numberGroups) of(group uint32) []uint32 {
	return groups.members[groups.starts[group]:groups.starts[group+1]]
}
