package load

import (
	"bytes"
	"crypto/sha256"
	"encoding/gob"
	"fmt"
	"os"
	"path/filepath"
	"reflect"
	"runtime"
	"slices"
	"strings"
	"testing"

	"golang.org/x/tools/go/packages"

	copiedbuild "github.com/system-inc/cohere/internal/go_language/load/build"
	"github.com/system-inc/cohere/internal/testing/temporary_links"
)

// listingFiles are a project module of three packages and a module beside it the project replaces by path, outside
// its directory: base, which embeds a file and has a test, user, which imports base and the replaced module's lib,
// and lib itself.
var listingFiles = map[string]string{
	"project/go.mod": "module example.com/listing\n\ngo 1.24\n\nrequire example.com/outside v0.0.0\n\n" +
		"replace example.com/outside => ../outside\n",
	"project/base/base.go": "package base\n\n// Base is one.\nfunc Base() int { return 1 }\n",
	"project/base/base_test.go": "package base\n\nimport \"testing\"\n\n// TestBase calls Base.\n" +
		"func TestBase(test *testing.T) {\n\ttest.Parallel()\n\t_ = Base()\n}\n",
	"project/base/embed.go": "package base\n\nimport \"embed\"\n\n// Static is the files base embeds.\n" +
		"//\n//go:embed static/*\nvar Static embed.FS\n",
	"project/base/static/first.txt": "first\n",
	"project/embedded/embedded.go": "package embedded\n\nimport \"embed\"\n\n" +
		"// Assets is the files in assets.\n//\n//go:embed assets/*\nvar Assets embed.FS\n\n" +
		"// Flat is the files in testdata/flat, which go's walk for packages leaves out.\n//\n" +
		"//go:embed testdata/flat/*\nvar Flat embed.FS\n\n" +
		"// Deep is everything below testdata/deep.\n//\n//go:embed testdata/deep\nvar Deep embed.FS\n",
	"project/embedded/assets/first.txt":              "first\n",
	"project/embedded/testdata/flat/first.txt":       "first\n",
	"project/embedded/testdata/deep/inner/first.txt": "first\n",
	"project/user/user.go": "package user\n\nimport (\n\t\"example.com/listing/base\"\n" +
		"\t\"example.com/outside/lib\"\n)\n\n// User calls Base and Lib.\n" +
		"func User() int { return base.Base() + lib.Lib() }\n",
	"outside/go.mod":     "module example.com/outside\n\ngo 1.24\n",
	"outside/lib/lib.go": "package lib\n\n// Lib is two.\nfunc Lib() int { return 2 }\n",
}

// writeListingFiles writes files into root, failing the test when one can't be written.
func writeListingFiles(test *testing.T, root string, files map[string]string) {
	test.Helper()
	if writeError := writeListing(root, files); writeError != nil {
		test.Fatal(writeError)
	}
}

// writeListing writes files into root, each named by its slash path, making the directories it needs, or says why it
// couldn't: what writeListingFiles writes, for a caller on a goroutine its test didn't start, as
// gotest.PlantUnjudgedNames calls its fixture's writers, where only an error reaches the test.
func writeListing(root string, files map[string]string) error {
	for name, contents := range files {
		path := filepath.Join(root, filepath.FromSlash(name))
		if makeError := os.MkdirAll(filepath.Dir(path), 0o755); makeError != nil {
			return fmt.Errorf("making the directory of %s: %w", name, makeError)
		}
		if writeError := os.WriteFile(path, []byte(contents), 0o644); writeError != nil {
			return fmt.Errorf("writing %s: %w", name, writeError)
		}
	}
	return nil
}

// loadSummary is what a load of directory under environment says of its packages and diagnostics, one line each,
// sorted, so two loads compare. Each import is said with the directory it was read from, which a replace or another
// version of its module moves while its name stays.
func loadSummary(test *testing.T, directory string, environment []string, listings ListingStore) ([]string, bool) {
	test.Helper()
	loaded, loadError := PackagesCached(directory, []string{"./..."}, environment, nil, Caching{Listings: listings})
	if loadError != nil {
		test.Fatalf("loading %s: %v", directory, loadError)
	}
	var summary []string
	for _, loadedPackage := range loaded.Packages {
		imports := make([]string, 0, len(loadedPackage.Imports))
		for path, imported := range loadedPackage.Imports {
			imports = append(imports, path+"="+imported.ID+" in "+imported.Dir)
		}
		slices.Sort(imports)
		summary = append(summary, fmt.Sprintf("%s files %v others %v embeds %v ignored %v imports %v", loadedPackage.ID,
			loadedPackage.GoFiles, loadedPackage.OtherFiles, loadedPackage.EmbedFiles, loadedPackage.IgnoredFiles,
			imports))
	}
	for _, diagnostic := range loaded.Diagnostics {
		summary = append(summary, fmt.Sprintf("diagnostic %+v", diagnostic))
	}
	slices.Sort(summary)
	return summary, loaded.ListingKept
}

