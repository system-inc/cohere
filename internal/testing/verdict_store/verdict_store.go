// Package verdict_store keeps a whole-tree reader's verdicts per file, so a test that judges every Go file of the tree
// judges again only the files whose content moved (#8036dsv).
//
// cohere's integrate job reruns a whole-tree reader's tests whenever any Go file it reads moves, and load's header
// differential then judged all of the tree's ten thousand Go files again, 2m43s under load, for the one that moved. A
// reader hands Judge the files it covers, each with the digest of its bytes. Judge replays the pass of every file this
// same test binary already passed at that digest, for the same reader under the same context, and hands the reader's
// judge only the rest, in one batch. A failure is never kept, so a file that failed is judged again on every run.
//
// The store is the directory `COHERE_VERDICT_STORE` names, which Judge only reads; unset or empty, there is none, and
// every file is judged. Judge writes to the directory `COHERE_VERDICT_PENDING` names, or to the store when that is
// unset, and the integrate job moves the pending files into the store only once the run's read proof passes, so a
// refused run's verdicts are never kept. Each binary, reader and context keep one file (storeFileName), written after
// each judging to hold exactly the covered files that passed, so a file the reader no longer covers drops out, and
// beside it the judging's count line (countFileName). Every file written, a temporary too, is named opening with the
// binary's digest. A verdict is keyed on the test
// binary's own digest, so any change to the code that judges, or to anything linked into it, starts from an empty
// store. Whatever the store can't vouch for, an unreadable or malformed file or a doubtful covered list, is judged
// afresh with the reason logged: the store only ever skips a judging it can show was already done.
package verdict_store

import (
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"testing"
)

// StoreVariable names the directory verdicts are read from.
const StoreVariable = "COHERE_VERDICT_STORE"

// PendingVariable names the directory verdicts and counts are written to, which must already be there. Unset or
// empty, they are written to StoreVariable's directory.
const PendingVariable = "COHERE_VERDICT_PENDING"

// Count is what one Judge did: how many covered files it handed the judge, how many it replayed, and how many were
// covered, Judged and Replayed together.
type Count struct {
	Judged   int
	Replayed int
	Covered  int
}

// executableDigest is the SHA-256 of the running test binary's bytes, in hex, read once a process.
var executableDigest = sync.OnceValues(func() (string, error) {
	path, pathError := os.Executable()
	if pathError != nil {
		return "", pathError
	}
	executable, openError := os.Open(path)
	if openError != nil {
		return "", openError
	}
	// Ignored: the file is only read, so its close has nothing left to lose.
	defer func() { _ = executable.Close() }()
	hash := sha256.New()
	if _, copyError := io.Copy(hash, executable); copyError != nil {
		return "", copyError
	}
	return hex.EncodeToString(hash.Sum(nil)), nil
})

// Judge has judge judge each of covered whose pass reader can't replay from the store under context, and returns what
// it judged and replayed. judge is handed every such file in one batch and returns the paths that passed; a file it
// fails it reports itself through test.Errorf and leaves out. A judge that ends the test, through test.Fatal or a
// panic, keeps nothing of this run. context must hold every setting of the judge's own that could change a verdict,
// since a verdict replays only under the same context, and one reader and context judge once a process.
func Judge(
	test *testing.T,
	reader string,
	context []string,
	covered []Covered,
	judge func(test *testing.T, fresh []Covered) []string,
) Count {
	test.Helper()
	readDirectory, writeDirectory, binaryDigest := os.Getenv(StoreVariable), os.Getenv(PendingVariable), ""
	// A hand run, or a test of the store's own, names a store and no pending directory, and keeps its verdicts there.
	if writeDirectory == "" {
		writeDirectory = readDirectory
	}
	if writeDirectory != "" {
		digest, digestError := executableDigest()
		if digestError != nil {
			test.Logf("verdict store %s: judging every covered file fresh and writing nothing, since the test "+
				"binary's digest can't be read: %v", reader, digestError)
			readDirectory, writeDirectory = "", ""
		}
		binaryDigest = digest
	}
	count, _ := judgeIn(test, processClaims, readDirectory, writeDirectory, binaryDigest, reader, context, covered,
		judge)
	return count
}

