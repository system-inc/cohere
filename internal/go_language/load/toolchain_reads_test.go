package load

import (
	"maps"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/system-inc/cohere/internal/testing/temporary_links"
)

// A test process's reads of the Go installation keep only what succeeded (#s3c3fwf): a directory that could not be
// read, here a file standing where it will be, is read again when next asked, so a passing error, as with too many
// files open at once, lasts one read, never the process, and once it reads it is read no more. A run's own reads keep
// the failure for the run, as ever.
func TestTheToolchainsReadsKeepOnlyWhatSucceeded(test *testing.T) {
	test.Parallel()
	root := test.TempDir()
	later := filepath.Join(root, "src", "later")
	if makeError := os.MkdirAll(filepath.Dir(later), 0o755); makeError != nil {
		test.Fatal(makeError)
	}
	if writeError := os.WriteFile(later, []byte("not yet a directory\n"), 0o644); writeError != nil {
		test.Fatal(writeError)
	}
	toolchain := NewToolchainReads(root)
	shared := NewSharedReadsOver(toolchain)
	own := NewSharedReads()
	for range 2 {
		if _, readError := shared.readDirectory(later); readError == nil {
			test.Fatalf("%s read as a directory while it was a file", later)
		}
	}
	if _, readError := own.readDirectory(later); readError == nil {
		test.Fatalf("%s read as a directory while it was a file", later)
	}
	if removeError := os.Remove(later); removeError != nil {
		test.Fatal(removeError)
	}
	if makeError := os.Mkdir(later, 0o755); makeError != nil {
		test.Fatal(makeError)
	}
	for range 2 {
		if _, readError := shared.readDirectory(later); readError != nil {
			test.Fatalf("%s, made, did not read: %v", later, readError)
		}
	}
	if reads := toolchain.DiskReads()[ToolchainRead{Kind: DirectoryRead, Path: later}]; reads != 3 {
		test.Errorf("%s was read from the disk %d times, want 3: twice failing and once made", later, reads)
	}
	if _, readError := own.readDirectory(later); readError == nil {
		test.Errorf("a run's own reads read %s again, where they keep its failure for the run", later)
	}
}

// A run reads only the Go installation's paths through the process's reads, and never a file it holds: a directory
// outside the installation is the run's alone, and a held file below it reads from its held bytes, which the
// process's reads never see, so they hold no read of one run.
func TestARunReadsOnlyTheInstallationsUnheldPathsThroughTheToolchains(test *testing.T) {
	test.Parallel()
	root := filepath.Join(test.TempDir(), "goroot")
	outside := test.TempDir()
	held := filepath.Join(root, "src", "held.s")
	unheld := filepath.Join(root, "src", "unheld.s")
	if makeError := os.MkdirAll(filepath.Dir(held), 0o755); makeError != nil {
		test.Fatal(makeError)
	}
	for _, file := range []string{held, unheld} {
		if writeError := os.WriteFile(file, []byte("TEXT ·disk(SB),0,$0\n"), 0o644); writeError != nil {
			test.Fatal(writeError)
		}
	}
	toolchain := NewToolchainReads(root)
	shared := NewSharedReadsOver(toolchain)
	holding := Held(func(file string) ([]byte, bool) { return []byte("TEXT ·held(SB),0,$0\n"), file == held })
	for _, file := range []string{held, unheld} {
		reader, openError := shared.openFile(holding)(file)
		if openError != nil {
			test.Fatal(openError)
		}
		if _, readError := readAllAndClose(reader); readError != nil {
			test.Fatal(readError)
		}
	}
	if _, readError := shared.readDirectory(outside); readError != nil {
		test.Fatal(readError)
	}
	reads := toolchain.DiskReads()
	if reads[ToolchainRead{Kind: HeadRead, Path: unheld}] != 1 ||
		reads[ToolchainRead{Kind: HeadRead, Path: held}] != 0 {
		test.Errorf("the toolchain's reads read %v, want %s's head alone, never the held %s", reads, unheld, held)
	}
	if reads[ToolchainRead{Kind: DirectoryRead, Path: outside}] != 0 || shared.directories[outside] == nil {
		test.Errorf("%s, outside the installation, was not the run's own read", outside)
	}
	if shared.toolchain.reads.files[held] != nil {
		test.Errorf("the toolchain's reads hold %s, which the run holds", held)
	}
}