// anotherTarget is a target other than host's, as the environment that names it: linux on amd64, or darwin on arm64
// where the host is linux on amd64, so the edit always asks for a target the first load did not list. Both are targets
// the in-process lister answers for, so the case reads the lister's key and not go list's.
func anotherTarget(hostOperatingSystem string, hostArchitecture string) []string {
	if hostOperatingSystem == "linux" && hostArchitecture == "amd64" {
		return []string{"GOOS=darwin", "GOARCH=arm64"}
	}
	return []string{"GOOS=linux", "GOARCH=amd64"}
}

// listingEdit is one change to the project after go list's answer was kept, and whether the answer may be kept
// through it.
type listingEdit struct {
	name string

	// before are files written over listingFiles before the first load, for an edit to a file the project does not have
	// otherwise, go.work among them, and links are symbolic links made then, each by its path to the path it leads to.
	before map[string]string
	links  map[string]string

	// files are written, removed are deleted, both relative to the directory holding the project and the module
	// beside it.
	files   map[string]string
	removed []string

	// workspace has the project load through a go.work that uses it, rather than with `GOWORK=off`.
	workspace bool

	// everyLoad is added to every load's environment, the edited one's too, so it never moves: `{root}` in it is the
	// directory holding the project.
	everyLoad []string

	// environment is added to the edited load's, as another target.
	environment []string

	kept bool

	// embedded is a file the edited load must list among a package's EmbedFiles, when the edit adds one.
	embedded string
}

// listingFlags are the flags every load of TestGoListsAnswerIsKeptUntilWhatItReadsMoves names, steward's pool's but
// its -p, so each case reads the same flags whatever the process was handed: TestMain seals the process's own away
// (own_go_cache.Seal), and a load that names no `GOFLAGS` reads its go env file's by another road, which a load that
// names some never keeps an answer across.
const listingFlags = "-buildvcs=false -trimpath"

// listingLeveled is a Go file only a build for power10 holds.
const listingLeveled = "//go:build ppc64le.power10\n\npackage user\n"

// listingFrame is an assembly file of one function.
const listingFrame = "TEXT ·Frame(SB), 0, $0\n\tRET\n"

