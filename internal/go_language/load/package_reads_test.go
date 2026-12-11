package load

import (
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"testing"

	"github.com/system-inc/cohere/internal/go_language/project"
	"github.com/system-inc/cohere/internal/testing/verdict_store"
)

// packageReadTargets are the builds that take the host's reads in the differential, each an environment over the
// host's: four ports, each with cgo off and on, and two with the race tag, the host's own port among them, whose
// only difference from the host's build is the tag.
var packageReadTargets = [][]string{
	{"GOOS=linux", "GOARCH=amd64", "CGO_ENABLED=0", "GOFLAGS="},
	{"GOOS=linux", "GOARCH=amd64", "CGO_ENABLED=1", "GOFLAGS="},
	{"GOOS=windows", "GOARCH=amd64", "CGO_ENABLED=0", "GOFLAGS="},
	{"GOOS=windows", "GOARCH=amd64", "CGO_ENABLED=1", "GOFLAGS="},
	{"GOOS=freebsd", "GOARCH=arm64", "CGO_ENABLED=0", "GOFLAGS="},
	{"GOOS=freebsd", "GOARCH=arm64", "CGO_ENABLED=1", "GOFLAGS="},
	{"GOOS=darwin", "GOARCH=amd64", "CGO_ENABLED=0", "GOFLAGS="},
	{"GOOS=darwin", "GOARCH=amd64", "CGO_ENABLED=1", "GOFLAGS="},
	{"GOOS=linux", "GOARCH=amd64", "CGO_ENABLED=0", "GOFLAGS=-tags=race"},
	{"CGO_ENABLED=1", "GOFLAGS=-tags=race"},
}

// packageReadHost is the host's build in the differential, an environment over the host's with cgo on, which reads
// every directory first, so each of packageReadTargets has reads to take.
var packageReadHost = []string{"CGO_ENABLED=1", "GOFLAGS="}

// packageReadFiles are a module beside the toolchain's and cohere's, which the differential's listers read in under
// -race, where they read no file of cohere's tree, and a directory it reads: a cgo file whose `#cgo` lines differ by
// operating system, which go/build matches with no tag recorded, cgo on or off, so its directory's tags alone would
// take one system's flags for another's.
var packageReadFiles = map[string]string{
	"go.mod": "module example.com/reads\n\ngo 1.27\n",
	"cgo/cgo.go": "package cgo\n\n// #cgo linux LDFLAGS: -lm\n// #cgo darwin LDFLAGS: -lz\n" +
		"// int one(void) { return 1; }\nimport \"C\"\n\n// One is one.\nfunc One() int { return int(C.one()) }\n",
}

// A build that takes the host's read of a directory, where it selects every file as the host's build did, reads the
// Package and the error go/build's own ImportDir reads under it, field for field (#y8cf1wf): every directory of the
// toolchain's two modules, as go's walk finds them (package_walk.Directories), testdata left out, and of the fixture,
// under four ports, cgo off and on, and a tag. The host reads every directory first, with cgo on, and each build after
// it takes what it can from the reads kept before it, so each takes some and reads some itself, or the test proves
// nothing. The toolchain's modules are read directory by directory, never listed, since each vendors its
// dependencies, which the lister doubts, so this test's corpus holds the commands' module, which
// TestEveryDirectoryReadsAsGoBuildReadsItOnCoheresBuilds' listing can't.
//
// Under -race that corpus is all it reads, in the fixture's module, and every directory read is below the toolchain's
// root or the fixture (requireReadsApartFromCoheresTree), so the race run is keyed on no file of cohere's tree and
// still drives the lister over some nine hundred directories at once (#8036dsv). In the plain run cohere's own
// directories join it, read in cohere's root, and every directory goes through the verdict store, which judges again
// only a directory whose digest moved (coveredDirectories).
func TestATakenReadIsGoBuildsOwn(test *testing.T) {
	test.Parallel()
	fixture := test.TempDir()
	writeListingFiles(test, fixture, packageReadFiles)
	if raceDetector {
		environment := []string{"GOWORK=off"}
		goRoot := goEnvironmentOf(test, fixture, slices.Concat(environment, packageReadHost)).value("GOROOT")
		directories := packageReadDirectories(test, goRoot, fixture, "")
		requireReadsApartFromCoheresTree(test, directories, goRoot, fixture)
		requireTakenReads(test, fixture, environment, directories, true)
		return
	}
	root := coheresRoot(test)
	hostEnvironment := goEnvironmentOf(test, root, packageReadHost)
	directories := packageReadDirectories(test, hostEnvironment.value("GOROOT"), fixture, root)
	workspace, workspaceError := project.ReadWorkspace(root)
	if workspaceError != nil {
		test.Fatal(workspaceError)
	}
	settings := []string{"host " + strings.Join(packageReadHost, " ")}
	for _, target := range packageReadTargets {
		settings = append(settings, "target "+strings.Join(target, " "))
	}
	verdict_store.Judge(test, "load/taken-read", verdictContext(test, hostEnvironment, workspace, settings),
		coveredDirectories(test, root, directories),
		func(test *testing.T, fresh []verdict_store.Covered) verdict_store.Verdicts {
			batch := make([]string, len(fresh))
			for index, each := range fresh {
				batch[index] = filepath.FromSlash(each.Path)
			}
			passed := requireTakenReads(test, root, nil, batch, len(batch) == len(directories))
			for index, each := range passed {
				passed[index] = filepath.ToSlash(each)
			}
			// None read by no reader: every covered directory is one the listers each read.
			return verdict_store.Verdicts{Passed: passed}
		})
}

