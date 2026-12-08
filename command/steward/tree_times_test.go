//go:build unix

package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	treestamp "github.com/system-inc/steward-go/source/tree"
)

// An integrate job stamps the tree it copies by content (#e94a6r4): every tracked file carries the time its blob's id
// gives, so the same content copied in another job reads the same to Go's test cache, every directory and the root
// carry the time the names in it give (treestamp.DirectoryTimes), so a change beneath one moves no listing above it
// (#ntrewm3), and a file the tree doesn't track keeps the time it was written.
func TestAnIntegrateJobStampsItsTreeByContent(test *testing.T) {
	test.Parallel()
	fixture := newIntegrateJobFixture(test)
	fixture.reply("measure.run", shacklerSays([]int64{9900, 9700, 9800}))
	merge := fixture.merged()
	ran := fixture.integrateJob(merge)
	if ran.exit != 0 {
		test.Fatalf("the integrate job exited %d:\n%s", ran.exit, ran.errors)
	}
	tree := filepath.Join(fixture.home, integrateJobScratch, "tree")
	if !strings.Contains(ran.errors, "its times by content") {
		test.Errorf("the copy step doesn't say it stamped the tree's times:\n%s", ran.errors)
	}
	listing := fixture.git(fixture.repository, "ls-tree", "-r", "-t", "--full-tree", merge)
	directoryStamps, directoriesError := treestamp.DirectoryTimes(
		fixture.git(fixture.repository, "ls-tree", "-r", "-t", "-z", "--full-tree", merge))
	if directoriesError != nil {
		test.Fatal(directoriesError)
	}
	entries := map[string]string{".": ""}
	for _, line := range strings.Split(strings.TrimSpace(listing), "\n") {
		header, path, _ := strings.Cut(line, "\t")
		fields := strings.Fields(header)
		if len(fields) == 3 && fields[0] != "160000" && fields[0] != "120000" {
			// A directory's entry is empty: it is stamped by the names in it, never by its tree's id.
			entries[path] = map[bool]string{true: fields[2], false: ""}[fields[1] == "blob"]
		}
	}
	if len(entries) < 3 {
		test.Fatalf("the fixture's merge lists %d entries to check, want a file and a directory at least:\n%s",
			len(entries), listing)
	}
	directories := 0
	for path, id := range entries {
		want := directoryStamps[path]
		if id == "" {
			directories++
		} else {
			stamp, wantError := treestamp.ObjectTime(id)
			if wantError != nil {
				test.Fatal(wantError)
			}
			want = stamp
		}
		information, statError := os.Stat(filepath.Join(tree, filepath.FromSlash(path)))
		if statError != nil {
			test.Errorf("stat %s: %v", path, statError)
			continue
		}
		if !information.ModTime().Equal(want) {
			test.Errorf("%s is stamped %v, want %v (its blob %q's time, or its names' for a directory)", path,
				information.ModTime(), want, id)
		}
	}
	if directories < 2 || directories == len(entries) {
		test.Errorf("the fixture's merge holds %d directories of %d entries, want the root, one directory beneath it "+
			"and a file", directories, len(entries))
	}
	// The tree's own .git, the worktree's file naming its git directory, written when the copy made the tree, is at
	// treestamp.GitEntryTime: a job that copies its tree afresh writes it anew, and a test listing the root reads its
	// stat.
	gitFile, gitError := os.Lstat(filepath.Join(tree, ".git"))
	if gitError != nil {
		test.Fatalf("the copied tree has no .git: %v", gitError)
	}
	if !gitFile.ModTime().Equal(treestamp.GitEntryTime()) {
		test.Errorf("the copied tree's .git is stamped %v, want treestamp.GitEntryTime, %v", gitFile.ModTime(),
			treestamp.GitEntryTime())
	}
}

// A tracked file whose bytes differ from `HEAD` when the stamp runs, the same size but other bytes, keeps the time it
// was written and is named, never stamped with its old blob's time, which would tell Go's test cache it is unchanged
// (system_cohere's review of #32). Its clean neighbor is stamped as ever, and a file only touched, its bytes `HEAD`'s,
// reads clean once the index is refreshed.
//
// Not parallel: it runs git in this process with a configuration of its own, set with test.Setenv.
func TestAFileThatDiffersFromHeadKeepsItsOwnTime(test *testing.T) {
	for _, setting := range [][2]string{{"GIT_CONFIG_GLOBAL", os.DevNull}, {"GIT_CONFIG_NOSYSTEM", "1"},
		{"GIT_AUTHOR_NAME", "test"}, {"GIT_AUTHOR_EMAIL", "test@example.com"}, {"GIT_COMMITTER_NAME", "test"},
		{"GIT_COMMITTER_EMAIL", "test@example.com"}} {
		test.Setenv(setting[0], setting[1])
	}
	tree := test.TempDir()
	for _, file := range []string{"changed.txt", "clean.txt", "touched.txt"} {
		writeFixtureFile(test, filepath.Join(tree, file), "the committed bytes\n")
	}
	for _, arguments := range [][]string{{"init", "-q"}, {"add", "."}, {"commit", "-q", "-m", "base"}} {
		if output, gitError := gitCombined(tree, arguments...); gitError != nil {
			test.Fatalf("git %v: %v\n%s", arguments, gitError, output)
		}
	}
	writeFixtureFile(test, filepath.Join(tree, "changed.txt"), "the committed bytez\n")
	if information, statError := os.Stat(filepath.Join(tree, "changed.txt")); statError != nil ||
		information.Size() != int64(len("the committed bytes\n")) {
		test.Fatalf("the changed file isn't the committed size: %v", statError)
	}
	now := time.Now()
	if changeError := os.Chtimes(filepath.Join(tree, "touched.txt"), now, now); changeError != nil {
		test.Fatal(changeError)
	}
	unstamped, stampError := treestamp.Stamp(tree, gitOutput)
	if stampError != nil {
		test.Fatal(stampError)
	}
	if len(unstamped) != 1 || unstamped[0] != "changed.txt" {
		test.Errorf("the stamp left %q unstamped, want changed.txt alone", unstamped)
	}
	for file, wantStamped := range map[string]bool{"changed.txt": false, "clean.txt": true, "touched.txt": true} {
		blob, blobError := gitOutput(tree, "rev-parse", "HEAD:"+file)
		if blobError != nil {
			test.Fatal(blobError)
		}
		stamp, timeError := treestamp.ObjectTime(blob)
		if timeError != nil {
			test.Fatal(timeError)
		}
		information, statError := os.Stat(filepath.Join(tree, file))
		if statError != nil {
			test.Fatal(statError)
		}
		if information.ModTime().Equal(stamp) != wantStamped {
			test.Errorf("%s is at %v, its blob's time %v: stamped %t, want %t", file, information.ModTime(), stamp,
				!wantStamped, wantStamped)
		}
	}
}
