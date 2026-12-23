package adamic

/*
 * copyNumbers numbers the names and the keys of adamic/no-prototype-member-copy's index in the order the join meets
 * them. A project's files write tens of thousands of names, most of them once, so a name is looked up once for each
 * file that writes it, and a road, a seed or a use is a few numbers from there on. A question's names are looked up when
 * it is asked.
 */
type copyNumbers struct {
	// names is each name by its number. The first is "", which a key with no declaration or no arguments holds.
	names  []string
	byName map[string]uint32

	// keys is each key by its number.
	keys []numberedKey
	// settled and open are, by a declaration's number, the key of the type it declares with no arguments and that of an
	// open one, each one more than its number and 0 for none.
	settled []uint32
	open    []uint32
	// instantiations is the number of every other key, by itself.
	instantiations map[numberedKey]uint32
}

// numberedKey is a flowKey with its names' numbers for them.
type numberedKey struct {
	declaration uint32
	text        uint32
	isOpen      bool
}

// newCopyNumbers has room for as many names as given, and for as many keys.
func newCopyNumbers(names int) *copyNumbers {
	numbers := &copyNumbers{
		names:          make([]string, 0, names+1),
		byName:         make(map[string]uint32, names+1),
		keys:           make([]numberedKey, 0, names),
		settled:        make([]uint32, 0, names+1),
		open:           make([]uint32, 0, names+1),
		instantiations: map[numberedKey]uint32{},
	}
	numbers.name("")
	return numbers
}

// name is a name's number, a new one for a name not met before.
func (numbers *copyNumbers) name(name string) uint32 {
	number, known := numbers.byName[name]
	if !known {
		number = uint32(len(numbers.names))
		numbers.byName[name] = number
		numbers.names = append(numbers.names, name)
		numbers.settled = append(numbers.settled, 0)
		numbers.open = append(numbers.open, 0)
	}
	return number
}

// key is a key's number, a new one for a key not met before.
func (numbers *copyNumbers) key(key numberedKey) uint32 {
	number, known := numbers.find(key)
	if known {
		return number
	}
	number = uint32(len(numbers.keys))
	numbers.keys = append(numbers.keys, key)
	switch {
	case key.text != 0:
		numbers.instantiations[key] = number
	case key.isOpen:
		numbers.open[key.declaration] = number + 1
	default:
		numbers.settled[key.declaration] = number + 1
	}
	return number
}

// find is a key's number, and whether any part holds the key.
func (numbers *copyNumbers) find(key numberedKey) (uint32, bool) {
	if key.text != 0 {
		number, known := numbers.instantiations[key]
		return number, known
	}
	declared := numbers.settled
	if key.isOpen {
		declared = numbers.open
	}
	number := declared[key.declaration]
	return number - 1, number != 0
}

// isGeneric is flowKey.generic of a key by its number.
func (numbers *copyNumbers) isGeneric(key uint32) bool {
	numbered := numbers.keys[key]
	return numbered.declaration != 0 && (numbered.isOpen || numbered.text != 0)
}

// flowKey is a key as the parts write it, by its number.
func (numbers *copyNumbers) flowKey(key uint32) flowKey {
	numbered := numbers.keys[key]
	return flowKey{
		declaration: numbers.names[numbered.declaration], text: numbers.names[numbered.text], open: numbered.isOpen,
	}
}
