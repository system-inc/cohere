package every_copy

import (
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"testing/fstest"

	"github.com/system-inc/cohere/internal/go_language/copied/upstream_text"
	"github.com/system-inc/cohere/internal/testing/dot_directories"
	"github.com/system-inc/cohere/internal/testing/verdict_store"
	"github.com/system-inc/cohere/internal/typescript_submodule"
)

// everyCopyReader names this reader's verdicts in the verdict store (#hzckpge).
const everyCopyReader = "every_copy"

// walkedTree is what the walk of a tree learns of every Go file it covers: each one's Covered for the verdict store,
// and of the files that declare a copy, their contents, which only a judging of them reads again, and the recorded
// path each names. Which files are copies and what they name come from every file's header on every run, never from a
// judging, so the questions asked across files hold whether a copy was judged or replayed.
type walkedTree struct {
	covered []verdict_store.Covered
	// copies are the slash paths, below the tree's root, of the files that declare a copy, sorted.
	copies []string
	// named are the recorded paths the copies name, each one a copy's header names.
	named map[string]bool
	// contents are the copies' bytes, by slash path.
	contents map[string][]byte
}

// walkTree walks root for every Go file outside skippedDirectories, dotted directories and the compiler submodule at
// typescript_submodule.Path, and returns what it learns of each (walkedTree), its copies keyed by the upstream text
// recorded holds for them (coveredFile).
func walkTree(test *testing.T, root string, recorded fs.FS) walkedTree {
	test.Helper()
	walked := walkedTree{named: map[string]bool{}, contents: map[string][]byte{}}
	compiler := filepath.Join(root, filepath.FromSlash(typescript_submodule.Path))
	walkError := filepath.WalkDir(root, func(path string, entry fs.DirEntry, pathError error) error {
		if pathError != nil {
			return pathError
		}
		if entry.IsDir() {
			if path != root && (strings.HasPrefix(entry.Name(), ".") || path == compiler ||
				slices.Contains(skippedDirectories, entry.Name())) {
				return filepath.SkipDir
			}
			return nil
		}
		if filepath.Ext(entry.Name()) != ".go" {
			return nil
		}
		contents, readError := os.ReadFile(path)
		if readError != nil {
			return readError
		}
		relative, relativeError := filepath.Rel(root, path)
		if relativeError != nil {
			return relativeError
		}
		slashPath := filepath.ToSlash(relative)
		covered, named, declared := coveredFile(recorded, slashPath, contents)
		walked.covered = append(walked.covered, covered)
		if declared {
			walked.copies = append(walked.copies, slashPath)
			walked.contents[slashPath] = contents
			if named != "" {
				walked.named[named] = true
			}
		}
		return nil
	})
	if walkError != nil {
		test.Fatalf("walking %s: %v", root, walkError)
	}
	slices.Sort(walked.copies)
	return walked
}

// The walk enters no directory whose name starts with a dot, at the root or below, which this reader's whole tree key
// leaves out on its word (whole_tree_readers' SkipsDotDirectories, #wk51swm): a Go file planted in each is never
// covered, and each is sealed, so a walk that lists one fails, while the file beside them is covered.
func TestItsWalkEntersNoDotDirectory(test *testing.T) {
	test.Parallel()
	root := test.TempDir()
	kept := dot_directories.Plant(test, root, "planted.go", "package planted\n")
	walked := walkTree(test, root, fstest.MapFS{})
	if len(walked.covered) != 1 || walked.covered[0].Path != kept {
		test.Errorf("the walk covered %v, want %s alone", walked.covered, kept)
	}
}

// everyCopyContext is what every verdict of this reader turns on beyond the files it covers: the recorded tree's
// SHA256SUMS, read from recordedDirectory, whose listing and digests decide whether a copy's recorded text is there
// and is the text it was, so no verdict replays once a line of it moves. What judges is the test binary, which the
// store keys every verdict on.
func everyCopyContext(test *testing.T, recordedDirectory string) []string {
	test.Helper()
	sums, readError := os.ReadFile(filepath.Join(recordedDirectory, "SHA256SUMS"))
	if readError != nil {
		test.Fatalf("reading the recorded tree's SHA256SUMS: %v", readError)
	}
	sum := sha256.Sum256(sums)
	return []string{"recorded SHA256SUMS " + hex.EncodeToString(sum[:])}
}

// coveredFile is the file at slashPath holding contents as the verdict store covers it, the recorded path its header
// names (empty when its header names none it can read), and whether it declares a copy. A file that declares none is
// covered by the digest of its bytes, which is all its verdict reads. A copy's verdict also reads the upstream text
// recorded for it, so a copy is covered by the digest of its bytes, the recorded path it names and that recorded
// file's bytes, read from recorded, and a copy whose recorded text moves is judged again though its own bytes didn't.
func coveredFile(recorded fs.FS, slashPath string, contents []byte) (verdict_store.Covered, string, bool) {
	header, declared, problem := upstream_text.Declared(slashPath, contents)
	own := verdict_store.CoveredFrom(slashPath, contents)
	if !declared {
		return own, "", false
	}
	named := ""
	if problem == "" {
		named = upstream_text.RecordedPath(header)
	}
	text, readError := fs.ReadFile(recorded, named)
	recordedDigest := "no recorded text"
	switch {
	case named == "":
		recordedDigest = "no header read"
	case readError == nil:
		sum := sha256.Sum256(text)
		recordedDigest = hex.EncodeToString(sum[:])
	case !errors.Is(readError, fs.ErrNotExist):
		recordedDigest = "unreadable: " + readError.Error()
	}
	// Each part is ended by a zero byte, which none of them can hold, so no two splits of one text are one key.
	sum := sha256.Sum256([]byte("copy\x00" + own.Digest + "\x00" + named + "\x00" + recordedDigest + "\x00"))
	return verdict_store.Covered{Path: slashPath, Digest: hex.EncodeToString(sum[:])}, named, true
}

// judgeCopies judges batch, files of the walk, against upstream: a file that declares no copy passes, since nothing in
// it is held to anything, and a copy passes when upstream_text.Check finds no problem with it. It returns the paths
// that passed and every problem found, each a sentence naming its file.
func judgeCopies(upstream upstream_text.Recorded, walked walkedTree, batch []verdict_store.Covered) ([]string,
	[]string) {
	var passed []string
	var problems []string
	for _, file := range batch {
		contents, isCopy := walked.contents[file.Path]
		if !isCopy {
			passed = append(passed, file.Path)
			continue
		}
		_, _, found := upstream_text.Check(upstream, file.Path, contents)
		if len(found) == 0 {
			passed = append(passed, file.Path)
		}
		problems = append(problems, found...)
	}
	return passed, problems
}
