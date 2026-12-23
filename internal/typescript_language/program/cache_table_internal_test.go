package program

import (
	"bytes"
	"crypto/sha256"
	"encoding/gob"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
)

var internalTestIdentity = CacheTableIdentity{
	SelfCommit:     "test",
	CompilerCommit: "test",
	GoToolchain:    "go-test",
	Platform:       "test/test",
}

// encodeRaw writes a header and a body exactly as given, so a test can produce what no current encoder
// would: an old version, a wrong magic, another commit, a list index past its table. The body is of whichever
// section's type the test writes.
func encodeRaw[Body any](test *testing.T, header cacheTableHeader, body Body) []byte {
	test.Helper()
	var buffer bytes.Buffer
	encoder := gob.NewEncoder(&buffer)
	if encodeError := encoder.Encode(header); encodeError != nil {
		test.Fatal(encodeError)
	}
	if encodeError := encoder.Encode(body); encodeError != nil {
		test.Fatal(encodeError)
	}
	return buffer.Bytes()
}

func currentHeader(section string) cacheTableHeader {
	return cacheTableHeader{
		Magic:    cacheTableMagic,
		Version:  cacheTableVersion,
		Identity: internalTestIdentity,
		Section:  section,
	}
}

// writeRaw puts a raw file into a table's directory.
func writeRaw(test *testing.T, directory string, name string, contents []byte) {
	test.Helper()
	if writeError := os.WriteFile(filepath.Join(directory, name), contents, 0o644); writeError != nil {
		test.Fatal(writeError)
	}
}

// TestCacheTableRefusesAnotherFormat covers the header fields no other build of this code can get wrong,
// and so only a raw write can: whatever the version is now, never a number someone must remember to
// update, the magic, and the section a file says it holds.
func TestCacheTableRefusesAnotherFormat(test *testing.T) {
	test.Parallel()
	for name, header := range map[string]cacheTableHeader{
		"an older version": {
			Magic:    cacheTableMagic,
			Version:  cacheTableVersion - 1,
			Identity: internalTestIdentity,
			Section:  cacheTableTypesSection,
		},
		"a newer version": {
			Magic:    cacheTableMagic,
			Version:  cacheTableVersion + 1,
			Identity: internalTestIdentity,
			Section:  cacheTableTypesSection,
		},
		"another magic": {
			Magic:    "something else",
			Version:  cacheTableVersion,
			Identity: internalTestIdentity,
			Section:  cacheTableTypesSection,
		},
		"another section": {
			Magic:    cacheTableMagic,
			Version:  cacheTableVersion,
			Identity: internalTestIdentity,
			Section:  cacheTableFormatSection,
		},
		"another toolchain": {Magic: cacheTableMagic, Version: cacheTableVersion, Identity: CacheTableIdentity{
			SelfCommit:     "test",
			CompilerCommit: "test",
			GoToolchain:    "other",
			Platform:       "test/test",
		}, Section: cacheTableTypesSection},
	} {
		test.Run(name, func(test *testing.T) {
			test.Parallel()
			directory := test.TempDir()
			writeRaw(
				test,
				directory,
				cacheTableFile(cacheTableTypesSection),
				encodeRaw(test, header, &TypesSection{Version: typesSectionVersion}),
			)
			table, readCacheTableError := ReadCacheTable(
				directory,
				internalTestIdentity,
				CacheTableSections{Types: true},
				PathAnchor{},
			)
			if !errors.Is(readCacheTableError, ErrorCacheTableUnreadable) || table.Types != nil {
				test.Fatalf("read %s: section %v, error %v", name, table.Types, readCacheTableError)
			}
		})
	}
}

// A parts file whose body doesn't unpack is dropped and named, as any other unreadable file is.
func TestPartsThatDontUnpackAreDropped(test *testing.T) {
	test.Parallel()
	directory := test.TempDir()
	writeRaw(
		test,
		directory,
		cacheTableFile(cacheTablePartsSection),
		encodeRaw(test, currentHeader(cacheTablePartsSection), []byte("nothing compressed")),
	)
	table, readCacheTableError := ReadCacheTable(
		directory,
		internalTestIdentity,
		CacheTableSections{Parts: true},
		PathAnchor{},
	)
	if !errors.Is(readCacheTableError, ErrorCacheTableUnreadable) || table.Parts != nil {
		test.Fatalf("read parts that don't unpack: section %v, error %v", table.Parts, readCacheTableError)
	}
}