// A file of the Go installation longer than its head reads its rest from the disk once for the test process: the
// first reader that reads on past the head keeps the rest, and every reader after, in this run or another, takes it,
// each reading the whole file. A file outside the installation is never kept past a run: a second run reads it from
// the disk, so a file edited between two runs reads as edited.
func TestTheToolchainsReadsKeepAFilesRestPastItsHead(test *testing.T) {
	test.Parallel()
	root := filepath.Join(test.TempDir(), "goroot")
	long := filepath.Join(root, "src", "long.s")
	outside := filepath.Join(test.TempDir(), "outside.s")
	if makeError := os.MkdirAll(filepath.Dir(long), 0o755); makeError != nil {
		test.Fatal(makeError)
	}
	installed := "// " + strings.Repeat("x", 3*sharedFileHead) + "\nTEXT ·long(SB),0,$0\n"
	before := "// " + strings.Repeat("b", 3*sharedFileHead) + "\nTEXT ·before(SB),0,$0\n"
	for file, contents := range map[string]string{long: installed, outside: before} {
		if writeError := os.WriteFile(file, []byte(contents), 0o644); writeError != nil {
			test.Fatal(writeError)
		}
	}
	toolchain := NewToolchainReads(root)
	readWhole := func(shared *SharedReads, file string) string {
		test.Helper()
		reader, openError := shared.openFile(nil)(file)
		if openError != nil {
			test.Fatal(openError)
		}
		read, readError := readAllAndClose(reader)
		if readError != nil {
			test.Fatal(readError)
		}
		return read
	}
	first := NewSharedReadsOver(toolchain)
	for range 2 {
		if read := readWhole(first, long); read != installed {
			test.Fatalf("%s read %d bytes, want its %d", long, len(read), len(installed))
		}
	}
	if read := readWhole(first, outside); read != before {
		test.Fatalf("%s read %d bytes, want its %d", outside, len(read), len(before))
	}
	after := "// " + strings.Repeat("a", 5*sharedFileHead) + "\nTEXT ·after(SB),0,$0\n"
	if writeError := os.WriteFile(outside, []byte(after), 0o644); writeError != nil {
		test.Fatal(writeError)
	}
	second := NewSharedReadsOver(toolchain)
	if read := readWhole(second, long); read != installed {
		test.Fatalf("%s read %d bytes in a second run, want its %d", long, len(read), len(installed))
	}
	if read := readWhole(second, outside); read != after {
		test.Errorf("%s, edited between two runs, read %q in the second, want the edit %q", outside, clipped(read),
			clipped(after))
	}
	reads := toolchain.DiskReads()
	if reads[ToolchainRead{Kind: RestRead, Path: long}] != 1 {
		test.Errorf("%s's rest was read from the disk %d times over three readers, want once", long,
			reads[ToolchainRead{Kind: RestRead, Path: long}])
	}
	if reads[ToolchainRead{Kind: RestRead, Path: outside}] != 0 || first.toolchain.reads.files[outside] != nil {
		test.Errorf("the toolchain's reads read %s, outside the installation", outside)
	}
}

// A listing's prefetch of the standard library, under a test process's reads of the Go installation, walks the
// installation's source from the disk once for the process (#4qdm8tr): the first listing's walk is kept, and every
// listing after starts its reads from it, reading the very directories a listing reading for itself prefetches. Reads
// of an installation at another root than the listing's keep no walk of it.
func TestAListingsPrefetchTakesTheProcesssWalkOfTheStandardLibrary(test *testing.T) {
	test.Parallel()
	directory := test.TempDir()
	writeListingFiles(test, directory, heldModule)
	goEnvironment := goEnvironmentOf(test, directory, []string{"GOWORK=off"})
	listerOver := func(shared *SharedReads) *inProcessLister {
		test.Helper()
		lister, doubt := newInProcessLister(goEnvironment, nil, shared, nil)
		if doubt != "" {
			test.Fatalf("the lister could not be built: %s", doubt)
		}
		return lister
	}
	// The directories a whole prefetch reads: the walk and every read it started are waited for before the prefetch
	// is stopped, so none is cut short.
	prefetched := func(lister *inProcessLister) []string {
		test.Helper()
		lister.prefetchStandardLibrary()
		lister.prefetching.Wait()
		lister.stopPrefetch()
		return slices.Sorted(maps.Keys(lister.reads))
	}
	alone := listerOver(nil)
	own := prefetched(alone)
	source := filepath.Join(alone.context.GOROOT, "src")
	toolchain := NewToolchainReads(alone.context.GOROOT)
	for listing := range 2 {
		if through := prefetched(listerOver(NewSharedReadsOver(toolchain))); !slices.Equal(through, own) {
			test.Errorf("listing %d through the process's reads prefetched %d directories, want the %d a listing "+
				"reading for itself prefetches", listing+1, len(through), len(own))
		}
	}
	if walks := toolchain.DiskReads()[ToolchainRead{Kind: TreeRead, Path: source}]; walks != 1 {
		test.Errorf("two listings walked %s from the disk %d times, want once", source, walks)
	}
	elsewhere := NewToolchainReads(test.TempDir())
	listing := listerOver(NewSharedReadsOver(elsewhere))
	listing.prefetchStandardLibrary()
	listing.stopPrefetch()
	if _, walked := elsewhere.walked(source); walked || len(elsewhere.DiskReads()) > 0 {
		test.Errorf("reads of an installation at another root kept the walk of %s, or read %v", source,
			elsewhere.DiskReads())
	}
}

