//go:build unix

package main

import (
	"bytes"
	"crypto/sha1"
	"encoding/binary"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	treestamp "github.com/system-inc/steward-go/source/tree"
	"golang.org/x/sys/unix"
)

// keptIndexRepository is a repository whose commit holds base.txt, same.txt, an executable tool.sh, a symbolic link
// to base.txt and a gitlink, library, an empty directory on disk as an unpopulated submodule's is, and the git that
// runs in it, with no one's settings, as the fixture's own and as a gitReader. The link's time is put an hour back, so
// no write of the index in this test's second reads it as racy.
func keptIndexRepository(
	test *testing.T,
) (string, func(directory string, arguments ...string) string, gitReader) {
	test.Helper()
	repository, git := gitlinkRepository(test)
	writeFixtureFile(test, filepath.Join(repository, "same.txt"), "same\n")
	writeFixtureFile(test, filepath.Join(repository, "tool.sh"), "#!/bin/sh\n")
	if changeError := os.Chmod(filepath.Join(repository, "tool.sh"), 0o755); changeError != nil {
		test.Fatal(changeError)
	}
	link := filepath.Join(repository, "link.txt")
	if linkError := os.Symlink("base.txt", link); linkError != nil {
		test.Fatal(linkError)
	}
	past := unix.NsecToTimespec(time.Now().Add(-time.Hour).UnixNano())
	if changeError := unix.UtimesNanoAt(unix.AT_FDCWD, link, []unix.Timespec{past, past},
		unix.AT_SYMLINK_NOFOLLOW); changeError != nil {
		test.Fatal(changeError)
	}
	git(repository, "add", ".")
	git(repository, "update-index", "--add", "--cacheinfo", "160000,"+git(repository, "rev-parse", "HEAD")+",library")
	git(repository, "commit", "-q", "-m", "files, a link and a gitlink")
	if makeError := os.Mkdir(filepath.Join(repository, "library"), 0o755); makeError != nil {
		test.Fatal(makeError)
	}
	// The fixture's git fails the test on any exit but 0, so the reader's error is always nil.
	return repository, git, func(directory string, arguments ...string) (string, error) {
		test.Helper()
		return git(directory, arguments...), nil
	}
}

// keptIndexEnvironment is the environment a check of a tree against its commit runs git in, with no one's settings.
func keptIndexEnvironment() []string {
	return append(os.Environ(), "GIT_CONFIG_GLOBAL=/dev/null", "GIT_CONFIG_NOSYSTEM=1")
}

// keptIndexBlob is the commit's entry at path in repository, as keptIndexEntries reads it.
func keptIndexBlob(test *testing.T, repository string, git func(string, ...string) string, path string) keptBlob {
	test.Helper()
	entries, entriesError := keptIndexEntries(git(repository, "ls-tree", "-r", "-z", "--full-tree", "HEAD"))
	if entriesError != nil {
		test.Fatalf("listing the commit: %v", entriesError)
	}
	for _, entry := range entries {
		if entry.blob.path == path {
			return entry.blob
		}
	}
	test.Fatalf("the commit holds no %s", path)
	return keptBlob{}
}

