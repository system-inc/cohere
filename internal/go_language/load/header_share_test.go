package load

import (
	"fmt"
	"maps"
	"path/filepath"
	"reflect"
	"slices"
	"strings"
	"sync"
	"testing"

	copiedbuild "github.com/system-inc/cohere/internal/go_language/load/build"
	"github.com/system-inc/cohere/internal/go_language/project"
	"github.com/system-inc/cohere/internal/testing/verdict_store"
)

// headerModuleFiles are a module whose directories read every way go/build reads a header: build constraints written
// only as `// +build` lines, as both kinds where they disagree and `//go:build` decides, and as two `//go:build` lines,
// which is an error; a header longer than a shared file head, and a `//go:embed` line past one; a byte order mark; a
// header that does not parse, read whole; a binary-only package; a documentation file; tests of both kinds; a custom
// tag; and a cgo file, whose directory go/build reads itself.
var headerModuleFiles = map[string]string{
	"go.mod":           "module example.com/headers\n\ngo 1.27\n",
	"plain.go":         "// Package headers is read.\npackage headers\n\nimport \"os\"\n\nvar _ = os.Args\n",
	"plus_build.go":    "// +build linux darwin\n\npackage headers\n\nimport _ \"container/list\"\n",
	"plus_negated.go":  "// +build !windows,!freebsd\n\npackage headers\n\nimport _ \"container/ring\"\n",
	"both.go":          "//go:build windows\n// +build windows\n\npackage headers\n\nimport _ \"container/heap\"\n",
	"disagree.go":      "//go:build linux\n// +build windows\n\npackage headers\n\nimport _ \"hash/adler32\"\n",
	"tagged.go":        "//go:build cohere_listing_tag\n\npackage headers\n\nimport _ \"hash/crc32\"\n",
	"documentation.go": "package documentation\n",
	"plain_test.go":    "package headers\n\nimport \"testing\"\n\nfunc TestPlain(test *testing.T) {}\n",
	"external_test.go": "package headers_test\n\nimport (\n\t\"testing\"\n\n\t_ \"example.com/headers\"\n)\n\n" +
		"func TestExternal(test *testing.T) {}\n",
	"twice/twice.go": "//go:build linux\n//go:build darwin\n\npackage twice\n",
	"long/long.go": "// " + strings.Repeat("x", 2*sharedFileHead) + "\n\npackage long\n\nimport \"os\"\n\n" +
		"var _ = os.Args\n",
	"embedded/embedded.go": "package embedded\n\nimport _ \"embed\"\n\n// " + strings.Repeat("y", 2*sharedFileHead) +
		"\n\n//go:embed data.txt\nvar data string\n",
	"embedded/data.txt": "data\n",
	"bom/bom.go":        "\ufeffpackage bom\n\nimport \"os\"\n\nvar _ = os.Args\n",
	"syntax/bad.go":     "package bad\n\nimport (\n\t\"os\"\n",
	"binary/binary.go":  "//go:binary-only-package\n\npackage binary\n",
	"cgo/cgo.go": "package cgo\n\n// #cgo linux LDFLAGS: -lm\n// int one(void) { return 1; }\nimport \"C\"\n\n" +
		"// One is one.\nfunc One() int { return int(C.one()) }\n",
}

// headerModuleDirectories are headerModuleFiles' directories, the module's own first.
var headerModuleDirectories = []string{".", "twice", "long", "embedded", "bom", "syntax", "binary", "cgo"}