// A load under a test process's reads of the Go installation parses each Go file of the installation from bytes read
// from the disk once for the process (#4qdm8tr): a second load parses the first's. A file outside the installation is
// read from the disk at each load, so one edited between the two loads parses as edited.
func TestALoadParsesTheInstallationsFilesFromOneReadAProcess(test *testing.T) {
	test.Parallel()
	directory := test.TempDir()
	parsed := filepath.Join(directory, "parsed.go")
	writeListingFiles(test, directory, map[string]string{
		"go.mod": "module example.com/parsed\n\ngo 1.24\n",
		"parsed.go": "package parsed\n\nimport \"unicode/utf8\"\n\n// Before is how long a rune is.\n" +
			"func Before(character rune) int { return utf8.RuneLen(character) }\n",
	})
	toolchain := NewToolchainReads(goEnvironmentOf(test, directory, []string{"GOWORK=off"}).value("GOROOT"))
	loadOnce := func() *Loaded {
		test.Helper()
		loaded, loadError := PackagesCached(directory, []string{"./..."}, []string{"GOWORK=off"}, nil,
			Caching{ToolchainReads: toolchain})
		if loadError != nil {
			test.Fatal(loadError)
		}
		if len(loaded.Packages) != 1 || len(loaded.Diagnostics) > 0 {
			test.Fatalf("loaded %d packages with %+v, want 1 with none", len(loaded.Packages), loaded.Diagnostics)
		}
		return loaded
	}
	loadOnce()
	edited := "package parsed\n\nimport \"unicode/utf8\"\n\n// After is how long a rune is, edited.\n" +
		"func After(character rune) int { return utf8.RuneLen(character) }\n"
	if writeError := os.WriteFile(parsed, []byte(edited), 0o644); writeError != nil {
		test.Fatal(writeError)
	}
	if scope := loadOnce().Packages[0].Types.Scope(); scope.Lookup("After") == nil || scope.Lookup("Before") != nil {
		test.Errorf("the second load did not parse %s as edited between the two: it declares %v", parsed,
			scope.Names())
	}
	files := 0
	for read, count := range toolchain.DiskReads() {
		if read.Kind != FileRead {
			continue
		}
		files++
		if !toolchain.covers(read.Path) {
			test.Errorf("the toolchain's reads read %s, outside the installation", read.Path)
		}
		if count != 1 {
			test.Errorf("two loads read %s from the disk %d times, want once", read.Path, count)
		}
	}
	if files == 0 {
		test.Error("the loads parsed no file of the installation through the process's reads")
	}
}

