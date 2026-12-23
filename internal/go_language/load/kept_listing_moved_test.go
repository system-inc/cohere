package load

import (
	"os"
	"path/filepath"
	"testing"
)

// movedFiles are a go.work of a module that replaces another by a folder and embeds a folder of files, and of one
// beside it that nothing imports.
var movedFiles = map[string]string{
	"go.work": "go 1.27\n\nuse (\n\t.\n\t./beside\n)\n",
	"go.mod": "module example.com/moved\n\ngo 1.27\n\nrequire example.com/replaced v0.0.0\n\n" +
		"replace example.com/replaced => ./replaced\n",
	"moved.go": "package moved\n\nimport (\n\t\"embed\"\n\n\t\"example.com/replaced\"\n)\n\n//go:embed assets\n" +
		"var files embed.FS\n\n// Moved is the replaced module's.\nconst Moved = replaced.Replaced\n",
	"assets/one.txt":       "One.\n",
	"assets/below/two.txt": "Two.\n",
	"replaced/go.mod":      "module example.com/replaced\n\ngo 1.27\n",
	"replaced/replaced.go": "package replaced\n\n// Replaced is one.\nconst Replaced = 1\n",
	"other/go.mod":         "module example.com/replaced\n\ngo 1.27\n",
	"other/replaced.go":    "package replaced\n\n// Replaced is a word.\nconst Replaced = \"one\"\n",
	"beside/go.mod":        "module example.com/beside\n\ngo 1.27\n",
	"beside/beside.go":     "package beside\n",
}

// saved is change's file under root written again with addition at its end, as an editor saves it.
func saved(name string, addition string) func(test *testing.T, root string) {
	return func(test *testing.T, root string) {
		test.Helper()
		path := filepath.Join(root, filepath.FromSlash(name))
		contents, readError := os.ReadFile(path)
		if readError != nil && !os.IsNotExist(readError) {
			test.Fatal(readError)
		}
		writeListingFiles(test, root, map[string]string{name: string(contents) + addition})
	}
}

// A listing is kept only where the module files are what they were before it was made, and where its packages embed
// what their patterns match (#ybe1md5), whichever lister made it. Each change is made once the workspace is listed and
// before it is fingerprinted, so the fingerprint alone reads it. A go.work.sum is left out, since the run's own go
// commands write it, and so is a file no pattern matches. A go.mod with an ignore line is one the lister in process
// leaves to go list.
func TestAListingIsKeptOnlyWhereWhatItWasReadFromStands(test *testing.T) {
	test.Parallel()

	for _, lister := range []struct {
		name      string
		goMod     string
		inProcess bool
	}{{"in process", "", true}, {"go list", "\nignore ./unused\n", false}} {
		for _, change := range []struct {
			name   string
			change func(test *testing.T, root string)
			want   bool
		}{
			{"nothing", func(*testing.T, string) { /* The workspace stays as it was listed. */ }, true},
			{"the go.mod saved", saved("go.mod", "\nreplace example.com/more => ./other\n"), false},
			{"the go.work saved", saved("go.work", "\nuse ./other\n"), false},
			{"the go.mod of a used module saved", saved("beside/go.mod", "\n// Saved.\n"), false},
			{"the go.mod of a replaced module saved", saved("replaced/go.mod", "\n// Saved.\n"), false},
			{"a go.sum added", saved("go.sum", "\n"), false},
			{"the go.work.sum saved", saved("go.work.sum", "\n"), true},
			{"an embedded file added", saved("assets/three.txt", "Three.\n"), false},
			{"an embedded file added in a folder below", saved("assets/below/three.txt", "Three.\n"), false},
			{"an embedded file saved", saved("assets/one.txt", "Two.\n"), true},
			{"a file added that no pattern matches", saved("assets/.hidden", "Hidden.\n"), true},
			{"an embedded file removed", func(test *testing.T, root string) {
				test.Helper()
				if removeError := os.Remove(filepath.Join(root, "assets", "below", "two.txt")); removeError != nil {
					test.Fatal(removeError)
				}
			}, false},
		} {
			test.Run(lister.name+", "+change.name, func(test *testing.T) {
				test.Parallel()

				root := test.TempDir()
				writeListingFiles(test, root, movedFiles)
				saved("go.mod", lister.goMod)(test, root)
				goEnvironment := goEnvironmentOf(test, root, nil)
				listed := listedAs(test, goEnvironment, lister.inProcess)
				change.change(test, root)
				if _, keepable := keepListing(goEnvironment, listed, nil, NewFingerprints()); keepable != change.want {
					test.Errorf("the listing may be kept: %t, want %t", keepable, change.want)
				}
			})
		}
	}
}