// Every directory every build reads through the copy of go/build's directory read is the Package and the error
// go/build's own ImportDir reads under that build's context, field for field, though each Go file's header is read
// once for every build (#tb538na): each build matches the files by its own name rules, constraints and cgo setting.
// One build's file is held, so its header is read from the held bytes, which differ from the disk's.
func TestEveryDirectoryReadsAsGoBuildReadsIt(test *testing.T) {
	test.Parallel()
	directory := test.TempDir()
	writeListingFiles(test, directory, headerModuleFiles)
	plain := filepath.Join(directory, "plain.go")
	heldPlain := []byte("// Package headers is held.\npackage headers\n\nimport \"strings\"\n\nvar _ = strings.Cut\n")
	held := Held(func(file string) ([]byte, bool) { return heldPlain, file == plain })
	shared := NewSharedReads()
	if shared.headers == nil {
		test.Fatalf("the shared reads share no header: %s", shared.HeadersUnshared())
	}
	reads := 0
	for _, target := range sharedListingTargets {
		goEnvironment := goEnvironmentOf(test, directory, append([]string{"GOWORK=off"}, target...))
		lister, doubt := newInProcessLister(goEnvironment, held, shared, nil)
		if doubt != "" {
			test.Fatalf("%v: no lister: %s", target, doubt)
		}
		for _, each := range headerModuleDirectories {
			reads++
			requireGoBuildsRead(test, lister, filepath.Join(directory, each), fmt.Sprint(target))
		}
	}
	// Every Go file is read once, the held one included, however many builds read it: without the shared reads each
	// build would read every file its names admit.
	goFiles := 0
	for name := range headerModuleFiles {
		if strings.HasSuffix(name, ".go") {
			goFiles++
		}
	}
	if parsed := shared.headers.Parsed(); parsed == 0 || parsed > int64(goFiles) {
		test.Errorf("%d directory reads read %d headers, want each of the %d Go files' once at most", reads, parsed,
			goFiles)
	}
}

// wideModuleFiles are a module whose listing reaches far into the standard library, so the listers that list it
// read and prefetch it as a listing of cohere's workspace does: a package importing a wide spread of it, a file for
// each of three operating systems and one for an architecture, each importing a package of its own, a file only the
// race tag builds, a package importing the module's own, and a cgo directory whose `#cgo` lines differ by operating
// system, imported by none, so a build with cgo off lists it as holding no Go file. It holds no command, whose
// external linking would have some targets doubted.
var wideModuleFiles = map[string]string{
	"go.mod": "module example.com/wide\n\ngo 1.27\n",
	"wide.go": "// Package wide reaches far into the standard library.\npackage wide\n\nimport (\n" +
		"\t_ \"archive/zip\"\n\t_ \"compress/gzip\"\n\t_ \"crypto/tls\"\n\t_ \"crypto/x509\"\n" +
		"\t_ \"database/sql\"\n\t_ \"debug/elf\"\n\t_ \"debug/macho\"\n\t_ \"debug/pe\"\n" +
		"\t_ \"encoding/json\"\n\t_ \"encoding/xml\"\n\t_ \"expvar\"\n\t_ \"go/printer\"\n\t_ \"go/types\"\n" +
		"\t_ \"html/template\"\n\t_ \"image/png\"\n\t_ \"log/slog\"\n\t_ \"mime/multipart\"\n" +
		"\t_ \"net/http\"\n\t_ \"net/http/httptest\"\n\t_ \"net/rpc\"\n\t_ \"net/smtp\"\n\t_ \"os/exec\"\n" +
		"\t_ \"os/signal\"\n\t_ \"os/user\"\n\t_ \"runtime/pprof\"\n\t_ \"testing\"\n" +
		"\t_ \"text/template\"\n)\n",
	"wide_windows.go":  "package wide\n\nimport _ \"container/list\"\n",
	"wide_linux.go":    "package wide\n\nimport _ \"container/ring\"\n",
	"wide_freebsd.go":  "package wide\n\nimport _ \"container/heap\"\n",
	"wide_arm64.go":    "package wide\n\nimport _ \"unicode/utf16\"\n",
	"raced.go":         "//go:build race\n\npackage wide\n\nimport _ \"hash/crc32\"\n",
	"nested/nested.go": "package nested\n\nimport _ \"example.com/wide\"\n",
	"cgo/cgo.go": "package cgo\n\n// #cgo linux LDFLAGS: -lm\n// #cgo darwin LDFLAGS: -lz\n" +
		"// int one(void) { return 1; }\nimport \"C\"\n\n// One is one.\nfunc One() int { return int(C.one()) }\n",
}