// listingEdits are one edit of each kind go list reads, and one it does not.
var listingEdits = []listingEdit{
	{name: "a body edited", kept: true, files: map[string]string{
		"project/base/base.go": "package base\n\n// Base is two.\nfunc Base() int { return 2 }\n\n// Added below.\n",
	}},
	{name: "an import added", files: map[string]string{
		"project/base/base.go": "package base\n\nimport \"strings\"\n\n// Base is one.\n" +
			"func Base() int { return len(strings.Repeat(\"a\", 1)) }\n",
	}},
	{name: "a build constraint added", files: map[string]string{
		"project/base/base_test.go": "//go:build ignore\n\n" + listingFiles["project/base/base_test.go"],
	}},
	{name: "a Go file added", files: map[string]string{
		"project/base/more.go": "package base\n\n// More is two.\nfunc More() int { return 2 }\n",
	}},
	{name: "a Go file removed", removed: []string{"project/base/base_test.go"}},
	{name: "an assembly file added", files: map[string]string{
		"project/user/stub.s": "// An assembly file go list names among the package's files.\n",
	}},
	// Directories go's walk leaves out, as the findings store's `.cache` is (#78whs52), each with a Go file go never
	// reads, keep the answer. Each is beside packages that embed nothing: below one that does, the embed's walk reads
	// it.
	{name: "directories go's walk leaves out added", kept: true, files: map[string]string{
		"project/.cache/cohere/hidden.go":  "package hidden\n",
		"project/_skipped/skipped.go":      "package skipped\n",
		"project/user/testdata/fixture.go": "package fixture\n",
	}},
	{name: "a package added", files: map[string]string{
		"project/extra/extra.go": "package extra\n\n// Extra is three.\nfunc Extra() int { return 3 }\n",
	}},
	{name: "a package directory renamed", removed: []string{"project/user/user.go", "project/user"},
		files: map[string]string{"project/client/user.go": listingFiles["project/user/user.go"]}},
	{name: "an embed target added", files: map[string]string{"project/base/static/second.txt": "second\n"}},
	{name: "an embed target added in a directory a pattern matches",
		files:    map[string]string{"project/embedded/assets/second.txt": "second\n"},
		embedded: "project/embedded/assets/second.txt"},
	{name: "an embed target added in testdata, which go's walk leaves out",
		files:    map[string]string{"project/embedded/testdata/flat/second.txt": "second\n"},
		embedded: "project/embedded/testdata/flat/second.txt"},
	{name: "an embed target added two directories down an embedded directory",
		files:    map[string]string{"project/embedded/testdata/deep/inner/lower/second.txt": "second\n"},
		embedded: "project/embedded/testdata/deep/inner/lower/second.txt"},
	{name: "a replace changed", files: map[string]string{
		"project/go.mod":         strings.Replace(listingFiles["project/go.mod"], "../outside", "../moved", 1),
		"moved/go.mod":           listingFiles["outside/go.mod"],
		"moved/lib/lib.go":       listingFiles["outside/lib/lib.go"],
		"moved/lib/elsewhere.go": "package lib\n\n// Elsewhere is four.\nfunc Elsewhere() int { return 4 }\n",
	}},
	{name: "a file added in the replaced module", files: map[string]string{
		"outside/lib/more.go": "package lib\n\n// More is three.\nfunc More() int { return 3 }\n",
	}},
	{name: "the go version changed", files: map[string]string{
		"project/go.mod": strings.Replace(listingFiles["project/go.mod"], "go 1.24", "go 1.25", 1),
	}},
	{name: "a go.work use added", workspace: true, files: map[string]string{
		"project/go.work": "go 1.24\n\nuse (\n\t.\n\t../outside\n)\n",
	}},
	{name: "another target", environment: anotherTarget(runtime.GOOS, runtime.GOARCH)},
	// Flags that change only what go prints, or how many packages it builds at once, keep the answer, as steward's
	// pool sets -p to each token's share; a flag that changes what it lists, a build tag, does not. Each keeps the
	// base's flags (listingFlags), so it changes only what it names.
	{
		name: "another pool share", kept: true,
		environment: []string{"GOFLAGS=" + listingFlags + " -p=7 -v -x"},
	},
	{
		name:        "another build tag",
		environment: []string{"GOFLAGS=" + listingFlags + " -tags=probe"},
	},
	// An architecture's level is a build tag, which go reads from the process alone: go env answers the go env file's
	// level whether the process sets it or not, and only the process's own builds the file.
	{
		name:        "another architecture level",
		everyLoad:   []string{"GOOS=linux", "GOARCH=ppc64le"},
		before:      map[string]string{"project/user/ten.go": listingLeveled},
		environment: []string{"GOPPC64=power10"},
	},
	{
		name:      "an architecture level the go env file names too",
		everyLoad: []string{"GOOS=linux", "GOARCH=ppc64le", "GOENV={root}/env"},
		before: map[string]string{
			"env":                 "GOPPC64=power10\n",
			"project/user/ten.go": listingLeveled,
		},
		environment: []string{"GOPPC64=power10"},
	},
	// go/build reads the build line of an assembly file as it reads a Go file's, and it alone decides whether the file
	// is among the package's other files or its ignored ones. Nothing below the file's leading comments moves the
	// answer.
	{
		name:   "a build constraint removed from an assembly file",
		before: map[string]string{"project/user/frame.s": "//go:build ignore\n\n" + listingFrame},
		files:  map[string]string{"project/user/frame.s": listingFrame},
	},
	{
		name: "the body of an assembly file edited", kept: true,
		before: map[string]string{"project/user/frame.s": "//go:build !ignore\n\n" + listingFrame},
		files:  map[string]string{"project/user/frame.s": "//go:build !ignore\n\n" + listingFrame + "// Below.\n"},
	},
	// go/build opens a symbolic link as the file it leads to, so a build line moves in a file no listed directory
	// holds.
	{
		name:   "a build constraint removed from an assembly file a link leads to",
		before: map[string]string{"shared/frame.s": "//go:build ignore\n\n" + listingFrame},
		links:  map[string]string{"project/user/frame.s": "shared/frame.s"},
		files:  map[string]string{"shared/frame.s": listingFrame},
	},
	{
		name:   "a build constraint removed from a Go file a link leads to",
		before: map[string]string{"shared/more.go": "//go:build ignore\n\npackage user\n"},
		links:  map[string]string{"project/user/more.go": "shared/more.go"},
		files:  map[string]string{"shared/more.go": "package user\n"},
	},
	// Go builds a workspace against the highest version any of its modules requires, so a module `./...` lists no
	// package of, as a tools module whose one file is behind a tag, still decides which directory dep is read from.
	{
		name:      "the version a workspace module with no listed package requires",
		workspace: true,
		before:    listingToolsWorkspace("v1.2.0"),
		files: map[string]string{
			"project/tools/go.mod": listingToolsWorkspace("v1.3.0")["project/tools/go.mod"],
		},
	},
	// The same choice made by a module that is no part of the workspace: `project` requires `middle`, no listed package
	// imports it, and what its go.mod requires of dep still counts.
	{
		name:      "the version a replaced module with no listed package requires",
		workspace: true,
		before:    listingMiddleWorkspace("v1.2.0"),
		files:     map[string]string{"middle/go.mod": listingMiddleWorkspace("v1.3.0")["middle/go.mod"]},
	},
	// `-modfile` and `GOWORK` each name a file go reads in place of the workspace's own. The name is in the listing's
	// key and never moves here, so only the file's bytes say the answer did.
	{
		name:      "a replace changed in the file -modfile names",
		everyLoad: []string{"GOFLAGS=" + listingFlags + " -modfile=other.mod"},
		before: map[string]string{
			"project/other.mod": listingFiles["project/go.mod"],
			"moved/go.mod":      listingFiles["outside/go.mod"],
			"moved/lib/lib.go":  listingFiles["outside/lib/lib.go"],
		},
		files: map[string]string{
			"project/other.mod": strings.Replace(listingFiles["project/go.mod"], "../outside", "../moved", 1),
		},
	},
	{
		name:      "a replace changed in the go.work GOWORK names elsewhere",
		everyLoad: []string{"GOWORK={root}/elsewhere/go.work"},
		before: map[string]string{
			"elsewhere/go.work": "go 1.24\n\nuse ../project\n",
			"moved/go.mod":      listingFiles["outside/go.mod"],
			"moved/lib/lib.go":  listingFiles["outside/lib/lib.go"],
		},
		files: map[string]string{
			"elsewhere/go.work": "go 1.24\n\nuse ../project\n\nreplace example.com/outside => ../moved\n",
		},
	},
}