// formatFifteenStoredDiagnostic is a stored type diagnostic as format 15 encoded it, before its offset read
// Start and its arguments MessageArguments. gob matches fields by name, so this shape decoded by the current
// one would leave both at their zero value without an error.
type formatFifteenStoredDiagnostic struct {
	//cohere:ignore consistency-no-abbreviated-identifier gob reads the name, and format 15 wrote this one
	Pos, End   int
	Code       int32
	MessageKey string
	//cohere:ignore consistency-no-abbreviated-identifier gob reads the name, and format 15 wrote this one
	MessageArgs []string
}

// formatFifteenTypesSection is the types section as format 15 encoded it, around its diagnostics.
type formatFifteenTypesSection struct {
	Version int
	Entries map[string]formatFifteenTypesEntry
}

// formatFifteenTypesEntry is one file's diagnostics as format 15 encoded them.
type formatFifteenTypesEntry struct {
	Diagnostics []formatFifteenStoredDiagnostic
}

// TestCacheTableRebuildsATypesSectionOfFormatFifteen: a table written before the stored diagnostic's fields
// were spelled out is discarded on its version, never read into a diagnostic at offset zero with no
// arguments, and the section written in its place reads back whole.
func TestCacheTableRebuildsATypesSectionOfFormatFifteen(test *testing.T) {
	test.Parallel()
	directory := test.TempDir()
	formatFifteenHeader := currentHeader(cacheTableTypesSection)
	formatFifteenHeader.Version = 15
	writeRaw(test, directory, cacheTableFile(cacheTableTypesSection), encodeRaw(test, formatFifteenHeader,
		&formatFifteenTypesSection{
			Version: typesSectionVersion,
			Entries: map[string]formatFifteenTypesEntry{
				"/a.ts": {Diagnostics: []formatFifteenStoredDiagnostic{
					{Pos: 7, End: 9, Code: 2322, MessageKey: "key", MessageArgs: []string{"string"}},
				}},
			},
		}))
	sections := CacheTableSections{Types: true}
	discarded, readFormatFifteenError := ReadCacheTable(directory, internalTestIdentity, sections, PathAnchor{})
	if !errors.Is(readFormatFifteenError, ErrorCacheTableUnreadable) || discarded.Types != nil {
		test.Fatalf("a format 15 types section was read: section %v, error %v", discarded.Types, readFormatFifteenError)
	}

	rebuilt := &TypesSection{Version: typesSectionVersion, Entries: map[string]TypesEntry{
		"/a.ts": {Diagnostics: []StoredDiagnostic{
			{Start: 7, End: 9, Code: 2322, MessageKey: "key", MessageArguments: []string{"string"}},
		}},
	}}
	writeError := WriteCacheTable(directory, &CacheTable{Types: rebuilt}, internalTestIdentity, sections, PathAnchor{})
	if writeError != nil {
		test.Fatal(writeError)
	}
	read, readRebuiltError := ReadCacheTable(directory, internalTestIdentity, sections, PathAnchor{})
	if readRebuiltError != nil {
		test.Fatal(readRebuiltError)
	}
	if !reflect.DeepEqual(read.Types, rebuilt) {
		test.Fatalf("the rebuilt types section read back as %+v, written as %+v", read.Types, rebuilt)
	}
}

// TestCacheTableRefusesAListIndexPastItsTable pins the one check gob cannot make for us. The rule lists
// are interned by hand, and an index trusted past its table would hand an entry another file's rules.
func TestCacheTableRefusesAListIndexPastItsTable(test *testing.T) {
	test.Parallel()
	for _, field := range []string{"Rules", "TypedRules", "Listening", "ShapedRules"} {
		test.Run(field, func(test *testing.T) {
			test.Parallel()
			entry := lintCacheWireEntry{Path: "/a.ts"}
			reflect.ValueOf(&entry).Elem().FieldByName(field).SetInt(1)
			wire := &lintCacheWire{
				Version: lintCacheVersion,
				Lists:   [][]string{{"no-debugger"}},
				Entries: []lintCacheWireEntry{entry},
			}
			directory := test.TempDir()
			writeRaw(
				test,
				directory,
				cacheTableFile(cacheTableFindingsSection),
				encodeRaw(test, currentHeader(cacheTableFindingsSection), wire),
			)
			table, readCacheTableError := ReadCacheTable(
				directory,
				internalTestIdentity,
				CacheTableSections{Findings: true},
				PathAnchor{},
			)
			if !errors.Is(readCacheTableError, ErrorCacheTableUnreadable) || table.Findings != nil {
				test.Fatalf("an entry whose %s index is past the list table was read: %v", field, readCacheTableError)
			}
		})
	}
}

