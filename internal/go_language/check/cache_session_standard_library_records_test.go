package check

import (
	"testing"

	"golang.org/x/tools/go/packages"

	"github.com/system-inc/cohere/internal/go_language/build_dependence"
	"github.com/system-inc/cohere/internal/go_language/cache"
)

// standardLibraryRecordsSession is a session over a project's store and a system cache's whose stamp is not
// cohere-go's identity, as a test's stamp sets it, holding a package of each standing a standard-library record is
// asked of: restored and unrecorded, standard-library packages restored from the system cache's store; given, one
// Analyze was given, keyed apart but kept in the project's store (KeptBySystemCache), restored from there and written
// there; checked, one the system cache missed, checked from source; and project, the project's own, restored from its
// store.
type standardLibraryRecordsSession struct {
	session    *CacheSession
	restored   *packages.Package
	unrecorded *packages.Package
	given      *packages.Package
	checked    *packages.Package
	project    *packages.Package
}

const (
	recordsExecutable = "cohere-go"
	recordsStamp      = "a test's stamp"
	recordsToolchain  = "go1.27 /goroot"
)

func newStandardLibraryRecordsSession(test *testing.T, records *dependenceRecords) standardLibraryRecordsSession {
	test.Helper()
	held := standardLibraryRecordsSession{
		restored:   &packages.Package{ID: "strings", PkgPath: "strings"},
		unrecorded: &packages.Package{ID: "unicode", PkgPath: "unicode"},
		given:      &packages.Package{ID: "errors", PkgPath: "errors"},
		checked:    &packages.Package{ID: "unicode/utf8", PkgPath: "unicode/utf8"},
		project:    &packages.Package{ID: "example.com/project", PkgPath: "example.com/project"},
	}
	held.session = &CacheSession{
		caching: &Caching{
			Store:   cache.OpenAt(test.TempDir(), nil),
			Context: cache.Context{ExecutableIdentity: recordsExecutable},
			StandardLibrary: &StandardLibraryCaching{
				System:    systemStore(test),
				Context:   cache.StandardLibraryContext{ExecutableIdentity: recordsStamp},
				Toolchain: recordsToolchain,
			},
		},
		keys: map[*packages.Package]cache.Key{held.given: {9}, held.project: {10}},
		hits: map[*packages.Package]*restoredPackage{
			held.restored: {}, held.unrecorded: {}, held.given: {}, held.project: {},
		},
		given:   map[*packages.Package]bool{held.given: true},
		written: map[*packages.Package]bool{held.given: true},
		standardLibraryKeys: map[*packages.Package]cache.Key{
			held.restored: {1}, held.unrecorded: {2}, held.given: {3}, held.checked: {4},
		},
		dependence: records,
	}
	return held
}

// A whole standard-library record is written for a package restored from the system cache's store alone, and only
// when the side load built it (WriteStandardLibraryRecords), under cohere-go's own identity: never the system cache's
// stamp, which can stay one across binaries whose collectors record otherwise. Over a session that asks it of every
// standing, with the side load holding every record but unrecorded's, restored's record is written and nothing else.
// Write one for unrecorded, as an empty record the next run says is in another format, or for the given, checked or
// project's package, and the count is more than one; key it by the stamp, and the store holds none under cohere-go's
// identity.
func TestOnlyARestoredStandardLibraryPackageHasItsWholeRecordWritten(test *testing.T) {
	test.Parallel()

	held := newStandardLibraryRecordsSession(test, &dependenceRecords{})
	var asked []string
	failed, writeError := held.session.WriteStandardLibraryRecords(func(path string) ([]byte, bool) {
		asked = append(asked, path)
		if path == held.unrecorded.PkgPath {
			return nil, false
		}
		return []byte("the record of " + path), true
	})
	if failed != 0 || writeError != nil {
		test.Fatalf("%d writes failed: %v", failed, writeError)
	}
	if written := held.session.dependence.counts.StandardLibraryWritten; written != 1 {
		test.Errorf("wrote %d whole standard-library records, asked of %q, want restored's alone", written, asked)
	}
	restoredKey := StandardLibraryDependenceRecordKey(held.session.standardLibraryKeys[held.restored],
		recordsExecutable, recordsToolchain)
	if record, isStored := held.session.caching.Store.Get(restoredKey); !isStored ||
		string(record) != "the record of strings" {
		test.Errorf("the store holds %q, %t under cohere-go's identity, want restored's record", record, isStored)
	}
	unrecordedKey := StandardLibraryDependenceRecordKey(held.session.standardLibraryKeys[held.unrecorded],
		recordsExecutable, recordsToolchain)
	if held.session.caching.Store.Holds(unrecordedKey) {
		test.Error("the store holds a record of unrecorded, which the side load did not build")
	}
}