// listingVersions replace dep's two versions by a directory each, so which one go chose shows in the listing as the
// directory dep's file is in, and nothing is asked of a network.
const listingVersions = "\nreplace (\n\texample.com/dep v1.2.0 => ../dep12\n\texample.com/dep v1.3.0 => ../dep13\n)\n"

// listingDependencies are dep's two versions, and the project requiring the older with a package that calls it.
func listingDependencies(goWork string, projectRequires string) map[string]string {
	return map[string]string{
		"dep12/go.mod": "module example.com/dep\n\ngo 1.24\n",
		"dep12/dep.go": "package dep\n\n// Old is one.\nfunc Old() int { return 1 }\n",
		"dep13/go.mod": "module example.com/dep\n\ngo 1.24\n",
		"dep13/dep.go": "package dep\n\n// Old is one.\nfunc Old() int { return 1 }\n",
		"project/go.mod": listingFiles["project/go.mod"] + "\nrequire example.com/dep v1.2.0\n" +
			projectRequires,
		"project/go.work": goWork + listingVersions,
		"project/caller/caller.go": "package caller\n\nimport \"example.com/dep\"\n\n// Call calls Old.\n" +
			"func Call() int { return dep.Old() }\n",
	}
}

// listingToolsWorkspace is a workspace of the project and a tools module that requires dep at version and holds one
// file, behind a build tag no load sets.
func listingToolsWorkspace(version string) map[string]string {
	files := listingDependencies("go 1.24\n\nuse (\n\t.\n\t./tools\n)\n", "")
	files["project/tools/go.mod"] = "module example.com/tools\n\ngo 1.24\n\nrequire example.com/dep " + version + "\n"
	files["project/tools/tools.go"] = "//go:build tools\n\npackage tools\n\nimport _ \"example.com/dep\"\n"
	return files
}

