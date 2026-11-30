package load

import (
	"encoding/json"
	"fmt"
	"go/build"
	"io/fs"
	"maps"
	"os"
	"path/filepath"
	"reflect"
	"slices"
	"strconv"
	"strings"
	"sync"
	"testing"

	copiedbuild "github.com/system-inc/cohere/internal/go_language/load/build"
	"github.com/system-inc/cohere/internal/go_language/project"
)

// The readers of a Go file of cohere's tree, each by the function that reads its bytes (headerReaders).
const (
	// goBuildReader is the in-process lister with no shared reads, as TestInProcessListingIsGoListsAnswerOnCohere
	// lists, which reads each directory through the toolchain's go/build (inProcessLister.readDirectory).
	goBuildReader = "go/build.(*Context).Import"

	// copyReader is the in-process lister with shared reads, through the copy of go/build, each header read once a run.
	copyReader = "github.com/system-inc/cohere/internal/go_language/load/build.(*Context).openAndReadGoInfo"

	// buildsReader is the builds a run checks cohere under, for which BuildsFor reads each census file whole and
	// then parses its header alone.
	buildsReader = "github.com/system-inc/cohere/internal/go_language/project.BuildsFor"

	// goListReader is the go child, `go list -e -deps -json=<fields>`, as listWithGoList runs it.
	goListReader = "github.com/system-inc/cohere/internal/go_language/load.runList"

	// positionReader parses a root's test files from the disk to place the error of a package only those tests
	// import, which go list wrote with no position. No package of cohere's tree is such under any build, which the
	// differential requires of go list's listing, so it is never reached and needs no truncation.
	positionReader = "github.com/system-inc/cohere/internal/go_language/load.importPosition"
)

// headerReaders are every reader of a Go file of cohere's tree that load's whole tree tests reach, each by the function
// that reads the file's bytes, and how the header differential (TestEveryReaderOfCoheresGoFilesReadsOnlyTheirHeaders)
// serves it the truncation, or why it serves it none. A test that reaches a tree Go file through any other function
// reads what the differential never held to the header (#11p0bcc).
var headerReaders = map[string]string{
	goBuildReader:  "the lister's build context's OpenFile, from Held",
	copyReader:     "the copy's held bytes and its build context's OpenFile, from Held",
	buildsReader:   "its reader",
	goListReader:   "go list's -overlay, in GOFLAGS",
	positionReader: "none: unreached on cohere's tree",
}

// The import paths treeCallees names functions of.
const (
	loadPackagePath    = "github.com/system-inc/cohere/internal/go_language/load"
	copiedPackagePath  = "github.com/system-inc/cohere/internal/go_language/load/build"
	projectPackagePath = "github.com/system-inc/cohere/internal/go_language/project"
)