// The index the copy writes is one git reads as its own: every entry at stage 0 with the tree's mode and id, every
// proven file's and link's stat as an lstat gives it after the write, the gitlink's the zero stat, as `read-tree`
// writes one, every flag word clean, and nothing git reads as changed: `git diff-files`, which never hashes, exits 0,
// and `git status` says nothing, with no refresh run.
func TestGitReadsTheKeptIndexBack(test *testing.T) {
	test.Parallel()
	repository, git, reader := keptIndexRepository(test)
	if _, indexError := writeCheckoutIndex(reader, &copyTimes{}, keptCheckout{place: repository, commit: "HEAD"},
		keptIndexLater); indexError != nil {
		test.Fatal(indexError)
	}
	listing := git(repository, "ls-tree", "-r", "--full-tree", "HEAD")
	staged := git(repository, "ls-files", "-s")
	want := []string{}
	for _, line := range strings.Split(listing, "\n") {
		header, path, _ := strings.Cut(line, "\t")
		fields := strings.Fields(header)
		want = append(want, fields[0]+" "+fields[2]+" 0\t"+path)
	}
	if lines := strings.Split(staged, "\n"); !slices.Equal(lines, want) {
		test.Errorf("git lists the index's entries as\n%s\nnot\n%s", staged, strings.Join(want, "\n"))
	}
	debug := git(repository, "ls-files", "--debug")
	read := map[string]string{}
	for _, entry := range strings.SplitAfter(debug+"\n", "flags: 0\n") {
		path, fields, _ := strings.Cut(entry, "\n")
		read[path] = fields
	}
	for _, path := range []string{"base.txt", "same.txt", "tool.sh", "link.txt", "library"} {
		var status unix.Stat_t
		if statError := unix.Lstat(filepath.Join(repository, path), &status); statError != nil {
			test.Fatal(statError)
		}
		stat := keptStatOf(&status)
		if path == "library" {
			stat = keptStat{}
		}
		fields := fmt.Sprintf("  ctime: %d:%d\n  mtime: %d:%d\n  dev: %d\tino: %d\n  uid: %d\tgid: %d\n  size: %d\t"+
			"flags: 0\n", uint32(stat.changedSeconds), uint32(stat.changedNanoseconds), uint32(stat.modifiedSeconds),
			uint32(stat.modifiedNanoseconds), uint32(stat.device), uint32(stat.inode), stat.user, stat.group,
			uint32(stat.size))
		if read[path] != fields {
			test.Errorf("git reads %s's entry as\n%s\nnot\n%s", path, read[path], fields)
		}
	}
	if tags := git(repository, "ls-files", "-v"); strings.Count(tags, "H ") != len(want) {
		test.Errorf("git tags the index's entries\n%s\nnot each H, a file it checks", tags)
	}
	// The fixture's git fails the test on any exit but 0.
	git(repository, "diff-files", "--quiet")
	if status := git(repository, "status", "--porcelain"); status != "" {
		test.Errorf("git status says %q after the index is written", status)
	}
}

// A file of the blob's size whose bytes aren't the blob's, its time put back to the blob's stamp, so its stat reads
// as the stamped file's, is never proven: the settle's checkout writes it, and the tree is the commit's byte for byte.
func TestAPlantedDifferingFileIsWrittenByTheSettle(test *testing.T) {
	test.Parallel()
	repository, git, reader := keptIndexRepository(test)
	same := filepath.Join(repository, "same.txt")
	writeFixtureFile(test, same, "sane\n")
	stamp, timeError := treestamp.ObjectTime(keptIndexBlob(test, repository, git, "same.txt").id)
	if timeError != nil {
		test.Fatal(timeError)
	}
	if changeError := os.Chtimes(same, stamp, stamp); changeError != nil {
		test.Fatal(changeError)
	}
	if _, doubt := settleWorkingFiles(reader, &copyTimes{}, keptCheckout{place: repository,
		commit: "HEAD"}, time.Now, giveTreeBack); doubt != "" {
		test.Fatalf("the settle doubted: %s", doubt)
	}
	checkTreeIsCommit(test, keptIndexEnvironment(), repository, repository, "HEAD")
}

// A symbolic link standing where the commit holds a file or a submodule, which only something the last job ran could
// have put there, is found by the proof's own lstat of the path and named with what the commit holds there, and the
// settle doubts the files for it before its checkout, which leaves both links standing; the commit's own link,
// link.txt, is never named. Cohere's settle says the doubt as itself, and TypeScript's names its files first, so the
// copy's account says whose links they are. TestAKeptTreesLinkWhereAFileStoodIsCopiedAfresh moves a link where a file
// and a directory stood through a whole job, and TestAProofNeverReadsThroughADirectorySwappedForALink proves the files
// beneath a directory swapped for one.
func TestALinkWhereTheCommitHoldsAFileOrASubmoduleIsADoubt(test *testing.T) {
	test.Parallel()
	links := "2 symbolic link(s) stand where the merge tracks no link: library where the merge has a submodule, " +
		"same.txt where the merge has a file"
	for _, row := range []struct {
		name  string
		label string
		doubt string
	}{
		{"cohere's", "", links},
		{"TypeScript's", "TypeScript ", "its TypeScript files: " + links},
	} {
		test.Run(row.name, func(test *testing.T) {
			test.Parallel()
			repository, _, reader := keptIndexRepository(test)
			outside := test.TempDir()
			for _, path := range []string{"same.txt", "library"} {
				swapped := filepath.Join(repository, path)
				if swapError := errors.Join(os.RemoveAll(swapped), os.Symlink(outside, swapped)); swapError != nil {
					test.Fatal(swapError)
				}
			}
			_, doubt := settleWorkingFiles(reader, &copyTimes{}, keptCheckout{label: row.label, place: repository,
				commit: "HEAD"}, keptIndexLater, giveTreeBack)
			if doubt != row.doubt {
				test.Errorf("the settle doubted %q, not %q", doubt, row.doubt)
			}
			for _, path := range []string{"same.txt", "library"} {
				if information, statError := os.Lstat(filepath.Join(repository, path)); statError != nil ||
					information.Mode()&os.ModeSymlink == 0 {
					test.Errorf("%s is no longer the link the test put there, so the checkout ran: %v", path,
						statError)
				}
			}
		})
	}
}

