package load

import (
	"bytes"
	"encoding/gob"
	"os"
	"path/filepath"
	"slices"
	"testing"
)

// namedFiles are a module whose listing on linux with cgo off names every file of base, the ones linux leaves out too,
// no package of windowed, whose only file is windows's, and every file of native but its C source.
var namedFiles = map[string]string{
	"go.mod":                       "module example.com/named\n\ngo 1.24\n",
	"base/base.go":                 "package base\n\n// Base is one.\nconst Base = 1\n",
	"base/more.go":                 "package base\n\n// More is two.\nconst More = 2\n",
	"base/base_test.go":            "package base\n",
	"base/base_windows.go":         "package base\n",
	"base/assembly_windows.s":      "// Nothing.\n",
	"base/object_windows.syso":     "",
	"windowed/windowed_windows.go": "package windowed\n",
	"native/native.go":             "package native\n\n// #include \"native.h\"\nimport \"C\"\n",
	"native/plain.go":              "package native\n",
	"native/native.c":              "// Nothing.\n",
	"native/native.h":              "// Nothing.\n",
}

// linuxModules and linuxVendor are linux's environment for a module that lists in process, and for one go list lists,
// since the lister that answers in process never takes a vendored one.
var (
	linuxModules = []string{"GOWORK=off", "GOOS=linux", "CGO_ENABLED=0", "GOFLAGS="}
	linuxVendor  = []string{"GOWORK=off", "GOOS=linux", "CGO_ENABLED=0", "GOFLAGS=-mod=vendor"}
)

// listNamed writes namedFiles into a directory of its own and lists it under environment, in process or by go list as
// inProcess says, returning the directory, its go environment and the listing.
func listNamed(test *testing.T, environment []string, inProcess bool) (string, *GoEnvironment, *listing) {
	test.Helper()
	root := test.TempDir()
	writeListingFiles(test, root, namedFiles)
	goEnvironment, environmentError := ReadGoEnvironment(root, environment, nil, nil)
	if environmentError != nil {
		test.Fatal(environmentError)
	}
	listed, listError := list(goEnvironment, []string{"./..."}, nil, nil, nil, nil, nil)
	if listError != nil {
		test.Fatal(listError)
	}
	if listed.inProcess != inProcess {
		test.Fatalf("listed in process %t, want %t: %s", listed.inProcess, inProcess, listed.goListReason)
	}
	return root, goEnvironment, listed
}

// A listing is kept only where it names every file its fingerprint read (#ybe1md5), whichever lister made it: one
// changed between the two would read as current from then on. Each change here is made once the module is listed and
// before it is fingerprinted. A file added to a package, one its build leaves out, a package added whole and a file
// removed each leave the listing unkept. One nothing changed under is kept, though linux builds nothing of windowed,
// leaves some of base's files out and names no C source of native, and so is one where windowed gained a file linux
// leaves out, native a C source, or base one that is no source file, none of which a listing names.
func TestAListingIsKeptOnlyWhereItNamesEveryFileThatIsThere(test *testing.T) {
	test.Parallel()

	write := func(name string, contents string) func(test *testing.T, root string) {
		return func(test *testing.T, root string) {
			test.Helper()
			writeListingFiles(test, root, map[string]string{name: contents})
		}
	}
	for _, lister := range []struct {
		name        string
		environment []string
		inProcess   bool
	}{{"in process", linuxModules, true}, {"go list", linuxVendor, false}} {
		for _, change := range []struct {
			name   string
			change func(test *testing.T, root string)
			want   bool
		}{
			{"nothing", func(*testing.T, string) { /* The module stays as it was listed. */ }, true},
			{"a file added", write("base/added.go", "package base\n"), false},
			{"a test added", write("base/added_test.go", "package base\n"), false},
			{"an assembly file added", write("base/added.s", "// Nothing.\n"), false},
			{"a file added that linux leaves out", write("base/added_windows.go", "package base\n"), false},
			{"a package added", write("fresh/fresh.go", "package fresh\n"), false},
			{"a file removed", func(test *testing.T, root string) {
				test.Helper()
				if removeError := os.Remove(filepath.Join(root, "base", "more.go")); removeError != nil {
					test.Fatal(removeError)
				}
			}, false},
			{"a file added where linux builds none", write("windowed/more_windows.go", "package windowed\n"), true},
			{"a C source added with cgo off", write("native/more.c", "// Nothing.\n"), true},
			{"a header added with cgo off", write("native/more.h", "// Nothing.\n"), false},
			{"a note added", write("base/notes.txt", "A note.\n"), true},
		} {
			test.Run(lister.name+", "+change.name, func(test *testing.T) {
				test.Parallel()

				root, goEnvironment, listed := listNamed(test, lister.environment, lister.inProcess)
				change.change(test, root)
				if _, keepable := keepListing(goEnvironment, listed, nil, NewFingerprints()); keepable != change.want {
					test.Errorf("the listing may be kept: %t, want %t", keepable, change.want)
				}
			})
		}
	}
}

// A file added once the module was listed and before it was fingerprinted is listed by the next run (#ybe1md5), which
// reads what the first kept, for go list and for the lister in process.
func TestAFileAddedOnceTheModuleWasListedIsListedByTheNextRun(test *testing.T) {
	test.Parallel()

	for _, lister := range []struct {
		name        string
		environment []string
		inProcess   bool
	}{{"in process", linuxModules, true}, {"go list", linuxVendor, false}} {
		test.Run(lister.name, func(test *testing.T) {
			test.Parallel()

			root, goEnvironment, listed := listNamed(test, lister.environment, lister.inProcess)
			writeListingFiles(test, root, map[string]string{"base/added.go": "package base\n"})
			store := newMemoryStore()
			if kept, keepable := keepListing(goEnvironment, listed, nil, NewFingerprints()); keepable {
				var encoded bytes.Buffer
				if encodeError := gob.NewEncoder(&encoded).Encode(kept); encodeError != nil {
					test.Fatal(encodeError)
				}
				if keepError := store.KeepListing(listingKey(goEnvironment, []string{"./..."}),
					encoded.Bytes()); keepError != nil {
					test.Fatal(keepError)
				}
			}
			next, _, listError := cachedList(goEnvironment, []string{"./..."}, store, nil, nil, NewFingerprints(), nil,
				nil)
			if listError != nil {
				test.Fatal(listError)
			}
			if files := next.byPath["example.com/named/base"].GoFiles; !slices.Contains(files, "added.go") {
				test.Errorf("the next run lists %q of base, want added.go among them", files)
			}
		})
	}
}
