package adamic

import "encoding/binary"

// copyPartReader reads bytes copyPartWriter wrote, each name by its text: a file's questions (answerAgain). A part's
// are read by copyJoin, by number. Once a read finds what no such bytes hold it has failed, and every later read gives
// a zero.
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