// keptIndexRoot is an os.Root of repository's checkout, as the proof reads one, closed once the test is done.
func keptIndexRoot(test *testing.T, repository string) *os.Root {
	test.Helper()
	root, openError := os.OpenRoot(repository)
	if openError != nil {
		test.Fatal(openError)
	}
	test.Cleanup(func() {
		if closeError := root.Close(); closeError != nil {
			test.Error(closeError)
		}
	})
	return root
}

// keptIndexLater is a clock an hour ahead, for a test whose fixture files were written moments ago and must still be
// proven: keptRecentChange refuses any file changed within a second of the clock, and no test can move a change time
// back.
func keptIndexLater() time.Time {
	return time.Now().Add(time.Hour)
}

// keptRewrite rewrites the file at path with bytes of its own size that aren't its own, and puts its modification time
// back, so only its change time can say it moved.
func keptRewrite(test *testing.T, path string) {
	test.Helper()
	stamped := statusOf(test, path)
	writeFixtureFile(test, path, "sane\n")
	if changeError := unix.UtimesNano(path, []unix.Timespec{stamped.modified, stamped.modified}); changeError != nil {
		test.Fatal(changeError)
	}
}

// A file rewritten while it is verified, after its bytes are read and before the stat after the read, the same size
// and its time put back, is unproven, since the stats before and after the read disagree; left alone, it is proven.
// The clock is an hour on, so keptRecentChange never decides, and the rewrite waits 20 ms first, longer than any tick
// of the clock Linux stamps change times from, so the two stats can tell it.
func TestAFileChangedAsItIsHashedIsUnproven(test *testing.T) {
	test.Parallel()
	repository, git, _ := keptIndexRepository(test)
	blob := keptIndexBlob(test, repository, git, "same.txt")
	root := keptIndexRoot(test, repository)
	buffer := make([]byte, 64*1024)
	if _, proven := verifyKeptFile(root, "same.txt", blob, buffer, nil, keptIndexLater); !proven {
		test.Fatal("same.txt, left alone, is unproven")
	}
	rewrite := func(path string) {
		time.Sleep(20 * time.Millisecond)
		keptRewrite(test, path)
	}
	if stat, proven := verifyKeptFile(root, "same.txt", blob, buffer, rewrite, keptIndexLater); proven {
		test.Errorf("same.txt, rewritten as it was hashed, is proven with %+v", stat)
	}
}

// A file whose change time is within keptRecentChange of the clock is unproven, whatever its two stats say: on Linux a
// rewrite in the read's own tick, its time put back, leaves them alike (#7dc333b). Here same.txt is stamped and proven
// under a clock an hour on, then verified twice under a clock standing at its change time, so the second is never up
// however slow the machine: left alone, its stamp is too recent; rewritten as it is hashed, with no wait, so the stats
// may well agree, it is unproven all the same.
func TestARecentlyChangedKeptFileIsUnproven(test *testing.T) {
	test.Parallel()
	repository, git, _ := keptIndexRepository(test)
	blob := keptIndexBlob(test, repository, git, "same.txt")
	root := keptIndexRoot(test, repository)
	buffer := make([]byte, 64*1024)
	if _, proven := verifyKeptFile(root, "same.txt", blob, buffer, nil, keptIndexLater); !proven {
		test.Fatal("same.txt, left alone under a clock an hour on, is unproven")
	}
	status := statusOf(test, filepath.Join(repository, "same.txt"))
	stamped := func() time.Time { return time.Unix(status.changed.Unix()) }
	if stat, proven := verifyKeptFile(root, "same.txt", blob, buffer, nil, stamped); proven {
		test.Errorf("same.txt, stamped as the clock reads, is proven with %+v", stat)
	}
	rewrite := func(path string) {
		keptRewrite(test, path)
	}
	if stat, proven := verifyKeptFile(root, "same.txt", blob, buffer, rewrite, stamped); proven {
		test.Errorf("same.txt, rewritten as it was hashed, is proven with %+v", stat)
	}
}