// treeCallees are every function outside load's test files that a function of them reaching cohere's tree calls or
// takes as a value, by types.Func's full name, each with the header reader it reaches or why it reads no Go file of
// the tree, which the guard of load's tests holds them to
// (TestEveryLoadTestReachesCoheresTreeOnlyThroughHeaderReaders).
var treeCallees = map[string]string{
	loadPackagePath + ".listInProcess": "its listing reads each directory through " + goBuildReader +
		", or through " + copyReader + " when its reads are shared",
	"(*" + loadPackagePath + ".inProcessLister).list": "it reads each directory through " + goBuildReader +
		", or through " + copyReader + " when its reads are shared",
	"(*" + loadPackagePath + ".inProcessLister).readDirectory": "it reads a directory through " + goBuildReader +
		", or through " + copyReader + " when its reads are shared",
	"(*go/build.Context).ImportDir":     "it is " + goBuildReader + " of one directory",
	loadPackagePath + ".listWithGoList": "it runs " + goListReader,
	projectPackagePath + ".BuildsFor":   "it reads each census file through its reader, " + buildsReader,
	loadPackagePath + ".newInProcessLister": "no Go file: it asks go for the build list and the build context, and " +
		"reads the main modules' go.mod and go.work, and its listing reads (list)",
	loadPackagePath + ".ReadGoEnvironment":                   "no Go file: it asks go env, and reads the go env file",
	loadPackagePath + ".NewSharedReads":                      "no Go file: it makes an empty table",
	"(*" + loadPackagePath + ".SharedReads).HeadersUnshared": "no Go file: it reads the table",
	"(*" + loadPackagePath + ".GoEnvironment).Target":        "no Go file: it reads go env's answer",
	loadPackagePath + ".sortedKeys":                          "no Go file: it sorts a set",
	loadPackagePath + ".packageDirectories":                  "no Go file: it walks directories by name and type",
	"(*" + copiedPackagePath + ".Headers).Parsed":            "no Go file: it reads a count",
	copiedPackagePath + ".HeaderSpan":                        "no Go file: it reads the bytes it is given",
	projectPackagePath + ".ReadWorkspace": "no Go file: it reads go.work, the modules' go.mod " +
		"and the gitlinks",
	projectPackagePath + ".TakeCensus": "no Go file: it walks the modules by name, reading the go.mod and ignore " +
		"files",
	projectPackagePath + ".ReadPorts":                    "no Go file: it asks go tool dist list",
	projectPackagePath + ".HostBuild":                    "no Go file: it reads the build context it is given",
	"(" + projectPackagePath + ".Workspace).Environment": "no Go file: it reads the workspace",
	"(" + projectPackagePath + ".Workspace).Patterns":    "no Go file: it reads the workspace",
	"(" + projectPackagePath + ".Build).Environment":     "no Go file: it reads the build",
	"(" + projectPackagePath + ".Build).String":          "no Go file: it reads the build",
	"path/filepath.Abs": "no Go file: it joins a path onto the working " +
		"directory, which rule one bounds",
	"path/filepath.Join":      "no Go file: it joins names",
	"path/filepath.FromSlash": "no Go file: it rewrites a name",
	"path/filepath.WalkDir":   "no Go file: it reads directories by name and type",
	"os.WriteFile": "no Go file: it writes a fixture or the " +
		"differential's truncation",
	"os.MkdirAll":                "no Go file: it makes a fixture's directory",
	"path/filepath.Dir":          "no Go file: it trims a name",
	"(io/fs.DirEntry).IsDir":     "no Go file: it reads a walked entry's type",
	"(io/fs.DirEntry).Name":      "no Go file: it reads a walked entry's name",
	"(io/fs.DirEntry).Type":      "no Go file: it reads a walked entry's type",
	"(io/fs.FileMode).IsRegular": "no Go file: it reads a mode",
	loadPackagePath + ".predictedContextKey": "no Go file: it keys a build context by the host's go env answer, " +
		"the go env file and the go binary",
	loadPackagePath + ".ownContextKey": "no Go file: it keys a build context by its go env answer, the go env file " +
		"and the go binary",
	loadPackagePath + ".modulesSharedWith": "no Go file: it compares two go env answers",
}

// treePairs are each function of load's test files that reaches cohere's tree and calls a function outside them no
// other may, `caller -> callee`, with why (TestEveryLoadTestReachesCoheresTreeOnlyThroughHeaderReaders).
var treePairs = map[string]string{
	"truncateCoheresGoFiles -> os.ReadFile": "the header differential's own read: every Go file is read whole to " +
		"cut it at its span, and a reader past the span reads the tail in place of the body, which is red where " +
		"the two read differently (the guard's doc says where they may not)",
	"coheresBuildsReadBy -> os.ReadFile": "it reads CohereSettings.json, no Go file",
	"coheresBuilds -> os.ReadFile": "it hands os.ReadFile to " + buildsReader + " as its reader, which parses " +
		"each file's header alone",
}

// treeAbsolutes are the functions of load's test files but coheresRoot that may make a relative path absolute, each
// with why (TestEveryLoadTestReachesCoheresTreeOnlyThroughHeaderReaders).
var treeAbsolutes = map[string]string{
	"TestEveryBuildsListingIsItsOwnWithTheRunsTablesShared": "a cgo fixture in go_language's testdata",
	"TestOnlyTheSameAnswerAndPatternsTakeTheEarlyListing":   "its own temporary directory's vendored workspace",
	"TestAFailedEarlyListingIsNeverTaken":                   "its own temporary directory's vendored workspace",
}

// headerTail is what follows each truncated file's header span in place of its body: an import of "C", which every
// reader of a Go file records as cgo. A reader stops at the span's last byte, the first of the first declaration, so
// it never reaches the tail; a span one byte short ends before that byte, and the reader reads the tail's import as
// the file's. A truncation with no tail would read alike there, since readGoInfo drops that byte from the header.
const headerTail = "\nimport \"C\"\n"

