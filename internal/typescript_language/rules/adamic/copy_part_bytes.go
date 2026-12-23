package adamic

import "encoding/binary"

/*
 * A copyPart's bytes are its table of names and then its lists. A file writes the same few names over and over, so each
 * is spelled once, in the order the lists first use it, and is a number in them. Every count and number is a uvarint,
 * and each list opens with its length, so no two parts share their bytes.
 */

// copyPartWriter is a part's bytes being made: the lists so far, and the names they use.
type copyPartWriter struct {
	lists   []byte
	names   []string
	numbers map[string]int
}

// encode is the part's bytes, once settle has put it in the form they are made from.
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

// withNames is lists after the table of the names they use.
func (writer *copyPartWriter) withNames(lists []byte) []byte {
	encoded := binary.AppendUvarint(nil, uint64(len(writer.names)))
	for _, name := range writer.names {
		encoded = binary.AppendUvarint(encoded, uint64(len(name)))
		encoded = append(encoded, name...)
	}
	return append(encoded, lists...)
}

func (writer *copyPartWriter) number(value int) {
	writer.lists = binary.AppendUvarint(writer.lists, uint64(value))
}

func (writer *copyPartWriter) name(name string) {
	number, known := writer.numbers[name]
	if !known {
		number = len(writer.names)
		writer.numbers[name] = number
		writer.names = append(writer.names, name)
	}
	writer.number(number)
}

func (writer *copyPartWriter) key(key flowKey) {
	writer.name(key.declaration)
	writer.name(key.text)
	open := 0
	if key.open {
		open = 1
	}
	writer.number(open)
}

// copyPartReader reads bytes written this way, each name by its text: a file's questions (answerAgain). A part's are read
// by copyJoin, by number. Once a read finds what no such bytes hold it has failed, and every later read gives a zero.
type copyPartReader struct {
	rest   []byte
	names  []string
	failed bool
}

// readNames reads the table withNames writes, which every later read of a name looks in.
func (reader *copyPartReader) readNames() {
	reader.each(func() {
		length := reader.number()
		if length > len(reader.rest) {
			reader.failed = true
			return
		}
		reader.names = append(reader.names, string(reader.rest[:length]))
		reader.rest = reader.rest[length:]
	})
}

// each reads a list's length, then calls readEntry for each entry until one fails, so a length no list has reads no
// further than the bytes go.
func (reader *copyPartReader) each(readEntry func()) {
	for count := reader.number(); count > 0 && !reader.failed; count-- {
		readEntry()
	}
}

func (reader *copyPartReader) number() int {
	value, size := binary.Uvarint(reader.rest)
	if reader.failed || size <= 0 || value > 1<<31 {
		reader.failed = true
		return 0
	}
	reader.rest = reader.rest[size:]
	return int(value)
}

func (reader *copyPartReader) name() string {
	number := reader.number()
	if reader.failed || number >= len(reader.names) {
		reader.failed = true
		return ""
	}
	return reader.names[number]
}

func (reader *copyPartReader) key() flowKey {
	key := flowKey{declaration: reader.name(), text: reader.name()}
	open := reader.number()
	reader.failed = reader.failed || open > 1
	key.open = open == 1
	return key
}
