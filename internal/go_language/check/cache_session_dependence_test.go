package check

import (
	"crypto/sha256"
	"testing"

	"github.com/system-inc/cohere/internal/go_language/cache"
)

// Each kind of dependence record is kept under a key its version's text is hashed into, the one place a version is
// read (#mtfdb1m), so a record the previous version wrote is under another key and never read: the host's records at
// dependence-record-9, the standard library's at standard-library-dependence-record-9, and the declarations-only ones
// of both at declarations-record-2 beside the whole records' version (#anfjtr3), each named here as its text is, so a
// version moved back fails the first check, and the second with it. Each key is derived as the store's reader derives
// it (DependenceRecordKey, StandardLibraryDependenceRecordKey, DeclarationsRecordKey,
// StandardLibraryDeclarationsRecordKey) and must be the one the named text is hashed into, so a version left out of
// its key fails the second alone. Those two are the whole pin: a record of 6 was kept under the key 6's text is hashed
// into, which is not 9's, so a third check against it could fail only where the second does.
func TestEachDependenceRecordIsReadOnlyUnderItsOwnVersionsKey(test *testing.T) {
	test.Parallel()

	key := cache.DigestOf([]byte("a package's first key"))
	hostKey := func(version string) cache.Key {
		return sha256.Sum256(append([]byte("dependence record "+version+" "), key[:]...))
	}
	standardLibraryKey := func(version string) cache.Key {
		return cache.DigestOf([]byte("standard library dependence record "+version), []byte("executable"),
			[]byte("toolchain"), key[:])
	}
	hostDeclarationsKey := func(version string) cache.Key {
		return sha256.Sum256(append([]byte("declarations record "+version+" dependence-record-9 "), key[:]...))
	}
	standardLibraryDeclarationsKey := func(version string) cache.Key {
		return cache.DigestOf([]byte("standard library declarations record "+version),
			[]byte("dependence-record-9"), []byte("executable"), []byte("toolchain"), key[:])
	}
	for _, each := range []struct {
		name    string
		version string
		want    string
		derived cache.Key
		at      func(string) cache.Key
	}{
		{"the host's", DependenceRecordVersion, "dependence-record-9", DependenceRecordKey(key), hostKey},
		{"the standard library's", StandardLibraryDependenceRecordVersion, "standard-library-dependence-record-9",
			StandardLibraryDependenceRecordKey(key, "executable", "toolchain"), standardLibraryKey},
		{"the host's declarations-only", DeclarationsRecordVersion, "declarations-record-2", DeclarationsRecordKey(key),
			hostDeclarationsKey},
		{"the standard library's declarations-only", DeclarationsRecordVersion, "declarations-record-2",
			StandardLibraryDeclarationsRecordKey(key, "executable", "toolchain"), standardLibraryDeclarationsKey},
	} {
		if each.version != each.want {
			test.Errorf("%s records are at %q, want %q", each.name, each.version, each.want)
		}
		if each.derived != each.at(each.want) {
			test.Errorf("%s record key is not the one %q is hashed into", each.name, each.want)
		}
	}
}