// listingMiddleWorkspace is a workspace of the project alone, which requires middle, a module beside it that requires
// dep at version and holds a package nothing imports.
func listingMiddleWorkspace(version string) map[string]string {
	files := listingDependencies("go 1.24\n\nuse .\n",
		"\nrequire example.com/middle v0.0.0\n\nreplace example.com/middle => ../middle\n")
	files["middle/go.mod"] = "module example.com/middle\n\ngo 1.24\n\nrequire example.com/dep " + version + "\n"
	files["middle/middle.go"] = "package middle\n\nimport _ \"example.com/dep\"\n"
	return files
}

// go list's answer is kept until something it reads moves. An edit below a file's imports keeps it; each kind of
// edit go list reads asks it again: an import, a build constraint, a Go or assembly file added or removed, a package
// added or renamed, a new file an embed matches, a replace changed or a file added in the module it names outside the
// project, the module's go version, a go.work use, another target or architecture level, the build line of an assembly
// file or of a file a link leads to, a version required by a module no listed package is in, or an edit to the file
// `-modfile` or `GOWORK` names. Either way the load is the one a load without a kept answer gives, and an edit that
// must ask again is one that moves that load.
func TestGoListsAnswerIsKeptUntilWhatItReadsMoves(test *testing.T) {
	test.Parallel()

	for _, edit := range listingEdits {
		test.Run(edit.name, func(test *testing.T) {
			test.Parallel()

			root, resolveError := filepath.EvalSymlinks(test.TempDir())
			if resolveError != nil {
				test.Fatalf("resolving the temporary directory: %v", resolveError)
			}
			writeListingFiles(test, root, listingFiles)
			project := filepath.Join(root, "project")
			environment := []string{"GOWORK=off", "GOFLAGS=" + listingFlags}
			if edit.workspace {
				writeListingFiles(test, root, map[string]string{"project/go.work": "go 1.24\n\nuse .\n"})
				environment = []string{"GOFLAGS=" + listingFlags}
			}
			writeListingFiles(test, root, edit.before)
			for _, variable := range edit.everyLoad {
				environment = append(environment, strings.ReplaceAll(variable, "{root}", root))
			}
			for link, target := range edit.links {
				temporary_links.Make(test, filepath.Join(root, filepath.FromSlash(target)),
					filepath.Join(root, filepath.FromSlash(link)))
			}
			listings := &listingMap{listings: map[[sha256.Size]byte][]byte{}}
			first, kept := loadSummary(test, project, environment, listings)
			if kept {
				test.Fatalf("want the first load to ask go list")
			}
			if _, kept := loadSummary(test, project, environment, listings); !kept {
				test.Fatalf("want the second load, with nothing moved, to keep go list's answer")
			}
			for _, removed := range edit.removed {
				if removeError := os.Remove(filepath.Join(root, filepath.FromSlash(removed))); removeError != nil {
					test.Fatalf("removing %s: %v", removed, removeError)
				}
			}
			writeListingFiles(test, root, edit.files)
			editedEnvironment := append(slices.Clone(environment), edit.environment...)
			edited, kept := loadSummary(test, project, editedEnvironment, listings)
			fresh, _ := loadSummary(test, project, editedEnvironment, nil)
			// An edit that moves nothing go list says cannot show a kept answer to be stale.
			if edit.before != nil && slices.Equal(first, fresh) != edit.kept {
				test.Fatalf("want a load without a kept answer moved %t by the edit, got\n%s\nfrom\n%s", !edit.kept,
					strings.Join(fresh, "\n"), strings.Join(first, "\n"))
			}
			if kept != edit.kept {
				test.Errorf("want the answer kept %t after the edit, got %t", edit.kept, kept)
			}
			if edit.embedded != "" && !strings.Contains(strings.Join(edited, "\n"),
				filepath.Join(root, filepath.FromSlash(edit.embedded))) {
				test.Errorf("want %s among the embedded files, got\n%s", edit.embedded, strings.Join(edited, "\n"))
			}
			if strings.Join(edited, "\n") != strings.Join(fresh, "\n") {
				test.Fatalf("after the edit\n%s\nwithout a kept answer\n%s", strings.Join(edited, "\n"),
					strings.Join(fresh, "\n"))
			}
		})
	}
}