// packageReadDirectories are the directories TestATakenReadIsGoBuildsOwn reads, sorted: the fixture's cgo directory,
// every package directory of the toolchain's two modules at goRoot, the standard library's and the commands', and of
// root's, cohere's, when root is set.
func packageReadDirectories(test *testing.T, goRoot string, fixture string, root string) []string {
	test.Helper()
	source := filepath.Join(goRoot, "src")
	directories := slices.Concat([]string{filepath.Join(fixture, "cgo")}, packageDirectoriesOf(test, source, "."),
		packageDirectoriesOf(test, source, "cmd"))
	if root != "" {
		directories = append(directories, packageDirectoriesOf(test, root, ".")...)
	}
	// Sorted and each once, so how many a target took and read again counts each directory once.
	slices.Sort(directories)
	return slices.Compact(directories)
}

// requireTakenReads fails unless every one of directories reads as go/build reads it under the host's build and each
// of packageReadTargets, the host's read first and each target's after, taking what it can, each in workspace under
// environment, and returns the directories every target read so. With whole, directories are the test's whole
// corpus, and each target must take some and read some again, or one way was never compared. A batch the verdict
// store hands is smaller and can't hold that: a batch of directories every build selects alike is taken whole by
// every target, none read again, and one of a directory whose files are cgo's is read again whole by a target with
// cgo off. So each target is held, whole or not, to have taken or read again every one of directories once.
func requireTakenReads(
	test *testing.T,
	workspace string,
	environment []string,
	directories []string,
	whole bool,
) []string {
	test.Helper()
	shared := NewSharedReads()
	host, doubt := newInProcessLister(goEnvironmentOf(test, workspace, slices.Concat(environment, packageReadHost)),
		nil, shared, nil)
	if doubt != "" {
		test.Fatalf("no host lister: %s", doubt)
	}
	readEvery(host, directories)
	// differs is written at each directory's own index by its own goroutine, one target at a time.
	differs := make([]bool, len(directories))
	for _, target := range packageReadTargets {
		goEnvironment := goEnvironmentOf(test, workspace, slices.Concat(environment, target))
		lister, doubt := newInProcessLister(goEnvironment, nil, shared, nil)
		if doubt != "" {
			test.Fatalf("%v: no lister: %s", target, doubt)
		}
		readEvery(lister, directories)
		var group sync.WaitGroup
		for index, directory := range directories {
			group.Go(func() {
				if !requireGoBuildsRead(test, lister, directory, strings.Join(target, " ")) {
					differs[index] = true
				}
			})
		}
		group.Wait()
		taken, read := lister.directoriesTaken.Load(), lister.directoriesRead.Load()
		test.Logf("%v: %d directories taken, %d read again", target, taken, read)
		switch {
		case taken+read != int64(len(directories)):
			test.Errorf("%v: %d directories taken and %d read again of %d, so some was never compared", target,
				taken, read, len(directories))
		case whole && (taken == 0 || read == 0):
			test.Errorf("%v: %d directories taken and %d read again, so one way was never compared", target, taken,
				read)
		}
	}
	var passed []string
	for index, directory := range directories {
		if !differs[index] {
			passed = append(passed, directory)
		}
	}
	return passed
}

// readEvery reads every one of directories through lister, all at once, as a listing's walk and imports read them.
func readEvery(lister *inProcessLister, directories []string) {
	var group sync.WaitGroup
	for _, directory := range directories {
		group.Go(func() { lister.readDirectory(directory) })
	}
	group.Wait()
}

// requireReadsApartFromCoheresTree fails unless every one of directories is below one of corpora, the toolchain's
// root and the test's own fixtures, as a test's reads under -race must be: steward keys load's -race run on no file
// of cohere's tree, so a read of one there would pass green over an edit nothing reran (#8036dsv). coheresRoot fails
// a test that spells the tree's root; this fails one that reaches the tree another way.
func requireReadsApartFromCoheresTree(test *testing.T, directories []string, corpora ...string) {
	test.Helper()
	for _, directory := range directories {
		apart := false
		for _, corpus := range corpora {
			apart = apart || directory == corpus || strings.HasPrefix(directory, corpus+string(filepath.Separator))
		}
		if !apart {
			test.Errorf("under -race %s was read, which is below none of %v, so it may be cohere's tree", directory,
				corpora)
		}
	}
}
