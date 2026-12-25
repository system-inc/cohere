package load

import (
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// movedFiles are a go.work of a module that replaces another by a folder and embeds a folder of files, with a folder
// linux builds nothing of and one nothing imports, and of a module beside it.
var movedFiles = map[string]string{
	"go.work": "go 1.27\n\nuse (\n\t.\n\t./beside\n)\n",
	"go.mod": "module example.com/moved\n\ngo 1.27\n\nrequire example.com/replaced v0.0.0\n\n" +
		"replace example.com/replaced => ./replaced\n",
	"moved.go": "package moved\n\nimport (\n\t\"embed\"\n\n\t\"example.com/replaced\"\n)\n\n//go:embed assets\n" +
		"var files embed.FS\n\n// Moved is the replaced module's.\nconst Moved = replaced.Replaced\n",
	"more.go":                      "package moved\n\n// More is two.\nconst More = 2\n",
	"assets/one.txt":               "One.\n",
	"assets/below/two.txt":         "Two.\n",
	"alone/alone.go":               "package alone\n",
	"windowed/windowed_windows.go": "package windowed\n",
	"replaced/go.mod":              "module example.com/replaced\n\ngo 1.27\n",
	"replaced/replaced.go":         "package replaced\n\n// Replaced is one.\nconst Replaced = 1\n",
	"other/go.mod":                 "module example.com/replaced\n\ngo 1.27\n",
	"other/replaced.go":            "package replaced\n\n// Replaced is a word.\nconst Replaced = \"one\"\n",
	"beside/go.mod":                "module example.com/beside\n\ngo 1.27\n",
	"beside/beside.go":             "package beside\n",
	"later/go.mod":                 "module example.com/later\n\ngo 1.27\n",
	"later/later.go":               "package later\n",
}

// movedPatterns are what movedFiles' workspace is listed by.
var movedPatterns = []string{"./...", "example.com/beside/..."}

// goDebugLine is a go.mod's line that leaves its workspace to go list, and changes nothing go list says.
const goDebugLine = "\ngodebug panicnil=1\n"

// written is a save of contents to the file name names, made when it isn't there.
func written(name string, contents string) func(test *testing.T, root string) {
	return func(test *testing.T, root string) {
		test.Helper()
		writeListingFiles(test, root, map[string]string{name: contents})
	}
}

// appended is a save of the file name names with addition at its end.
func appended(name string, addition string) func(test *testing.T, root string) {
	return func(test *testing.T, root string) {
		test.Helper()
		contents, readError := os.ReadFile(filepath.Join(root, filepath.FromSlash(name)))
		if readError != nil {
			test.Fatal(readError)
		}
		writeListingFiles(test, root, map[string]string{name: string(contents) + addition})
	}
}

// removed is the removal of the file name names.
func removed(name string) func(test *testing.T, root string) {
	return func(test *testing.T, root string) {
		test.Helper()
		if removeError := os.Remove(filepath.Join(root, filepath.FromSlash(name))); removeError != nil {
			test.Fatal(removeError)
		}
	}
}

// aheadRuns are runs of cohere over one workspace, each listing patterns under a go environment and fingerprints of
// its own, over one store.
type aheadRuns struct {
	root        string
	environment []string
	patterns    []string
	store       ListingStore
}

// next is one more run's listing and whether it read it kept.
func (runs *aheadRuns) next(test *testing.T) (*listing, bool) {
	test.Helper()
	listed, kept, listError := cachedList(goEnvironmentOf(test, runs.root, runs.environment), runs.patterns, runs.store,
		nil, nil, NewFingerprints(), nil, nil)
	if listError != nil {
		test.Fatal(listError)
	}
	return listed, kept
}

// holdToFresh fails the test where the next run lists otherwise than a run that keeps nothing.
func (runs *aheadRuns) holdToFresh(test *testing.T) {
	test.Helper()
	goEnvironment := goEnvironmentOf(test, runs.root, runs.environment)
	fresh, freshError := list(goEnvironment, runs.patterns, nil, nil, nil, nil, nil)
	if freshError != nil {
		test.Fatal(freshError)
	}
	if listed, kept := runs.next(test); !sameListing(listed, fresh) {
		test.Errorf("the next run, its listing kept %t, lists otherwise than a run that keeps nothing", kept)
	}
}

// movedSaves are saves to movedFiles' workspace, by what each does.
var movedSaves = map[string]func(test *testing.T, root string){
	"nothing":                       func(*testing.T, string) { /* The workspace stays as it was listed. */ },
	"a file added":                  written("alone/added.go", "package alone\n"),
	"a test added":                  written("alone/alone_test.go", "package alone\n"),
	"an assembly file added":        written("alone/added.s", "// Nothing.\n"),
	"a file added for windows":      written("alone/added_windows.go", "package alone\n"),
	"a file added beside windows's": written("windowed/windowed.go", "package windowed\n"),
	"a package added":               written("fresh/fresh.go", "package fresh\n"),
	"an import added":               written("alone/alone.go", "package alone\n\nimport _ \"strings\"\n"),
	"an import of the replaced module added": written("replaced/replaced.go",
		"package replaced\n\nimport _ \"strings\"\n\n// Replaced is one.\nconst Replaced = 1\n"),
	"a file removed":                removed("more.go"),
	"a package removed":             removed("alone/alone.go"),
	"an embedded file added":        written("assets/three.txt", "Three.\n"),
	"an embedded file added below":  written("assets/below/three.txt", "Three.\n"),
	"an embedded file removed":      removed("assets/below/two.txt"),
	"a go.mod made in a folder":     written("alone/go.mod", "module example.com/moved/alone\n\ngo 1.27\n"),
	"the go.mod's replace changed":  written("go.mod", movedGoMod("./other")),
	"the go.work's use added":       written("go.work", "go 1.27\n\nuse (\n\t.\n\t./beside\n\t./later\n)\n"),
	"the replaced go.mod saved":     appended("replaced/go.mod", "\n// Saved.\n"),
	"the go.mod of a module beside": appended("beside/go.mod", "\n// Saved.\n"),
}

// Whatever is saved around a listing, the next run lists what a run that keeps nothing lists (#ybe1md5): saved the
// moment the listing is made, too late for it to see; saved once what it is kept under is read and before it lists; and
// saved there and put back once the run is over, as `git stash` and `git stash pop` do, when the listing saw what the
// next run doesn't. Each is held to both listers, and to go list's in the early batch.
func TestWhateverIsSavedAroundAListingIsListedByTheNextRun(test *testing.T) {
	test.Parallel()

	for name, save := range movedSaves {
		for _, moment := range []struct {
			name      string
			hooks     *listedHooks
			isPutBack bool
		}{
			{"as it is made", &packagesListedHooks, false},
			{"before it is made", &packagesReadAheadHooks, false},
			{"before it is made, then put back", &packagesReadAheadHooks, true},
		} {
			for _, lister := range []struct {
				name      string
				goMod     string
				inProcess bool
				early     bool
			}{
				{"in process", "", true, false},
				{"go list", goDebugLine, false, false},
				{"go list early", goDebugLine, false, true},
			} {
				test.Run(name+", "+moment.name+", "+lister.name, func(test *testing.T) {
					test.Parallel()

					root := test.TempDir()
					writeListingFiles(test, root, movedFiles)
					appended("beside/go.mod", lister.goMod)(test, root)
					before := filesOf(test, root)
					runs := &aheadRuns{root: root, environment: []string{"GOOS=linux", "CGO_ENABLED=0", "GOFLAGS="},
						patterns: movedPatterns, store: newMemoryStore()}
					goEnvironment := goEnvironmentOf(test, root, runs.environment)
					saved := false
					stop := moment.hooks.on(goEnvironment.workspace, func() {
						if !saved {
							saved = true
							save(test, root)
						}
					})
					defer stop()
					if lister.early {
						goEnvironment = withFailedBuildList(goEnvironment)
						goEnvironment.ListEarly(runs.patterns, nil)
						if !saved {
							test.Fatal("the early batch listed nothing, so this proves nothing of it")
						}
					}
					first, _, listError := cachedList(goEnvironment, runs.patterns, runs.store, nil, nil,
						NewFingerprints(), nil, nil)
					if listError != nil {
						test.Fatal(listError)
					}
					if first.inProcess != lister.inProcess || !saved {
						test.Fatalf("listed in process %t, want %t, saved %t: %s", first.inProcess, lister.inProcess,
							saved, first.goListReason)
					}
					if moment.isPutBack {
						putBack(test, root, before)
					}
					runs.holdToFresh(test)
					if _, kept := runs.next(test); !kept {
						test.Error("a run after nothing more was saved lists again")
					}
				})
			}
		}
	}
}

// filesOf are the contents of every file below root, by its slash path there.
func filesOf(test *testing.T, root string) map[string]string {
	test.Helper()
	files := map[string]string{}
	if walkError := fs.WalkDir(os.DirFS(root), ".", func(name string, entry fs.DirEntry, pathError error) error {
		if pathError != nil || entry.IsDir() {
			return pathError
		}
		contents, readError := fs.ReadFile(os.DirFS(root), name)
		files[name] = string(contents)
		return readError
	}); walkError != nil {
		test.Fatal(walkError)
	}
	return files
}

// putBack leaves root's files as before says they were, each other one removed.
func putBack(test *testing.T, root string, before map[string]string) {
	test.Helper()
	for name := range filesOf(test, root) {
		if _, wasThere := before[name]; !wasThere {
			removed(name)(test, root)
		}
	}
	writeListingFiles(test, root, before)
}

// movedGoMod is movedFiles' go.mod with its replaced module in directory.
func movedGoMod(directory string) string {
	return "module example.com/moved\n\ngo 1.27\n\nrequire example.com/replaced v0.0.0\n\n" +
		"replace example.com/replaced => " + directory + "\n"
}

// withFailedBuildList is goEnvironment with a build list that failed, as a vendored workspace's does, so a workspace of
// modules lists early too (ListEarly).
func withFailedBuildList(goEnvironment *GoEnvironment) *GoEnvironment {
	state := &listerState{}
	state.once.Do(func() {
		state.outputs = make([][]byte, len(listerCommands))
		state.failures = make([]error, len(listerCommands))
		state.failures[buildList] = os.ErrInvalid
	})
	failed := *goEnvironment
	failed.listerState = state
	return &failed
}

// A workspace nothing changes in keeps its listing whatever else its folders hold (#ybe1md5): Go that no pattern
// names, no build holds or go passes over, a package only another build imports, and a run that lists one folder of
// many. The second run reads it kept.
func TestAWorkspaceNothingChangesInKeepsItsListing(test *testing.T) {
	test.Parallel()

	module := "module example.com/still\n\ngo 1.27\n"
	vendored := "module example.com/still\n\ngo 1.27\n\nrequire example.com/dependency v1.0.0\n"
	vendoredModules := "# example.com/dependency v1.0.0\n## explicit; go 1.27\nexample.com/dependency\n" +
		"example.com/dependency/trap\n"
	for name, each := range map[string]struct {
		files       map[string]string
		folder      string
		patterns    []string
		environment []string
		inProcess   bool
	}{
		"a module": {files: map[string]string{"go.mod": module, "still.go": "package still\n"}},
		"an ignored folder of Go": {files: map[string]string{"go.mod": module + "\nignore ./node_modules\n",
			"still.go": "package still\n", "node_modules/x/x.go": "package x\n"}},
		"a loose Go file beside a go.work": {files: map[string]string{"go.work": "go 1.27\n\nuse ./used\n",
			"used/go.mod": module, "used/used.go": "package used\n", "loose/loose.go": "package loose\n"},
			patterns: []string{"./used/..."}},
		"a folder of package documentation": {files: map[string]string{"go.mod": module, "still.go": "package still\n",
			"docs/docs.go": "package documentation\n"}},
		"a vendored package only windows imports": {files: map[string]string{"go.mod": vendored,
			"vendor/modules.txt":                       vendoredModules,
			"vendor/example.com/dependency/one.go":     "package dependency\n",
			"vendor/example.com/dependency/trap/of.go": "package trap\n",
			"still.go":         "package still\n\nimport _ \"example.com/dependency\"\n",
			"still_windows.go": "package still\n\nimport _ \"example.com/dependency/trap\"\n"},
			environment: []string{"GOFLAGS=-mod=vendor"}},
		"a root a glob's character names": {folder: "[client]", files: map[string]string{"go.mod": module,
			"still.go": "package still\n\nimport _ \"embed\"\n\n//go:embed one.txt\nvar one string\n",
			"one.txt":  "One.\n"}},
		"a script named vendor": {files: map[string]string{"go.mod": module, "still.go": "package still\n",
			"vendor": "#!/bin/sh\n"}, inProcess: true},
		"a script named vendor beside a go.work": {files: map[string]string{"go.work": "go 1.27\n\nuse ./used\n",
			"used/go.mod": module, "used/used.go": "package used\n", "used/vendor": "#!/bin/sh\n",
			"vendor": "#!/bin/sh\n"}, patterns: []string{"example.com/still/..."}, inProcess: true},
		"a save of one folder of many": {files: map[string]string{"go.mod": module, "one/one.go": "package one\n",
			"two/two.go": "package two\n"}, patterns: []string{"./one"}},
		"a module above a pattern's": {files: map[string]string{"go.work": "go 1.27\n\nuse (\n\t./core\n\t./more\n)\n",
			"core/go.mod":          "module example.com/core\n\ngo 1.27\n",
			"core/command/main.go": "package main\n\nfunc main() {}\n",
			"more/go.mod":          "module example.com/core/more\n\ngo 1.27\n", "more/more.go": "package more\n"},
			patterns: []string{"example.com/core/more/..."}},
	} {
		test.Run(name, func(test *testing.T) {
			test.Parallel()

			root := filepath.Join(test.TempDir(), each.folder)
			writeListingFiles(test, root, each.files)
			runs := &aheadRuns{root: root, patterns: each.patterns, store: newMemoryStore(),
				environment: append([]string{"GOOS=linux", "CGO_ENABLED=0", "GOFLAGS="}, each.environment...)}
			if runs.patterns == nil {
				runs.patterns = []string{"./..."}
			}
			if first, _ := runs.next(test); each.inProcess && !first.inProcess {
				test.Errorf("go list listed it: %s", first.goListReason)
			}
			if _, kept := runs.next(test); !kept {
				test.Error("the second run lists again")
			}
			runs.holdToFresh(test)
		})
	}
}

// A package below a folder go's walk leaves out, which another imports by its path, is read ahead of no first listing
// (#ybe1md5): what is kept of that one is only what the next reads ahead, so the third run reads the second's. A file
// added to the package as the first listing is made, which nothing read ahead of it, is listed by the second.
func TestAFolderNoWalkEntersIsReadAheadOfTheSecondListing(test *testing.T) {
	test.Parallel()

	for _, adds := range []bool{false, true} {
		root := test.TempDir()
		writeListingFiles(test, root, map[string]string{
			"go.mod":                     "module example.com/hidden\n\ngo 1.27\n",
			"hidden.go":                  "package hidden\n\nimport _ \"example.com/hidden/testdata/below\"\n",
			"testdata/below/below.go":    "package below\n",
			"testdata/beside/beside.go":  "package beside\n",
			"testdata/below/notes.txt":   "Notes.\n",
			"testdata/below/below_js.go": "package below\n",
		})
		runs := &aheadRuns{root: root, environment: []string{"GOOS=linux"}, patterns: []string{"./..."},
			store: newMemoryStore()}
		workspace := goEnvironmentOf(test, root, runs.environment).workspace
		stop := packagesListedHooks.on(workspace, func() {
			if adds {
				writeListingFiles(test, root, map[string]string{"testdata/below/added.go": "package below\n"})
			}
		})
		runs.next(test)
		stop()
		if _, kept := runs.next(test); kept {
			test.Errorf("adding %t: the second run reads the first's listing, which nothing read ahead of", adds)
		}
		if _, kept := runs.next(test); !kept {
			test.Errorf("adding %t: the third run lists again", adds)
		}
		runs.holdToFresh(test)
	}
}

// A listing made of the run's shared reads is kept without its answer where one of them is older than its fingerprint
// (#ybe1md5): the run's fingerprints start over when it writes a file and its shared reads go on, so a file added
// between a listing before the write and one after it is in the second's fingerprint and not in the second. The next
// run lists it, and the run after reads that kept.
func TestAListingOfReadsOlderThanItsFingerprintIsNeverRead(test *testing.T) {
	test.Parallel()

	for _, name := range []string{"alone/added.go", "windowed/windowed.go"} {
		root := test.TempDir()
		writeListingFiles(test, root, movedFiles)
		runs := &aheadRuns{root: root, environment: []string{"GOOS=linux", "CGO_ENABLED=0", "GOFLAGS="},
			patterns: movedPatterns, store: newMemoryStore()}
		goEnvironment := goEnvironmentOf(test, root, runs.environment)
		shared := NewSharedReads()
		if _, _, listError := cachedList(goEnvironment, runs.patterns, newMemoryStore(), nil, shared, NewFingerprints(),
			nil, nil); listError != nil {
			test.Fatal(listError)
		}
		writeListingFiles(test, root, map[string]string{name: "package " + filepath.Dir(name) + "\n"})
		if _, _, listError := cachedList(goEnvironment, runs.patterns, runs.store, nil, shared, NewFingerprints(), nil,
			nil); listError != nil {
			test.Fatal(listError)
		}
		runs.holdToFresh(test)
		if _, kept := runs.next(test); !kept {
			test.Errorf("%s: a run after nothing more was saved lists again", name)
		}
	}
}

// madeAbove is a workspace whose module imports a package some folders below a module's root, and the go.mod whose
// making, in one of them, takes the package out of the module.
type madeAbove struct {
	files map[string]string
	made  string
}

// goModsMadeAbove are the places such a go.mod is made: in a module replaced by a folder of the workspace or beside it,
// and below the folders go's walk leaves out by name.
func goModsMadeAbove() map[string]madeAbove {
	const alone = "module example.com/above\n\ngo 1.27\n"
	replacing := func(directory string) string {
		return alone + "\nrequire example.com/replaced v0.0.0\n\nreplace example.com/replaced => " + directory + "\n"
	}
	importing := func(path string) string { return "package above\n\nimport _ \"" + path + "\"\n" }
	return map[string]madeAbove{
		"in a replaced module": {map[string]string{
			"workspace/go.mod":            replacing("./replaced"),
			"workspace/above.go":          importing("example.com/replaced/sub/deep"),
			"workspace/replaced/go.mod":   "module example.com/replaced\n\ngo 1.27\n",
			"workspace/replaced/one.go":   "package replaced\n",
			"workspace/replaced/sub/a.md": "Sub.\n", "workspace/replaced/sub/deep/deep.go": "package deep\n",
		}, "workspace/replaced/sub/go.mod"},
		"in a module replaced from beside": {map[string]string{
			"workspace/go.mod":     replacing("../replaced"),
			"workspace/above.go":   importing("example.com/replaced/sub/deep"),
			"replaced/go.mod":      "module example.com/replaced\n\ngo 1.27\n",
			"replaced/sub/a.md":    "Sub.\n",
			"replaced/sub/deep.go": "package sub\n", "replaced/sub/deep/deep.go": "package deep\n",
		}, "replaced/sub/go.mod"},
		"below testdata in a module replaced from beside": {map[string]string{
			"workspace/go.mod":                   replacing("../replaced"),
			"workspace/above.go":                 importing("example.com/replaced/testdata/sub/deep"),
			"replaced/go.mod":                    "module example.com/replaced\n\ngo 1.27\n",
			"replaced/testdata/sub/deep/deep.go": "package deep\n",
		}, "replaced/testdata/sub/go.mod"},
		"below testdata": {map[string]string{
			"workspace/go.mod":                   alone,
			"workspace/above.go":                 importing("example.com/above/testdata/sub/deep"),
			"workspace/testdata/sub/deep/one.go": "package deep\n",
		}, "workspace/testdata/sub/go.mod"},
		"in testdata itself": {map[string]string{
			"workspace/go.mod":                   alone,
			"workspace/above.go":                 importing("example.com/above/testdata/sub/deep"),
			"workspace/testdata/sub/deep/one.go": "package deep\n",
		}, "workspace/testdata/go.mod"},
		"below an underscore folder": {map[string]string{
			"workspace/go.mod":                alone,
			"workspace/above.go":              importing("example.com/above/_more/sub/deep"),
			"workspace/_more/sub/deep/one.go": "package deep\n",
		}, "workspace/_more/sub/go.mod"},
	}
}

// goModMade is what is saved in a go.mod made above a package.
const goModMade = "module example.com/made\n\ngo 1.27\n"

// A go.mod made between runs in a folder above a listed package, and below its module's root, takes the package out of
// the module, and the next run lists without it (#dkj0aby), where no pattern's walk enters the folder.
func TestAGoModMadeAboveAPackageIsListedByTheNextRun(test *testing.T) {
	test.Parallel()

	for name, each := range goModsMadeAbove() {
		test.Run(name, func(test *testing.T) {
			test.Parallel()

			root := test.TempDir()
			writeListingFiles(test, root, each.files)
			runs := &aheadRuns{root: filepath.Join(root, "workspace"), patterns: []string{"./..."},
				environment: []string{"GOOS=linux", "CGO_ENABLED=0", "GOFLAGS="}, store: newMemoryStore()}
			runs.next(test)
			runs.next(test)
			if _, kept := runs.next(test); !kept {
				test.Fatal("the third run lists again, so this proves nothing")
			}
			written(each.made, goModMade)(test, root)
			if _, kept := runs.next(test); kept {
				test.Error("the run after the go.mod was made reads the listing from before it")
			}
			runs.holdToFresh(test)
		})
	}
}

// The driver replays a whole run while none of its inputs has moved, so a go.mod made above a listed package moves one,
// the entries of the folder it's made in (#dkj0aby).
func TestAGoModMadeAboveAPackageMovesTheInputs(test *testing.T) {
	test.Parallel()

	for name, each := range goModsMadeAbove() {
		test.Run(name, func(test *testing.T) {
			test.Parallel()

			holdToMovedInputs(test, each.files, "workspace", written(each.made, goModMade))
		})
	}
}

// The builds of a run read what their listings are kept under once more between them, not once each (#ybe1md5): a
// reading that began once a listing had ended answers for it, and one that began before, for a listing that has ended
// since, is made again.
func TestASecondReadingServesEveryListingThatEndedBeforeIt(test *testing.T) {
	test.Parallel()

	root := test.TempDir()
	writeListingFiles(test, root, movedFiles)
	kept := keptListing{Roots: []string{root}}
	fingerprints := NewFingerprints()
	fingerprint, _ := listingFingerprint(kept.Roots, kept.Directories, kept.ModuleFiles, nil, fingerprints)
	first, second := &readMoment{}, &readMoment{}
	first.came()
	second.came()
	if !fingerprints.readsAgain(kept, fingerprint, nil, second) {
		test.Fatal("a tree nothing changed in reads otherwise")
	}
	writeListingFiles(test, root, map[string]string{"alone/added.go": "package alone\n"})
	if !fingerprints.readsAgain(kept, fingerprint, nil, first) {
		test.Error("a listing that ended before the reading began is read for again")
	}
	third := &readMoment{}
	third.came()
	if fingerprints.readsAgain(kept, fingerprint, nil, third) {
		test.Error("a listing that ended after the reading began is answered by it, without the file added since")
	}
}

// A build whose listing always fails keeps no other build from keeping its own (#ybe1md5): what the failing one names
// is kept without an answer, so the next run reads it ahead for every build.
func TestABuildThatNeverListsLeavesTheOthersTheirListings(test *testing.T) {
	test.Parallel()

	root := test.TempDir()
	writeListingFiles(test, root, map[string]string{
		"go.mod":                  "module example.com/some\n\ngo 1.27\n",
		"some.go":                 "package some\n",
		"some_linux.go":           "package some\n\nimport _ \"example.com/some/testdata/below\"\n",
		"some_windows.go":         "package some\n\nimport _ \"example.com/some/testdata/below\"\n",
		"gone_windows.go":         "package some\n\nimport _ \"example.com/some/gone\"\n",
		"testdata/below/below.go": "package below\n",
	})
	store := newMemoryStore()
	for run := range 4 {
		shared, fingerprints := NewSharedReads(), NewFingerprints()
		for _, system := range []string{"windows", "linux"} {
			goEnvironment := goEnvironmentOf(test, root, []string{"GOOS=" + system, "CGO_ENABLED=0"})
			listed, kept, listError := cachedList(goEnvironment, []string{"./..."}, store, nil, shared, fingerprints,
				nil, nil)
			if listError != nil {
				test.Fatal(listError)
			}
			if listed.hasError() != (system == "windows" && !kept) {
				test.Fatalf("%s's listing has an error: %t", system, listed.hasError())
			}
			if system == "linux" && run == 3 && !kept {
				test.Error("linux's build lists again in every run")
			}
		}
	}
}

// A vendor directory made once the lister is, and before it lists, is a doubt (#ybe1md5): what the listing may be kept
// under is read between the two, and holds the directory, which go would list from.
func TestAVendorDirectoryIsAskedForAsTheListingStarts(test *testing.T) {
	test.Parallel()

	root := test.TempDir()
	writeListingFiles(test, root, movedFiles)
	lister, doubt := newInProcessLister(goEnvironmentOf(test, root, []string{"GOOS=linux"}), nil, nil, nil)
	if doubt != "" {
		test.Fatal(doubt)
	}
	if makeError := os.Mkdir(filepath.Join(root, "beside", "vendor"), 0o755); makeError != nil {
		test.Fatal(makeError)
	}
	if _, doubt := lister.list(movedPatterns); !strings.Contains(doubt, "vendor directory") {
		test.Errorf("the listing's doubt is %q, want the vendor directory", doubt)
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
			runs := &aheadRuns{root: root, environment: []string{"GOOS=linux"},
				patterns: []string{"example.com/used/...", pattern}, store: newMemoryStore()}
			runs.next(test)
			if _, kept := runs.next(test); !kept {
				test.Errorf("%s over %s: the listing isn't kept, so this proves nothing", pattern, holds)
			}
			writeListingFiles(test, root, map[string]string{"fresh/fresh.go": "package fresh\n"})
			if listed, _ := runs.next(test); listed.byPath["example.com/fresh"] == nil {
				test.Errorf("%s over %s: the module's first file isn't listed by the next run", pattern, holds)
			}
		}
	}
}

