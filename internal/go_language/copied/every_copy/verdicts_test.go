package every_copy

import (
	"crypto/sha256"
	"encoding/hex"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/system-inc/cohere/internal/go_language/copied/upstream_text"
	"github.com/system-inc/cohere/internal/testing/verdict_store"
)

// plantedDirectory is upstream_text's planted copies of x/tools' driverutil/url.go, from this package's directory:
// faithful/url.go passes, and unmarked/url.go is the same copy with one line edited and no cohere: comment.
var plantedDirectory = filepath.Join("..", "upstream_text", "testdata")

// recordedUrl is the recorded path both planted copies name.
const recordedUrl = "golang.org/x/tools@v0.50.0/internal/analysis/driverutil/url.go"

// copyFixture is a tree of three Go files and a recorded tree for them, each below a directory of the test's own: a
// faithful copy (faithful.go), a copy with an unmarked edit (unmarked.go), a file of ours (ours.go), and the one
// recorded file the copies name with its SHA256SUMS.
type copyFixture struct {
	root     string
	recorded string
}

// writeCopyFixture writes a copyFixture from the planted copies and the recorded upstream text this package reads.
func writeCopyFixture(test *testing.T) copyFixture {
	test.Helper()
	fixture := copyFixture{root: test.TempDir(), recorded: test.TempDir()}
	for name, planted := range map[string]string{"faithful.go": "faithful", "unmarked.go": "unmarked"} {
		contents := readFixtureFile(test, filepath.Join(plantedDirectory, planted, "url.go"))
		writeFixtureFile(test, filepath.Join(fixture.root, "copies", name), contents)
	}
	writeFixtureFile(test, filepath.Join(fixture.root, "ours", "ours.go"),
		[]byte("package ours\n\n// Ours is a file of ours, which declares no copy.\nfunc Ours() {}\n"))
	writeRecordedText(test, fixture, readFixtureFile(test, filepath.Join(recordedDirectory,
		filepath.FromSlash(recordedUrl))))
	return fixture
}

// writeRecordedText makes fixture's recorded tree hold text as recordedUrl, with SHA256SUMS listing its digest.
func writeRecordedText(test *testing.T, fixture copyFixture, text []byte) {
	test.Helper()
	writeFixtureFile(test, filepath.Join(fixture.recorded, filepath.FromSlash(recordedUrl)), text)
	sum := sha256.Sum256(text)
	writeFixtureFile(test, filepath.Join(fixture.recorded, "SHA256SUMS"),
		[]byte(hex.EncodeToString(sum[:])+"  "+recordedUrl+"\n"))
}

// readFixtureFile is the file at path's bytes.
func readFixtureFile(test *testing.T, path string) []byte {
	test.Helper()
	contents, readError := os.ReadFile(path)
	if readError != nil {
		test.Fatal(readError)
	}
	return contents
}

// writeFixtureFile writes contents to path, making its directory.
func writeFixtureFile(test *testing.T, path string, contents []byte) {
	test.Helper()
	if makeError := os.MkdirAll(filepath.Dir(path), 0o755); makeError != nil {
		test.Fatal(makeError)
	}
	if writeError := os.WriteFile(path, contents, 0o644); writeError != nil {
		test.Fatal(writeError)
	}
}

// walkFixture walks fixture's tree as the reader walks the module, with its recorded tree.
func walkFixture(test *testing.T, fixture copyFixture) walkedTree {
	test.Helper()
	return walkTree(test, fixture.root, os.DirFS(fixture.recorded))
}

// judgeFixture judges batch of walked against fixture's recorded tree.
func judgeFixture(test *testing.T, fixture copyFixture, walked walkedTree, batch []verdict_store.Covered) ([]string,
	[]string) {
	test.Helper()
	upstream, recordedError := upstream_text.ReadRecorded(os.DirFS(fixture.recorded))
	if recordedError != nil {
		test.Fatal(recordedError)
	}
	return judgeCopies(upstream, walked, batch)
}

// digestsOf is each covered file's digest, by its path.
func digestsOf(walked walkedTree) map[string]string {
	digests := map[string]string{}
	for _, file := range walked.covered {
		digests[file.Path] = file.Digest
	}
	return digests
}

// requireMoved fails the test unless exactly the paths in moved have digests in after other than in before.
func requireMoved(test *testing.T, what string, before map[string]string, after map[string]string, moved ...string) {
	test.Helper()
	var changed []string
	for path, digest := range after {
		if before[path] != digest {
			changed = append(changed, path)
		}
	}
	slices.Sort(changed)
	slices.Sort(moved)
	if !slices.Equal(changed, moved) {
		test.Errorf("once %s, the digests of %v moved, want %v", what, changed, moved)
	}
}