// headerTruncation is every Go file of cohere's tree as one read found it, by the path the load names it, and the
// truncation of each: its header span and headerTail, or the file whole where the span is the whole file
// (copiedbuild.HeaderSpan).
type headerTruncation struct {
	root      string
	whole     map[string][]byte
	truncated map[string][]byte

	// keptWhole are the files whose span is the whole file, which the truncation serves whole.
	keptWhole map[string]bool
}

// Every reader of a Go file of cohere's tree that load's whole tree tests reach (headerReaders) reads the same of it
// from its header span alone as from the whole file, so a key of each file's span holds what load's whole tree tests
// read of it, and an edit past the header, a function's body, leaves them as they were (#11p0bcc). Each reader reads
// cohere's workspace twice, as load's tests read it, under every build cohere-go checks it with: once over each file
// whole and once over each file truncated to its span followed by a tail that imports "C" (headerTail), and every
// value it reads is the same both times: each directory's Package, positions, imports, embed patterns and their
// positions, directives and errors among it, each listing, each build BuildsFor gives and each file it leaves
// unbuilt, and go list's answer. The truncation reaches each reader without moving a path: through Held, which the
// lister's build context and the copy of go/build open a file from, through BuildsFor's reader, and through go list's
// -overlay. importPosition is the one reader it does not reach, and go list's listing is required to give it nothing
// to read. Counts of what was compared are logged and required, so a differential that compares nothing fails.
func TestEveryReaderOfCoheresGoFilesReadsOnlyTheirHeaders(test *testing.T) {
	test.Parallel()
	root := coheresRoot(test)
	workspace, workspaceError := project.ReadWorkspace(root)
	if workspaceError != nil {
		test.Fatal(workspaceError)
	}
	truncation := truncateCoheresGoFiles(test, workspace)
	truncatedCount := len(truncation.whole) - len(truncation.keptWhole)
	test.Logf("%d Go files truncated to their headers, %d kept whole: %s", truncatedCount, len(truncation.keptWhole),
		strings.Join(sortedKeys(truncation.keptWhole), " "))
	// About 10,900 files on cohere's tree, and some 40 kept whole, 21 of them importing "embed": a walk that found far
	// fewer read the wrong tree.
	if truncatedCount < 10000 || len(truncation.keptWhole) < 10 {
		test.Fatalf("%d files truncated and %d kept whole, too few to be cohere's tree", truncatedCount,
			len(truncation.keptWhole))
	}

	// BuildsFor, once over each side, as coheresBuilds reads it.
	_, builds, unbuilt := coheresBuildsReadBy(test, truncation.reader(test, truncation.whole))
	_, truncatedBuilds, truncatedUnbuilt := coheresBuildsReadBy(test, truncation.reader(test, truncation.truncated))
	if !reflect.DeepEqual(truncatedBuilds, builds) {
		test.Errorf("%s gives builds %v over the truncation and %v over the files whole", buildsReader,
			truncatedBuilds, builds)
	}
	if !reflect.DeepEqual(truncatedUnbuilt, unbuilt) {
		test.Errorf("%s leaves %v unbuilt over the truncation and %v over the files whole", buildsReader,
			truncatedUnbuilt, unbuilt)
	}

	overlay := truncation.writeOverlay(test)
	// The copy's reads are shared across every build of one side, as a run shares them, and never across the sides,
	// so no header one side read is taken by the other.
	sharedWhole, sharedTruncated := NewSharedReads(), NewSharedReads()
	if sharedWhole.headers == nil {
		test.Fatalf("the shared reads share no header, so the copy of go/build is not read: %s",
			sharedWhole.HeadersUnshared())
	}
	copyFilesInAll := 0
	for _, each := range builds {
		goEnvironment := goEnvironmentOf(test, root, append(workspace.Environment(), each.Environment()...))
		goBuildPackages, goBuildFiles := requireListedAlike(test, goBuildReader, each, goEnvironment,
			workspace.Patterns(), truncation, nil, nil)
		copyPackages, copyFiles := requireListedAlike(test, copyReader, each, goEnvironment, workspace.Patterns(),
			truncation, sharedWhole, sharedTruncated)
		copyFilesInAll += copyFiles
		goListPackages := requireGoListedAlike(test, each, goEnvironment, workspace.Patterns(), truncation, overlay)
		test.Logf("%s: go/build read %d tree packages and %d truncated files, the copy %d and %d, go list %d tree "+
			"packages", each, goBuildPackages, goBuildFiles, copyPackages, copyFiles, goListPackages)
		// Each reader reads about 600 of cohere's packages under every build, and go/build about 6,000 truncated files.
		// The copy may take a later build's reads from an earlier one's, so it is counted in all.
		if goBuildPackages < 500 || copyPackages < 500 || goListPackages < 500 || goBuildFiles < 5000 {
			test.Errorf("%s: too little was compared to prove anything", each)
		}
	}
	if copyFilesInAll < 5000 {
		test.Errorf("%s was served %d truncated files in all builds, too few to prove anything", copyReader,
			copyFilesInAll)
	}
}

