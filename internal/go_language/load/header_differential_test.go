package load

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"go/build"
	"hash"
	"io/fs"
	"os"
	"path/filepath"
	"reflect"
	"runtime"
	"slices"
	"strconv"
	"strings"
	"testing"
	"time"

	copiedbuild "github.com/system-inc/cohere/internal/go_language/load/build"
	"github.com/system-inc/cohere/internal/go_language/package_walk"
	"github.com/system-inc/cohere/internal/go_language/project"
	"github.com/system-inc/cohere/internal/testing/temporary_links"
	"github.com/system-inc/cohere/internal/testing/verdict_store"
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
// over cohere's tree and over a copy of it written on disk, every Go file truncated to its header, so each reads the
// truncation from the disk as it reads the tree. A test that reaches a tree Go file through any other function reads
// what the differential never held to the header (#11p0bcc). The comments and spaces skipped after a file's last
// import are cut to one newline, so a reader of that run reads differently over the copy (#24pasb6).
var headerReaders = []string{goBuildReader, copyReader, buildsReader, goListReader, positionReader,
	importDirectoryReader}

// The import paths treeCallees and treePairs name functions of.
const (
	loadPackagePath        = "github.com/system-inc/cohere/internal/go_language/load"
	copiedPackagePath      = "github.com/system-inc/cohere/internal/go_language/load/build"
	projectPackagePath     = "github.com/system-inc/cohere/internal/go_language/project"
	packageWalkPackagePath = "github.com/system-inc/cohere/internal/go_language/package_walk"
)

// treeCallees are the functions outside load's test files that a function of them reaching cohere's tree may call or
// take as a value though the header differential does not run them over its copy, by types.Func's full name, each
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
	"os.WriteFile":               "no Go file: it writes a fixture or the differential's copy",
	"os.MkdirAll":                "no Go file: it makes a fixture's directory or a copied tree's root",
	"path/filepath.Dir":          "no Go file: it trims a name",
	"(io/fs.DirEntry).IsDir":     "no Go file: it reads a walked entry's type",
	"(io/fs.DirEntry).Name":      "no Go file: it reads a walked entry's name",
	"(io/fs.DirEntry).Type":      "no Go file: it reads a walked entry's type",
	"(io/fs.FileMode).IsRegular": "no Go file: it reads a mode",
	"path/filepath.ToSlash":      "no Go file: it rewrites a name",
	"path.Dir":                   "no Go file: it trims a slash name",
	"github.com/system-inc/cohere/internal/testing/verdict_store.CoveredFrom": "no Go file: it digests bytes it is " +
		"handed",
	"runtime.Version": "no Go file: it reads the toolchain this binary was built with",
	// Compared while the differential listed the whole workspace; it lists the batch's directories now (readSideBuild).
	"(" + projectPackagePath + ".Workspace).Patterns": "no Go file: it spells each owned module's pattern from the " +
		"workspace it is handed",
	"(" + projectPackagePath + ".Workspace).ModuleDirectories": "no Go file: it lists each module's directory from " +
		"the workspace it is handed",
	"(*" + loadPackagePath + ".GoEnvironment).value": "no Go file: it reads an answer of go env",
	"github.com/system-inc/cohere/internal/testing/verdict_store.Judge": "no Go file: it reads and writes only its " +
		"store, outside the tree, and the test binary itself, and judges through the judge it is handed, which the " +
		"guard reads as the test files' own",
	loadPackagePath + ".writeParts": "no Go file: it hashes the parts it is handed",
	packageWalkPackagePath + ".MembershipLines": "no Go file: it reads a go.work, go.mod, go.sum, go.work.sum or " +
		"Cohere.jsonc whole for the verdict store's context, files the integrate job keys load's tests by content, " +
		"and walks the tree's directories by name and type for its go.mod files",
	"crypto/sha256.New":           "no Go file: it makes a hash",
	"crypto/sha256.Sum256":        "no Go file: it hashes the bytes it is handed",
	"(hash.Hash).Sum":             "no Go file: it reads a hash's sum",
	"encoding/hex.EncodeToString": "no Go file: it encodes the bytes it is handed",
	// The differential runs it over the copy through load's own code rather than calling it itself, so the guard sees
	// no call of it there.
	importDirectoryReader: "go/build's read of a directory with mode 0, which the differential runs over the copy as " +
		goBuildReader + "'s read of each directory (inProcessLister.readDirectory), every batch directory's under " +
		"every build",
}

// treePairs are each function of load's test files that reaches cohere's tree and calls a function outside them no
// other may, `caller -> callee`, with why (TestEveryLoadTestReachesCoheresTreeOnlyThroughHeaderReaders).
var treePairs = map[string]string{
	"copyTree -> os.ReadFile": "the header differential's copy: every Go file and every file of copiedContents' " +
		"kinds is read whole, to digest each Go file, covering it in the verdict store or holding it to its cover, " +
		"to digest each such file into its directory's key (recordCopied), to cut a batch file at its span and copy " +
		"the rest as it is; a reader past the span reads the tail over the copy, which is red where the two read " +
		"differently (the guard's doc says where they may not)",
	"copyTree -> " + copiedPackagePath + ".HeaderSkip": "it cuts each Go file of the batch at the span go/build " +
		"reads, the run skipped after its imports written as one newline",
	"copyTree -> os.Mkdir": "it makes a directory of the copy",
	"copyTree -> path/filepath.Rel": "it names an entry by its path below the tree it copies, " +
		"a name alone",
	"copyTree -> path/filepath.ToSlash": "it compares an entry's name with the submodules', " +
		"a name alone",
	"coheresRoot -> github.com/system-inc/cohere/internal/testing/tree_gate.SkipUnlessOpen": "it reads " +
		"tree_tests.Gate, which opens load's tree tests (#unexpl1, #y9x94tc), and skips the test unless it is 1, " +
		"reading no file",
	"copyLink -> os.Readlink": "it reads a link's text, to copy it again",
	"copyLink -> path/filepath.EvalSymlinks": "it resolves a link of the tree, to copy a directory outside it " +
		"that the link names, which go reads through the link",
	"copyLink -> path/filepath.Rel":   "it places a link's target in the tree or outside it, a name alone",
	"copyLink -> path/filepath.IsAbs": "it reads whether a link's text is absolute, a name alone",
	"copyTruncated -> path/filepath.EvalSymlinks": "the test's own directory, resolved, so the copy's root is the " +
		"path its readers name",
	"copyTruncated -> github.com/system-inc/cohere/internal/testing/temporary_links.Make": "it makes each " +
		"link of the copy, to the copy of what it names, once every tree is copied, with the one function a keyed " +
		"reader may make a link with, which refuses a link leaving the test's temporary root",
	"copyTruncated -> path/filepath.Base": "the copy's root takes the name of cohere's, a name alone",
	"copyTruncated -> " + projectPackagePath + ".IndexEntries": "the tree's index by the one git a check starts " +
		"in it, `ls-files --stage -z`, which the copy's repository is written from",
	"copyTruncated -> github.com/system-inc/cohere/internal/testing/written_repository.Write": "the copy's " +
		"repository, its index the tree's, written without git",
	"removeCopy -> os.Remove": "the copy's own files and directories, each by name, when the test ends",
	"requireCopySealed -> os.ReadFile": "it reads the copy's Go files, below the test's own directory, never the " +
		"tree's, each held to its cut or to the digest the tree's bytes were covered with",
	"requireCopySealed -> path/filepath.EvalSymlinks": "it resolves each link of the copy, to hold it inside the copy",
	"requireCopySealed -> path/filepath.Rel":          "it names an entry of the copy by its path below it",
	"requireCopySealed -> path/filepath.ToSlash":      "it reads an entry of the copy's segments, a name alone",
	"requireCopySealed -> " + copiedPackagePath + ".HeaderSkip": "it reads the span of a Go file of the copy, " +
		"copied truncated or whole",
	"directoryDigest -> os.ReadDir": "the verdict store's digest of a directory reads its entries by name and type, " +
		"as go/build matches its files by name",
	"directoryDigest -> os.ReadFile": "the verdict store's digest of a directory reads each Go file whole only to " +
		"cut its keyed header, as steward's key does, and each file of copiedContents' other kinds whole, as the " +
		"key holds them by content; what it reads moves only whether the store judges the directory again, never a " +
		"verdict",
	"directoryDigest -> " + copiedPackagePath + ".HeaderKeyed": "the verdict store's digest holds each Go file by " +
		"the bytes steward's key holds of it",
	"directoryDigest -> path/filepath.Rel": "it names an entry by its path below cohere's root, so the settings are " +
		"held whole at the root alone (copiedWhole), a name alone",
	"copiedWhole -> path.Base": "it names a file by the last part of its path below cohere's root, a name alone",
	"(*sideFiles).held -> os.ReadFile": "a side's one read of each Go file below its own root, whole, which it holds " +
		"for " + goBuildReader + " and " + copyReader + " through Held, the seam a run's loads read through too; the " +
		"copy's side reads the copy's files, the batch's copied truncated, so its listers read what they would open, " +
		"and requireHeldAsCopied holds both sides to them",
	"coheresBuildsAt -> os.ReadFile": "it hands os.ReadFile to " + buildsReader + " as its reader, which " +
		"parses each file's header alone; the differential compares what both read over the copy",
}