// TestCacheTableDropsAFindingsSectionOfAnotherMeaning: the findings section keeps its own version, for
// changes in what an entry means rather than in its shape. One of another version is dropped, which is a
// miss, and the run beside it is kept, since each is proven by its own key.
func TestCacheTableDropsAFindingsSectionOfAnotherMeaning(test *testing.T) {
	test.Parallel()
	directory := test.TempDir()
	writeRaw(test, directory, cacheTableRunFile("--no-fix"),
		encodeRaw(
			test,
			currentHeader(cacheTableRunSection),
			cacheTableRunBody{Invocation: "--no-fix", Run: &RunCache{Key: "kept"}},
		))
	writeRaw(
		test,
		directory,
		cacheTableFile(cacheTableFindingsSection),
		encodeRaw(test, currentHeader(cacheTableFindingsSection),
			&lintCacheWire{
				Version: lintCacheVersion - 1,
				Lists:   [][]string{{}},
				Entries: []lintCacheWireEntry{{Path: "/a.ts"}},
			}),
	)
	table, readCacheTableError := ReadCacheTable(
		directory,
		internalTestIdentity,
		CacheTableSections{Runs: []string{"--no-fix"}, Findings: true},
		PathAnchor{},
	)
	if readCacheTableError != nil {
		test.Fatalf("reading: %v", readCacheTableError)
	}
	if table.Findings != nil {
		test.Error("a findings section of another version was used")
	}
	if table.Runs["--no-fix"] == nil {
		test.Error("the run was thrown away with the findings")
	}
}

// A file written by another cohere commit is discarded alone (#45ekc65): planted beside current files, it
// takes nothing else with it, and the error names it. The format record from another commit is the one file
// kept, for its own key to decide. A run file answering for another invocation than its name is dropped too.
func TestAFileFromAnotherCohereCommitIsDiscardedAlone(test *testing.T) {
	test.Parallel()
	directory := test.TempDir()
	current := &CacheTable{
		Runs:     map[string]*RunCache{"": {Key: "bare"}, "--no-fix": {Key: "no-fix"}},
		Findings: &LintCache{Version: lintCacheVersion, Entries: []LintCacheEntry{{Path: "/a.ts"}}},
		Shapes:   map[string]FileShape{"/a.ts": {Version: "1"}},
		Types:    &TypesSection{Version: typesSectionVersion},
	}
	if writeCacheTableError := WriteCacheTable(
		directory,
		current,
		internalTestIdentity,
		EveryCacheTableSection,
		PathAnchor{},
	); writeCacheTableError != nil {
		test.Fatal(writeCacheTableError)
	}
	other := internalTestIdentity
	other.SelfCommit = "another"
	otherHeader := func(section string) cacheTableHeader {
		header := currentHeader(section)
		header.Identity = other
		return header
	}
	writeRaw(test, directory, cacheTableFile(cacheTableShapesSection),
		encodeRaw(
			test,
			otherHeader(cacheTableShapesSection),
			map[string]FileShape{"/a.ts": {Version: "stale"}},
		))
	writeRaw(test, directory, cacheTableFile(cacheTableFormatSection),
		encodeRaw(test, otherHeader(cacheTableFormatSection), &FormatSection{Key: "formatter"}))

	table, readCacheTableError := ReadCacheTable(directory, internalTestIdentity, EveryCacheTableSection, PathAnchor{})
	if !errors.Is(readCacheTableError, ErrorCacheTablePartlyKept) ||
		!strings.Contains(readCacheTableError.Error(), cacheTableFile(cacheTableShapesSection)) {
		test.Fatalf("the planted file was not reported as another commit's: %v", readCacheTableError)
	}
	if table.Shapes != nil {
		test.Error("another commit's shapes were used")
	}
	if table.Formatted == nil || table.Formatted.Key != "formatter" {
		test.Error("another commit's format record was not kept for its key to decide")
	}
	if table.Runs[""] == nil || table.Runs["--no-fix"] == nil || table.Findings == nil || table.Types == nil {
		test.Errorf(
			"a current file went with the planted one: runs %v, findings %v, types %v",
			table.Runs,
			table.Findings != nil,
			table.Types != nil,
		)
	}

	// A run file under the wrong name is refused, whatever it holds.
	if renameError := os.Rename(
		filepath.Join(directory, cacheTableRunFile("")),
		filepath.Join(directory, cacheTableRunFile("--fix")),
	); renameError != nil {
		test.Fatal(renameError)
	}
	table, readCacheTableError = ReadCacheTable(
		directory,
		internalTestIdentity,
		CacheTableSections{Runs: []string{"--fix"}},
		PathAnchor{},
	)
	if !errors.Is(readCacheTableError, ErrorCacheTableUnreadable) || table.Runs["--fix"] != nil {
		test.Fatalf("a run recorded for the bare invocation answered for --fix: %v", readCacheTableError)
	}
}