// The same holds at cohere's own root, under every build cohere-go checks it with, through the one run's shared reads:
// the host's first, as its load comes before the builds', and then the extra builds all at once, as they list side
// by side, each taking the reads it selects every file of alike (PackageReads, #y8cf1wf). Every package directory of
// the workspace's modules and of the modules it uses in a submodule is read so, and every directory of the standard
// library, which a listing of the workspace reads and prefetches, each through the verdict store, which judges again
// only a directory whose digest moved (coveredDirectories). How many directories each build took and read again is
// logged.
//
// Under -race it reads no file of cohere's tree (#8036dsv), and lists instead: the host's build lists wideModuleFiles
// and then each of packageReadTargets lists it at once, all ten, so the lister's walk, imports and prefetch run as
// wide as they do over cohere's builds, and every directory each listing read, the standard library's it reached and
// prefetched among them, is go/build's own. The toolchain's own modules can't be listed, since each vendors its
// dependencies, which the lister doubts; TestATakenReadIsGoBuildsOwn reads them directory by directory.
func TestEveryDirectoryReadsAsGoBuildReadsItOnCoheresBuilds(test *testing.T) {
	test.Parallel()
	if raceDetector {
		requireWideModuleListsAsGoBuildReadsIt(test)
		return
	}
	workspace, builds := coheresBuilds(test)
	hostEnvironment := goEnvironmentOf(test, workspace.Root, slices.Concat(workspace.Environment(),
		builds[0].Environment()))
	var directories []string
	for _, module := range workspace.Modules {
		directories = append(directories, packageDirectoriesOf(test, workspace.Root, module.Directory)...)
	}
	for _, directory := range workspace.InSubmodule {
		directories = append(directories, packageDirectoriesOf(test, workspace.Root, directory)...)
	}
	// The standard library's directories, the commands' left out, as the prefetch reads them.
	directories = append(directories, packageDirectoriesOf(test, filepath.Join(hostEnvironment.value("GOROOT"), "src"),
		".")...)
	slices.Sort(directories)
	directories = slices.Compact(directories)
	var settings []string
	for _, each := range builds {
		settings = append(settings, "build "+each.String()+" "+
			strings.Join(slices.Concat(workspace.Environment(), each.Environment()), " "))
	}
	context := verdictContext(test, hostEnvironment, workspace, settings)
	verdict_store.Judge(test, "load/every-directory-reads", context, coveredDirectories(
		test,
		workspace.Root,
		directories,
	),
		func(test *testing.T, fresh []verdict_store.Covered) verdict_store.Verdicts {
			batch := make([]string, len(fresh))
			for index, each := range fresh {
				batch[index] = filepath.FromSlash(each.Path)
			}
			// The batch of a fresh store, every covered directory, is the whole tree's comparison, which must read a
			// header through the shared reads; a batch the store left smaller may hold no directory whose Go file a
			// build's name rules admit (#1sj7d01).
			passed := requireBuildsReadAsGoBuild(test, workspace, builds, batch, len(fresh) == len(directories))
			for index, each := range passed {
				passed[index] = filepath.ToSlash(each)
			}
			// None read by no reader: every covered directory is one the listers each read.
			return verdict_store.Verdicts{Passed: passed}
		})
}

// A batch the verdict store leaves of a directory that holds no Go file, as bench/results holds data alone, reads as
// go/build reads it and passes, though it reads no header through the shared reads: only the whole tree's batch must
// read one, since go/build matches a file by its name before it reads its header (#1sj7d01). Red with the check of a
// header read made of every batch.
func TestABatchOfADirectoryWithNoGoFileReadsAsGoBuildReadsIt(test *testing.T) {
	test.Parallel()
	root := test.TempDir()
	writeListingFiles(test, root, map[string]string{
		"go.mod":            "module example.com/batch\n\ngo 1.27\n",
		"batch.go":          "package batch\n",
		"results/data.json": "{}\n",
	})
	workspace, workspaceError := project.ReadWorkspace(root)
	if workspaceError != nil {
		test.Fatal(workspaceError)
	}
	buildContext, goFlags := goEnvironmentOf(test, root, workspace.Environment()).Target()
	builds := []project.Build{project.HostBuild(buildContext, goFlags)}
	results := filepath.Join(root, "results")
	if passed := requireBuildsReadAsGoBuild(test, workspace, builds, []string{results}, false); !slices.Equal(passed,
		[]string{results}) {
		test.Errorf("the batch of %s passed %v, want it", results, passed)
	}
}