// treeAbsolutes are the functions of load's test files but coheresRoot that may make a relative path absolute, each
// with why (TestEveryLoadTestReachesCoheresTreeOnlyThroughHeaderReaders).
var treeAbsolutes = map[string]string{
	"TestOnlyTheSameAnswerAndPatternsTakeTheEarlyListing": "its own temporary directory's vendored workspace",
	"TestAFailedEarlyListingIsNeverTaken":                 "its own temporary directory's vendored workspace",
}

// headerTail is what follows each truncated file's header span in place of its body: an import of "C", which every
// reader of a Go file records as cgo. A reader stops at the span's last byte, the first of the first declaration, so
// it never reaches the tail; a span one byte short ends before that byte, and the reader reads the tail's import as
// the file's. A truncation with no tail would read alike there, since readGoInfo drops that byte from the header.
// Before that byte the comments and spaces skipped after the last import are cut to one newline (copiedHeader).
const headerTail = "\nimport \"C\"\n"

// copiedContents are the names of the files besides Go files whose bytes the copy holds, the kinds load's readers read
// the content of: the module files, the ignore files, cohere's settings, and by extension every kind go/build reads a
// `//go:build` line of (copiedbuild.BuildLineExtensions), cgo's sources and assembly among them, so a build line moved
// in an `.S` file is held as one in an `.s` file is. A name led by a slash is held at the root alone, as an ignore
// file anchors one: the settings, since the census reads the Cohere.jsonc at the root or above it and never one below,
// so one deeper is a fixture's. Every other file is copied empty, by its name alone, so a reader that came to read
// one's content reads nothing over the copy and is red, never green. They are the kinds the integrate job keys load's
// tests by (whole_tree_readers.Reader's Judges for the names, the settings at the root alone, JudgesBuildLineKinds
// for the extensions, from the same list), so copying opens no file of the tree that key leaves out, as a full copy
// would.
var copiedContents = slices.Concat([]string{"go.mod", "go.sum", "go.work", "go.work.sum", "/Cohere.jsonc",
	".gitignore"}, copiedbuild.BuildLineExtensions)

// headerDifferentialReader is the header differential's name in the verdict store.
const headerDifferentialReader = "load/header-differential"

// truncatedCopy is cohere's tree copied to disk by copyTruncated: every Go file of the batch truncated to its header
// span, its skipped run collapsed, and headerTail (copiedHeader), or whole where the span is the whole file, and every
// other Go file whole.
type truncatedCopy struct {
	// base is the test's own directory, its links resolved, which every copied tree is below.
	base string

	// root is the copy of cohere's root, base and the name of cohere's root.
	root string

	// rerooted are each copied tree and the directory of cohere's it stands for: the copy's root for cohere's root, and
	// a linked tree's copy for the directory the link names.
	rerooted [][2]string

	// cut are the Go files of the batch the copy truncates, and covered the digest of each Go file's whole bytes when
	// it was covered, which every Go file the copy reads is held to, each by the path load's readers name it at
	// cohere's root. dry walks the trees as the copy would, reading and digesting each Go file and writing nothing, to
	// cover them (coveredGoFiles), and records in entries every entry it would copy, by the directory load's readers
	// name it in (recordCopied), to key each directory by.
	cut     map[string]bool
	covered map[string]string
	dry     bool
	entries map[string]hash.Hash

	// truncated and keptWhole are the batch's Go files copied truncated and copied whole for a span that is the whole
	// file, each by the path load's readers name it at cohere's root.
	truncated map[string]bool
	keptWhole map[string]bool

	// digests are the digest of each Go file the copy read, by the path load's readers name it, copiedAt that path by
	// where the copy wrote it, and moved each file whose bytes were not what was covered.
	digests  map[string]string
	copiedAt map[string]string
	moved    []string
}

// copiedTree is one tree copyTree copies: from, the path load's readers name it by, to, where it is copied to, and the
// directory from resolves to.
type copiedTree struct {
	from     string
	to       string
	resolved string
}

// Every reader of a Go file of cohere's tree that load's whole tree tests reach (headerReaders) reads the same of it
// from its header span alone as from the whole file, so a key of each file's span holds what load's whole tree tests
// read of it, and an edit past the header, a function's body, leaves them as they were (#11p0bcc). cohere's tree is
// read twice as load's tests read it (readTreeSide): once at its root, and once at a copy written on disk
// (copyTruncated), where every Go file but testdata's is its header span, the comments and spaces skipped after its
// last import cut to one newline, followed by a tail that imports "C" (headerTail, copiedHeader), and each other file
// the readers read is whole. So a key of each span less that run, which build.HeaderKeyed keys by the error of the
// header's parse alone, holds what load's whole tree tests read (#24pasb6). Every value read is the same both times,
// the copy's root read as cohere's: the workspace, the census, each build BuildsFor gives and each file it leaves
// unbuilt, every package directory, the in-process listing, and under every build cohere-go checks it with each
// listing by go/build, the copy and go list, each directory's read, every batch directory's among go/build's, and
// what its build context keys and its build list share. Every reader reads the copy from the disk: go list, project's
// builds and go/build's other opens themselves, and the in-process listers through Held, the seam a run's loads hold
// their files through in production too, from each side's one read of its own Go files (sideFiles), which on the copy's
// side is the copy's, as requireHeldAsCopied holds it. So none is served the truncation but as the disk holds it,
// and none can read past it.
//
// It judges per file through the verdict store (#8036dsv): every Go file the copy covers, testdata's left out, is
// covered by the digest of its whole bytes and of every entry the copy writes in its directory (keyedByDirectory), so a
// body edit judges its directory again, and so does a sibling of any kind added, removed or edited, and the store
// hands the judge only the files it holds no verdict for, the batch (judgeHeaders). The batch alone is truncated,
// every other Go file copied whole, and the readers read only the batch's directories, so a file passes when every
// reader read its directory alike under every build. A fresh store's batch is every covered file, today's whole
// differential, and then counts of what was compared are required, so a differential that compares nothing fails
// (requireEnoughCompared).
func TestEveryReaderOfCoheresGoFilesReadsOnlyTheirHeaders(test *testing.T) {
	test.Parallel()
	root := coheresRoot(test)
	covered, directories := coveredGoFiles(test, root)
	// About 10,900 files on cohere's tree: a walk that covered far fewer walked the wrong tree.
	if len(covered) < 10000 {
		test.Fatalf("%d Go files covered, too few to be cohere's tree", len(covered))
	}
	verdict_store.Judge(test, headerDifferentialReader, headerDifferentialContext(test, root),
		keyedByDirectory(covered, directories),
		func(test *testing.T, fresh []verdict_store.Covered) verdict_store.Verdicts {
			judgement := judgeHeaders(test, root, covered, fresh)
			// The batch of a fresh store, every covered file, is the whole tree's differential, which compares as
			// much as the differential before the store did.
			if len(fresh) == len(covered) {
				requireEnoughCompared(test, judgement)
			}
			return verdict_store.Verdicts{Passed: judgement.passed, Unread: judgement.unread}
		})
}