// A file the table no longer has is removed on sight and never read, whatever it holds: the single file it was before
// format 8, and the one of declaration signatures it had until format 20.
func TestARetiredFileOfTheTableIsRemovedUnread(test *testing.T) {
	test.Parallel()
	for _, retired := range retiredCacheTableFiles {
		directory := test.TempDir()
		writeRaw(test, directory, retired, []byte("whatever an older cohere wrote"))
		_, readCacheTableError := ReadCacheTable(directory, internalTestIdentity, EveryCacheTableSection, PathAnchor{})
		if !errors.Is(readCacheTableError, os.ErrNotExist) {
			test.Errorf("reading a directory holding only %s: %v", retired, readCacheTableError)
		}
		if _, statError := os.Stat(filepath.Join(directory, retired)); !errors.Is(statError, os.ErrNotExist) {
			test.Errorf("%s is still there: %v", retired, statError)
		}
	}
}

// pinnedCacheTableShapes is the encoded shape each format version stands for. gob decodes a renamed,
// added or removed field without error, into a zero value, so a shape that changes under an unchanged
// version is a silent partial read of every old table. Changing a field means bumping cacheTableVersion
// and pinning the new shape under it, and this test says so when it is forgotten.
var pinnedCacheTableShapes = map[int]string{
	1:  "3db631dcfd27db51bf5c9e29a4a0ac41a7ba30dc90aeb8712037e057a516effb",
	2:  "30d879299d079a880679687f46936674d9ecd124a5916a1ea76ff210d6e67873",
	3:  "c01be7eecead0ab5c95964ed45cb149bcfd0883b2130a21e39d8d25e3c1d3622",
	4:  "f215adaa07ccb0ee6926835db75c04bc8d9b001003eefac84388b95e1f85e9e9",
	5:  "850508d7af486cc0b05eab3dd93ac299e60b678a00ff30e8702f98210505949f",
	6:  "cc48115e6624c13b4d674cf5c0d4c47da536f02516afdd5575344321ce77dc2b",
	7:  "efe906781bbaf6e01d9c195c2b08f8cb9f5e855fdb445bfc5b2edcdada8d4ada",
	8:  "b75bba7c7483bb48bb6fc5c8e2d2b38a3d337fbddb67d95ce423069807772e5e",
	9:  "51a0ac42299c64e9c01ee4daae5e05482437993bec1ae5cb730a7dda7e7f592b",
	10: "295b6d55fc54d1269471e40676b04b3876baac62a8779c23d79e0c9f1118481c",
	11: "05b274b78356fdf614f2b8b60faa41a4fdeaa9522627a8244ff3a4e9e1314507",
	12: "9205583b30639c3716e0f12554904157381c15dfabc355233523722aa3c50594",
	13: "92cec94e75987f5af469a8fe4e611c4e95ee9d56a41ad9003db764354922a60c",
	14: "5c81e8d748ea0cf87759a0e7de3d205cbc70a6ab930d09b7a827d34e2dd9eb4b",
	15: "5b2612f8b8bd8ec1aefe9b94d18dd81bf2a05115282a3c2e80edc8b6fe40abd5",
	16: "f63ccb50b6678d64a2e10aac7265ffa0d4711bbde7839a073e86015b41cf3dc9",
	17: "b5dda13c3c6edad32c8ac143baee8efdd93d17b67e334e315a4d0c028db6311d",
	18: "9850c27a78c420aef1021f468d9dc9aace03efe8237bc76c7d5aa81d22f9ce2f",
	19: "f1eea86cf7fcb176d111b563a7467a69d09f5904c09791c815641a2b4a377be1",
	20: "4fcbd4b113e2363c950921d899cad37769b1470fb50c29535b7adf27b3631dc7",
	21: "2a9446595c110316241bf58906390406ce7c419db080a22b2203a3ac8c5b1698",
	22: "53ea79c61633b06bc35425530741aebc7e7e00ea018acf70a4ad0889074274f4",
	23: "55395b683a17f82ed20ee247bd46d4bb4ed1153da3f1abda3b1b815f262fb69a",
}

