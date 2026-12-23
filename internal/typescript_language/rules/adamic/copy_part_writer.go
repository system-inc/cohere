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