// The first file added to a module that held none is listed by the next run (#ybe1md5): the module lists no package, so
// its go.work names it and nothing else does. The same holds of one whose every file is another build's.
func TestTheFirstFileOfAModuleIsListedByTheNextRun(test *testing.T) {
	test.Parallel()

	for _, pattern := range []string{"./fresh/...", "example.com/fresh/..."} {
		for _, holds := range []string{"fresh/notes.txt", "fresh/fresh_windows.go"} {
			root := test.TempDir()
			writeListingFiles(test, root, map[string]string{
				"go.work":      "go 1.27\n\nuse (\n\t./used\n\t./fresh\n)\n",
				"used/go.mod":  "module example.com/used\n\ngo 1.27\n",
				"used/used.go": "package used\n",
				"fresh/go.mod": "module example.com/fresh\n\ngo 1.27\n",
				holds:          "package fresh\n",
			})
			patterns := []string{"example.com/used/...", pattern}
			store := newMemoryStore()
			next := func() (*listing, bool) {
				listed, kept, listError := cachedList(goEnvironmentOf(test, root, []string{"GOOS=linux"}), patterns,
					store, nil, nil, NewFingerprints(), nil, nil)
				if listError != nil {
					test.Fatal(listError)
				}
				return listed, kept
			}
			next()
			if _, kept := next(); !kept {
				test.Errorf("%s over %s: the listing isn't kept, so this proves nothing", pattern, holds)
			}
			writeListingFiles(test, root, map[string]string{"fresh/fresh.go": "package fresh\n"})
			if listed, _ := next(); listed.byPath["example.com/fresh"] == nil {
				test.Errorf("%s over %s: the module's first file isn't listed by the next run", pattern, holds)
			}
		}
	}
}

// An extra build that reads the host's build list keeps no listing where a module file moved after the host's was
// read, though it moved before the build's own go env was asked (#ybe1md5): the versions it lists are the host's.
func TestAListingUnderTheHostsBuildListIsHeldToTheHostsModuleFiles(test *testing.T) {
	test.Parallel()

	for _, moves := range []bool{false, true} {
		root := test.TempDir()
		writeListingFiles(test, root, movedFiles)
		host := goEnvironmentOf(test, root, nil)
		host.FetchListerState(nil)
		if moves {
			saved("go.mod", "\n// Saved.\n")(test, root)
		}
		build := goEnvironmentOf(test, root, []string{"GOOS=plan9", "CGO_ENABLED=0"})
		if !build.ShareModulesOf(host, false) {
			test.Fatal("the build doesn't read the host's build list, so this proves nothing")
		}
		listed := listedAs(test, build, true)
		if _, keepable := keepListing(build, listed, nil, NewFingerprints()); keepable == moves {
			test.Errorf("with the go.mod moved %t, the listing may be kept: %t", moves, keepable)
		}
	}
}

// listedAs is goEnvironment's workspace listed, failing the test where the lister in process answered other than
// inProcess says, or where the listing has an error, which is never kept.
func listedAs(test *testing.T, goEnvironment *GoEnvironment, inProcess bool) *listing {
	test.Helper()
	listed, listError := list(goEnvironment, []string{"./...", "example.com/beside/..."}, nil, nil, nil, nil, nil)
	if listError != nil {
		test.Fatal(listError)
	}
	if listed.inProcess != inProcess {
		test.Fatalf("listed in process %t, want %t: %s", listed.inProcess, inProcess, listed.goListReason)
	}
	for _, each := range listed.packages {
		if each.Error != nil {
			test.Fatalf("%s: %s", each.ImportPath, each.Error.Message)
		}
	}
	return listed
}