// truncateCoheresGoFiles reads every Go file of workspace's modules once, the ones a submodule holds among them,
// outside every testdata directory, links left unfollowed as go's walk leaves them, and truncates each to its header
// span and headerTail.
func truncateCoheresGoFiles(test *testing.T, workspace project.Workspace) *headerTruncation {
	test.Helper()
	truncation := &headerTruncation{root: workspace.Root, whole: map[string][]byte{}, truncated: map[string][]byte{},
		keptWhole: map[string]bool{}}
	var directories []string
	for _, module := range workspace.Modules {
		directories = append(directories, module.Directory)
	}
	for _, each := range slices.Concat(directories, workspace.InSubmodule) {
		start := filepath.Join(workspace.Root, filepath.FromSlash(each))
		walkError := filepath.WalkDir(start, func(path string, entry fs.DirEntry, pathError error) error {
			if pathError != nil {
				return pathError
			}
			if entry.IsDir() && entry.Name() == "testdata" {
				return filepath.SkipDir
			}
			// A nested module's files are walked from its parent's directory as well, and read once.
			if entry.IsDir() || !strings.HasSuffix(path, ".go") || truncation.whole[path] != nil {
				return nil
			}
			// A link is no regular file, and go's walk follows no link.
			if !entry.Type().IsRegular() {
				return nil
			}
			contents, readError := os.ReadFile(path)
			if readError != nil {
				return readError
			}
			truncation.whole[path] = contents
			end, whole := copiedbuild.HeaderSpan(contents)
			if whole {
				truncation.truncated[path] = contents
				truncation.keptWhole[path] = true
				return nil
			}
			truncation.truncated[path] = append(contents[:end:end], headerTail...)
			return nil
		})
		if walkError != nil {
			test.Fatal(walkError)
		}
	}
	return truncation
}

// held is files as a Held, each file of the tree from files and every other from the disk, and adds each tree file it
// serves truncated to served.
func (truncation *headerTruncation) held(files map[string][]byte, served *sync.Map) Held {
	return func(file string) ([]byte, bool) {
		contents, inTree := files[file]
		if inTree && !truncation.keptWhole[file] {
			served.Store(file, true)
		}
		return contents, inTree
	}
}

// reader is files as BuildsFor's reader. Every file BuildsFor asks is a census file, a Go file of the tree, so one the
// truncation did not read is a walk that missed it, and fails. It is read from the disk on neither side, so the guard
// of load's tests finds no read here (TestEveryLoadTestReachesCoheresTreeOnlyThroughHeaderReaders).
func (truncation *headerTruncation) reader(test *testing.T, files map[string][]byte) func(string) ([]byte, error) {
	return func(file string) ([]byte, error) {
		contents, inTree := files[file]
		if !inTree {
			test.Errorf("%s read %s, which the truncation never read", buildsReader, file)
			return nil, fmt.Errorf("%s is no file the truncation read", file)
		}
		return contents, nil
	}
}

