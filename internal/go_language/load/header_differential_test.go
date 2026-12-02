package load

import (
	"bytes"
	"fmt"
	"go/build"
	"io/fs"
	"os"
	"path/filepath"
	"reflect"
	"slices"
	"strings"
	"testing"

	copiedbuild "github.com/system-inc/cohere/internal/go_language/load/build"
	"github.com/system-inc/cohere/internal/go_language/project"
	"github.com/system-inc/cohere/internal/testing/temporary_links"
	"github.com/system-inc/cohere/internal/testing/written_repository"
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
	// import, which go list wrote with no position, as listWithGoList's listing does.
	positionReader = "github.com/system-inc/cohere/internal/go_language/load.importPosition"

	// importDirectoryReader is go/build's ImportDir of one directory, which TestATakenReadIsGoBuildsOwn holds the
	// in-process lister's reads to.
	importDirectoryReader = "(*go/build.Context).ImportDir"
)

// headerReaders are every reader of a Go file of cohere's tree that load's whole tree tests reach, each by the function
// that reads the file's bytes. The header differential (TestEveryReaderOfCoheresGoFilesReadsOnlyTheirHeaders) runs each
// over cohere's tree and over a copy of it laid on disk, every Go file truncated to its header, so each reads the
// truncation from the disk as it reads the tree. A test that reaches a tree Go file through any other function reads
// what the differential never held to the header (#11p0bcc). The comments and spaces skipped after a file's last
// import are laid as one newline, so a reader of that run reads differently over the copy (#24pasb6).
var headerReaders = []string{goBuildReader, copyReader, buildsReader, goListReader, positionReader,
	importDirectoryReader}

// The import paths treeCallees and treePairs name functions of.
const (
	loadPackagePath    = "github.com/system-inc/cohere/internal/go_language/load"
	copiedPackagePath  = "github.com/system-inc/cohere/internal/go_language/load/build"
	projectPackagePath = "github.com/system-inc/cohere/internal/go_language/project"
)

// treeCallees are the functions outside load's test files that a function of them reaching cohere's tree may call or
// take as a value though the header differential does not run them over its laid copy, by types.Func's full name, each
// with the header reader it reaches or why it reads no Go file, which the guard of load's tests holds them to
// (TestEveryLoadTestReachesCoheresTreeOnlyThroughHeaderReaders). A function the differential runs over the copy, one
// readTreeSide's closure calls, is compared there and needs no entry, and the guard refuses one.
var treeCallees = map[string]string{
	loadPackagePath + ".sortedKeys": "no Go file: it sorts a set",
	// How many headers the shared reads parsed turns on how far a lister's prefetch of the standard library got, so the
	// differential does not compare it.
	"(*" + copiedPackagePath + ".Headers).Parsed": "no Go file: it reads a count",
	"path/filepath.Abs": "no Go file: it joins a path onto the working " +
		"directory, which rule one bounds",
	"path/filepath.Join":         "no Go file: it joins names",
	"path/filepath.FromSlash":    "no Go file: it rewrites a name",
	"path/filepath.WalkDir":      "no Go file: it reads directories by name and type",
	"os.WriteFile":               "no Go file: it writes a fixture or the differential's laid copy",
	"os.MkdirAll":                "no Go file: it makes a fixture's directory or a laid tree's root",
	"path/filepath.Dir":          "no Go file: it trims a name",
	"(io/fs.DirEntry).IsDir":     "no Go file: it reads a walked entry's type",
	"(io/fs.DirEntry).Name":      "no Go file: it reads a walked entry's name",
	"(io/fs.DirEntry).Type":      "no Go file: it reads a walked entry's type",
	"(io/fs.FileMode).IsRegular": "no Go file: it reads a mode",
	// The differential runs it over the copy through load's own code rather than calling it itself, so the guard sees
	// no call of it there.
	importDirectoryReader: "go/build's read of a directory with mode 0, which the differential runs over the copy as " +
		goBuildReader + "'s read of each directory (inProcessLister.readDirectory), every package directory's under " +
		"every build",
}