// An extra build that reads the host's build list keeps no listing where a module file moved after the host's was
// read, though it moved before the build's own go env was asked (#ybe1md5): what it lists of a module is the host's,
// here the go version its go.mod names, and the next run lists what the file names now.
func TestAListingUnderTheHostsBuildListIsHeldToTheHostsModuleFiles(test *testing.T) {
	test.Parallel()

	for _, moves := range []bool{false, true} {
		root := test.TempDir()
		writeListingFiles(test, root, movedFiles)
		host := goEnvironmentOf(test, root, nil)
		host.FetchListerState(nil)
		if moves {
			written("beside/go.mod", "module example.com/beside\n\ngo 1.26\n")(test, root)
		}
		// The processor is named too, since go has no plan9 for the arm64 some hosts are.
		runs := &aheadRuns{root: root, environment: []string{"GOOS=plan9", "GOARCH=amd64", "CGO_ENABLED=0"},
			patterns: movedPatterns, store: newMemoryStore()}
		build := goEnvironmentOf(test, root, runs.environment)
		if !build.ShareModulesOf(host, false) {
			test.Fatal("the build doesn't read the host's build list, so this proves nothing")
		}
		if _, _, listError := cachedList(build, runs.patterns, runs.store, nil, nil, NewFingerprints(), nil,
			nil); listError != nil {
			test.Fatal(listError)
		}
		if _, stored := runs.store.KeptListing(listingKey(build, runs.patterns)); stored == moves {
			test.Errorf("with the go.mod moved %t, the listing is kept: %t", moves, stored)
		}
		runs.holdToFresh(test)
	}
}