// headerDifferentialContext is every setting the header differential's verdict turns on, which the verdict store
// replays a verdict under only when each is the same: each build it reads under, the go command's version and this
// binary's toolchain's, the rule of the span (HeaderSpanVersion), the tail written after it, the kinds of file the copy
// holds the bytes of, and every file that decides which directories the readers read (package_walk.MembershipLines),
// so a file no reader read when it passed is judged afresh once one comes to.
func headerDifferentialContext(test *testing.T, root string) []string {
	test.Helper()
	read := coheresBuildsAt(test, root)
	host := goEnvironmentOf(test, root, slices.Concat(read.workspace.Environment(), noGoEnvironmentFile))
	context := []string{"go command " + host.value("GOVERSION"), "built with " + runtime.Version(),
		"header span version " + strconv.Itoa(copiedbuild.HeaderSpanVersion),
		"header tail " + strconv.Quote(headerTail), "copied contents " + strings.Join(copiedContents, " ")}
	for _, each := range read.builds {
		context = append(context, "build "+each.String())
	}
	membership, membershipError := package_walk.MembershipLines(read.workspace.Root, read.workspace.ModuleDirectories())
	if membershipError != nil {
		test.Fatalf("the header differential's context: %v", membershipError)
	}
	return append(context, membership...)
}

// coveredGoFiles are every Go file of root the copy holds, testdata's left out, each by its slash path below root and
// the digest of its whole bytes, sorted by path, and the digest of what the copy writes in each directory, by its slash
// path below root, in lowercase hex (recordCopied): the copy's own walk, dry (truncatedCopy.dry), so the copy and the
// key cover and hold alike.
func coveredGoFiles(test *testing.T, root string) ([]verdict_store.Covered, map[string]string) {
	test.Helper()
	treeCopy := &truncatedCopy{root: root, dry: true, digests: map[string]string{}, copiedAt: map[string]string{},
		entries: map[string]hash.Hash{}}
	walkTrees(test, treeCopy, root)
	covered := make([]verdict_store.Covered, 0, len(treeCopy.digests))
	for path, digest := range treeCopy.digests {
		covered = append(covered, verdict_store.Covered{Path: rootRelative(root, path), Digest: digest})
	}
	slices.SortFunc(covered, func(left verdict_store.Covered, right verdict_store.Covered) int {
		return strings.Compare(left.Path, right.Path)
	})
	directories := make(map[string]string, len(treeCopy.entries))
	for directory, digest := range treeCopy.entries {
		directories[rootRelative(root, directory)] = hex.EncodeToString(digest.Sum(nil))
	}
	return covered, directories
}

// rootRelative is path below root as a slash path, `.` for root itself.
func rootRelative(root string, path string) string {
	if path == root {
		return "."
	}
	return filepath.ToSlash(strings.TrimPrefix(path, root+string(filepath.Separator)))
}

// judgeHeaders judges batch, Go files of root's covered, by the header differential and returns its judgement: root
// copied below the test's own directory with the batch's files truncated and every other Go file whole, both sides read
// over the batch's directories alone, and each batch file passed when every reader read its directory alike under every
// build and each reader that reads a package there read it, and said unread when no reader read its directory. It logs
// how long the copy, the reads and the comparison took, each apart.
func judgeHeaders(
	test *testing.T,
	root string,
	covered []verdict_store.Covered,
	batch []verdict_store.Covered,
) *headerJudgement {
	test.Helper()
	started := time.Now()
	digests := make(map[string]string, len(covered))
	for _, each := range covered {
		digests[filepath.Join(root, filepath.FromSlash(each.Path))] = each.Digest
	}
	cut := make(map[string]bool, len(batch))
	var directories []string
	for _, each := range batch {
		cut[filepath.Join(root, filepath.FromSlash(each.Path))] = true
		directories = append(directories, filepath.ToSlash(filepath.Dir(filepath.FromSlash(each.Path))))
	}
	slices.Sort(directories)
	directories = slices.Compact(directories)
	judgement := &headerJudgement{treeCopy: copyTruncated(test, root, cut, digests)}
	judgement.copiedTruncated = requireCopySealed(test, judgement.treeCopy)
	test.Logf("%d of %d batch files copied truncated to their headers, %d kept whole: %s", judgement.copiedTruncated,
		len(batch), len(judgement.treeCopy.keptWhole), strings.Join(sortedKeys(judgement.treeCopy.keptWhole), " "))
	copiedAt := time.Now()
	// Both sides at once, each a subtest of its own, which this one waits for.
	// Not parallel: the group returns only once both sides are read, which the comparison below reads.
	test.Run("sides", func(test *testing.T) {
		test.Run("whole", func(test *testing.T) {
			test.Parallel()
			judgement.whole = readTreeSide(test, root, directories)
		})
		test.Run("truncated", func(test *testing.T) {
			test.Parallel()
			judgement.truncated = readTreeSide(test, judgement.treeCopy.root, directories)
		})
	})
	if judgement.whole == nil || judgement.truncated == nil {
		test.Fatal("a side was not read")
	}
	readAt := time.Now()
	judgement.treeCopy.reroot(judgement.truncated)
	verdicts := &headerVerdicts{batch: map[string]bool{}, failed: map[string]bool{}}
	for _, directory := range directories {
		verdicts.batch[filepath.Join(root, filepath.FromSlash(directory))] = true
	}
	judgement.heldTruncated = requireHeldAsCopied(test, judgement.treeCopy, judgement.truncated.files,
		judgement.whole.files, verdicts)
	// A file read unlike its covered bytes was judged on bytes the store would not key it by.
	for _, path := range judgement.treeCopy.moved {
		verdicts.fail(filepath.Dir(path))
	}
	requireSidesAlike(test, judgement.treeCopy, judgement.truncated, judgement.whole, verdicts)
	requireBatchRead(test, judgement.whole, verdicts)
	judgement.passed = verdicts.passed(root, batch)
	judgement.unread = readByNoReader(root, judgement.passed, judgement.whole)
	test.Logf("judged %d files in %d directories, %d passed, %d of them read by no reader: copied in %s, read in %s, "+
		"compared in %s", len(batch), len(directories), len(judgement.passed), len(judgement.unread),
		copiedAt.Sub(started).Round(time.Millisecond), readAt.Sub(copiedAt).Round(time.Millisecond),
		time.Since(readAt).Round(time.Millisecond))
	return judgement
}

// readByNoReader are the paths of passed, batch files by their slash paths below root, whose directory is no package
// directory of whole, so no reader read it: each passed judged by nothing, which the verdict store counts apart.
func readByNoReader(root string, passed []string, whole *treeSide) []string {
	var unread []string
	for _, each := range passed {
		directory := filepath.Dir(filepath.Join(root, filepath.FromSlash(each)))
		if !slices.Contains(whole.batchDirectories, directory) {
			unread = append(unread, each)
		}
	}
	return unread
}