// judgeIn is Judge reading the store in readDirectory and writing to writeDirectory, each empty for none, for the
// binary of binaryDigest, with reader and context claimed in claimed, so this package's tests run on directories of
// their own, as a binary of their choosing, and as many processes as they make claims. It returns the count and each
// doubt it logged: a reason it judged fresh what the store might have replayed, or kept or counted nothing.
func judgeIn(
	test *testing.T,
	claimed *claims,
	readDirectory string,
	writeDirectory string,
	binaryDigest string,
	reader string,
	context []string,
	covered []Covered,
	judge func(test *testing.T, fresh []Covered) []string,
) (Count, []string) {
	test.Helper()
	doubts := []string{}
	doubt := func(format string, arguments ...any) {
		test.Helper()
		reason := fmt.Sprintf(format, arguments...)
		doubts = append(doubts, reason)
		test.Logf("verdict store %s: %s", reader, reason)
	}
	// named says this judging's files have names of their own: a store or pending directory, a context, the reader
	// and context claimed by no other judging of this process, and a binary digest to open each name with.
	named := readDirectory != "" || writeDirectory != ""
	if len(context) == 0 {
		test.Errorf("verdict store %s: the context is empty, and it must hold the judge's own settings", reader)
		named = false
	}
	if !claimed.claim(reader, context) {
		test.Errorf("verdict store %s: this reader already judged under context %q in this process, and a second "+
			"judging could race the first on one store file", reader, context)
		named = false
	}
	if named && !isDigest(binaryDigest) {
		doubt("judging every covered file fresh, since the test binary's digest %q is no SHA-256", binaryDigest)
		named = false
	}
	// stored says verdicts are read and written this call: the files are named, and nothing of covered is in doubt.
	stored := named
	if stored {
		if problem := coveredProblem(covered); problem != "" {
			doubt("judging every covered file fresh, since %s", problem)
			stored = false
		}
	}
	name, kept := storeFileName(binaryDigest, reader, context), map[string]string{}
	if stored && readDirectory != "" {
		read, readError := readStoreFile(filepath.Join(readDirectory, name))
		if readError != nil {
			// The file is still rewritten below from this run's verdicts, so one malformed file costs one run.
			doubt("judging every covered file fresh, since %v", readError)
		} else {
			kept = read
		}
	}

	fresh, replayed := []Covered{}, []Covered{}
	for _, file := range covered {
		if digest, isKept := kept[file.Path]; isKept && digest == file.Digest {
			replayed = append(replayed, file)
		} else {
			fresh = append(fresh, file)
		}
	}
	passed := map[string]bool{}
	if len(fresh) > 0 {
		handed := map[string]bool{}
		for _, file := range fresh {
			handed[file.Path] = true
		}
		// The judge gets a copy, so a judge that sorts or edits its batch can't move what is written back.
		for _, path := range judge(test, slices.Clone(fresh)) {
			if !handed[path] {
				test.Errorf("verdict store %s: the judge returned %q as passed, a path it wasn't handed", reader, path)
				continue
			}
			passed[path] = true
		}
	}

	count := Count{Judged: len(fresh), Replayed: len(replayed), Covered: len(covered)}
	line := countLine(reader, count)
	test.Logf("%s", line)
	if count.Judged+count.Replayed != count.Covered {
		test.Errorf("verdict store %s: judged %d and replayed %d, which is not the %d covered", reader, count.Judged,
			count.Replayed, count.Covered)
	}
	if stored && writeDirectory != "" {
		keep := slices.Clone(replayed)
		for _, file := range fresh {
			if passed[file.Path] {
				keep = append(keep, file)
			}
		}
		if writeError := writeStoreFile(writeDirectory, name, keep); writeError != nil {
			doubt("keeping none of this run's verdicts for the next, since %v", writeError)
		}
	}
	// The count is written even when covered is in doubt, since it is as true then, and the job says it either way.
	if named && writeDirectory != "" {
		countName := countFileName(binaryDigest, reader, context)
		if writeError := writeByRename(writeDirectory, countName, line+"\n"); writeError != nil {
			doubt("writing no count for the job to say, since %v", writeError)
		}
	}
	return count, doubts
}

// countLine is the line a judging logs and writes beside its verdicts: `verdict store <reader>: judged N, replayed M,
// of T covered`.
func countLine(reader string, count Count) string {
	return fmt.Sprintf("verdict store %s: judged %d, replayed %d, of %d covered", reader, count.Judged, count.Replayed,
		count.Covered)
}

// coveredProblem is why covered can't be kept in a store file, or empty when it can: a path named twice, which would
// leave which of its digests passed in doubt, an empty path, one a line can't hold, or a digest that is none.
func coveredProblem(covered []Covered) string {
	seen := map[string]bool{}
	for _, file := range covered {
		switch {
		case seen[file.Path]:
			return fmt.Sprintf("%q is covered twice", file.Path)
		case file.Path == "":
			return "a covered file's path is empty"
		case strings.Contains(file.Path, "\n"):
			return fmt.Sprintf("%q holds a newline, which a store file's line can't", file.Path)
		case !isDigest(file.Digest):
			return fmt.Sprintf("%q's digest %q is no SHA-256", file.Path, file.Digest)
		}
		seen[file.Path] = true
	}
	return ""
}
