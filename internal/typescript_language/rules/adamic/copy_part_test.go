package adamic

import (
	"bytes"
	"reflect"
	"slices"
	"testing"
)

// writtenCopyPart is a part with every list filled, its entries out of order and one of each twice.
func writtenCopyPart() copyPart {
	style := flowKey{declaration: "source/Style.ts#265:Style"}
	box := flowKey{declaration: "source/Box.ts#264:Box", text: "<number>"}
	openBox := flowKey{declaration: "source/Box.ts#264:Box", open: true}
	carbon := flowPackage{name: "carbon", directory: "node_modules/carbon"}
	return copyPart{
		classes: []copyClass{
			{file: "source/Lazy.ts", name: "source/Lazy.ts#264:Lazy", accessors: []string{"width", "height"}},
			{file: "source/Lazy.ts", name: "source/Lazy.ts#264:Eager", accessors: []string{"width"}},
		},
		roads: []copyRoad{
			{from: style, to: openBox}, {from: box, to: style}, {from: style, to: openBox}, {from: box, to: box},
			{from: style, to: box}, {from: openBox, to: openBox},
		},
		seeds: []copySeed{
			{class: "source/Lazy.ts#264:Lazy", to: style}, {class: "source/Lazy.ts#264:Eager", to: style},
			{class: "source/Lazy.ts#264:Lazy", to: style},
		},
		narrowedFromAnything: []flowKey{style, box, style},
		handed: []copyHanded{
			{from: carbon, key: style}, {from: carbon, key: box}, {from: carbon, key: style},
		},
		uses: []copyUse{
			{of: "source/Card.tsx#263:Card", way: copyUseOther},
			{of: "source/Card.tsx#263:Card", way: copyUseHandedOn, into: "source/Memo.tsx#261:Memo"},
			{of: "source/Card.tsx#263:Card", way: copyUseRendered},
			{of: "source/Card.tsx#263:Card", way: copyUseOther},
		},
	}
}

// TestACopyPartReadsBackAsItWasWritten holds each list to its bytes: the part read back is the part settled.
func TestACopyPartReadsBackAsItWasWritten(test *testing.T) {
	test.Parallel()
	written := writtenCopyPart()
	written.settle()
	if len(written.roads) != 4 || len(written.seeds) != 2 || len(written.narrowedFromAnything) != 2 ||
		len(written.handed) != 2 || len(written.uses) != 3 {
		test.Fatalf("a settled part holds each entry once, with no road from a settled type to itself and the open "+
			"one's kept, and this one holds %+v", written)
	}
	read, whole := decodeCopyPart(written.encode())
	if !whole || !reflect.DeepEqual(read, written) {
		test.Errorf("read back whole %v:\n%+v\nwant\n%+v", whole, read, written)
	}
	empty, whole := decodeCopyPart((&copyPart{}).encode())
	if !whole || !reflect.DeepEqual(empty, copyPart{}) {
		test.Errorf("an empty part read back whole %v as %+v", whole, empty)
	}
}

// TestACopyPartsBytesFollowNoOrderItWasReadIn holds the bytes to what the part says: the same roads, seeds, types and
// uses met in another order make the same bytes, and the classes' order, which decides the one a finding names, moves
// them.
func TestACopyPartsBytesFollowNoOrderItWasReadIn(test *testing.T) {
	test.Parallel()
	forward, backward, reclassed := writtenCopyPart(), writtenCopyPart(), writtenCopyPart()
	slices.Reverse(backward.roads)
	slices.Reverse(backward.seeds)
	slices.Reverse(backward.narrowedFromAnything)
	slices.Reverse(backward.handed)
	slices.Reverse(backward.uses)
	slices.Reverse(reclassed.classes)
	forward.settle()
	backward.settle()
	reclassed.settle()
	if !bytes.Equal(forward.encode(), backward.encode()) {
		test.Error("the order a file's roads were met in moved its part's bytes")
	}
	if bytes.Equal(forward.encode(), reclassed.encode()) {
		test.Error("two classes in the other order made the same bytes")
	}
}

// TestDamagedBytesAreNoCopyPart cuts a part's bytes at every length and adds one more, and reads none of them as a
// part, so a file whose kept part was damaged is read again.
func TestDamagedBytesAreNoCopyPart(test *testing.T) {
	test.Parallel()
	written := writtenCopyPart()
	written.settle()
	encoded := written.encode()
	for length := range encoded {
		if part, whole := decodeCopyPart(encoded[:length]); whole {
			test.Errorf("the first %d of %d bytes read as the part %+v", length, len(encoded), part)
		}
	}
	if _, whole := decodeCopyPart(append(bytes.Clone(encoded), 0)); whole {
		test.Error("a part with a byte after it read as whole")
	}
	unknownWay := copyPart{uses: []copyUse{{of: "source/Card.tsx#263:Card", way: copyUseOther + 1}}}
	if _, whole := decodeCopyPart(unknownWay.encode()); whole {
		test.Error("a use of no known way read as whole")
	}
}