// The margin itself is a second, not a clock's tick: a file changed half a second before the clock is unproven, and one
// changed a second and a half before it is proven. Both clocks are read from the file's own change time, so a margin
// cut to zero, or to the few milliseconds of Linux's tick, fails the first, and one widened past a second and a half
// fails the second.
func TestTheRecentChangeMarginIsASecond(test *testing.T) {
	test.Parallel()
	repository, git, _ := keptIndexRepository(test)
	blob := keptIndexBlob(test, repository, git, "same.txt")
	path := filepath.Join(repository, "same.txt")
	root := keptIndexRoot(test, repository)
	buffer := make([]byte, 64*1024)
	if _, proven := verifyKeptFile(root, "same.txt", blob, buffer, nil, keptIndexLater); !proven {
		test.Fatal("same.txt, left alone under a clock an hour on, is unproven")
	}
	status := statusOf(test, path)
	changed := time.Unix(status.changed.Unix())
	for _, row := range []struct {
		after  time.Duration
		proven bool
	}{
		{500 * time.Millisecond, false},
		{1500 * time.Millisecond, true},
	} {
		clock := func() time.Time { return changed.Add(row.after) }
		if _, proven := verifyKeptFile(root, "same.txt", blob, buffer, nil, clock); proven != row.proven {
			test.Errorf("same.txt, changed %v before the clock, is proven %t, not %t", row.after, proven, row.proven)
		}
	}
}

// The stat a proven file's entry holds is the one after its stamp: the stamp moves its change time, which git
// compares, so a stat from before it would have git read every stamped file as changed.
func TestAKeptFilesStatIsTheOneAfterItsStamp(test *testing.T) {
	test.Parallel()
	repository, git, _ := keptIndexRepository(test)
	blob := keptIndexBlob(test, repository, git, "same.txt")
	path := filepath.Join(repository, "same.txt")
	root := keptIndexRoot(test, repository)
	stamp, timeError := treestamp.ObjectTime(blob.id)
	if timeError != nil {
		test.Fatal(timeError)
	}
	before := statusOf(test, path)
	stat, proven := verifyKeptFile(root, "same.txt", blob, make([]byte, 64*1024), nil, keptIndexLater)
	after := statusOf(test, path)
	if changedSeconds, changedNanoseconds := after.changed.Unix(); !proven || after.changed == before.changed ||
		stat.changedSeconds != changedSeconds || stat.changedNanoseconds != changedNanoseconds ||
		!keptModifiedAt(stat, stamp) {
		test.Errorf("same.txt is proven %t with %+v; its change time was %+v before the stamp and %+v after it, and "+
			"its stamp is %v", proven, stat, before.changed, after.changed, stamp)
	}
}

// keptIndexRead is one entry of an index as readKeptIndex reads it: its ten stat and mode words, its id, its flags and
// its path.
type keptIndexRead struct {
	words  [10]uint32
	object [sha1.Size]byte
	flags  uint16
	path   string
}

// readKeptIndex reads contents as git's index format version 2, failing the test unless it is exactly a header, its
// entries and the sha1 of them, no extension between.
func readKeptIndex(test *testing.T, contents []byte) []keptIndexRead {
	test.Helper()
	if len(contents) < 32 || string(contents[:4]) != "DIRC" || binary.BigEndian.Uint32(contents[4:8]) != 2 {
		test.Fatalf("the index opens %q, not version 2's header", contents[:min(len(contents), 12)])
	}
	entries := []keptIndexRead{}
	offset := 12
	for range binary.BigEndian.Uint32(contents[8:12]) {
		entry := keptIndexRead{}
		for word := range entry.words {
			entry.words[word] = binary.BigEndian.Uint32(contents[offset+4*word:])
		}
		entry.object = [sha1.Size]byte(contents[offset+40 : offset+60])
		entry.flags = binary.BigEndian.Uint16(contents[offset+60:])
		name := contents[offset+62:]
		entry.path = string(name[:bytes.IndexByte(name, 0)])
		entries = append(entries, entry)
		offset += (62 + len(entry.path) + 8) &^ 7
	}
	if trailer := sha1.Sum(contents[:offset]); !bytes.Equal(contents[offset:], trailer[:]) {
		test.Errorf("%d bytes follow the index's entries, not only their sha1: an extension, or a trailer that isn't "+
			"theirs", len(contents)-offset)
	}
	return entries
}