// treePairs are each function of load's test files that reaches cohere's tree and calls a function outside them no
// other may, `caller -> callee`, with why (TestEveryLoadTestReachesCoheresTreeOnlyThroughHeaderReaders).
var treePairs = map[string]string{
	"layTree -> os.ReadFile": "the header differential's lay: every Go file and every file of laidContents' kinds is " +
		"read whole, to cut a Go file at its span and lay the rest as it is; a reader past the span reads the tail " +
		"over the copy, which is red where the two read differently (the guard's doc says where they may not)",
	"layTree -> " + copiedPackagePath + ".HeaderSkip": "the lay cuts each Go file at the span go/build reads, the " +
		"run skipped after its imports laid as one newline",
	"layTree -> os.Mkdir": "the lay makes a directory of the copy",
	"layTree -> path/filepath.Rel": "the lay names an entry by its path below the tree it lays, " +
		"a name alone",
	"layTree -> path/filepath.ToSlash": "the lay compares an entry's name with the submodules', " +
		"a name alone",
	"layLink -> os.Readlink": "the lay reads a link's text, to lay it again",
	"layLink -> path/filepath.EvalSymlinks": "the lay resolves a link of the tree, to lay a directory outside it " +
		"that the link names, which go reads through the link",
	"layLink -> path/filepath.Rel":   "the lay places a link's target in the tree or outside it, a name alone",
	"layLink -> path/filepath.IsAbs": "the lay reads whether a link's text is absolute, a name alone",
	"layTruncatedCopy -> path/filepath.EvalSymlinks": "the test's own directory, resolved, so the copy's root is the " +
		"path its readers name",
	"layTruncatedCopy -> github.com/system-inc/cohere/internal/testing/temporary_links.Make": "the lay makes each " +
		"link of the copy, to the copy of what it names, once every tree is laid, through the one door a keyed " +
		"reader may make a link through, which refuses a link leaving the test's temporary root",
	"layTruncatedCopy -> path/filepath.Base": "the copy's root takes the name of cohere's, a name alone",
	"layTruncatedCopy -> " + projectPackagePath + ".IndexEntries": "the tree's index by the one git a check starts " +
		"in it, `ls-files --stage -z`, which the copy's repository is written from",
	"layTruncatedCopy -> github.com/system-inc/cohere/internal/testing/written_repository.Write": "the copy's " +
		"repository, its index the tree's, written without git",
	"removeLaid -> os.Remove": "the copy's own files and directories, each by name, when the test ends",
	"requireLaidSealed -> os.ReadFile": "it reads the copy's Go files, below the test's own directory, never the " +
		"tree's",
	"requireLaidSealed -> path/filepath.EvalSymlinks": "it resolves each link of the copy, to hold it inside the copy",
	"requireLaidSealed -> path/filepath.Rel":          "it names an entry of the copy by its path below it",
	"requireLaidSealed -> path/filepath.ToSlash":      "it reads an entry of the copy's segments, a name alone",
	"requireLaidSealed -> " + copiedPackagePath + ".HeaderSkip": "it reads the span of a Go file of the copy, " +
		"laid truncated or whole",
	"(*sideFiles).held -> os.ReadFile": "a side's one read of each Go file below its own root, whole, which it holds " +
		"for " + goBuildReader + " and " + copyReader + " through Held, the seam a run's loads read through too; the " +
		"copy's side reads the copy's files, laid truncated, so its listers read what they would open, and " +
		"requireHeldAsLaid holds both sides to them",
	"coheresBuildsAt -> os.ReadFile": "it reads CohereSettings.json at the root it is given, and hands os.ReadFile " +
		"to " + buildsReader + " as its reader, which parses each file's header alone; the differential compares " +
		"what both read over the copy",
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
// Before that byte the comments and spaces skipped after the last import are laid as one newline (laidHeader).
const headerTail = "\nimport \"C\"\n"

// laidContents are the names of the files besides Go files whose bytes the copy holds, the kinds load's readers read
// the content of: the module files, the ignore files, cohere's settings, and cgo's sources, by extension. Every other
// file is laid empty, by its name alone, so a reader that came to read one's content reads nothing over the copy and
// is red, never green. They are the kinds the integrate job keys load's tests by (whole_tree_reader.go's judges), so
// the lay opens no file of the tree that key leaves out, as a copy of every file would.
var laidContents = []string{"go.mod", "go.sum", "go.work", "go.work.sum", "CohereSettings.json", ".gitignore", ".c",
	".h", ".s"}

// laidCopy is cohere's tree laid on disk by layTruncatedCopy: every Go file but a testdata directory's truncated to its
// header span, its skipped run collapsed, and headerTail (laidHeader), or whole where the span is the whole file.
type laidCopy struct {
	// base is the test's own directory, its links resolved, which every laid tree is below.
	base string

	// root is the copy of cohere's root, base and the name of cohere's root.
	root string

	// rerooted are each laid tree and the directory of cohere's it stands for: the copy's root for cohere's root, and
	// a linked tree's copy for the directory the link names.
	rerooted [][2]string

	// truncated and keptWhole are the Go files laid truncated and laid whole for a span that is the whole file, each
	// by the path load's readers name it at cohere's root.
	truncated map[string]bool
	keptWhole map[string]bool
}

// laidTree is one tree layTree lays: from, the path load's readers name it by, to, where it is laid, and the
// directory from resolves to.
type laidTree struct {
	from     string
	to       string
	resolved string
}

// Every reader of a Go file of cohere's tree that load's whole tree tests reach (headerReaders) reads the same of it
// from its header span alone as from the whole file, so a key of each file's span holds what load's whole tree tests
// read of it, and an edit past the header, a function's body, leaves them as they were (#11p0bcc). cohere's tree is
// read twice as load's tests read it (readTreeSide): once at its root, and once at a copy laid on disk
// (layTruncatedCopy), where every Go file but testdata's is its header span, the comments and spaces skipped after its
// last import laid as one newline, followed by a tail that imports "C" (headerTail, laidHeader), and each other file
// the readers read is whole. So a key of each span less that run, which build.HeaderKeyed keys by the error of the
// header's parse alone, holds what load's whole tree tests read (#24pasb6). Every value read is the same both times,
// the copy's root read as cohere's: the workspace, the census, each build BuildsFor gives and each file it leaves
// unbuilt, every package directory, the in-process listing, and under every build cohere-go checks it with each
// listing by go/build, the copy and go list, each directory's read, every package directory's among go/build's, and
// what its build context keys and its build list share. Every reader reads the copy from the disk: go list, project's
// builds and go/build's other opens themselves, and the in-process listers through Held, the seam a run's loads hold
// their files through in production too, from each side's one read of its own Go files (sideFiles), which on the copy's
// side is the copy's, as requireHeldAsLaid holds it. So none is served the truncation but as the disk holds it,
// and none can read past it. Counts of what was compared are logged and required, so a differential that compares
// nothing fails.
func TestEveryReaderOfCoheresGoFilesReadsOnlyTheirHeaders(test *testing.T) {
	test.Parallel()
	root := coheresRoot(test)
	laid := layTruncatedCopy(test, root)
	laidTruncated := requireLaidSealed(test, laid)
	test.Logf("%d Go files laid truncated to their headers, %d kept whole: %s", laidTruncated, len(laid.keptWhole),
		strings.Join(sortedKeys(laid.keptWhole), " "))
	// About 10,900 files on cohere's tree, and some 40 kept whole, 21 of them importing "embed": a lay that truncated
	// far fewer laid the wrong tree.
	if laidTruncated < 10000 || len(laid.keptWhole) < 10 {
		test.Fatalf("%d files laid truncated and %d kept whole, too few to be cohere's tree", laidTruncated,
			len(laid.keptWhole))
	}
	var whole *treeSide
	var truncated *treeSide
	// Both sides at once, each a subtest of its own, which this one waits for.
	// Not parallel: the group returns only once both sides are read, which the comparison below reads.
	test.Run("sides", func(test *testing.T) {
		test.Run("whole", func(test *testing.T) {
			test.Parallel()
			whole = readTreeSide(test, root)
		})
		test.Run("truncated", func(test *testing.T) {
			test.Parallel()
			truncated = readTreeSide(test, laid.root)
		})
	})
	if whole == nil || truncated == nil {
		test.Fatal("a side was not read")
	}
	requireHeldAsLaid(test, laid, truncated.files, whole.files)
	laid.reroot(truncated)
	requireSidesAlike(test, laid, truncated, whole)
}

// layTruncatedCopy lays cohere's tree at root below the test's own directory and returns it (laidCopy): every
// directory but a dot directory, every Go file truncated or whole, each file of laidContents' kinds whole, every other
// file empty, each link to the copy of what it names, and the repository written from the tree's index. Every laid
// file is removed by name when the test ends.
func layTruncatedCopy(test *testing.T, root string) *laidCopy {
	test.Helper()
	base, baseError := filepath.EvalSymlinks(test.TempDir())
	if baseError != nil {
		test.Fatal(baseError)
	}
	test.Cleanup(func() { removeLaid(test, base) })
	laid := &laidCopy{base: base, root: filepath.Join(base, filepath.Base(root)), truncated: map[string]bool{},
		keptWhole: map[string]bool{}}
	workspace, workspaceError := project.ReadWorkspace(root)
	if workspaceError != nil {
		test.Fatal(workspaceError)
	}
	trees := []laidTree{{from: root, to: laid.root, resolved: root}}
	var links []laidLink
	// Each directory outside the tree a link of it names is laid in its turn.
	for index := 0; index < len(trees); index++ {
		linkedTrees, treeLinks := layTree(test, laid, root, workspace.Submodules, trees[index])
		trees = append(trees, linkedTrees...)
		links = append(links, treeLinks...)
		laid.rerooted = append(laid.rerooted, [2]string{trees[index].to, trees[index].resolved})
	}
	// Each link once every tree is laid, since temporary_links resolves its target, which must be there.
	for _, each := range links {
		temporary_links.Make(test, each.target, each.link)
	}
	entries, entriesError := project.IndexEntries(root)
	if entriesError != nil {
		test.Fatal(entriesError)
	}
	if writeError := written_repository.Write(laid.root, entries...); writeError != nil {
		test.Fatal(writeError)
	}
	return laid
}

// layTree lays tree, its paths named from cohere's root as load's readers name them, and returns each directory outside
// root that a link of it names, to be laid in its turn, and each link to make once every tree is. A dot directory is
// not laid, as no reader enters one, but a nested repository's `.git`, laid empty, which the census asks after by name;
// nor is the root's own `.git`, which the repository written from the index stands for; nor is a testdata directory
// below a submodule (TypeScript/tsc's 61,000 files), which nothing cohere's workspace builds embeds and go never reads
// as a package, so a reader that came to read one reads nothing over the copy and is red, never green.
func layTree(test *testing.T, laid *laidCopy, root string, submodules []string, tree laidTree) ([]laidTree,
	[]laidLink) {
	test.Helper()
	var linkedTrees []laidTree
	var links []laidLink
	// A tree named through a link is walked through it, so each path is the one its readers name.
	start := tree.from + string(filepath.Separator) + "."
	walkError := filepath.WalkDir(start, func(path string, entry fs.DirEntry, pathError error) error {
		if pathError != nil {
			return pathError
		}
		if path == start {
			return os.MkdirAll(tree.to, 0o755)
		}
		relative, relativeError := filepath.Rel(tree.from, path)
		if relativeError != nil {
			return relativeError
		}
		fromRoot, rootError := filepath.Rel(root, path)
		if rootError != nil {
			return rootError
		}
		target := filepath.Join(tree.to, relative)
		name := entry.Name()
		if path == filepath.Join(root, ".git") {
			return skipEntry(entry)
		}
		if entry.IsDir() {
			inSubmodule := slices.ContainsFunc(submodules, func(submodule string) bool {
				return strings.HasPrefix(filepath.ToSlash(fromRoot)+"/", submodule+"/")
			})
			switch {
			case name == ".git":
				if makeError := os.Mkdir(target, 0o755); makeError != nil {
					return makeError
				}
				return filepath.SkipDir
			case strings.HasPrefix(name, "."), name == "testdata" && inSubmodule:
				return filepath.SkipDir
			}
			return os.Mkdir(target, 0o755)
		}
		if entry.Type()&fs.ModeSymlink != 0 {
			link, linked, linkError := layLink(laid, root, path, target)
			if linked != nil {
				linkedTrees = append(linkedTrees, *linked)
			}
			links = append(links, link)
			return linkError
		}
		if !entry.Type().IsRegular() {
			return nil
		}
		if strings.HasSuffix(name, ".go") {
			contents, readError := os.ReadFile(path)
			if readError != nil {
				return readError
			}
			declaredEnd, end, whole := copiedbuild.HeaderSkip(contents)
			switch {
			// A fixture is read whole, never as a package of the tree.
			case slices.Contains(strings.Split(filepath.ToSlash(fromRoot), "/"), "testdata"):
			case whole:
				laid.keptWhole[path] = true
			default:
				laid.truncated[path] = true
				contents = laidHeader(contents, declaredEnd, end)
			}
			return os.WriteFile(target, contents, 0o644)
		}
		if !slices.ContainsFunc(laidContents, func(kind string) bool {
			return name == kind || strings.HasPrefix(kind, ".") && strings.HasSuffix(name, kind)
		}) {
			return os.WriteFile(target, nil, 0o644)
		}
		contents, readError := os.ReadFile(path)
		if readError != nil {
			return readError
		}
		return os.WriteFile(target, contents, 0o644)
	})
	if walkError != nil {
		test.Fatal(walkError)
	}
	return linkedTrees, links
}

// laidHeader is a Go file not whole laid truncated: its span with the comments and spaces skipped after the last
// import (copiedbuild.HeaderSkip) laid as one newline, which proves no reader of load's tests reads that run but
// through the parse error build.HeaderKeyed keys, and then headerTail. A file with no run left out, one with no
// import among them, is laid to its span as it is, since all of it is keyed.
func laidHeader(contents []byte, declaredEnd int, end int) []byte {
	if declaredEnd == end-1 {
		return slices.Concat(contents[:end], []byte(headerTail))
	}
	return slices.Concat(contents[:declaredEnd], []byte("\n"), contents[end-1:end], []byte(headerTail))
}

// skipEntry is what a walk returns to leave entry out: its directory unwalked, or nothing for a file.
func skipEntry(entry fs.DirEntry) error {
	if entry.IsDir() {
		return filepath.SkipDir
	}
	return nil
}

// laidLink is a link of the copy to make, at link, to target, once every tree is laid.
type laidLink struct {
	target string
	link   string
}

// layLink is the link at path laid as target: to the copy of what it names inside root, and to a copy of a directory
// outside root, which it returns to be laid, and which its readers name through the link, as go names TypeScript/tsc's
// files.
func layLink(laid *laidCopy, root string, path string, target string) (laidLink, *laidTree, error) {
	text, readError := os.Readlink(path)
	if readError != nil {
		return laidLink{}, nil, readError
	}
	resolved, resolveError := filepath.EvalSymlinks(path)
	if resolveError != nil {
		return laidLink{}, nil, resolveError
	}
	withinRoot, withinError := filepath.Rel(root, resolved)
	if withinError != nil {
		return laidLink{}, nil, withinError
	}
	if withinRoot != ".." && !strings.HasPrefix(withinRoot, ".."+string(filepath.Separator)) {
		// A relative link lays as written; an absolute one to the copy of what it names.
		laidText := text
		if filepath.IsAbs(text) {
			laidText = filepath.Join(laid.root, withinRoot)
		}
		return laidLink{target: laidText, link: target}, nil, nil
	}
	linked, linkedError := filepath.Rel(root, path)
	if linkedError != nil {
		return laidLink{}, nil, linkedError
	}
	copied := filepath.Join(laid.base, "linked", linked)
	return laidLink{target: copied, link: target}, &laidTree{from: path, to: copied, resolved: resolved}, nil
}

// removeLaid removes every file and link below base by name, and then each directory, the deepest first.
func removeLaid(test *testing.T, base string) {
	var directories []string
	walkError := filepath.WalkDir(base, func(path string, entry fs.DirEntry, pathError error) error {
		if pathError != nil {
			return pathError
		}
		if entry.IsDir() {
			directories = append(directories, path)
			return nil
		}
		return os.Remove(path)
	})
	if walkError != nil {
		test.Error(walkError)
		return
	}
	slices.Reverse(directories)
	for _, directory := range directories {
		if removeError := os.Remove(directory); removeError != nil {
			test.Error(removeError)
		}
	}
}

// requireLaidSealed fails unless the copy holds no Go file whole past its span but testdata's, nor one laid truncated
// longer than laidHeader lays it, its span with at most one newline after the last import, and no link resolving
// outside it, so every reader over the copy reads only headers, and returns how many Go files the copy holds
// truncated, counted from the copy itself.
func requireLaidSealed(test *testing.T, laid *laidCopy) int {
	test.Helper()
	truncated := 0
	walkError := filepath.WalkDir(laid.base, func(path string, entry fs.DirEntry, pathError error) error {
		if pathError != nil {
			return pathError
		}
		relative, relativeError := filepath.Rel(laid.base, path)
		if relativeError != nil {
			return relativeError
		}
		if entry.Type()&fs.ModeSymlink != 0 {
			resolved, resolveError := filepath.EvalSymlinks(path)
			if resolveError != nil {
				return resolveError
			}
			if !strings.HasPrefix(resolved, laid.base+string(filepath.Separator)) {
				test.Errorf("the copy's link %s resolves to %s, outside the copy, whose files are read whole", relative,
					resolved)
			}
			return nil
		}
		if entry.IsDir() || !strings.HasSuffix(path, ".go") ||
			slices.Contains(strings.Split(filepath.ToSlash(relative), "/"), "testdata") {
			return nil
		}
		contents, readError := os.ReadFile(path)
		if readError != nil {
			return readError
		}
		if bytes.HasSuffix(contents, []byte(headerTail)) {
			// The laid header ends on the byte that ends its imports, with one newline at most skipped before it.
			header := contents[:len(contents)-len(headerTail)]
			if declaredEnd, end, whole := copiedbuild.HeaderSkip(header); whole || end != len(header) ||
				end-1-declaredEnd > 1 {
				test.Errorf("the copy's %s is laid truncated past its header, its span ending at byte %d of %d, whole "+
					"%t, with %d bytes skipped after its imports", relative, end, len(header), whole, end-1-declaredEnd)
			}
			truncated++
			return nil
		}
		if _, end, whole := copiedbuild.HeaderSkip(contents); !whole {
			test.Errorf("the copy's %s is laid whole past its header span, which ends at byte %d of %d", relative, end,
				len(contents))
		}
		return nil
	})
	if walkError != nil {
		test.Fatal(walkError)
	}
	return truncated
}

// treeSide is what load's whole tree tests read of a root, cohere's or the laid copy's (readTreeSide).
type treeSide struct {
	read coheresRead

	// directories are every package directory of the workspace's modules and of the modules it uses in a submodule,
	// as go's walk finds them (packageDirectories), each of which every build's go/build lister reads.
	directories []string

	// files is the side's one read of its Go files, which every in-process lister of the side reads through.
	files *sideFiles

	// hostListed is listInProcess's listing under the host's build.
	hostListed *listing

	builds []sideBuild
}

// sideBuild is what one build reads of a root.
type sideBuild struct {
	// goBuild, copied and goList are the listing through go/build, through the copy with the run's shared reads, and
	// by go list; goBuildReads and copyReads are every directory the two in-process listers read, every package
	// directory among go/build's.
	goBuild      *listing
	copied       *listing
	goList       *listing
	goBuildReads map[string]importedDirectory
	copyReads    map[string]importedDirectory

	// contextPredicted is whether the key predicted from the host's go env is the build's own, and modulesShared
	// whether it shares the host's build list.
	contextPredicted bool
	modulesShared    bool
}

// importedDirectory is one directory's read: the Package, and the error by its type and text.
type importedDirectory struct {
	Built *build.Package
	Error string
}

// readTreeSide reads root, cohere's or the laid copy's, as load's whole tree tests read cohere's: its workspace,
// census and builds (coheresBuildsAt), every package directory, the in-process listing under the host's build, and
// under every build, the host's first, each listing and directory read by go/build, every package directory's among
// them, the copy and go list, with what its build context keys and its build list share. Each in-process lister reads
// root's Go files through the side's one read of them (sideFiles). It reads root alone, never cohere's root, which the
// guard holds it to, so what its closure calls is compared over the copy.
func readTreeSide(test *testing.T, root string) *treeSide {
	test.Helper()
	side := &treeSide{read: coheresBuildsAt(test, root), files: &sideFiles{root: root, files: map[string]*sideFile{}}}
	workspace := side.read.workspace
	for _, module := range workspace.Modules {
		side.directories = append(side.directories, packageDirectoriesOf(test, root, module.Directory)...)
	}
	for _, directory := range workspace.InSubmodule {
		side.directories = append(side.directories, packageDirectoriesOf(test, root, directory)...)
	}
	slices.Sort(side.directories)
	side.directories = slices.Compact(side.directories)
	// The copy's reads are shared across every build of one side, as a run shares them, and never across the sides.
	shared := NewSharedReads()
	if shared.headers == nil {
		test.Fatalf("the shared reads share no header, so the copy of go/build is not read: %s",
			shared.HeadersUnshared())
	}
	host := goEnvironmentOf(test, root, slices.Concat(workspace.Environment(), noGoEnvironmentFile))
	side.builds = make([]sideBuild, len(side.read.builds))
	// Each build reads as a parallel subtest of its own, its three listings one after another, so the test starts no
	// goroutine itself and stays off load's -race list (TestEveryNarrowedRaceRunKeepsItsPackagesConcurrency), whose
	// run over every build of the whole tree would cost minutes there.
	// Not parallel: the group returns only once every build has read, which the directory reads below and the
	// comparison read.
	test.Run("builds", func(test *testing.T) {
		for index, each := range side.read.builds {
			test.Run(each.String(), func(test *testing.T) {
				test.Parallel()
				readSideBuild(test, side, root, workspace, host, shared, index, each)
			})
		}
	})
	if test.Failed() {
		test.FailNow()
	}
	hostEnvironment := goEnvironmentOf(test, root, append(workspace.Environment(),
		side.read.builds[0].Environment()...))
	hostListed, doubt := listInProcess(hostEnvironment, workspace.Patterns(), side.files.held, nil, nil, nil)
	if doubt != "" {
		test.Fatalf("%s: listInProcess doubted: %s", side.read.builds[0].String(), doubt)
	}
	side.hostListed = hostListed
	// go/build's ImportDir of each package directory under the host's build is not read again here: the host build's
	// go/build lister read every one of them by go/build's ImportDir with mode 0 (inProcessLister.readDirectory) under
	// the same build context, so its reads, which requireSidesAlike compares, are those, and a loop here doubled them.
	return side
}

// readSideBuild reads one build of side, index of its builds, into side.builds[index]: its context keys and build
// list against host's, and its listing by go/build, every directory go/build reads, the copy with shared, and go
// list, one after another, every directory go/build reads included, in a plain loop so the test starts no goroutine
// itself. Both in-process listers read the side's Go files through its one read of them (sideFiles).
//
// Mutates: side gains its build at index, each build writing its own index
func readSideBuild(
	test *testing.T,
	side *treeSide,
	root string,
	workspace project.Workspace,
	host *GoEnvironment,
	shared *SharedReads,
	index int,
	each project.Build,
) {
	test.Helper()
	built := &side.builds[index]
	keyed := goEnvironmentOf(test, root, slices.Concat(workspace.Environment(), noGoEnvironmentFile,
		each.Environment()))
	predicted, predictedKeeps := predictedContextKey(host, keyed.environment)
	own, ownKeeps := ownContextKey(keyed)
	built.contextPredicted = predictedKeeps && ownKeeps && predicted == own
	built.modulesShared = modulesSharedWith(keyed, host, false)
	goEnvironment := goEnvironmentOf(test, root, append(workspace.Environment(), each.Environment()...))
	goBuildLister, doubt := newInProcessLister(goEnvironment, side.files.held, nil, nil)
	if doubt != "" {
		test.Fatalf("%s: no go/build lister: %s", each.String(), doubt)
	}
	copyLister, doubt := newInProcessLister(goEnvironment, side.files.held, shared, nil)
	if doubt != "" {
		test.Fatalf("%s: no copy lister: %s", each.String(), doubt)
	}
	var goBuildDoubt string
	var copyDoubt string
	var goListError error
	built.goBuild, goBuildDoubt = goBuildLister.list(workspace.Patterns())
	for _, directory := range side.directories {
		goBuildLister.readDirectory(directory)
	}
	built.copied, copyDoubt = copyLister.list(workspace.Patterns())
	built.goList, goListError = listWithGoList(goEnvironment.guard, root, goEnvironment.fullEnvironment,
		workspace.Patterns(), nil)
	if goBuildDoubt != "" || copyDoubt != "" || goListError != nil {
		test.Fatalf("%s: go/build doubted %q, the copy %q, go list failed %v", each.String(), goBuildDoubt,
			copyDoubt, goListError)
	}
	built.goBuildReads = importedOf(goBuildLister.reads)
	built.copyReads = importedOf(copyLister.reads)
}

// requireHeldAsLaid fails unless every Go file the copy laid truncated that both sides held was held by the copy's
// side as the copy lays it, ending in headerTail, and by the tree's side as the tree holds it, never the same bytes,
// and unless thousands were, so the listers each side serves through Held read that side's own disk: a hold keyed by
// anything but the side's own path, serving one side's file in the other's place, reads alike on both sides and hides
// a reader past the header.
func requireHeldAsLaid(test *testing.T, laid *laidCopy, truncated *sideFiles, whole *sideFiles) {
	test.Helper()
	heldTruncated := 0
	for file, truncatedRead := range truncated.files {
		treeFile := laid.rerootPath(file)
		wholeRead := whole.files[treeFile]
		if !laid.truncated[treeFile] || !truncatedRead.isRead || wholeRead == nil || !wholeRead.isRead {
			continue
		}
		heldTruncated++
		if !bytes.HasSuffix(truncatedRead.contents, []byte(headerTail)) ||
			bytes.Equal(truncatedRead.contents, wholeRead.contents) {
			test.Errorf("%s is held with %d bytes over the copy and %d over the tree, not as each side lays it",
				treeFile, len(truncatedRead.contents), len(wholeRead.contents))
		}
	}
	test.Logf("both sides held %d Go files the copy laid truncated", heldTruncated)
	// About 10,600 of the files the copy lays truncated are in the packages the listers read.
	if heldTruncated < 5000 {
		test.Errorf("both sides held %d Go files the copy laid truncated, too few to prove the listers read them",
			heldTruncated)
	}
}

// packageDirectoriesOf is every package directory of the module at directory below root, slash separated, as go's
// walk finds them, and fails unless it walked all of it.
func packageDirectoriesOf(test *testing.T, root string, directory string) []string {
	test.Helper()
	walked, whole := packageDirectories(filepath.Join(root, filepath.FromSlash(directory)))
	if !whole {
		test.Fatalf("%s was not walked whole", directory)
	}
	return walked
}

// importedOf is each directory of reads by its read.
func importedOf(reads map[string]*directoryRead) map[string]importedDirectory {
	imported := make(map[string]importedDirectory, len(reads))
	for directory, read := range reads {
		imported[directory] = importedDirectory{Built: read.built,
			Error: fmt.Sprintf("%T %v", read.importError, read.importError)}
	}
	return imported
}

// reroot names every path side read below a laid tree by the directory of cohere's it stands for, on a path's
// boundary, so the copy's side reads as cohere's. A path outside every laid tree, the toolchain's or the module
// cache's, is the same on both sides and left as it is.
func (laid *laidCopy) reroot(side *treeSide) {
	for _, value := range []any{&side.read.workspace, &side.read.census, &side.read.builds, &side.read.unbuilt,
		&side.directories} {
		laid.rerootValue(reflect.ValueOf(value).Elem())
	}
	laid.rerootListing(side.hostListed)
	for index := range side.builds {
		each := &side.builds[index]
		for _, listed := range []*listing{each.goBuild, each.copied, each.goList} {
			laid.rerootListing(listed)
		}
		laid.rerootValue(reflect.ValueOf(&each.goBuildReads).Elem())
		laid.rerootValue(reflect.ValueOf(&each.copyReads).Elem())
	}
}

// rerootListing reroots each package of listed, whose fields are its own (rerootValue).
func (laid *laidCopy) rerootListing(listed *listing) {
	for _, listedPackage := range listed.packages {
		laid.rerootValue(reflect.ValueOf(listedPackage).Elem())
	}
}

// rerootValue reroots every string value holds, through pointers, structs, slices and maps, a map's keys among them,
// setting only a string that moves, so a value both sides share, the standard library's, is never written.
func (laid *laidCopy) rerootValue(value reflect.Value) {
	switch value.Kind() {
	case reflect.String:
		if rerooted := laid.rerootPath(value.String()); rerooted != value.String() && value.CanSet() {
			value.SetString(rerooted)
		}
	case reflect.Pointer, reflect.Interface:
		if !value.IsNil() {
			laid.rerootValue(value.Elem())
		}
	case reflect.Struct:
		for index := range value.NumField() {
			if value.Type().Field(index).IsExported() {
				laid.rerootValue(value.Field(index))
			}
		}
	case reflect.Slice, reflect.Array:
		for index := range value.Len() {
			laid.rerootValue(value.Index(index))
		}
	case reflect.Map:
		if value.IsNil() || !value.CanSet() {
			return
		}
		rerooted := reflect.MakeMapWithSize(value.Type(), value.Len())
		moved := false
		iterator := value.MapRange()
		for iterator.Next() {
			key := reflect.New(value.Type().Key()).Elem()
			key.Set(iterator.Key())
			laid.rerootValue(key)
			element := reflect.New(value.Type().Elem()).Elem()
			element.Set(iterator.Value())
			laid.rerootValue(element)
			moved = moved || !reflect.DeepEqual(key.Interface(), iterator.Key().Interface()) ||
				!reflect.DeepEqual(element.Interface(), iterator.Value().Interface())
			rerooted.SetMapIndex(key, element)
		}
		// A map no path of which moved is left the one it was, so one both sides share is never written.
		if moved {
			value.Set(rerooted)
		}
	}
}

// rerootPath is text, a path or text naming paths, with each laid tree named by the directory of cohere's it stands
// for, wherever the tree's path ends at a path's boundary.
func (laid *laidCopy) rerootPath(text string) string {
	rerootedText := text
	for _, each := range laid.rerooted {
		if !strings.Contains(rerootedText, each[0]) {
			continue
		}
		var rerooted strings.Builder
		rest := rerootedText
		for {
			index := strings.Index(rest, each[0])
			if index < 0 {
				break
			}
			after := rest[index+len(each[0]):]
			rerooted.WriteString(rest[:index])
			if after == "" || !isNameByte(after[0]) {
				rerooted.WriteString(each[1])
			} else {
				rerooted.WriteString(each[0])
			}
			rest = after
		}
		rerooted.WriteString(rest)
		rerootedText = rerooted.String()
	}
	return rerootedText
}

// isNameByte reports whether character continues a path's name, so a laid tree's path followed by it names another.
func isNameByte(character byte) bool {
	return character == '.' || character == '_' || character == '-' || character >= '0' && character <= '9' ||
		character >= 'a' && character <= 'z' || character >= 'A' && character <= 'Z'
}

// requireSidesAlike fails unless the copy's side, rerooted, read every value the tree's side did, naming the reader,
// the build and what differs, and unless enough of the tree was compared to prove anything.
func requireSidesAlike(test *testing.T, laid *laidCopy, truncated *treeSide, whole *treeSide) {
	test.Helper()
	if !reflect.DeepEqual(truncated.read.workspace, whole.read.workspace) {
		test.Errorf("project.ReadWorkspace reads %+v over the copy and %+v over the tree", truncated.read.workspace,
			whole.read.workspace)
	}
	if !reflect.DeepEqual(truncated.read.census, whole.read.census) {
		test.Errorf("project.TakeCensus reads %d files, %d ours and %d excluded over the copy and %d, %d and %d over "+
			"the tree", len(truncated.read.census.Files), len(truncated.read.census.Ours),
			len(truncated.read.census.Excluded), len(whole.read.census.Files), len(whole.read.census.Ours),
			len(whole.read.census.Excluded))
	}
	if !reflect.DeepEqual(truncated.read.builds, whole.read.builds) {
		test.Fatalf("%s gives builds %v over the copy and %v over the tree", buildsReader, truncated.read.builds,
			whole.read.builds)
	}
	if !reflect.DeepEqual(truncated.read.unbuilt, whole.read.unbuilt) {
		test.Errorf("%s leaves %v unbuilt over the copy and %v over the tree", buildsReader, truncated.read.unbuilt,
			whole.read.unbuilt)
	}
	if !slices.Equal(truncated.directories, whole.directories) {
		test.Errorf("packageDirectories walks %d directories over the copy and %d over the tree",
			len(truncated.directories), len(whole.directories))
	}
	host := whole.read.builds[0]
	root := whole.read.workspace.Root
	requireListingsAlike(test, "listInProcess", host, truncated.hostListed, whole.hostListed)
	copyFilesInAll := 0
	for index, each := range whole.read.builds {
		truncatedBuild, wholeBuild := truncated.builds[index], whole.builds[index]
		requireListingsAlike(test, goBuildReader, each, truncatedBuild.goBuild, wholeBuild.goBuild)
		requireListingsAlike(test, copyReader, each, truncatedBuild.copied, wholeBuild.copied)
		requireListingsAlike(test, goListReader, each, truncatedBuild.goList, wholeBuild.goList)
		requireReadsAlike(test, goBuildReader, each, root, laid.base, truncatedBuild.goBuildReads,
			wholeBuild.goBuildReads)
		requireReadsAlike(test, copyReader, each, root, laid.base, truncatedBuild.copyReads, wholeBuild.copyReads)
		if truncatedBuild.contextPredicted != wholeBuild.contextPredicted ||
			truncatedBuild.modulesShared != wholeBuild.modulesShared {
			test.Errorf("%s: over the copy its build context key is predicted %t and its build list shared %t, over "+
				"the tree %t and %t", each, truncatedBuild.contextPredicted, truncatedBuild.modulesShared,
				wholeBuild.contextPredicted, wholeBuild.modulesShared)
		}
		goBuildPackages, goBuildFiles := treeReads(root, laid, truncatedBuild.goBuildReads)
		copyPackages, copyFiles := treeReads(root, laid, truncatedBuild.copyReads)
		copyFilesInAll += copyFiles
		goListPackages := treePackages(root, truncatedBuild.goList)
		test.Logf("%s: go/build read %d tree packages and %d truncated files, the copy %d and %d, go list %d tree "+
			"packages", each, goBuildPackages, goBuildFiles, copyPackages, copyFiles, goListPackages)
		// Each reader reads about 600 of cohere's packages under every build, and go/build every package directory's
		// truncated files. The copy may take a later build's reads from an earlier one's, so it is counted in all.
		if goBuildPackages < 500 || copyPackages < 500 || goListPackages < 500 || goBuildFiles < 5000 {
			test.Errorf("%s: too little was compared to prove anything", each)
		}
	}
	if copyFilesInAll < 5000 {
		test.Errorf("%s read %d truncated files in all builds, too few to prove anything", copyReader, copyFilesInAll)
	}
	// About 740 package directories: cohere's modules' and TypeScript/tsc's.
	if len(whole.directories) < 600 {
		test.Errorf("%d package directories walked, too few to be cohere's tree", len(whole.directories))
	}
	// go/build's ImportDir of every package directory under the host's build is compared as the host build's go/build
	// lister read it (readTreeSide).
	for _, directory := range whole.directories {
		if _, isRead := whole.builds[0].goBuildReads[directory]; !isRead {
			test.Errorf("%s: the package directory %s was not read by go/build", host, directory)
		}
	}
}

// requireReadsAlike fails unless reader's reads of every directory of the tree, below root, are the same over the copy,
// rerooted, as over the tree, naming reader, the build, the directory and the field. A directory still below laidBase
// is one no directory of the tree stands for. The toolchain's directories are left out: both sides read the same
// files there, and which of them a lister read turns on how far its prefetch of the standard library got.
func requireReadsAlike(
	test *testing.T,
	reader string,
	each project.Build,
	root string,
	laidBase string,
	truncated map[string]importedDirectory,
	whole map[string]importedDirectory,
) {
	test.Helper()
	if !slices.Contains(headerReaders, reader) {
		test.Fatalf("%s is compared but not among headerReaders, which the guard of load's tests reads", reader)
	}
	for directory, truncatedRead := range truncated {
		if strings.HasPrefix(directory, laidBase) {
			test.Errorf("%s, %s: %s is a directory of the copy no tree directory stands for", reader, each, directory)
			continue
		}
		if !belowRoot(root, directory) {
			continue
		}
		wholeRead, isRead := whole[directory]
		if !isRead {
			test.Errorf("%s, %s: %s is read over the copy and not over the tree", reader, each, directory)
			continue
		}
		if differences := packageDifferences(truncatedRead.Built, wholeRead.Built); differences != "" {
			test.Errorf("%s, %s: %s reads differently truncated: %s", reader, each, directory, differences)
		}
		if truncatedRead.Error != wholeRead.Error {
			test.Errorf("%s, %s: %s reads with %s truncated and %s whole", reader, each, directory,
				truncatedRead.Error, wholeRead.Error)
		}
	}
	for directory := range whole {
		if _, isRead := truncated[directory]; belowRoot(root, directory) && !isRead {
			test.Errorf("%s, %s: %s is read over the tree and not over the copy", reader, each, directory)
		}
	}
}

// requireListingsAlike fails unless truncated is whole, package for package in order, with the same roots and the same
// packages only tests import, naming reader and the build.
func requireListingsAlike(test *testing.T, reader string, each project.Build, truncated *listing, whole *listing) {
	test.Helper()
	if differences := listingDifferences(truncated, whole); differences != "" {
		test.Errorf("%s, %s: the listing over the copy differs from the tree's (theirs is go list's):\n%s",
			reader, each, differences)
	}
	if !reflect.DeepEqual(truncated.roots, whole.roots) || !reflect.DeepEqual(truncated.testOnly, whole.testOnly) {
		test.Errorf("%s, %s: roots %v and test-only %v over the copy, %v and %v over the tree", reader, each,
			sortedKeys(truncated.roots), sortedKeys(truncated.testOnly), sortedKeys(whole.roots),
			sortedKeys(whole.testOnly))
	}
}

// treeReads are how many directories of reads below root hold a package, and how many of their Go files the copy
// laid truncated.
func treeReads(root string, laid *laidCopy, reads map[string]importedDirectory) (int, int) {
	packages, files := 0, 0
	for directory, read := range reads {
		if !belowRoot(root, directory) || read.Built == nil || read.Built.Name == "" {
			continue
		}
		packages++
		for _, name := range slices.Concat(read.Built.GoFiles, read.Built.CgoFiles, read.Built.IgnoredGoFiles,
			read.Built.TestGoFiles, read.Built.XTestGoFiles) {
			if laid.truncated[filepath.Join(directory, name)] {
				files++
			}
		}
	}
	return packages, files
}

// treePackages are how many packages of listed are below root.
func treePackages(root string, listed *listing) int {
	count := 0
	for _, listedPackage := range listed.packages {
		if belowRoot(root, listedPackage.Directory) {
			count++
		}
	}
	return count
}

// belowRoot reports whether path is root or below it.
func belowRoot(root string, path string) bool {
	return path == root || strings.HasPrefix(path, root+string(filepath.Separator))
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