// A listing an earlier cohere kept, naming the module files of listed packages alone, is never read: it is checked
// against the files it names, so the version a tools module requires could move under it and it would still answer.
func TestAListingKeptNamingFewerModuleFilesIsNeverRead(test *testing.T) {
	test.Parallel()

	root, resolveError := filepath.EvalSymlinks(test.TempDir())
	if resolveError != nil {
		test.Fatalf("resolving the temporary directory: %v", resolveError)
	}
	writeListingFiles(test, root, listingFiles)
	writeListingFiles(test, root, listingToolsWorkspace("v1.2.0"))
	project := filepath.Join(root, "project")
	environment := []string{"GOFLAGS=" + listingFlags}
	listings := &listingMap{listings: map[[sha256.Size]byte][]byte{}}
	loadSummary(test, project, environment, listings)

	goEnvironment := goEnvironmentOf(test, project, environment)
	key := listingKey(goEnvironment, []string{"./..."})
	contents, stored := listings.KeptListing(key)
	if !stored {
		test.Fatal("the load kept no listing under the key this test makes")
	}
	var kept keptListing
	if decodeError := gob.NewDecoder(bytes.NewReader(contents)).Decode(&kept); decodeError != nil {
		test.Fatal(decodeError)
	}
	tools := filepath.Join(project, "tools", "go.mod")
	if !slices.Contains(kept.ModuleFiles, tools) {
		test.Fatalf("the listing names no %s among %q, so leaving it out proves nothing", tools, kept.ModuleFiles)
	}
	kept.ModuleFiles = slices.DeleteFunc(kept.ModuleFiles, func(file string) bool { return file == tools })
	fingerprint, certain := listingFingerprint(kept.Roots, kept.Directories, kept.ModuleFiles, nil, nil)
	if !certain {
		test.Fatal("the shorter listing's fingerprint is a doubt")
	}
	kept.Fingerprint = fingerprint
	var encoded bytes.Buffer
	if encodeError := gob.NewEncoder(&encoded).Encode(kept); encodeError != nil {
		test.Fatal(encodeError)
	}
	earlier := &listingMap{listings: map[[sha256.Size]byte][]byte{
		listingKeyUnder("go-language-listing-2", goEnvironment, []string{"./..."}): encoded.Bytes(),
	}}

	writeListingFiles(test, root, map[string]string{
		"project/tools/go.mod": listingToolsWorkspace("v1.3.0")["project/tools/go.mod"],
	})
	edited, wasKept := loadSummary(test, project, environment, earlier)
	if wasKept {
		test.Error("a listing naming no tools/go.mod answered after that file moved")
	}
	if fresh, _ := loadSummary(test, project, environment, nil); !slices.Equal(edited, fresh) {
		test.Errorf("after the edit\n%s\nwithout a kept answer\n%s", strings.Join(edited, "\n"),
			strings.Join(fresh, "\n"))
	}
}

// The build line of every kind of file go/build reads one of moves its directory's fingerprint, whether the file is
// held or on the disk, and a line below the file's comments moves none. A `.syso` file, which go/build lists by its
// name, and a file whose name go/build passes over move none whatever they hold.
func TestADirectorysFingerprintHoldsEveryBuildLineGoReads(test *testing.T) {
	test.Parallel()

	const unconstrained = "// A source file.\n\n"
	const constrained = "//go:build ignore\n\n"
	fingerprintOf := func(name string, contents string, isHeld bool) [sha256.Size]byte {
		test.Helper()
		directory := test.TempDir()
		file := filepath.Join(directory, name)
		var held Held
		onDisk := contents
		if isHeld {
			// The disk's bytes never move, so only the held ones can move the fingerprint.
			onDisk = ""
			held = func(path string) ([]byte, bool) { return []byte(contents), path == file }
		}
		if writeError := os.WriteFile(file, []byte(onDisk), 0o644); writeError != nil {
			test.Fatal(writeError)
		}
		fingerprint, whole := directoryFingerprint(directory, held)
		if !whole {
			test.Fatalf("%s was not read", name)
		}
		return fingerprint
	}
	for _, isHeld := range []bool{false, true} {
		for _, extension := range copiedbuild.BuildLineExtensions {
			name := "kind" + extension
			before := fingerprintOf(name, unconstrained+"body\n", isHeld)
			if fingerprintOf(name, constrained+"body\n", isHeld) == before {
				test.Errorf("%s, held %t: a build line added moved no fingerprint", name, isHeld)
			}
			if fingerprintOf(name, unconstrained+"another body\n", isHeld) != before {
				test.Errorf("%s, held %t: an edit below the comments moved the fingerprint", name, isHeld)
			}
		}
		for _, name := range []string{"kind.syso", "_kind.s", ".kind.s", "_kind.go", "kind.txt"} {
			if fingerprintOf(name, unconstrained, isHeld) != fingerprintOf(name, constrained, isHeld) {
				test.Errorf("%s, held %t: bytes go/build never reads moved the fingerprint", name, isHeld)
			}
		}
	}
}