// writeOverlay writes each truncated file to the test's own directory and go's overlay of them, which maps each to
// its truncation, and returns the overlay's path.
func (truncation *headerTruncation) writeOverlay(test *testing.T) string {
	test.Helper()
	directory := test.TempDir()
	replace := map[string]string{}
	for index, file := range slices.Sorted(maps.Keys(truncation.truncated)) {
		if truncation.keptWhole[file] {
			continue
		}
		// Named by index, so no two files of one name collide, and kept a Go file, which go reads as one.
		copied := filepath.Join(directory, strconv.Itoa(index)+".go")
		if writeError := os.WriteFile(copied, truncation.truncated[file], 0o600); writeError != nil {
			test.Fatal(writeError)
		}
		replace[file] = copied
	}
	encoded, encodeError := json.Marshal(map[string]map[string]string{"Replace": replace})
	if encodeError != nil {
		test.Fatal(encodeError)
	}
	overlay := filepath.Join(directory, "overlay.json")
	if writeError := os.WriteFile(overlay, encoded, 0o600); writeError != nil {
		test.Fatal(writeError)
	}
	return overlay
}

// requireListedAlike lists patterns in process under goEnvironment twice, over the files whole and over the
// truncation, through go/build when sharedWhole and sharedTruncated are nil and through the copy when they are set,
// and fails unless the two listings and every tree directory's read are the same, naming reader, the build, the
// directory and the field. It returns how many tree packages and how many truncated files the truncated listing read.
func requireListedAlike(
	test *testing.T,
	reader string,
	each project.Build,
	goEnvironment *GoEnvironment,
	patterns []string,
	truncation *headerTruncation,
	sharedWhole *SharedReads,
	sharedTruncated *SharedReads,
) (int, int) {
	test.Helper()
	if headerReaders[reader] == "" {
		test.Fatalf("%s is compared but not among headerReaders, which the guard of load's tests reads", reader)
	}
	var servedWhole sync.Map
	var servedTruncated sync.Map
	wholeLister, doubt := newInProcessLister(goEnvironment, truncation.held(truncation.whole, &servedWhole),
		sharedWhole, nil)
	if doubt != "" {
		test.Fatalf("%s, %s: no lister over the files whole: %s", reader, each, doubt)
	}
	truncatedLister, doubt := newInProcessLister(goEnvironment,
		truncation.held(truncation.truncated, &servedTruncated), sharedTruncated, nil)
	if doubt != "" {
		test.Fatalf("%s, %s: no lister over the truncation: %s", reader, each, doubt)
	}
	var whole *listing
	var truncated *listing
	var wholeDoubt string
	var truncatedDoubt string
	var group sync.WaitGroup
	group.Go(func() { whole, wholeDoubt = wholeLister.list(patterns) })
	group.Go(func() { truncated, truncatedDoubt = truncatedLister.list(patterns) })
	group.Wait()
	if wholeDoubt != "" || truncatedDoubt != "" {
		test.Fatalf("%s, %s: the lister doubted, over the files whole %q and over the truncation %q", reader, each,
			wholeDoubt, truncatedDoubt)
	}
	requireListingsAlike(test, reader, each, truncated, whole)
	wholeDirectories := treeDirectories(truncation.root, wholeLister.reads)
	truncatedDirectories := treeDirectories(truncation.root, truncatedLister.reads)
	if !slices.Equal(truncatedDirectories, wholeDirectories) {
		test.Errorf("%s, %s: the truncation's listing read %d tree directories and the whole files' %d", reader, each,
			len(truncatedDirectories), len(wholeDirectories))
	}
	for _, directory := range truncatedDirectories {
		truncatedRead, wholeRead := truncatedLister.reads[directory], wholeLister.reads[directory]
		if wholeRead == nil {
			continue
		}
		if differences := packageDifferences(truncatedRead.built, wholeRead.built); differences != "" {
			test.Errorf("%s, %s: %s reads differently truncated: %s", reader, each, directory, differences)
		}
		truncatedError := fmt.Sprintf("%T %v", truncatedRead.importError, truncatedRead.importError)
		wholeError := fmt.Sprintf("%T %v", wholeRead.importError, wholeRead.importError)
		if truncatedError != wholeError {
			test.Errorf("%s, %s: %s reads with %s truncated and %s whole", reader, each, directory, truncatedError,
				wholeError)
		}
	}
	files := 0
	servedTruncated.Range(func(any, any) bool {
		files++
		return true
	})
	return len(truncatedDirectories), files
}