// Every entry of the index the copy writes has flags holding only its path's length: none assume-valid, none extended,
// so none skip-worktree, all at stage 0, and no extension follows the entries.
func TestTheKeptIndexsFlagsHoldOnlyThePathsLength(test *testing.T) {
	test.Parallel()
	repository, _, reader := keptIndexRepository(test)
	if _, indexError := writeCheckoutIndex(reader, &copyTimes{}, keptCheckout{place: repository, commit: "HEAD"},
		keptIndexLater); indexError != nil {
		test.Fatal(indexError)
	}
	contents, readError := os.ReadFile(filepath.Join(repository, ".git", "index"))
	if readError != nil {
		test.Fatal(readError)
	}
	entries := readKeptIndex(test, contents)
	if len(entries) != 5 {
		test.Errorf("the index holds %d entries, not the commit's 5", len(entries))
	}
	for _, entry := range entries {
		if entry.flags != uint16(len(entry.path)) {
			test.Errorf("%s's flags are %#04x, not its path's length alone", entry.path, entry.flags)
		}
	}
}

// A proven entry whose modification time is in the second the index is written in, or after it, is written with the
// zero stat, which git would read as racy; one before it keeps its stat. The clock is a seam, set here to the second of
// the latest stamped file's time, so that file is written with no stat, and so is the link, whose time is this year's.
func TestARacyKeptEntryIsWrittenWithNoStat(test *testing.T) {
	test.Parallel()
	repository, git, _ := keptIndexRepository(test)
	listing := git(repository, "ls-tree", "-r", "-z", "--full-tree", "HEAD")
	entries, entriesError := keptIndexEntries(listing)
	if entriesError != nil {
		test.Fatal(entriesError)
	}
	if standing, removed, closeError := proveKeptEntries(keptIndexRoot(test, repository), entries, nil,
		keptIndexLater); closeError != nil || len(standing) > 0 || len(removed) > 0 {
		test.Fatalf("the proof found links standing at %q and removed %q (%v)", standing, removed, closeError)
	}
	latest := ""
	written := time.Time{}
	for _, entry := range entries {
		if entry.blob.mode != 0o120000 && entry.blob.mode != 0o160000 &&
			time.Unix(entry.stat.modifiedSeconds, 0).After(written) {
			latest, written = entry.blob.path, time.Unix(entry.stat.modifiedSeconds, 0)
		}
	}
	index := filepath.Join(test.TempDir(), "index")
	if _, writeError := writeKeptIndex(index, entries, func() time.Time { return written }); writeError != nil {
		test.Fatal(writeError)
	}
	contents, readError := os.ReadFile(index)
	if readError != nil {
		test.Fatal(readError)
	}
	for _, read := range readKeptIndex(test, contents) {
		zero := read.words[0] == 0 && read.words[2] == 0 && read.words[5] == 0 && read.words[9] == 0
		if wantZero := read.path == latest || read.path == "link.txt" || read.path == "library"; zero != wantZero {
			test.Errorf("%s's entry is written with the words %v at %v, and the zero stat is wanted %t", read.path,
				read.words, written, wantZero)
		}
	}
}

// keptIndexBulk is how many files of keptIndexBulkBytes keptIndexBulkRepository commits, so each of the proof's
// workers, one for every core, still has files to take while the others start, and they prove side by side: with the
// five entries of keptIndexRepository, how many ran at once was the scheduler's to say.
const keptIndexBulk = 64

// keptIndexBulkBytes is the size of each of keptIndexBulkRepository's files.
const keptIndexBulkBytes = 256 * 1024