// A whole standard-library record is read for a package restored from the system cache's store alone
// (readStandardLibraryRecords): a standard-library package checked from source, or one Analyze was given, which the
// project's store keeps, has none read, though the store holds bytes under the key it would have. Read one, and
// those bytes are a problem said and counted unreadable.
func TestOnlyARestoredStandardLibraryPackageHasItsWholeRecordRead(test *testing.T) {
	test.Parallel()

	held := newStandardLibraryRecordsSession(test, &dependenceRecords{})
	for _, each := range []*packages.Package{held.checked, held.given} {
		key := StandardLibraryDependenceRecordKey(held.session.standardLibraryKeys[each], recordsExecutable,
			recordsToolchain)
		if putError := held.session.caching.Store.Put(key, []byte("not a record")); putError != nil {
			test.Fatal(putError)
		}
	}
	held.session.readStandardLibraryRecords([]*packages.Package{held.checked, held.given, held.project})
	for _, each := range []*packages.Package{held.checked, held.given, held.project} {
		if _, isRecorded := held.session.StandardLibraryRecord(each); isRecorded {
			test.Errorf("%s has a standard-library record read", each.ID)
		}
	}
	if counts, problems := held.session.dependence.counts, held.session.counts.Problems; counts !=
		(DependenceRecordCounts{}) || len(problems) != 0 {
		test.Errorf("the read counts %+v and says %q, want nothing read", counts, problems)
	}
}

// A standard-library declarations record is read from the system cache's store for a package restored from there
// alone (readStandardLibraryDeclarations): one the system cache missed, checked from source, has none read, though the
// store holds bytes under the key it would have. Read one, and those bytes are a problem said and counted unreadable.
func TestOnlyARestoredStandardLibraryPackageHasItsDeclarationsRecordRead(test *testing.T) {
	test.Parallel()

	held := newStandardLibraryRecordsSession(test,
		&dependenceRecords{declarationsOnly: true, decode: build_dependence.DecodeRecord})
	key := StandardLibraryDeclarationsRecordKey(held.session.standardLibraryKeys[held.checked], recordsStamp,
		recordsToolchain)
	if putError := held.session.caching.StandardLibrary.System.Put(key, []byte("not a record")); putError != nil {
		test.Fatal(putError)
	}
	held.session.readStandardLibraryDeclarations([]*packages.Package{held.checked, held.given, held.project})
	if _, isRecorded := held.session.StandardLibraryRecord(held.checked); isRecorded {
		test.Error("checked, which the system cache missed, has a declarations record read")
	}
	if counts, problems := held.session.dependence.counts, held.session.counts.Problems; counts !=
		(DependenceRecordCounts{}) || len(problems) != 0 {
		test.Errorf("the read counts %+v and says %q, want nothing read", counts, problems)
	}
}

// A standard-library package Analyze was given has its declarations record written beside its entry in the project's
// store, and never one in the system cache's (WriteDeclarationsRecords, standardLibraryDeclarationsKey), which holds
// no package the project's rules report on; restored's goes to the system cache's store under its stamp, and
// unrecorded, whose graph holds no live record, has none. Give the given package a key there, and two
// standard-library records are written.
func TestAGivenStandardLibraryPackagesDeclarationsRecordStaysInTheProjectsStore(test *testing.T) {
	test.Parallel()

	held := newStandardLibraryRecordsSession(test,
		&dependenceRecords{declarationsOnly: true, decode: build_dependence.DecodeRecord})
	failed, writeError := held.session.WriteDeclarationsRecords(func(saved *packages.Package) ([]byte, bool) {
		if saved == held.unrecorded {
			return nil, false
		}
		return []byte("the declarations record of " + saved.PkgPath), true
	})
	if failed != 0 || writeError != nil {
		test.Fatalf("%d writes failed: %v", failed, writeError)
	}
	if counts := held.session.dependence.counts; counts.Written != 1 || counts.StandardLibraryWritten != 1 {
		test.Errorf("the writes count %+v, want the given package's in the project's store and restored's in the "+
			"system cache's", counts)
	}
	if !held.session.caching.Store.Holds(DeclarationsRecordKey(held.session.keys[held.given])) {
		test.Error("the project's store holds no declarations record of the given package")
	}
	restoredKey := StandardLibraryDeclarationsRecordKey(held.session.standardLibraryKeys[held.restored], recordsStamp,
		recordsToolchain)
	if !held.session.caching.StandardLibrary.System.Holds(restoredKey) {
		test.Error("the system cache's store holds no declarations record of restored under its stamp")
	}
}