// requireBuildsReadAsGoBuild fails unless every one of directories reads as go/build reads it under each of builds in
// workspace, through one run's shared reads, the host's build reading every one first and the extra builds reading
// them all at once after it, and returns the directories every build read so. When whole, the batch every covered
// directory, at least one header is read through the shared reads, or nothing was compared. A smaller batch needn't
// read one: a covered directory may hold no Go file, as bench/results, or only files no build's name rules admit,
// as the toolchain's runtime/syscall/windows under darwin, linux and freebsd builds, and go/build matches a file by
// its name before it reads the header. A batch of those alone still compares each build's read of them with
// go/build's own (#1sj7d01).
func requireBuildsReadAsGoBuild(
	test *testing.T,
	workspace project.Workspace,
	builds []project.Build,
	directories []string,
	whole bool,
) []string {
	test.Helper()
	shared := NewSharedReads()
	listers := make([]*inProcessLister, len(builds))
	for index, each := range builds {
		goEnvironment := goEnvironmentOf(test, workspace.Root, slices.Concat(workspace.Environment(),
			each.Environment()))
		var doubt string
		listers[index], doubt = newInProcessLister(goEnvironment, nil, shared, nil)
		if doubt != "" {
			test.Fatalf("%s: no lister: %s", each, doubt)
		}
	}
	readEvery(listers[0], directories)
	var group sync.WaitGroup
	for _, lister := range listers[1:] {
		group.Go(func() { readEvery(lister, directories) })
	}
	group.Wait()
	differs := map[string]bool{}
	for index, each := range builds {
		test.Logf("%s: %d directories taken, %d read again", each, listers[index].directoriesTaken.Load(),
			listers[index].directoriesRead.Load())
		for _, directory := range directories {
			if !requireGoBuildsRead(test, listers[index], directory, each.String()) {
				differs[directory] = true
			}
		}
	}
	if whole && shared.headers.Parsed() == 0 {
		test.Error("no header was read through the shared reads, so nothing was compared")
	}
	var passed []string
	for _, directory := range directories {
		if !differs[directory] {
			passed = append(passed, directory)
		}
	}
	return passed
}

// requireWideModuleListsAsGoBuildReadsIt is TestEveryDirectoryReadsAsGoBuildReadsItOnCoheresBuilds under -race:
// wideModuleFiles listed under the host's build and then under every one of packageReadTargets at once, through one
// run's shared reads, and every directory each listing read held to go/build's own read, each below the toolchain's
// root or the fixture (requireReadsApartFromCoheresTree).
func requireWideModuleListsAsGoBuildReadsIt(test *testing.T) {
	test.Helper()
	fixture := test.TempDir()
	writeListingFiles(test, fixture, wideModuleFiles)
	environment := []string{"GOWORK=off"}
	targets := slices.Concat([][]string{packageReadHost}, packageReadTargets)
	shared := NewSharedReads()
	listers := make([]*inProcessLister, len(targets))
	doubts := make([]string, len(targets))
	for index, target := range targets {
		goEnvironment := goEnvironmentOf(test, fixture, slices.Concat(environment, target))
		listers[index], doubts[index] = newInProcessLister(goEnvironment, nil, shared, nil)
		if doubts[index] != "" {
			test.Fatalf("%v: no lister: %s", target, doubts[index])
		}
	}
	patterns := []string{"./..."}
	_, doubts[0] = listers[0].list(patterns)
	var group sync.WaitGroup
	for index := range targets[1:] {
		group.Go(func() { _, doubts[index+1] = listers[index+1].list(patterns) })
	}
	group.Wait()
	test.Logf("%d builds listed at once after the host's", len(targets)-1)
	goRoot := listers[0].context.GOROOT
	for index, target := range targets {
		if doubts[index] != "" {
			test.Fatalf("%v: the lister did not answer: %s", target, doubts[index])
		}
		read := slices.Sorted(maps.Keys(listers[index].reads))
		test.Logf("%v: %d directories read, %d taken, %d read again", target, len(read),
			listers[index].directoriesTaken.Load(), listers[index].directoriesRead.Load())
		requireReadsApartFromCoheresTree(test, read, goRoot, fixture)
		for _, directory := range read {
			requireGoBuildsRead(test, listers[index], directory, strings.Join(target, " "))
		}
	}
	if shared.headers.Parsed() == 0 {
		test.Error("no header was read through the shared reads, so nothing was compared")
	}
}