// A source file nobody can read is a doubt, of either kind, so no listing is kept over it: an unreadable assembly file
// gives no header, as a readable one with no leading comments does, and a listing kept over the first would still stand
// once the file was the second, which go/build then holds. Made readable, the same file leaves no doubt.
func TestAnUnreadableSourceFileIsADoubt(test *testing.T) {
	test.Parallel()
	if os.Geteuid() == 0 {
		test.Skip("root reads a file whatever its mode says")
	}

	for name, contents := range map[string]string{"frame.s": listingFrame, "more.go": "package user\n"} {
		directory := test.TempDir()
		file := filepath.Join(directory, name)
		if writeError := os.WriteFile(file, []byte(contents), 0o000); writeError != nil {
			test.Fatal(writeError)
		}
		if _, whole := directoryFingerprint(directory, nil); whole {
			test.Errorf("%s can't be read, and its directory's fingerprint says all of it was", name)
		}
		if modeError := os.Chmod(file, 0o600); modeError != nil {
			test.Fatal(modeError)
		}
		if _, whole := directoryFingerprint(directory, nil); !whole {
			test.Errorf("%s can be read, and its directory's fingerprint is a doubt", name)
		}
	}
}

// The case for another target asks for one other than the host's on every host the in-process lister answers for, so
// it reads the same on the Mac and on Home: a target equal to the host's is no other target, and its answer is kept.
func TestAnotherTargetIsNeverTheHosts(test *testing.T) {
	test.Parallel()

	for _, host := range [][2]string{{"darwin", "amd64"}, {"darwin", "arm64"}, {"linux", "amd64"}, {"linux", "arm64"}} {
		other := anotherTarget(host[0], host[1])
		if slices.Equal(other, []string{"GOOS=" + host[0], "GOARCH=" + host[1]}) {
			test.Errorf("want a target other than %s/%s, got %q", host[0], host[1], other)
		}
	}
}

// A listed package's directory is left out of the fingerprint only when it cannot move: in the module cache under a
// module with a version, or in the toolchain's root in no module. A directory there that is neither, a replace into
// the module cache by path or a module under the toolchain's root, is read like the workspace's, and a listing with
// an error in it is never kept.
func TestOnlyWhatCannotMoveIsLeftOutOfTheListing(test *testing.T) {
	test.Parallel()

	root := test.TempDir()
	moduleCache := filepath.Join(root, "modules")
	toolchainRoot := filepath.Join(root, "toolchain")
	for _, directory := range []string{"modules/versioned", "modules/replaced", "toolchain/standard",
		"toolchain/moduled", "workspace"} {
		if makeError := os.MkdirAll(filepath.Join(root, filepath.FromSlash(directory)), 0o755); makeError != nil {
			test.Fatalf("making %s: %v", directory, makeError)
		}
	}
	listed := &listing{roots: map[string]bool{}, testOnly: map[string]bool{}, byPath: map[string]*listedPackage{}}
	listed.packages = []*listedPackage{
		{ImportPath: "versioned", Directory: filepath.Join(moduleCache, "versioned"),
			Module: &packages.Module{Path: "versioned", Version: "v1.0.0"}},
		{ImportPath: "replaced", Directory: filepath.Join(moduleCache, "replaced"),
			Module: &packages.Module{Path: "replaced", Replace: &packages.Module{Path: "../replaced"}}},
		{ImportPath: "standard", Directory: filepath.Join(toolchainRoot, "standard")},
		{ImportPath: "moduled", Directory: filepath.Join(toolchainRoot, "moduled"),
			Module: &packages.Module{Path: "moduled"}},
	}
	goEnvironment := &GoEnvironment{workspace: filepath.Join(root, "workspace"),
		answer: map[string]string{"GOMODCACHE": moduleCache, "GOROOT": toolchainRoot}}
	want := []string{filepath.Join(moduleCache, "replaced"), filepath.Join(toolchainRoot, "moduled")}
	ahead := readAhead(goEnvironment, nil, keptListing{Directories: want}, nil, nil, nil)
	kept, keepable := keepListing(goEnvironment, listed, ahead)
	if !keepable || len(kept.Packages) != len(listed.packages) {
		test.Fatalf("want a listing without errors kept")
	}
	if !slices.Equal(kept.Directories, want) {
		test.Fatalf("want only what can move read, %q, got %q", want, kept.Directories)
	}
	listed.packages[0].Error = &listedError{Message: "cannot find module"}
	if _, keepable := keepListing(goEnvironment, listed, ahead); keepable {
		test.Fatalf("want a listing with an error never kept")
	}
}