// A path named below the Go installation's root is not the installation's when it leaves the root: through a `..`
// element, through a link to a directory or a file out of it, or in a directory beside it whose name starts with the
// root's. Each is read from the disk at every ask, by the parse, by a file's rest past its head and by the walk of the
// standard library, so a file edited between two reads of one test process reads as edited, and the installation's
// reads read none of them.
func TestAPathThatLeavesTheInstallationsRootIsReadAtEveryAsk(test *testing.T) {
	test.Parallel()
	directory := test.TempDir()
	root := filepath.Join(directory, "goroot")
	outside := filepath.Join(directory, "outside")
	beside := filepath.Join(directory, "goroot-other")
	for _, made := range []string{filepath.Join(root, "src"), outside, beside} {
		if makeError := os.MkdirAll(made, 0o755); makeError != nil {
			test.Fatal(makeError)
		}
	}
	linkedDirectory := filepath.Join(root, "src", "linked")
	linkedFile := filepath.Join(root, "src", "linked.s")
	temporary_links.Make(test, outside, linkedDirectory)
	// The link checker resolves a target, so the file a link names is there before the link is made; each case writes
	// it again before its first read.
	if writeError := os.WriteFile(filepath.Join(outside, "long.s"), nil, 0o644); writeError != nil {
		test.Fatal(writeError)
	}
	temporary_links.Make(test, filepath.Join(outside, "long.s"), linkedFile)
	// Joined by hand, since filepath.Join would clean the `..` elements away.
	dotted := strings.Join([]string{root, "src", "..", "..", "outside"}, string(filepath.Separator))
	cases := []struct {
		name      string
		directory string
		file      string
		written   string
	}{
		{"through a `..` element", dotted, dotted + string(filepath.Separator) + "long.s",
			filepath.Join(outside, "long.s")},
		{"through a link to a directory", linkedDirectory, filepath.Join(linkedDirectory, "long.s"),
			filepath.Join(outside, "long.s")},
		{"through a link to a file", "", linkedFile, filepath.Join(outside, "long.s")},
		{"beside the root", beside, filepath.Join(beside, "long.s"), filepath.Join(beside, "long.s")},
	}
	toolchain := NewToolchainReads(root)
	readWhole := func(file string) string {
		test.Helper()
		reader, openError := NewSharedReadsOver(toolchain).openFile(nil)(file)
		if openError != nil {
			test.Fatal(openError)
		}
		read, readError := readAllAndClose(reader)
		if readError != nil {
			test.Fatal(readError)
		}
		return read
	}
	parse := func(file string) string {
		test.Helper()
		read, readError := Held(nil).readThrough(file, toolchain)
		if readError != nil {
			test.Fatal(readError)
		}
		return string(read)
	}
	for index, each := range cases {
		letter := strings.Repeat(string(rune('a'+index)), 3*sharedFileHead)
		before := "// " + letter + "\nTEXT ·before(SB),0,$0\n"
		after := "// edited " + letter + letter + "\nTEXT ·after(SB),0,$0\n"
		if writeError := os.WriteFile(each.written, []byte(before), 0o644); writeError != nil {
			test.Fatal(writeError)
		}
		if parse(each.file) != before || readWhole(each.file) != before {
			test.Fatalf("%s, %s, did not read its bytes", each.file, each.name)
		}
		if writeError := os.WriteFile(each.written, []byte(after), 0o644); writeError != nil {
			test.Fatal(writeError)
		}
		if read := parse(each.file); read != after {
			test.Errorf("%s, %s, edited between two parses, parsed %q, want the edit %q", each.file, each.name,
				clipped(read), clipped(after))
		}
		if read := readWhole(each.file); read != after {
			test.Errorf("%s, %s, edited between two runs, read %q past its head, want the edit %q", each.file,
				each.name, clipped(read), clipped(after))
		}
		if each.directory == "" {
			continue
		}
		toolchain.keepWalk(each.directory, []string{each.directory})
		if _, walked := toolchain.walked(each.directory); walked {
			test.Errorf("a listing would take a kept walk of %s, %s, rather than walk the disk", each.directory,
				each.name)
		}
	}
	for read := range toolchain.DiskReads() {
		test.Errorf("the installation's reads read %s's %s, which is no path of the installation", read.Path, read.Kind)
	}
}

// An installation whose root is given through a symbolic link, as a temporary directory under `/var` or a Homebrew go
// reached through `opt` is, holds its files as any root does, a link of its own to another of its files among them:
// the root is resolved too, so the link, resolved whole to the file's real path, is still below it. A parse and a
// file's rest past its head read the disk once for the test process, by either name.
func TestAnInstallationRootGivenThroughALinkReadsItsFilesOnce(test *testing.T) {
	test.Parallel()
	installed := filepath.Join(test.TempDir(), "goroot")
	if makeError := os.MkdirAll(filepath.Join(installed, "src"), 0o755); makeError != nil {
		test.Fatal(makeError)
	}
	root := filepath.Join(test.TempDir(), "linked-goroot")
	temporary_links.Make(test, installed, root)
	long := filepath.Join(root, "src", "long.s")
	contents := "// " + strings.Repeat("x", 3*sharedFileHead) + "\nTEXT ·long(SB),0,$0\n"
	if writeError := os.WriteFile(long, []byte(contents), 0o644); writeError != nil {
		test.Fatal(writeError)
	}
	alias := filepath.Join(root, "src", "alias.s")
	temporary_links.Make(test, filepath.Join(installed, "src", "long.s"), alias)
	toolchain := NewToolchainReads(root)
	for run := range 4 {
		file := []string{long, alias}[run%2]
		parsed, parseError := Held(nil).readThrough(file, toolchain)
		if parseError != nil || string(parsed) != contents {
			test.Fatalf("run %d parsed %d bytes of %s with %v, want its %d", run+1, len(parsed), file, parseError,
				len(contents))
		}
		reader, openError := NewSharedReadsOver(toolchain).openFile(nil)(file)
		if openError != nil {
			test.Fatal(openError)
		}
		if read, readError := readAllAndClose(reader); readError != nil || read != contents {
			test.Fatalf("run %d read %d bytes of %s with %v, want its %d", run+1, len(read), file, readError,
				len(contents))
		}
	}
	reads := toolchain.DiskReads()
	for _, file := range []string{long, alias} {
		for _, kind := range []ToolchainReadKind{FileRead, RestRead} {
			if count := reads[ToolchainRead{Kind: kind, Path: file}]; count != 1 {
				test.Errorf("two runs read %s's %s from the disk %d times, want once: the root given through a "+
					"link did not hold it", file, kind, count)
			}
		}
	}
}