func TestCacheTableShapeIsPinnedToItsVersion(test *testing.T) {
	test.Parallel()
	shape := describeShape(reflect.TypeOf(cacheTableHeader{})) +
		"\n" +
		describeShape(reflect.TypeOf(cacheTableBodies{}))
	sum := fmt.Sprintf("%x", sha256.Sum256([]byte(shape)))
	pinned, found := pinnedCacheTableShapes[cacheTableVersion]
	if !found || pinned != sum {
		test.Fatalf("the cache table's encoded shape is %s under version %d, pinned as %q.\n"+
			"If a field changed, bump cacheTableVersion and pin %s under the new version: an old table would "+
			"otherwise decode into zero values without an error.\nThe shape:\n%s",
			sum, cacheTableVersion, pinned, sum, shape)
	}
}

// describeShape renders a type the way gob sees it: exported fields by name and type, recursively.
func describeShape(subject reflect.Type) string {
	var out strings.Builder
	var walk func(reflect.Type, map[reflect.Type]bool)
	walk = func(subject reflect.Type, seen map[reflect.Type]bool) {
		switch subject.Kind() {
		case reflect.Pointer:
			out.WriteString("*")
			walk(subject.Elem(), seen)
		case reflect.Slice:
			out.WriteString("[]")
			walk(subject.Elem(), seen)
		case reflect.Array:
			fmt.Fprintf(&out, "[%d]", subject.Len())
			walk(subject.Elem(), seen)
		case reflect.Map:
			out.WriteString("map[")
			walk(subject.Key(), seen)
			out.WriteString("]")
			walk(subject.Elem(), seen)
		case reflect.Struct:
			if seen[subject] {
				out.WriteString(subject.Name())
				return
			}
			seen[subject] = true
			out.WriteString(subject.Name() + "{")
			for index := range subject.NumField() {
				field := subject.Field(index)
				if !field.IsExported() {
					continue
				}
				out.WriteString(field.Name + " ")
				walk(field.Type, seen)
				out.WriteString("; ")
			}
			out.WriteString("}")
		default:
			out.WriteString(subject.Kind().String())
		}
	}
	walk(subject, map[reflect.Type]bool{})
	return out.String()
}

// Rule lists are interned by their length and their two ends, and that key is only a filter: two lists that
// share it and differ in the middle stay two lists, and every entry resolves back to exactly its own.
func TestInterningKeepsListsThatShareTheirEndsApart(test *testing.T) {
	test.Parallel()
	cache := &LintCache{Version: lintCacheVersion}
	lists := [][]string{
		{"a", "b", "c"},
		{"a", "x", "c"},
		{"a", "b", "c"},
		{},
		nil,
		{"a", "c"},
	}
	for index, list := range lists {
		cache.Entries = append(cache.Entries, LintCacheEntry{Path: fmt.Sprintf("/f%d.ts", index), Rules: list})
	}
	wire := cache.wire()
	if len(wire.Lists) != 4 {
		test.Errorf("%d distinct lists interned from 4 distinct ones: %v", len(wire.Lists), wire.Lists)
	}
	back, cacheError := wire.cache()
	if cacheError != nil {
		test.Fatal(cacheError)
	}
	for index, list := range lists {
		if strings.Join(back.Entries[index].Rules, ",") != strings.Join(list, ",") {
			test.Errorf("entry %d came back with %v, want %v", index, back.Entries[index].Rules, list)
		}
	}
}