// A module a go.work uses through a symbolic link is read: the walk follows a link that is the module's root, as go
// does (TestALinkedModuleRootIsWalkedWhereItLeads), and each listed package's directory is read through it. So a header
// edit inside the linked module asks go list again, and the load is the one without a kept answer.
func TestAModuleAGoWorkUsesThroughASymbolicLinkIsRead(test *testing.T) {
	test.Parallel()

	root, resolveError := filepath.EvalSymlinks(test.TempDir())
	if resolveError != nil {
		test.Fatalf("resolving the temporary directory: %v", resolveError)
	}
	writeListingFiles(test, root, map[string]string{
		"project/go.mod":  "module example.com/linked\n\ngo 1.24\n",
		"project/go.work": "go 1.24\n\nuse (\n\t.\n\t./outside\n)\n",
		"project/user/user.go": "package user\n\nimport \"example.com/outside/lib\"\n\n// User calls Lib.\n" +
			"func User() int { return lib.Lib() }\n",
		"elsewhere/go.mod":     listingFiles["outside/go.mod"],
		"elsewhere/lib/lib.go": listingFiles["outside/lib/lib.go"],
	})
	project := filepath.Join(root, "project")
	temporary_links.Make(test, filepath.Join(root, "elsewhere"), filepath.Join(project, "outside"))
	listings := &listingMap{listings: map[[sha256.Size]byte][]byte{}}
	loadSummary(test, project, nil, listings)
	if _, kept := loadSummary(test, project, nil, listings); !kept {
		test.Fatalf("want the second load, with nothing moved, to keep go list's answer")
	}
	writeListingFiles(test, root, map[string]string{
		"elsewhere/lib/lib.go": "package lib\n\nimport \"strings\"\n\n// Lib is two.\n" +
			"func Lib() int { return len(strings.Repeat(\"a\", 2)) }\n",
	})
	edited, kept := loadSummary(test, project, nil, listings)
	if kept {
		test.Fatalf("want a header edit inside the linked module to ask go list again")
	}
	fresh, _ := loadSummary(test, project, nil, nil)
	if strings.Join(edited, "\n") != strings.Join(fresh, "\n") {
		test.Fatalf("after the edit\n%s\nwithout a kept answer\n%s", strings.Join(edited, "\n"),
			strings.Join(fresh, "\n"))
	}
}

// A load that keeps go list's answer reads what one that asks go list reads: its Inputs, which cohere-go writes as
// the inputs record the driver's replay keys on, are the same paths, so the replay cannot tell the two apart. A
// kept answer that lost a package's directory would name other files and directories.
func TestAKeptListingReadsTheInputsGoListsAnswerReads(test *testing.T) {
	test.Parallel()

	root, resolveError := filepath.EvalSymlinks(test.TempDir())
	if resolveError != nil {
		test.Fatalf("resolving the temporary directory: %v", resolveError)
	}
	writeListingFiles(test, root, listingFiles)
	project := filepath.Join(root, "project")
	environment := []string{"GOWORK=off"}
	inputsOf := func(listings ListingStore) (Inputs, bool) {
		loaded, loadError := PackagesCached(project, []string{"./..."}, environment, nil, Caching{Listings: listings})
		if loadError != nil {
			test.Fatalf("loading %s: %v", project, loadError)
		}
		return loaded.Inputs(), loaded.ListingKept
	}
	listings := &listingMap{listings: map[[sha256.Size]byte][]byte{}}
	asked, _ := inputsOf(listings)
	kept, wasKept := inputsOf(listings)
	if !wasKept {
		test.Fatalf("want the second load to keep go list's answer")
	}
	fresh, _ := inputsOf(nil)
	if !reflect.DeepEqual(kept, fresh) || !reflect.DeepEqual(asked, fresh) {
		test.Fatalf("a kept answer's inputs\n%+v\ngo list's\n%+v", kept, fresh)
	}
	if len(fresh.Files) == 0 || len(fresh.Directories) == 0 {
		test.Fatalf("want inputs to compare, got %+v", fresh)
	}
}
