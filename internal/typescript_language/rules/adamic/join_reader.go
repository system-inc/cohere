package adamic

import "encoding/binary"

/*
 * joinReader reads a part's bytes as copyPartReader does, a name by its number in the whole index. Once a read finds
 * what no part's bytes hold it has failed, and every later read gives a zero.
 */
type joinReader struct {
	rest   []byte
	names  []uint32
	failed bool
}

func (reader *joinReader) number() uint32 {
	if len(reader.rest) > 0 && reader.rest[0] < 0x80 && !reader.failed {
		value := reader.rest[0]
		reader.rest = reader.rest[1:]
		return uint32(value)
	}
	value, size := binary.Uvarint(reader.rest)
	if reader.failed || size <= 0 || value > 1<<31 {
		reader.failed = true
		return 0
	}
	reader.rest = reader.rest[size:]
	return uint32(value)
}

func (reader *joinReader) name() uint32 {
	number := int(reader.number())
	if reader.failed || number >= len(reader.names) {
		reader.failed = true
		return 0
	}
	return reader.names[number]
}

func (reader *joinReader) key() numberedKey {
	key := numberedKey{declaration: reader.name(), text: reader.name()}
	open := reader.number()
	reader.failed = reader.failed || open > 1
	key.isOpen = open == 1
	return key
}