// copyTruncated copies cohere's tree at root below the test's own directory and returns it (truncatedCopy): every
// directory but a dot directory, each Go file of cut truncated or whole and every other Go file whole, each held to
// its digest in covered, each file of copiedContents' kinds whole, every other file empty, each link to the copy of
// what it names, and the repository written from the tree's index. Every copied file is removed by name when the test
// ends.
func copyTruncated(test *testing.T, root string, cut map[string]bool, covered map[string]string) *truncatedCopy {
	test.Helper()
	base, baseError := filepath.EvalSymlinks(test.TempDir())
	if baseError != nil {
		test.Fatal(baseError)
	}
	test.Cleanup(func() { removeCopy(test, base) })
	treeCopy := &truncatedCopy{base: base, root: filepath.Join(base, filepath.Base(root)), cut: cut, covered: covered,
		truncated: map[string]bool{}, keptWhole: map[string]bool{}, digests: map[string]string{},
		copiedAt: map[string]string{}}
	links := walkTrees(test, treeCopy, root)
	// Each link once every tree is copied, since temporary_links resolves its target, which must be there.
	for _, each := range links {
		temporary_links.Make(test, each.target, each.link)
	}
	entries, entriesError := project.IndexEntries(root)
	if entriesError != nil {
		test.Fatal(entriesError)
	}
	if writeError := written_repository.Write(treeCopy.root, entries...); writeError != nil {
		test.Fatal(writeError)
	}
	return treeCopy
}

// walkTrees copies each tree of root into treeCopy (copyTree): root, and each directory outside it a link of it names,
// in its turn, recording where each tree stands for which, and returns each link to make once every tree is copied.
//
// Mutates: treeCopy gains each copied tree and what it stands for, and what copyTree records of each Go file
func walkTrees(test *testing.T, treeCopy *truncatedCopy, root string) []copiedLink {
	test.Helper()
	workspace, workspaceError := project.ReadWorkspace(root)
	if workspaceError != nil {
		test.Fatal(workspaceError)
	}
	trees := []copiedTree{{from: root, to: treeCopy.root, resolved: root}}
	var links []copiedLink
	// Each directory outside the tree a link of it names is copied in its turn.
	for index := 0; index < len(trees); index++ {
		linkedTrees, treeLinks := copyTree(test, treeCopy, root, workspace.Submodules, trees[index])
		trees = append(trees, linkedTrees...)
		links = append(links, treeLinks...)
		treeCopy.rerooted = append(treeCopy.rerooted, [2]string{trees[index].to, trees[index].resolved})
	}
	return links
}

// copyTree copies tree, its paths named from cohere's root as load's readers name them, and returns each directory
// outside root that a link of it names, to be copied in its turn, and each link to make once every tree is. A dot
// directory is not copied, as no reader enters one, but a nested repository's `.git`, copied empty, which the census
// asks after by name; nor is the root's own `.git`, which the repository written from the index stands for; nor is a
// testdata directory below a submodule (libraries/typescript_go/tsc's 61,000 files), which nothing cohere's workspace
// builds embeds and go never reads as a package, so a reader that came to read one reads nothing over the copy and is
// red, never green. A dry treeCopy reads and digests each Go file and each file of copiedContents' kinds, records each
// entry it would copy (recordCopied), and writes nothing.
//
// Mutates: treeCopy gains each Go file's digest and where it is copied to, each moved file, each batch file copied
// truncated or whole, and, dry, each entry it would copy
func copyTree(
	test *testing.T,
	treeCopy *truncatedCopy,
	root string,
	submodules []string,
	tree copiedTree,
) ([]copiedTree,
	[]copiedLink) {
	test.Helper()
	var linkedTrees []copiedTree
	var links []copiedLink
	// A tree named through a link is walked through it, so each path is the one its readers name.
	start := tree.from + string(filepath.Separator) + "."
	walkError := filepath.WalkDir(start, func(path string, entry fs.DirEntry, pathError error) error {
		if pathError != nil {
			return pathError
		}
		if path == start {
			if treeCopy.dry {
				return nil
			}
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
				recordCopied(treeCopy, path, entry, "")
				if treeCopy.dry {
					return filepath.SkipDir
				}
				if makeError := os.Mkdir(target, 0o755); makeError != nil {
					return makeError
				}
				return filepath.SkipDir
			case strings.HasPrefix(name, "."), name == "testdata" && inSubmodule:
				return filepath.SkipDir
			}
			recordCopied(treeCopy, path, entry, "")
			if treeCopy.dry {
				return nil
			}
			return os.Mkdir(target, 0o755)
		}
		if entry.Type()&fs.ModeSymlink != 0 {
			recordCopied(treeCopy, path, entry, "")
			link, linked, linkError := copyLink(treeCopy, root, path, target)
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
			digest := verdict_store.CoveredFrom(path, contents).Digest
			recordCopied(treeCopy, path, entry, digest)
			// A fixture is read whole, never as a package of the tree, so it is neither covered nor cut.
			if !slices.Contains(strings.Split(filepath.ToSlash(fromRoot), "/"), "testdata") {
				treeCopy.digests[path] = digest
				treeCopy.copiedAt[target] = path
				if treeCopy.covered != nil && treeCopy.covered[path] != digest {
					test.Errorf("%s reads with digest %s, and was covered with %q: it moved while it was judged", path,
						digest, treeCopy.covered[path])
					treeCopy.moved = append(treeCopy.moved, path)
				}
				if treeCopy.cut[path] {
					declaredEnd, end, whole := copiedbuild.HeaderSkip(contents)
					if whole {
						treeCopy.keptWhole[path] = true
					} else {
						treeCopy.truncated[path] = true
						contents = copiedHeader(contents, declaredEnd, end)
					}
				}
			}
			if treeCopy.dry {
				return nil
			}
			return os.WriteFile(target, contents, 0o644)
		}
		if !copiedWhole(filepath.ToSlash(fromRoot)) {
			recordCopied(treeCopy, path, entry, "")
			if treeCopy.dry {
				return nil
			}
			return os.WriteFile(target, nil, 0o644)
		}
		contents, readError := os.ReadFile(path)
		if readError != nil {
			return readError
		}
		recordCopied(treeCopy, path, entry, verdict_store.CoveredFrom(path, contents).Digest)
		if treeCopy.dry {
			return nil
		}
		return os.WriteFile(target, contents, 0o644)
	})
	if walkError != nil {
		test.Fatal(walkError)
	}
	return linkedTrees, links
}

// copiedHeader is a Go file not whole copied truncated: its span with the comments and spaces skipped after the last
// import (copiedbuild.HeaderSkip) cut to one newline, which proves no reader of load's tests reads that run but
// through the parse error build.HeaderKeyed keys, and then headerTail. A file with no run left out, one with no
// import among them, is copied to its span as it is, since all of it is keyed.
func copiedHeader(contents []byte, declaredEnd int, end int) []byte {
	if declaredEnd == end-1 {
		return slices.Concat(contents[:end], []byte(headerTail))
	}
	return slices.Concat(contents[:declaredEnd], []byte("\n"), contents[end-1:end], []byte(headerTail))
}

// recordCopied records in treeCopy's entries, when treeCopy is dry, an entry the copy writes at path, in the digest of
// path's directory: its name and type, since go/build matches files by name, lists a `.syso` or a `.cc` file by it and
// passes over a directory, and digest, the sha256 of its whole bytes in lowercase hex for a file copied whole, a Go
// file or one of copiedContents' kinds, whose bytes a reader reads, a `//go:build` line of a `.s` or `.c` file among
// them, or empty for one copied by its name alone. A directory is held by name in its parent, its own entries in its
// own digest. The walk enters a directory's entries in lexical order, so a directory's digest is the same however often
// it is walked.
//
// Mutates: treeCopy gains the entry in its directory's digest
func recordCopied(treeCopy *truncatedCopy, path string, entry fs.DirEntry, digest string) {
	// The copy itself keys nothing: only the dry walk's record keys a directory (coveredGoFiles).
	if !treeCopy.dry {
		return
	}
	directory := filepath.Dir(path)
	if treeCopy.entries[directory] == nil {
		treeCopy.entries[directory] = sha256.New()
	}
	writeParts(
		treeCopy.entries[directory],
		[]string{entry.Name(), strconv.FormatUint(uint64(entry.Type()), 10), digest},
	)
}

