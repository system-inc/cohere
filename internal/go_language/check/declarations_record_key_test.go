package check

import (
	"testing"

	"github.com/system-inc/cohere/internal/go_language/cache"
)

// Both declarations-only record keys move with the whole records' version, DependenceRecordVersion (#anfjtr3): what
// the collector records is what that version names, so a collector change that moves it alone must leave every
// declarations-only record a miss, in the project's store and in the system cache's, whose executable identity a stamp
// can hold still across binaries. A record put under each key today is a miss under the same key at another whole
// records' version, and a hit at this one. Hash the version into neither key, and each record is a hit at the other
// version; hash another version than the whole records' into one, and its record is a miss at this one.
func TestADeclarationsRecordMissesOnceTheWholeRecordsVersionMoves(test *testing.T) {
	test.Parallel()

	store := cache.OpenAt(test.TempDir(), nil)
	key, record, moved := cache.Key{1, 2, 3}, []byte("a declarations-only record"), DependenceRecordVersion+"-moved"
	for _, kind := range []struct {
		name  string
		today cache.Key
		at    cache.Key
		after cache.Key
	}{
		{"the project's", DeclarationsRecordKey(key), declarationsRecordKeyAt(DependenceRecordVersion, key),
			declarationsRecordKeyAt(moved, key)},
		{"the standard library's", StandardLibraryDeclarationsRecordKey(key, "executable", "go1.27"),
			standardLibraryDeclarationsRecordKeyAt(DependenceRecordVersion, key, "executable", "go1.27"),
			standardLibraryDeclarationsRecordKeyAt(moved, key, "executable", "go1.27")},
	} {
		if putError := store.Put(kind.today, record); putError != nil {
			test.Fatal(putError)
		}
		if _, isHit := store.Get(kind.at); !isHit {
			test.Errorf("%s: want the record a hit at today's whole records' version", kind.name)
		}
		if _, isHit := store.Get(kind.after); isHit {
			test.Errorf("%s: want the record a miss once the whole records' version moves, got a hit", kind.name)
		}
	}
}

// A standard-library declarations record is read only by the cohere-go and under the toolchain that wrote it
// (StandardLibraryDeclarationsRecordKey): a record put under one is a miss under another executable's identity or
// another toolchain, and a hit under its own. Hash either into the key no more, and the record is a hit under another.
func TestAStandardLibraryDeclarationsRecordMissesUnderAnotherExecutableOrToolchain(test *testing.T) {
	test.Parallel()

	store := cache.OpenAt(test.TempDir(), nil)
	key := cache.Key{1, 2, 3}
	if putError := store.Put(StandardLibraryDeclarationsRecordKey(key, "executable", "go1.27"),
		[]byte("a declarations-only record")); putError != nil {
		test.Fatal(putError)
	}
	if _, isHit := store.Get(StandardLibraryDeclarationsRecordKey(key, "executable", "go1.27")); !isHit {
		test.Error("want the record a hit under its own executable and toolchain")
	}
	for _, other := range []struct {
		name       string
		executable string
		toolchain  string
	}{{"another executable", "another executable", "go1.27"}, {"another toolchain", "executable", "go1.28"}} {
		if _, isHit := store.Get(StandardLibraryDeclarationsRecordKey(key, other.executable, other.toolchain)); isHit {
			test.Errorf("want the record a miss under %s, got a hit", other.name)
		}
	}
}