// requireGoBuildsRead fails unless lister's read of directory is go/build's own under lister's build context, and
// reports whether it is.
func requireGoBuildsRead(test *testing.T, lister *inProcessLister, directory string, build string) bool {
	test.Helper()
	read := lister.readDirectory(directory)
	built, importError := lister.context.ImportDir(directory, 0)
	same := true
	if !reflect.DeepEqual(read.built, built) {
		test.Errorf("%s: %s reads\n%+v\nwhere go/build reads\n%+v", build, directory, read.built, built)
		same = false
	}
	if fmt.Sprintf("%T %v", read.importError, read.importError) != fmt.Sprintf("%T %v", importError, importError) {
		test.Errorf("%s: %s reads with %T %v where go/build reads with %T %v", build, directory, read.importError,
			read.importError, importError, importError)
		same = false
	}
	return same
}

// A held file the run writes between two listings, as the long-line wrap writes between the host's load and the
// extra builds', is read again, and the second listing reads it as written, never the first read's header.
func TestAHeldFileWrittenBetweenListingsIsReadAgain(test *testing.T) {
	test.Parallel()
	directory := test.TempDir()
	writeListingFiles(test, directory, headerModuleFiles)
	plain := filepath.Join(directory, "plain.go")
	shared := NewSharedReads()
	// Two imports no other file of the module makes, so the directory's imports say which bytes were read.
	versions := []string{"text/scanner", "text/template/parse"}
	for index, written := range versions {
		contents := []byte("package headers\n\nimport _ \"" + written + "\"\n")
		held := Held(func(file string) ([]byte, bool) { return contents, file == plain })
		goEnvironment := goEnvironmentOf(test, directory, append([]string{"GOWORK=off"}, sharedListingTargets[0]...))
		lister, doubt := newInProcessLister(goEnvironment, held, shared, nil)
		if doubt != "" {
			test.Fatalf("no lister: %s", doubt)
		}
		read := lister.readDirectory(directory)
		if read.importError != nil || !slices.Contains(read.built.Imports, written) ||
			index > 0 && slices.Contains(read.built.Imports, versions[0]) {
			test.Errorf("with plain.go importing %s, the directory reads imports %v with %v", written,
				read.built.Imports, read.importError)
		}
	}
}

// A binary linked by another Go release than the copy's reads every directory through go/build, and the shared reads
// say why, naming both releases, which cohere-go writes in its types record. The listing is the one the copy reads.
func TestAnotherGoReleaseReadsThroughGoBuildAndSaysSo(test *testing.T) {
	test.Parallel()
	directory := test.TempDir()
	writeListingFiles(test, directory, headerModuleFiles)
	goEnvironment := goEnvironmentOf(test, directory, append([]string{"GOWORK=off"}, sharedListingTargets[1]...))
	patterns := []string{"./bom", "./long", "./embedded"}
	another := newSharedReads("go1.28.0")
	if another.headers != nil {
		test.Error("a binary of go1.28.0 shares headers through the copy of go1.27.0's go/build")
	}
	unshared := another.HeadersUnshared()
	if !strings.Contains(unshared, "go1.28.0") || !strings.Contains(unshared, copiedbuild.CopiedToolchain) {
		test.Errorf("the shared reads say %q, naming not both releases", unshared)
	}
	throughGoBuild, doubt := listInProcess(goEnvironment, patterns, nil, another, nil, nil)
	if doubt != "" {
		test.Fatalf("the lister did not answer through go/build: %s", doubt)
	}
	copied := newSharedReads(copiedbuild.CopiedToolchain + " X:nodwarf5")
	if copied.headers == nil || copied.HeadersUnshared() != "" {
		test.Fatalf("a binary of the copy's release, an experiment on, shares no header: %s", copied.HeadersUnshared())
	}
	throughCopy, doubt := listInProcess(goEnvironment, patterns, nil, copied, nil, nil)
	if doubt != "" {
		test.Fatalf("the lister did not answer through the copy: %s", doubt)
	}
	if copied.headers.Parsed() == 0 {
		test.Error("the copy read no header")
	}
	if !reflect.DeepEqual(throughCopy, throughGoBuild) {
		test.Errorf("the listing through the copy differs from go/build's:\n%s",
			listingDifferences(throughCopy, throughGoBuild))
	}
	var nothing *SharedReads
	if nothing.HeadersUnshared() != "" {
		test.Error("no shared reads say headers were unshared")
	}
}