// skipEntry is what a walk returns to leave entry out: its directory unwalked, or nothing for a file.
func skipEntry(entry fs.DirEntry) error {
	if entry.IsDir() {
		return filepath.SkipDir
	}
	return nil
}

// copiedLink is a link of the copy to make, at link, to target, once every tree is copied.
type copiedLink struct {
	target string
	link   string
}

// copyLink is the link at path copied as target: to the copy of what it names inside root, and to a copy of a directory
// outside root, which it returns to be copied, and which its readers name through the link, as go names
// libraries/typescript_go/tsc's files.
func copyLink(treeCopy *truncatedCopy, root string, path string, target string) (copiedLink, *copiedTree, error) {
	text, readError := os.Readlink(path)
	if readError != nil {
		return copiedLink{}, nil, readError
	}
	resolved, resolveError := filepath.EvalSymlinks(path)
	if resolveError != nil {
		return copiedLink{}, nil, resolveError
	}
	withinRoot, withinError := filepath.Rel(root, resolved)
	if withinError != nil {
		return copiedLink{}, nil, withinError
	}
	if withinRoot != ".." && !strings.HasPrefix(withinRoot, ".."+string(filepath.Separator)) {
		// A relative link is copied as written; an absolute one to the copy of what it names.
		copiedText := text
		if filepath.IsAbs(text) {
			copiedText = filepath.Join(treeCopy.root, withinRoot)
		}
		return copiedLink{target: copiedText, link: target}, nil, nil
	}
	linked, linkedError := filepath.Rel(root, path)
	if linkedError != nil {
		return copiedLink{}, nil, linkedError
	}
	copied := filepath.Join(treeCopy.base, "linked", linked)
	return copiedLink{target: copied, link: target}, &copiedTree{from: path, to: copied, resolved: resolved}, nil
}

