package adamic

import (
	"cmp"
	"slices"
)

/*
 * copyPart is what one file adds to adamic/no-prototype-member-copy's index, in names alone (declarationNames,
 * flowTypeNames, accessorMemberName), so it can be read from the file once and kept while nothing the file can see has
 * moved. It is read by the checker that owns the file, whatever any other file holds: every class and every road is in
 * it, those no accessor class takes among them, since which classes hold an accessor is another file's to say.
 *
 * It holds nothing read from a plain comment, spacing or a place in the file, and its bytes (encode) say the same of
 * two readings of the same text.
 */
type copyPart struct {
	// classes is each class of the file whose instances hold an accessor, in the order they are written, which decides
	// the class a finding names.
	classes []copyClass
	// roads is each type a value of the file may hold with each type of a slot that value goes into.
	roads []copyRoad
	// seeds is each class a value of the file may be an instance of with each type of a slot that value goes into.
	seeds []copySeed
	// narrowedFromAnything is every type a narrowing from `unknown`, `object` or `{}` gives a value.
	narrowedFromAnything []flowKey
	// handed is each type the file takes a value of from an installed package that doesn't declare it.
	handed []copyHanded
	// uses is each use of a function or a const of the project.
	uses []copyUse
}

// copyClass is a class whose instances hold an accessor: its file's path (rule.FingerprintPath), its name
// (declarationNames) and each accessor's (accessorMemberName).
type copyClass struct {
	file      string
	name      string
	accessors []string
}

// copyRoad is a road a value takes, from a type it may hold to one of the slot it goes into.
type copyRoad struct {
	from flowKey
	to   flowKey
}

// copySeed is a road that starts at a value of a class, named as copyClass names it.
type copySeed struct {
	class string
	to    flowKey
}

// copyHanded is a type a value is taken from an installed package under, the default library's or another package's.
type copyHanded struct {
	from flowPackage
	key  flowKey
}

// copyUse is one way a file uses a function or a const the project declares, both named as declarationNames does.
type copyUse struct {
	of  string
	way copyUseWay
	// into is the const the value is handed to, for copyUseHandedOn, and "" for any other way.
	into string
}

// copyUseWay is a way a function or a const is used.
type copyUseWay int

const (
	// copyUseRendered is a use that renders it: a JSX tag name, or an argument to one of React's wrappers.
	copyUseRendered copyUseWay = iota
	// copyUseHandedOn is a use that makes it, or a React wrapper of it, another const's value.
	copyUseHandedOn
	// copyUseOther is any other use, a direct call among them, after which it may be called with anything.
	copyUseOther
)

// settle puts a part in the form its bytes are made from: each list but the classes sorted, and each entry once. A
// road from a settled type to itself carries nothing and is left out. One from an open type to itself stays: a value of
// `Box<number>` goes on from `Box<V>`'s roads without having reached `Box<V>`, and this road is what reaches it, and
// with it every other instantiation (flowAdmissions.reach).
func (part *copyPart) settle() {
	part.roads = slices.DeleteFunc(part.roads, func(road copyRoad) bool {
		return road.from == road.to && !road.from.open
	})
	part.roads = sortedOnce(part.roads, func(one copyRoad, other copyRoad) int {
		return cmp.Or(one.from.compare(other.from), one.to.compare(other.to))
	})
	part.seeds = sortedOnce(part.seeds, func(one copySeed, other copySeed) int {
		return cmp.Or(cmp.Compare(one.class, other.class), one.to.compare(other.to))
	})
	part.narrowedFromAnything = sortedOnce(part.narrowedFromAnything, flowKey.compare)
	part.handed = sortedOnce(part.handed, func(one copyHanded, other copyHanded) int {
		return cmp.Or(cmp.Compare(one.from.name, other.from.name),
			cmp.Compare(one.from.directory, other.from.directory), one.key.compare(other.key))
	})
	part.uses = sortedOnce(part.uses, func(one copyUse, other copyUse) int {
		return cmp.Or(cmp.Compare(one.of, other.of), cmp.Compare(one.way, other.way), cmp.Compare(one.into, other.into))
	})
}

// sortedOnce is entries sorted by compare, each kept once.
func sortedOnce[Entry comparable](entries []Entry, compare func(one Entry, other Entry) int) []Entry {
	slices.SortFunc(entries, compare)
	return slices.Compact(entries)
}

// encode is the part's bytes (copyPartWriter), once settle has put it in the form they are made from.
func (part *copyPart) encode() []byte {
	writer := &copyPartWriter{numbers: map[string]int{}}
	writer.number(len(part.classes))
	for _, class := range part.classes {
		writer.name(class.file)
		writer.name(class.name)
		writer.number(len(class.accessors))
		for _, accessor := range class.accessors {
			writer.name(accessor)
		}
	}
	writer.number(len(part.roads))
	for _, road := range part.roads {
		writer.key(road.from)
		writer.key(road.to)
	}
	writer.number(len(part.seeds))
	for _, seed := range part.seeds {
		writer.name(seed.class)
		writer.key(seed.to)
	}
	writer.number(len(part.narrowedFromAnything))
	for _, key := range part.narrowedFromAnything {
		writer.key(key)
	}
	writer.number(len(part.handed))
	for _, handed := range part.handed {
		writer.name(handed.from.name)
		writer.name(handed.from.directory)
		writer.key(handed.key)
	}
	writer.number(len(part.uses))
	for _, use := range part.uses {
		writer.name(use.of)
		writer.number(int(use.way))
		writer.name(use.into)
	}
	return writer.withNames(writer.lists)
}
