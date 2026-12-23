package adamic

/*
 * copyJoin makes adamic/no-prototype-member-copy's index of the files' parts, the same whether each was read just now
 * or kept from an earlier run, since it takes their bytes (copyPart.encode) and asks no checker and no file. The parts
 * may come in any order: the classes are put in their files' order at the end, and a query asks only what is reached,
 * which no order of the roads changes.
 *
 * A run that moves one file joins every other file's part again, so nothing is made of a part but the lists here: each
 * name is looked up once (copyNumbers), and each entry is a few numbers in one slice of its kind.
 */
type copyJoin struct {
	numbers *copyNumbers
	classes []copyClass
	// roads is each road's two keys, and seeds a class's name with the key a value of it goes into.
	roads                []numberPair
	seeds                []numberPair
	narrowedFromAnything []uint32
	handed               []numberedHanded
	uses                 []numberedUse

	// names is the number of each name in the table of the part being read, by its number there.
	names []uint32
}

// numberedHanded is a copyHanded, by number.
type numberedHanded struct {
	name      uint32
	directory uint32
	key       uint32
}

// numberedUse is a copyUse, by number.
type numberedUse struct {
	of   uint32
	into uint32
	way  copyUseWay
}

// newCopyJoin joins nothing yet. It has room for the parts of encoded, those it will likely be given.
func newCopyJoin(encoded [][]byte) *copyJoin {
	names := 0
	for _, part := range encoded {
		reader := &copyPartReader{rest: part}
		// A name takes a byte at least, so damaged bytes ask for no more room than they take.
		names += min(reader.number(), len(part))
	}
	return &copyJoin{
		numbers: newCopyNumbers(names),
		roads:   make([]numberPair, 0, names),
		uses:    make([]numberedUse, 0, names/2),
	}
}

// add joins one part by its bytes, and is false for bytes encode never makes, which are no part and add nothing: its
// file is read again.
func (join *copyJoin) add(encoded []byte) bool {
	before := *join
	reader := &joinReader{rest: encoded}
	// One copy of the part's bytes serves every name in it.
	text := string(encoded)
	join.names = join.names[:0]
	for count := reader.number(); count > 0 && !reader.failed; count-- {
		length := int(reader.number())
		if length > len(reader.rest) {
			reader.failed = true
			break
		}
		start := len(encoded) - len(reader.rest)
		join.names = append(join.names, join.numbers.name(text[start:start+length]))
		reader.rest = reader.rest[length:]
	}
	reader.names = join.names
	for count := reader.number(); count > 0 && !reader.failed; count-- {
		class := copyClass{file: join.numbers.names[reader.name()], name: join.numbers.names[reader.name()]}
		for accessors := reader.number(); accessors > 0 && !reader.failed; accessors-- {
			class.accessors = append(class.accessors, join.numbers.names[reader.name()])
		}
		join.classes = append(join.classes, class)
	}
	for count := reader.number(); count > 0 && !reader.failed; count-- {
		from := join.numbers.key(reader.key())
		join.roads = append(join.roads, numberPair{group: from, member: join.numbers.key(reader.key())})
	}
	for count := reader.number(); count > 0 && !reader.failed; count-- {
		class := reader.name()
		join.seeds = append(join.seeds, numberPair{group: class, member: join.numbers.key(reader.key())})
	}
	for count := reader.number(); count > 0 && !reader.failed; count-- {
		join.narrowedFromAnything = append(join.narrowedFromAnything, join.numbers.key(reader.key()))
	}
	for count := reader.number(); count > 0 && !reader.failed; count-- {
		handed := numberedHanded{name: reader.name(), directory: reader.name()}
		handed.key = join.numbers.key(reader.key())
		join.handed = append(join.handed, handed)
	}
	for count := reader.number(); count > 0 && !reader.failed; count-- {
		use := numberedUse{of: reader.name(), way: copyUseWay(reader.number()), into: reader.name()}
		reader.failed = reader.failed || use.way > copyUseOther
		join.uses = append(join.uses, use)
	}
	if reader.failed || len(reader.rest) != 0 {
		// Each list is as long as it was. A name or a key no entry holds answers nothing.
		*join = before
		return false
	}
	return true
}

// joinedUses is the uses joined.
func (join *copyJoin) joinedUses() *joinedUses {
	return newJoinedUses(join.numbers, join.uses)
}

// flow is the index of the roads and the classes joined.
func (join *copyJoin) flow() *flowAdmissions {
	numbers := join.numbers
	admissions := &flowAdmissions{
		classes:              map[string][]accessorClass{},
		named:                map[string]accessorClass{},
		numbers:              numbers,
		roads:                groupNumbers(join.roads, len(numbers.keys)),
		seeds:                groupNumbers(join.seeds, len(numbers.names)),
		narrowedFromAnything: join.narrowedFromAnything,
		handed:               map[flowPackage]numberSet{},
		closures:             map[flowPackage]packageClosure{},
		reached:              map[string]*flowReached{},
	}
	var instantiations []numberPair
	for key := range uint32(len(numbers.keys)) {
		if numbers.isGeneric(key) && len(admissions.roads.of(key)) != 0 {
			instantiations = append(instantiations, numberPair{group: numbers.keys[key].declaration, member: key})
		}
	}
	admissions.instantiations = groupNumbers(instantiations, len(numbers.names))
	for _, handed := range join.handed {
		from := flowPackage{name: numbers.names[handed.name], directory: numbers.names[handed.directory]}
		if admissions.handed[from] == nil {
			admissions.handed[from] = newNumberSet(len(numbers.keys))
		}
		admissions.handed[from].add(handed.key)
	}
	sortByPath(join.classes)
	for _, class := range join.classes {
		held := accessorClass{name: class.name, file: class.file}
		admissions.named[class.name] = held
		for _, accessor := range class.accessors {
			admissions.classes[accessor] = append(admissions.classes[accessor], held)
		}
	}
	return admissions
}