// removeCopy removes every file and link below base by name, and then each directory, the deepest first.
func removeCopy(test *testing.T, base string) {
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

// requireCopySealed fails unless every Go file of the copy but testdata's is one the copy read, each of the batch
// copied truncated no longer than copiedHeader writes it, its span with at most one newline after the last import, or
// whole for a span that is the whole file, and each other copied whole as the tree's bytes were covered, by their
// digest, and unless no link resolves outside the copy, so every reader over the copy reads only the batch's headers
// and the covered bytes of every other file. It returns how many Go files the copy holds truncated, counted from the
// copy itself.
func requireCopySealed(test *testing.T, treeCopy *truncatedCopy) int {
	test.Helper()
	truncated := 0
	walkError := filepath.WalkDir(treeCopy.base, func(path string, entry fs.DirEntry, pathError error) error {
		if pathError != nil {
			return pathError
		}
		relative, relativeError := filepath.Rel(treeCopy.base, path)
		if relativeError != nil {
			return relativeError
		}
		if entry.Type()&fs.ModeSymlink != 0 {
			resolved, resolveError := filepath.EvalSymlinks(path)
			if resolveError != nil {
				return resolveError
			}
			if !strings.HasPrefix(resolved, treeCopy.base+string(filepath.Separator)) {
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
		tree, isCopied := treeCopy.copiedAt[path]
		if !isCopied {
			test.Errorf("the copy's %s stands for no Go file the copy read", relative)
			return nil
		}
		if treeCopy.truncated[tree] {
			if !bytes.HasSuffix(contents, []byte(headerTail)) {
				test.Errorf("the copy's %s was cut and ends in no tail", relative)
				return nil
			}
			// The copied header ends on the byte that ends its imports, with one newline at most skipped before it.
			header := contents[:len(contents)-len(headerTail)]
			if declaredEnd, end, whole := copiedbuild.HeaderSkip(header); whole || end != len(header) ||
				end-1-declaredEnd > 1 {
				test.Errorf(
					"the copy's %s is copied truncated past its header, its span ending at byte %d of %d, whole "+
						"%t, with %d bytes skipped after its imports",
					relative,
					end,
					len(header),
					whole,
					end-1-declaredEnd,
				)
			}
			truncated++
			return nil
		}
		if digest := verdict_store.CoveredFrom(tree, contents).Digest; digest != treeCopy.covered[tree] {
			test.Errorf("the copy's %s is copied with digest %s, unlike the tree's bytes covered with %q", relative,
				digest, treeCopy.covered[tree])
		}
		if _, end, whole := copiedbuild.HeaderSkip(contents); treeCopy.cut[tree] && !whole {
			test.Errorf(
				"the copy's %s is of the batch and copied whole past its header span, which ends at byte %d of "+
					"%d",
				relative,
				end,
				len(contents),
			)
		}
		return nil
	})
	if walkError != nil {
		test.Fatal(walkError)
	}
	return truncated
}

// treeSide is what load's whole tree tests read of a root, cohere's or the copy's (readTreeSide).
type treeSide struct {
	read coheresRead

	// directories are every package directory of the workspace's modules and of the modules it uses in a submodule,
	// as go's walk finds them (package_walk.Directories).
	directories []string

	// files is the side's one read of its Go files, which every in-process lister of the side reads through.
	files *sideFiles

	// batchDirectories are the package directories among directories that hold a file of the batch, the only ones the
	// readers read, and inSubmodule those of a module the workspace uses in a submodule, libraries/typescript_go/tsc's.
	batchDirectories []string
	inSubmodule      map[string]bool

	// hostListed is listInProcess's listing under the host's build, nil when no batch directory holds a package there.
	hostListed *listing

	builds []sideBuild
}

// sideBuild is what one build reads of a root.
type sideBuild struct {
	// goBuild, copied and goList are the listing through go/build, through the copy with the run's shared reads, and
	// by go list, each nil when no batch directory holds a package under the build; goBuildReads and copyReads are
	// every directory the two in-process listers read, every batch directory among them.
	goBuild      *listing
	copied       *listing
	goList       *listing
	goBuildReads map[string]importedDirectory
	copyReads    map[string]importedDirectory

	// contextPredicted is whether the key predicted from the host's go env is the build's own, and modulesShared
	// whether it shares the host's build list.
	contextPredicted bool
	modulesShared    bool

	// holding are the batch directories that hold a package under the build, by go/build's read of each.
	// inProcessPatterns are the patterns the in-process listers list, holding's directories in a module of the
	// workspace's own, and goListPatterns those go list lists, every one of holding's.
	holding           []string
	inProcessPatterns []string
	goListPatterns    []string
}

// importedDirectory is one directory's read: the Package, and the error by its type and text.
type importedDirectory struct {
	Built *build.Package
	Error string
}

// readTreeSide reads root, cohere's or the copy's, as load's whole tree tests read cohere's: its workspace,
// census and builds (coheresBuildsAt), every package directory, and of batch, the directories of the batch's files by
// their slash paths below root, those that are package directories: the in-process listing under the host's build,
// and under every build, the host's first, each listing and directory read by go/build, every batch directory's among
// them, the copy and go list, with what its build context keys and its build list share. Each in-process lister reads
// root's Go files through the side's one read of them (sideFiles). It reads root alone, never cohere's root, which
// the guard holds it to, so what its closure calls is compared over the copy.
func readTreeSide(test *testing.T, root string, batch []string) *treeSide {
	test.Helper()
	side := &treeSide{read: coheresBuildsAt(test, root), files: &sideFiles{root: root, files: map[string]*sideFile{}},
		inSubmodule: map[string]bool{}}
	workspace := side.read.workspace
	for _, module := range workspace.Modules {
		side.directories = append(side.directories, packageDirectoriesOf(test, root, module.Directory)...)
	}
	for _, directory := range workspace.InSubmodule {
		for _, each := range packageDirectoriesOf(test, root, directory) {
			side.directories = append(side.directories, each)
			side.inSubmodule[each] = true
		}
	}
	slices.Sort(side.directories)
	side.directories = slices.Compact(side.directories)
	// A batch file in a directory that is no package directory, one go's walk leaves out, is read by no reader here,
	// as no reader of load's whole tree tests reads it.
	for _, directory := range batch {
		absolute := filepath.Join(root, filepath.FromSlash(directory))
		if _, isPackageDirectory := slices.BinarySearch(side.directories, absolute); isPackageDirectory {
			side.batchDirectories = append(side.batchDirectories, absolute)
		}
	}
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
	// Not parallel: the group returns only once every build has read, which the host's listing below and the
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
	if hostPatterns := side.builds[0].inProcessPatterns; len(hostPatterns) > 0 {
		hostEnvironment := goEnvironmentOf(test, root, append(workspace.Environment(),
			side.read.builds[0].Environment()...))
		hostListed, doubt := listInProcess(hostEnvironment, hostPatterns, side.files.held, nil, nil, nil)
		if doubt != "" {
			test.Fatalf("%s: listInProcess doubted: %s", side.read.builds[0].String(), doubt)
		}
		side.hostListed = hostListed
	}
	// go/build's ImportDir of each batch directory under the host's build is not read again here: the host build's
	// go/build lister read every one of them by go/build's ImportDir with mode 0 (inProcessLister.readDirectory) under
	// the same build context, so its reads, which requireSidesAlike compares, are those, and a loop here doubled them.
	return side
}

// readSideBuild reads one build of side, index of its builds, into side.builds[index]: its context keys and build
// list against host's, go/build's read of each batch directory, and the listing of those that hold a package by
// go/build, the copy with shared, and go list, one after another, every directory go/build reads included, in a plain
// loop so the test starts no goroutine itself. Both in-process listers read the side's Go files through its one read
// of them (sideFiles).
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
	for _, directory := range side.batchDirectories {
		// A directory go/build finds no Go file to build in holds no package under the build, as packagesIn decides,
		// and as a pattern would match none, which the lister doubts. Each side decides from its own read, and a read
		// that differs between them is red as goBuildReads are compared.
		var noGo *build.NoGoError
		if errors.As(goBuildLister.readDirectory(directory).importError, &noGo) {
			continue
		}
		built.holding = append(built.holding, directory)
		pattern := "."
		if directory != root {
			pattern = "./" + rootRelative(root, directory)
		}
		built.goListPatterns = append(built.goListPatterns, pattern)
		// A directory of libraries/typescript_go/tsc is listed by go list alone. As a root of the in-process listers it
		// doubts under every build: checkImports reads that github.com/microsoft/TypeScript/tsc/cmd/tsc imports
		// golang.org/x/term from golang.org/x/term@v0.48.0, which no main module requires at that version, tsc's go.mod
		// requiring v0.46.0 where the workspace selects v0.48.0. So the two in-process listers read it by
		// readDirectory, the read they list a package from (readFrom), which goBuildReads and copyReads compare field
		// by field, and requireBatchRead holds each of the three to it.
		if side.inSubmodule[directory] {
			copyLister.readDirectory(directory)
			continue
		}
		built.inProcessPatterns = append(built.inProcessPatterns, pattern)
	}
	var goBuildDoubt string
	var copyDoubt string
	var goListError error
	if len(built.inProcessPatterns) > 0 {
		built.goBuild, goBuildDoubt = goBuildLister.list(built.inProcessPatterns)
		built.copied, copyDoubt = copyLister.list(built.inProcessPatterns)
	}
	if len(built.goListPatterns) > 0 {
		built.goList, goListError = listWithGoList(goEnvironment.guard, root, goEnvironment.fullEnvironment,
			built.goListPatterns, nil)
	}
	if goBuildDoubt != "" || copyDoubt != "" || goListError != nil {
		test.Fatalf("%s: go/build doubted %q, the copy %q, go list failed %v", each.String(), goBuildDoubt,
			copyDoubt, goListError)
	}
	built.goBuildReads = importedOf(goBuildLister.reads)
	built.copyReads = importedOf(copyLister.reads)
}

// requireHeldAsCopied fails, every batch file in verdicts too, unless every Go file the copy wrote truncated that both
// sides held was held by the copy's side as the copy writes it, ending in headerTail, and by the tree's side as the
// tree holds it, never the same bytes, so the listers each side serves through Held read that side's own disk: a hold
// keyed by anything but the side's own path, serving one side's file in the other's place, reads alike on both sides
// and hides a reader past the header. It returns how many it held so, which requireEnoughCompared holds a fresh store's
// batch to.
//
// Mutates: verdicts fails every batch file when a file is held unlike its side's disk
func requireHeldAsCopied(
	test *testing.T,
	treeCopy *truncatedCopy,
	truncated *sideFiles,
	whole *sideFiles,
	verdicts *headerVerdicts,
) int {
	test.Helper()
	heldTruncated := 0
	for file, truncatedRead := range truncated.files {
		treeFile := treeCopy.rerootPath(file)
		wholeRead := whole.files[treeFile]
		if !treeCopy.truncated[treeFile] || !truncatedRead.isRead || wholeRead == nil || !wholeRead.isRead {
			continue
		}
		heldTruncated++
		if !bytes.HasSuffix(truncatedRead.contents, []byte(headerTail)) ||
			bytes.Equal(truncatedRead.contents, wholeRead.contents) {
			test.Errorf("%s is held with %d bytes over the copy and %d over the tree, not as each side copies it",
				treeFile, len(truncatedRead.contents), len(wholeRead.contents))
			// A side's listers read the other side's bytes, so no batch file's read is its own side's.
			verdicts.failAll()
		}
	}
	test.Logf("both sides held %d Go files the copy holds truncated", heldTruncated)
	return heldTruncated
}

// packageDirectoriesOf is every package directory of the module at directory below root, slash separated, as go's
// walk finds them, and fails unless it walked all of it.
func packageDirectoriesOf(test *testing.T, root string, directory string) []string {
	test.Helper()
	walked, whole := package_walk.Directories(filepath.Join(root, filepath.FromSlash(directory)))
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

// reroot names every path side read below a copied tree by the directory of cohere's it stands for, on a path's
// boundary, so the copy's side reads as cohere's. A path outside every copied tree, the toolchain's or the module
// cache's, is the same on both sides and left as it is.
func (treeCopy *truncatedCopy) reroot(side *treeSide) {
	for _, value := range []any{&side.read.workspace, &side.read.census, &side.read.builds, &side.read.unbuilt,
		&side.directories} {
		treeCopy.rerootValue(reflect.ValueOf(value).Elem())
	}
	treeCopy.rerootListing(side.hostListed)
	for index := range side.builds {
		each := &side.builds[index]
		for _, listed := range []*listing{each.goBuild, each.copied, each.goList} {
			treeCopy.rerootListing(listed)
		}
		treeCopy.rerootValue(reflect.ValueOf(&each.goBuildReads).Elem())
		treeCopy.rerootValue(reflect.ValueOf(&each.copyReads).Elem())
	}
}

// rerootListing reroots each package of listed, whose fields are its own (rerootValue), and nothing for no listing,
// as a side whose batch holds no package lists none.
func (treeCopy *truncatedCopy) rerootListing(listed *listing) {
	if listed == nil {
		return
	}
	for _, listedPackage := range listed.packages {
		treeCopy.rerootValue(reflect.ValueOf(listedPackage).Elem())
	}
}

// rerootValue reroots every string value holds, through pointers, structs, slices and maps, a map's keys among them,
// setting only a string that moves, so a value both sides share, the standard library's, is never written.
func (treeCopy *truncatedCopy) rerootValue(value reflect.Value) {
	switch value.Kind() {
	case reflect.String:
		if rerooted := treeCopy.rerootPath(value.String()); rerooted != value.String() && value.CanSet() {
			value.SetString(rerooted)
		}
	case reflect.Pointer, reflect.Interface:
		if !value.IsNil() {
			treeCopy.rerootValue(value.Elem())
		}
	case reflect.Struct:
		for index := range value.NumField() {
			if value.Type().Field(index).IsExported() {
				treeCopy.rerootValue(value.Field(index))
			}
		}
	case reflect.Slice, reflect.Array:
		for index := range value.Len() {
			treeCopy.rerootValue(value.Index(index))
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
			treeCopy.rerootValue(key)
			element := reflect.New(value.Type().Elem()).Elem()
			element.Set(iterator.Value())
			treeCopy.rerootValue(element)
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

// rerootPath is text, a path or text naming paths, with each copied tree named by the directory of cohere's it stands
// for, wherever the tree's path ends at a path's boundary.
func (treeCopy *truncatedCopy) rerootPath(text string) string {
	rerootedText := text
	for _, each := range treeCopy.rerooted {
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

// isNameByte reports whether character continues a path's name, so a copied tree's path followed by it names another.
func isNameByte(character byte) bool {
	return character == '.' || character == '_' || character == '-' || character >= '0' && character <= '9' ||
		character >= 'a' && character <= 'z' || character >= 'A' && character <= 'Z'
}

// requireSidesAlike fails unless the copy's side, rerooted, read every value the tree's side did, naming the reader,
// the build and what differs, and fails in verdicts each batch directory read differently, or every batch file where
// what differs is no batch directory's alone.
//
// Mutates: verdicts gains each directory read differently
func requireSidesAlike(test *testing.T, treeCopy *truncatedCopy, truncated *treeSide, whole *treeSide,
	verdicts *headerVerdicts) {
	test.Helper()
	if !reflect.DeepEqual(truncated.read.workspace, whole.read.workspace) {
		test.Errorf("project.ReadWorkspace reads %+v over the copy and %+v over the tree", truncated.read.workspace,
			whole.read.workspace)
		verdicts.failAll()
	}
	if !reflect.DeepEqual(truncated.read.census, whole.read.census) {
		test.Errorf("project.TakeCensus reads %d files, %d ours and %d excluded over the copy and %d, %d and %d over "+
			"the tree", len(truncated.read.census.Files), len(truncated.read.census.Ours),
			len(truncated.read.census.Excluded), len(whole.read.census.Files), len(whole.read.census.Ours),
			len(whole.read.census.Excluded))
		verdicts.failAll()
	}
	if !reflect.DeepEqual(truncated.read.builds, whole.read.builds) {
		test.Fatalf("%s gives builds %v over the copy and %v over the tree", buildsReader, truncated.read.builds,
			whole.read.builds)
	}
	if !reflect.DeepEqual(truncated.read.unbuilt, whole.read.unbuilt) {
		test.Errorf("%s leaves %v unbuilt over the copy and %v over the tree", buildsReader, truncated.read.unbuilt,
			whole.read.unbuilt)
		verdicts.failAll()
	}
	if !slices.Equal(truncated.directories, whole.directories) {
		test.Errorf("package_walk.Directories walks %d directories over the copy and %d over the tree",
			len(truncated.directories), len(whole.directories))
		verdicts.failAll()
	}
	host := whole.read.builds[0]
	root := whole.read.workspace.Root
	requireListingsAlike(test, "listInProcess", host, truncated.hostListed, whole.hostListed, verdicts)
	for index, each := range whole.read.builds {
		truncatedBuild, wholeBuild := truncated.builds[index], whole.builds[index]
		requireListingsAlike(test, goBuildReader, each, truncatedBuild.goBuild, wholeBuild.goBuild, verdicts)
		requireListingsAlike(test, copyReader, each, truncatedBuild.copied, wholeBuild.copied, verdicts)
		requireListingsAlike(test, goListReader, each, truncatedBuild.goList, wholeBuild.goList, verdicts)
		requireReadsAlike(test, goBuildReader, each, root, treeCopy.base, truncatedBuild.goBuildReads,
			wholeBuild.goBuildReads, verdicts)
		requireReadsAlike(test, copyReader, each, root, treeCopy.base, truncatedBuild.copyReads, wholeBuild.copyReads,
			verdicts)
		if truncatedBuild.contextPredicted != wholeBuild.contextPredicted ||
			truncatedBuild.modulesShared != wholeBuild.modulesShared {
			test.Errorf("%s: over the copy its build context key is predicted %t and its build list shared %t, over "+
				"the tree %t and %t", each, truncatedBuild.contextPredicted, truncatedBuild.modulesShared,
				wholeBuild.contextPredicted, wholeBuild.modulesShared)
			verdicts.failAll()
		}
		goBuildPackages, goBuildFiles := treeReads(root, treeCopy, truncatedBuild.goBuildReads)
		copyPackages, copyFiles := treeReads(root, treeCopy, truncatedBuild.copyReads)
		test.Logf("%s: go/build read %d tree packages and %d truncated files, the copy %d and %d, go list %d tree "+
			"packages", each, goBuildPackages, goBuildFiles, copyPackages, copyFiles,
			treePackages(root, truncatedBuild.goList))
	}
}

// requireEnoughCompared fails unless judgement, of every covered file of cohere's tree, compared as much as the whole
// tree's differential does, so a differential that compares nothing fails.
func requireEnoughCompared(test *testing.T, judgement *headerJudgement) {
	test.Helper()
	treeCopy, truncated, whole := judgement.treeCopy, judgement.truncated, judgement.whole
	// About 10,900 files on cohere's tree, and some 40 kept whole, 21 of them importing "embed": a copy that truncated
	// far fewer copied the wrong tree.
	if judgement.copiedTruncated < 10000 || len(treeCopy.keptWhole) < 10 {
		test.Errorf(
			"%d files copied truncated and %d kept whole, too few to be cohere's tree",
			judgement.copiedTruncated,
			len(treeCopy.keptWhole),
		)
	}
	root := whole.read.workspace.Root
	copyFilesInAll := 0
	for index, each := range whole.read.builds {
		truncatedBuild := truncated.builds[index]
		goBuildPackages, goBuildFiles := treeReads(root, treeCopy, truncatedBuild.goBuildReads)
		copyPackages, copyFiles := treeReads(root, treeCopy, truncatedBuild.copyReads)
		copyFilesInAll += copyFiles
		// Each reader reads about 600 of cohere's packages under every build, and go/build every package directory's
		// truncated files. The copy may take a later build's reads from an earlier one's, so it is counted in all.
		if goBuildPackages < 500 || copyPackages < 500 || treePackages(root, truncatedBuild.goList) < 500 ||
			goBuildFiles < 5000 {
			test.Errorf("%s: too little was compared to prove anything", each)
		}
	}
	if copyFilesInAll < 5000 {
		test.Errorf("%s read %d truncated files in all builds, too few to prove anything", copyReader, copyFilesInAll)
	}
	// About 740 package directories: cohere's modules' and libraries/typescript_go/tsc's, each a fresh store's batch's.
	if len(whole.directories) < 600 || len(whole.batchDirectories) < 600 {
		test.Errorf("%d package directories walked and %d of them the batch's, too few to be cohere's tree",
			len(whole.directories), len(whole.batchDirectories))
	}
	// About 10,600 of the files the copy writes truncated are in the packages the listers read.
	if judgement.heldTruncated < 5000 {
		test.Errorf("both sides held %d Go files the copy holds truncated, too few to prove the listers read them",
			judgement.heldTruncated)
	}
}

// requireBatchRead fails, in verdicts too, each batch directory of whole that go/build's ImportDir did not read under
// the host's build, and each that holds a package under a build, by go/build's read of it, that a reader of that build
// did not read: go/build's and the copy's directory reads, go list's listing, and the in-process listings by go/build
// and the copy for a directory of the workspace's own modules, and under the host's build, for such a directory,
// listInProcess's listing.
//
// Mutates: verdicts gains each directory a reader did not read
func requireBatchRead(test *testing.T, whole *treeSide, verdicts *headerVerdicts) {
	test.Helper()
	// go/build's ImportDir of every batch directory under the host's build is compared as the host build's go/build
	// lister read it (readTreeSide).
	for _, directory := range whole.batchDirectories {
		if _, isRead := whole.builds[0].goBuildReads[directory]; !isRead {
			test.Errorf("%s: the batch directory %s was not read by %s", whole.read.builds[0], directory,
				importDirectoryReader)
			verdicts.fail(directory)
		}
	}
	for index, each := range whole.read.builds {
		built := whole.builds[index]
		for _, directory := range built.holding {
			var unread []string
			if _, isRead := built.goBuildReads[directory]; !isRead {
				unread = append(unread, goBuildReader)
			}
			if _, isRead := built.copyReads[directory]; !isRead {
				unread = append(unread, copyReader)
			}
			if !listingHolds(built.goList, directory) {
				unread = append(unread, goListReader)
			}
			// A directory of libraries/typescript_go/tsc is listed by go list alone (readSideBuild).
			if !whole.inSubmodule[directory] {
				if !listingHolds(built.goBuild, directory) {
					unread = append(unread, goBuildReader+"'s listing")
				}
				if !listingHolds(built.copied, directory) {
					unread = append(unread, copyReader+"'s listing")
				}
				if index == 0 && !listingHolds(whole.hostListed, directory) {
					unread = append(unread, "listInProcess")
				}
			}
			if len(unread) > 0 {
				test.Errorf("%s: %s holds a package of the batch that %s did not read", each, directory,
					strings.Join(unread, ", "))
				verdicts.fail(directory)
			}
		}
	}
}

// listingHolds reports whether listed lists a package in directory.
func listingHolds(listed *listing, directory string) bool {
	return listed != nil && slices.ContainsFunc(listed.packages, func(listedPackage *listedPackage) bool {
		return listedPackage.Directory == directory
	})
}

// requireReadsAlike fails unless reader's reads of every directory of the tree, below root, are the same over the copy,
// rerooted, as over the tree, naming reader, the build, the directory and the field, and fails in verdicts each
// directory read differently. A directory still below copiedBase is one no directory of the tree stands for, which
// fails every batch file. The toolchain's directories are left out: both sides read the same files there, and which
// of them a lister read turns on how far its prefetch of the standard library got.
//
// Mutates: verdicts gains each directory read differently
func requireReadsAlike(
	test *testing.T,
	reader string,
	each project.Build,
	root string,
	copiedBase string,
	truncated map[string]importedDirectory,
	whole map[string]importedDirectory,
	verdicts *headerVerdicts,
) {
	test.Helper()
	if !slices.Contains(headerReaders, reader) {
		test.Fatalf("%s is compared but not among headerReaders, which the guard of load's tests reads", reader)
	}
	for directory, truncatedRead := range truncated {
		if strings.HasPrefix(directory, copiedBase) {
			test.Errorf("%s, %s: %s is a directory of the copy no tree directory stands for", reader, each, directory)
			verdicts.failAll()
			continue
		}
		if !belowRoot(root, directory) {
			continue
		}
		wholeRead, isRead := whole[directory]
		if !isRead {
			test.Errorf("%s, %s: %s is read over the copy and not over the tree", reader, each, directory)
			verdicts.fail(directory)
			continue
		}
		if differences := packageDifferences(truncatedRead.Built, wholeRead.Built); differences != "" {
			test.Errorf("%s, %s: %s reads differently truncated: %s", reader, each, directory, differences)
			verdicts.fail(directory)
		}
		if truncatedRead.Error != wholeRead.Error {
			test.Errorf("%s, %s: %s reads with %s truncated and %s whole", reader, each, directory,
				truncatedRead.Error, wholeRead.Error)
			verdicts.fail(directory)
		}
	}
	for directory := range whole {
		if _, isRead := truncated[directory]; belowRoot(root, directory) && !isRead {
			test.Errorf("%s, %s: %s is read over the tree and not over the copy", reader, each, directory)
			verdicts.fail(directory)
		}
	}
}

// requireListingsAlike fails unless truncated is whole, package for package in order, with the same roots and the same
// packages only tests import, naming reader and the build, or both are nil, listing nothing. It fails in verdicts the
// directory of each package listed differently at the same place, and every batch file where the two differ in what
// they list or in its order, which is no one directory's.
//
// Mutates: verdicts gains each directory listed differently
func requireListingsAlike(
	test *testing.T,
	reader string,
	each project.Build,
	truncated *listing,
	whole *listing,
	verdicts *headerVerdicts,
) {
	test.Helper()
	if truncated == nil || whole == nil {
		if truncated != whole {
			test.Errorf("%s, %s: one side listed and the other listed nothing, over the copy %t and over the tree %t",
				reader, each, truncated != nil, whole != nil)
			verdicts.failAll()
		}
		return
	}
	if differences := listingDifferences(truncated, whole); differences != "" {
		test.Errorf("%s, %s: the listing over the copy differs from the tree's (theirs is go list's):\n%s",
			reader, each, differences)
		if len(truncated.packages) != len(whole.packages) {
			verdicts.failAll()
		}
		for index := range min(len(truncated.packages), len(whole.packages)) {
			truncatedPackage, wholePackage := truncated.packages[index], whole.packages[index]
			switch {
			case reflect.DeepEqual(truncatedPackage, wholePackage):
			case truncatedPackage.ImportPath == wholePackage.ImportPath:
				verdicts.fail(wholePackage.Directory)
			default:
				verdicts.failAll()
			}
		}
	}
	if !reflect.DeepEqual(truncated.roots, whole.roots) || !reflect.DeepEqual(truncated.testOnly, whole.testOnly) {
		test.Errorf("%s, %s: roots %v and test-only %v over the copy, %v and %v over the tree", reader, each,
			sortedKeys(truncated.roots), sortedKeys(truncated.testOnly), sortedKeys(whole.roots),
			sortedKeys(whole.testOnly))
		verdicts.failAll()
	}
}

// treeReads are how many directories of reads below root hold a package, and how many of their Go files the copy
// wrote truncated.
func treeReads(root string, treeCopy *truncatedCopy, reads map[string]importedDirectory) (int, int) {
	packages, files := 0, 0
	for directory, read := range reads {
		if !belowRoot(root, directory) || read.Built == nil || read.Built.Name == "" {
			continue
		}
		packages++
		for _, name := range slices.Concat(read.Built.GoFiles, read.Built.CgoFiles, read.Built.IgnoredGoFiles,
			read.Built.TestGoFiles, read.Built.XTestGoFiles) {
			if treeCopy.truncated[filepath.Join(directory, name)] {
				files++
			}
		}
	}
	return packages, files
}

// treePackages are how many packages of listed are below root, none for no listing.
func treePackages(root string, listed *listing) int {
	count := 0
	if listed == nil {
		return count
	}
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
