package adamic

/*
 * joinedUses is how the whole program uses each function and const, by number (copyJoin). A question asks of one name
 * and those it is handed on to, a handful of the uses, so only those are written out by name, and copyUses answers for
 * them.
 */
type joinedUses struct {
	numbers *copyNumbers
	uses    []numberedUse
	// byName is, for each name, by its number, the places in uses of those of it.
	byName numberGroups
}

// joinedUses is the uses joined.
func (join *copyJoin) joinedUses() *joinedUses {
	places := make([]numberPair, len(join.uses))
	for place, use := range join.uses {
		places[place] = numberPair{group: use.of, member: uint32(place)}
	}
	return &joinedUses{
		numbers: join.numbers, uses: join.uses, byName: groupNumbers(places, len(join.numbers.names)),
	}
}

// usesOf is copyUses.usesOf over the whole program's uses.
func (joined *joinedUses) usesOf(name string) (allowed bool, rendering bool) {
	uses := copyUses{}
	number, known := joined.numbers.byName[name]
	if known {
		joined.gather(number, uses)
	}
	return uses.usesOf(name)
}

// gather adds to uses each use of the name of this number, and those of each const it is handed on to.
func (joined *joinedUses) gather(number uint32, uses copyUses) {
	of := joined.numbers.names[number]
	if _, gathered := uses[of]; gathered {
		return
	}
	places := joined.byName.of(number)
	for _, place := range places {
		use := joined.uses[place]
		uses.add([]copyUse{{of: of, way: use.way, into: joined.numbers.names[use.into]}})
	}
	for _, place := range places {
		if use := joined.uses[place]; use.way == copyUseHandedOn {
			joined.gather(use.into, uses)
		}
	}
}
