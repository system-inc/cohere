package adamic

import (
	"bytes"
	"fmt"
	"reflect"
	"testing"
)

// joinCopyParts is the index of the roads and the classes of parts, by their bytes, as a run joins them.
func joinCopyParts(parts []copyPart) *flowAdmissions {
	return joinedParts(parts).flow()
}

// joinedParts is a join of each of parts.
func joinedParts(parts []copyPart) *copyJoin {
	encoded := make([][]byte, len(parts))
	for place := range parts {
		encoded[place] = parts[place].encode()
	}
	join := newCopyJoin(encoded)
	for place := range encoded {
		if !join.add(encoded[place]) {
			panic(fmt.Sprintf("a part's own bytes are no part: %+v", parts[place]))
		}
	}
	return join
}

// decodeCopyPart is a part as the join reads it from its bytes, and false for bytes that are none.
func decodeCopyPart(encoded []byte) (copyPart, bool) {
	join := newCopyJoin([][]byte{encoded})
	if !join.add(encoded) {
		return copyPart{}, false
	}
	return join.part(), true
}

// part is everything the join holds, by name, in the order it was joined.
func (join *copyJoin) part() copyPart {
	numbers := join.numbers
	part := copyPart{classes: join.classes}
	for _, road := range join.roads {
		part.roads = append(part.roads, copyRoad{from: numbers.flowKey(road.group), to: numbers.flowKey(road.member)})
	}
	for _, seed := range join.seeds {
		part.seeds = append(part.seeds, copySeed{class: numbers.names[seed.group], to: numbers.flowKey(seed.member)})
	}
	for _, key := range join.narrowedFromAnything {
		part.narrowedFromAnything = append(part.narrowedFromAnything, numbers.flowKey(key))
	}
	for _, handed := range join.handed {
		from := flowPackage{name: numbers.names[handed.name], directory: numbers.names[handed.directory]}
		part.handed = append(part.handed, copyHanded{from: from, key: numbers.flowKey(handed.key)})
	}
	for _, use := range join.uses {
		part.uses = append(part.uses,
			copyUse{of: numbers.names[use.of], way: use.way, into: numbers.names[use.into]})
	}
	return part
}

// TestDamagedBytesLeaveAJoinAsItWas: bytes that are no part add nothing to a join, wherever they stop being one, so the
// index is the same as if the damaged part had never been kept.
func TestDamagedBytesLeaveAJoinAsItWas(test *testing.T) {
	test.Parallel()
	written := writtenCopyPart()
	written.settle()
	other := copyPart{
		classes:              []copyClass{{file: "Other.ts", name: "Other.ts#264:Other", accessors: []string{"other"}}},
		roads:                []copyRoad{{from: flowKey{declaration: "One"}, to: flowKey{declaration: "Two"}}},
		seeds:                []copySeed{{class: "Other.ts#264:Other", to: flowKey{declaration: "One"}}},
		narrowedFromAnything: []flowKey{{declaration: "Two", open: true}},
		handed:               []copyHanded{{from: flowPackage{name: "other"}, key: flowKey{text: "[string]"}}},
		uses:                 []copyUse{{of: "Other.ts#263:other", way: copyUseHandedOn, into: "Other.ts#261:into"}},
	}
	encoded := other.encode()
	for length := range encoded {
		join := joinedParts([]copyPart{written})
		if join.add(encoded[:length]) {
			test.Fatalf("the first %d of %d bytes joined as a part", length, len(encoded))
		}
		if after := join.part(); !reflect.DeepEqual(after, written) {
			test.Fatalf("the first %d of %d bytes left the join holding\n%+v\nwant\n%+v", length, len(encoded), after,
				written)
		}
	}
	join := joinedParts([]copyPart{written})
	if join.add(append(bytes.Clone(encoded), 0)) || !reflect.DeepEqual(join.part(), written) {
		test.Errorf("a part with a byte after it left the join holding\n%+v", join.part())
	}
	if !join.add(encoded) || reflect.DeepEqual(join.part(), written) {
		test.Error("the whole part joined nothing, so its damaged bytes prove nothing")
	}
}

// keptPartCount is how many parts BenchmarkAJoinOfKeptParts joins, the files of a middling project.
const keptPartCount = 2_000

// keptParts is a project's parts as an earlier run kept them, shaped as a generated project of as many files has them:
// 2 KB each, of some 30 names, half of them the file's own, with some 16 roads and 6 uses, most of them its own too.
func keptParts() [][]byte {
	shared := make([]flowKey, 200)
	for index := range shared {
		shared[index] = flowKey{
			declaration: fmt.Sprintf("source/shared/entities/Entity%03d.ts#265:Entity%03dInterface", index/4, index),
		}
		if index%4 == 3 {
			shared[index].text = "source/shared/entities/Identifier.ts#266:Identifier<>"
		}
	}
	encoded := make([][]byte, keptPartCount)
	for file := range encoded {
		path := fmt.Sprintf("source/feature%02d/Component%04d.tsx", file%50, file)
		var part copyPart
		if file%50 == 0 {
			part.classes = []copyClass{{file: path, name: path + "#264:Held", accessors: []string{"content", "width"}}}
			part.seeds = []copySeed{{class: path + "#264:Held", to: shared[file%len(shared)]}}
		}
		for index := range 16 {
			own := flowKey{declaration: fmt.Sprintf("%s#261:made/211:~%d", path, index)}
			part.roads = append(part.roads, copyRoad{from: own, to: shared[(file+index*7)%len(shared)]})
		}
		for index := range 6 {
			part.uses = append(part.uses, copyUse{of: fmt.Sprintf("%s#263:helper%d", path, index), way: copyUseOther})
		}
		part.settle()
		encoded[file] = part.encode()
	}
	return encoded
}

// BenchmarkAJoinOfKeptParts is what a run pays to have its index where no file moved: each kept part's bytes read and
// joined.
func BenchmarkAJoinOfKeptParts(benchmark *testing.B) {
	encoded := keptParts()
	total := 0
	for _, part := range encoded {
		total += len(part)
	}
	benchmark.SetBytes(int64(total))
	benchmark.ReportAllocs()
	for benchmark.Loop() {
		joinEncoded(benchmark, encoded)
	}
}

// joinEncoded joins parts by their bytes, as a run does that keeps them.
func joinEncoded(benchmark *testing.B, encoded [][]byte) {
	join := newCopyJoin(encoded)
	for _, part := range encoded {
		if !join.add(part) {
			benchmark.Fatal("a kept part's bytes are no part")
		}
	}
	join.flow()
	join.joinedUses()
}