// The reader's verdicts compose per file: on a fixture of a faithful copy, a copy with an unmarked edit and a file of
// ours, judging every file in one batch and judging each alone give the same verdicts, so a verdict the store keeps
// for one file holds whatever batch judged it. The faithful copy and ours pass, and the unmarked copy fails, naming its
// line.
func TestCopyVerdictsComposeOnAFixture(test *testing.T) {
	test.Parallel()
	fixture := writeCopyFixture(test)
	walked := walkFixture(test, fixture)
	together, togetherProblems := judgeFixture(test, fixture, walked, walked.covered)
	var alone []string
	var aloneProblems []string
	for _, file := range walked.covered {
		passed, problems := judgeFixture(test, fixture, walked, []verdict_store.Covered{file})
		alone = append(alone, passed...)
		aloneProblems = append(aloneProblems, problems...)
	}
	slices.Sort(together)
	slices.Sort(alone)
	want := []string{"copies/faithful.go", "ours/ours.go"}
	if !slices.Equal(together, want) || !slices.Equal(alone, want) {
		test.Errorf("judged together %v passed and alone %v, want %v", together, alone, want)
	}
	if !slices.Equal(togetherProblems, aloneProblems) || len(togetherProblems) != 1 ||
		!strings.HasPrefix(togetherProblems[0], "copies/unmarked.go:24: differs from golang.org/x/tools@v0.50.0") {
		test.Errorf("judged together the problems were %q and alone %q, want the unmarked copy's line 24 alone",
			togetherProblems, aloneProblems)
	}
}

// A verdict's key moves with everything it reads, and nothing else: a file of ours by its own bytes alone, and a copy
// by its bytes and by the recorded text it names, so a copy whose upstream text moved is judged again though its own
// bytes didn't. An unmarked edit planted in the faithful copy moves its key alone, and judged alone it fails, so a
// violation in the one changed file is red while every other file would replay. And the context moves with the
// recorded tree's SHA256SUMS. Red with the recorded text left out of a copy's key, or the copy's own bytes.
func TestACopysKeyMovesWithItsBytesAndItsRecordedText(test *testing.T) {
	test.Parallel()
	fixture := writeCopyFixture(test)
	before := digestsOf(walkFixture(test, fixture))
	contextBefore := everyCopyContext(test, fixture.recorded)

	writeFixtureFile(test, filepath.Join(fixture.root, "ours", "ours.go"),
		[]byte("package ours\n\n// Ours is a file of ours, edited.\nfunc Ours() {}\n"))
	edited := digestsOf(walkFixture(test, fixture))
	requireMoved(test, "ours.go was edited", before, edited, "ours/ours.go")

	writeFixtureFile(test, filepath.Join(fixture.root, "copies", "faithful.go"),
		readFixtureFile(test, filepath.Join(plantedDirectory, "unmarked", "url.go")))
	planted := walkFixture(test, fixture)
	requireMoved(test, "an unmarked edit was planted in faithful.go", edited, digestsOf(planted),
		"copies/faithful.go")
	moved := slices.IndexFunc(planted.covered, func(file verdict_store.Covered) bool {
		return file.Path == "copies/faithful.go"
	})
	passed, problems := judgeFixture(test, fixture, planted, planted.covered[moved:moved+1])
	if len(passed) != 0 || len(problems) != 1 || !strings.HasPrefix(problems[0], "copies/faithful.go:24: differs") {
		test.Errorf("judged alone, the planted copy passed %v with problems %q, want its line 24 to fail", passed,
			problems)
	}

	recordedText := readFixtureFile(test, filepath.Join(fixture.recorded, filepath.FromSlash(recordedUrl)))
	writeRecordedText(test, fixture, append(recordedText, []byte("// upstream's next release\n")...))
	requireMoved(test, "the recorded text moved", digestsOf(planted), digestsOf(walkFixture(test, fixture)),
		"copies/faithful.go", "copies/unmarked.go")
	if contextAfter := everyCopyContext(test, fixture.recorded); slices.Equal(contextBefore, contextAfter) {
		test.Errorf("the context stayed %q once SHA256SUMS moved", contextAfter)
	}
}

// Which files are copies and what each names come from the walk of every covered file, never from a judging, so the
// questions asked across files hold when the store replays every copy and the judge is handed nothing: here the
// fixture's two copies are found and name their recorded file with an empty batch judged. Red with the copies learned
// from the judged batch alone.
func TestTheQuestionsAcrossFilesReadEveryCoveredFile(test *testing.T) {
	test.Parallel()
	fixture := writeCopyFixture(test)
	walked := walkFixture(test, fixture)
	if passed, problems := judgeFixture(test, fixture, walked, nil); len(passed) != 0 || len(problems) != 0 {
		test.Fatalf("an empty batch passed %v with problems %q", passed, problems)
	}
	if want := []string{"copies/faithful.go", "copies/unmarked.go"}; !slices.Equal(walked.copies, want) {
		test.Errorf("the walk found the copies %v, want %v", walked.copies, want)
	}
	if !walked.named[recordedUrl] || len(walked.named) != 1 {
		test.Errorf("the copies name %v, want %s alone", walked.named, recordedUrl)
	}
}