// keptIndexBulkRepository is a repository whose commit holds base.txt and keptIndexBulk files under bulk, each of
// keptIndexBulkBytes and its own bytes, and the git that runs in it, with no one's settings, as the fixture's own and
// as a gitReader.
func keptIndexBulkRepository(
	test *testing.T,
) (string, func(directory string, arguments ...string) string, gitReader) {
	test.Helper()
	repository, git := gitlinkRepository(test)
	for index := range keptIndexBulk {
		line := fmt.Sprintf("bulk file %02d\n", index)
		writeFixtureFile(test, keptIndexBulkPath(repository, index), strings.Repeat(line, keptIndexBulkBytes/len(line)))
	}
	git(repository, "add", ".")
	git(repository, "commit", "-q", "-m", "bulk files")
	// The fixture's git fails the test on any exit but 0, so the reader's error is always nil.
	return repository, git, func(directory string, arguments ...string) (string, error) {
		test.Helper()
		return git(directory, arguments...), nil
	}
}

// keptIndexBulkPath is the path of keptIndexBulkRepository's file index in repository.
func keptIndexBulkPath(repository string, index int) string {
	return filepath.Join(repository, "bulk", fmt.Sprintf("%02d.txt", index))
}

// Every file of a checkout of dozens left as its commit wrote them is proven, its workers proving side by side: each
// entry of the index written holds its file's stat, and git reads nothing as changed, with no refresh run.
func TestEveryFileOfABulkCheckoutIsProvenInItsIndex(test *testing.T) {
	test.Parallel()
	repository, git, reader := keptIndexBulkRepository(test)
	if _, indexError := writeCheckoutIndex(reader, &copyTimes{}, keptCheckout{place: repository, commit: "HEAD"},
		keptIndexLater); indexError != nil {
		test.Fatal(indexError)
	}
	contents, readError := os.ReadFile(filepath.Join(repository, ".git", "index"))
	if readError != nil {
		test.Fatal(readError)
	}
	entries := readKeptIndex(test, contents)
	if len(entries) != 1+keptIndexBulk {
		test.Errorf("the index holds %d entries, not the commit's %d", len(entries), 1+keptIndexBulk)
	}
	for _, entry := range entries {
		if entry.words[0] == 0 && entry.words[2] == 0 && entry.words[5] == 0 && entry.words[9] == 0 {
			test.Errorf("%s's entry holds the zero stat, so it wasn't proven", entry.path)
		}
	}
	// The fixture's git fails the test on any exit but 0.
	git(repository, "diff-files", "--quiet")
	if status := git(repository, "status", "--porcelain"); status != "" {
		test.Errorf("git status says %q after the index is written", status)
	}
}

// Among dozens of files proven side by side, one of its blob's size whose bytes aren't the blob's and one whose
// owner's executable bit isn't its blob's mode are each unproven, holding the zero stat, and every other file is
// proven: no worker's verdict on one file lands on another's.
func TestAChangedFileAmongABulkCheckoutsIsUnproven(test *testing.T) {
	test.Parallel()
	repository, git, _ := keptIndexBulkRepository(test)
	differing := keptIndexBulkPath(repository, 17)
	contents, readError := os.ReadFile(differing)
	if readError != nil {
		test.Fatal(readError)
	}
	contents[0] = 'B'
	writeFixtureFile(test, differing, string(contents))
	executable := keptIndexBulkPath(repository, 42)
	if changeError := os.Chmod(executable, 0o755); changeError != nil {
		test.Fatal(changeError)
	}
	entries, entriesError := keptIndexEntries(git(repository, "ls-tree", "-r", "-z", "--full-tree", "HEAD"))
	if entriesError != nil {
		test.Fatal(entriesError)
	}
	if standing, removed, closeError := proveKeptEntries(keptIndexRoot(test, repository), entries, nil,
		keptIndexLater); closeError != nil || len(standing) > 0 || len(removed) > 0 {
		test.Fatalf("the proof found links standing at %q and removed %q (%v)", standing, removed, closeError)
	}
	unproven := map[string]bool{"bulk/17.txt": true, "bulk/42.txt": true}
	for _, entry := range entries {
		if entry.proven == unproven[entry.blob.path] || (!entry.proven && entry.stat != keptStat{}) {
			test.Errorf("%s is proven %t with %+v, want proven %t", entry.blob.path, entry.proven, entry.stat,
				!unproven[entry.blob.path])
		}
	}
	if len(entries) != 1+keptIndexBulk {
		test.Errorf("the commit lists %d entries, not %d", len(entries), 1+keptIndexBulk)
	}
}