// requireGoListedAlike lists patterns with go list under goEnvironment twice, over the files on disk and over the
// truncation through overlay, and fails unless the two listings are the same. It fails too when a package only the
// roots' tests import has an error, the one case importPosition reads a test file, which the truncation never reaches.
// It returns how many tree packages go list listed.
func requireGoListedAlike(
	test *testing.T,
	each project.Build,
	goEnvironment *GoEnvironment,
	patterns []string,
	truncation *headerTruncation,
	overlay string,
) int {
	test.Helper()
	overlaid := slices.Clone(goEnvironment.fullEnvironment)
	// withGoFlags leaves one `GOFLAGS`, last, whose flags the overlay joins.
	for index, variable := range overlaid {
		if flags, isGoFlags := strings.CutPrefix(variable, "GOFLAGS="); isGoFlags {
			overlaid[index] = "GOFLAGS=" + strings.TrimSpace(flags+" -overlay="+overlay)
		}
	}
	var whole *listing
	var truncated *listing
	var wholeError error
	var truncatedError error
	var group sync.WaitGroup
	group.Go(func() {
		whole, wholeError = listWithGoList(goEnvironment.guard, truncation.root, goEnvironment.fullEnvironment,
			patterns, nil)
	})
	group.Go(func() {
		truncated, truncatedError = listWithGoList(goEnvironment.guard, truncation.root, overlaid, patterns, nil)
	})
	group.Wait()
	if wholeError != nil || truncatedError != nil {
		test.Fatalf("%s, %s: over the files whole %v, over the truncation %v", goListReader, each, wholeError,
			truncatedError)
	}
	requireListingsAlike(test, goListReader, each, truncated, whole)
	for _, listed := range []*listing{whole, truncated} {
		for _, listedPackage := range listed.packages {
			if listed.testOnly[listedPackage.ImportPath] && listedPackage.Error != nil {
				test.Errorf("%s, %s: %s, which only tests import, has an error, which %s places by reading a test "+
					"file the truncation does not reach", goListReader, each, listedPackage.ImportPath, positionReader)
			}
		}
	}
	treePackages := 0
	for _, listedPackage := range truncated.packages {
		if listedPackage.Directory == truncation.root ||
			strings.HasPrefix(listedPackage.Directory, truncation.root+string(filepath.Separator)) {
			treePackages++
		}
	}
	return treePackages
}

// requireListingsAlike fails unless truncated is whole, package for package in order, with the same roots and the same
// packages only tests import, naming reader and the build.
func requireListingsAlike(test *testing.T, reader string, each project.Build, truncated *listing, whole *listing) {
	test.Helper()
	if differences := listingDifferences(truncated, whole); differences != "" {
		test.Errorf("%s, %s: the listing over the truncation differs from the whole files' (theirs is go list's):\n%s",
			reader, each, differences)
	}
	if !reflect.DeepEqual(truncated.roots, whole.roots) || !reflect.DeepEqual(truncated.testOnly, whole.testOnly) {
		test.Errorf("%s, %s: roots %v and test-only %v over the truncation, %v and %v whole", reader, each,
			sortedKeys(truncated.roots), sortedKeys(truncated.testOnly), sortedKeys(whole.roots),
			sortedKeys(whole.testOnly))
	}
}

// treeDirectories are the directories of reads under root, sorted.
func treeDirectories(root string, reads map[string]*directoryRead) []string {
	var directories []string
	for directory := range reads {
		if directory == root || strings.HasPrefix(directory, root+string(filepath.Separator)) {
			directories = append(directories, directory)
		}
	}
	slices.Sort(directories)
	return directories
}

// packageDifferences names each field of two reads of one directory that differs, with both values, and is empty
// when none does.
func packageDifferences(truncated *build.Package, whole *build.Package) string {
	if truncated == nil || whole == nil {
		if truncated != whole {
			return fmt.Sprintf("read %+v truncated and %+v whole", truncated, whole)
		}
		return ""
	}
	var differences []string
	truncatedValue, wholeValue := reflect.ValueOf(truncated).Elem(), reflect.ValueOf(whole).Elem()
	for index := range truncatedValue.NumField() {
		left, right := truncatedValue.Field(index), wholeValue.Field(index)
		if reflect.DeepEqual(left.Interface(), right.Interface()) {
			continue
		}
		differences = append(differences, truncatedValue.Type().Field(index).Name+": "+asJson(left)+" truncated, "+
			asJson(right)+" whole")
	}
	return strings.Join(differences, "; ")
}
