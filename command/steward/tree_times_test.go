//go:build unix

package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

// An object's time follows its id alone: the same id is the same time, ids that differ in their first sixteen bytes
// are different times, every time lies years in the past, out of reach of Go's two-second rule, and a string that
// isn't an object id is refused, never stamped.
func TestAnObjectsTimeFollowsItsId(test *testing.T) {
	test.Parallel()
	first, second := strings.Repeat("ab", 20), "ab"+strings.Repeat("cd", 19)
	firstTime, firstError := objectTime(first)
	again, againError := objectTime(first)
	secondTime, secondError := objectTime(second)
	if firstError != nil || againError != nil || secondError != nil {
		test.Fatalf("objectTime refused an object id: %v, %v, %v", firstError, againError, secondError)
	}
	if !firstTime.Equal(again) {
		test.Errorf("one id gave %v and %v", firstTime, again)
	}
	if firstTime.Equal(secondTime) {
		test.Errorf("two ids gave one time, %v", firstTime)
	}
	for _, stamped := range []time.Time{firstTime, secondTime} {
		if stamped.Before(objectTimeEpoch) || time.Since(stamped) < 365*24*time.Hour {
			test.Errorf("a stamped time %v lies outside 1980 to a year ago", stamped)
		}
	}
	// A sha256 object id is the same length of hex past its first sixteen bytes, and reads the same way.
	if _, sha256Error := objectTime(strings.Repeat("0f", 32)); sha256Error != nil {
		test.Errorf("a sha256 object id was refused: %v", sha256Error)
	}
	for _, refused := range []string{"", "not hex", strings.Repeat("ab", 15)} {
		if _, refusedError := objectTime(refused); refusedError == nil {
			test.Errorf("objectTime took %q as an object id", refused)
		}
	}
}

// A directory's time follows the names directly in it and their kinds, and nothing else (#pp8rm6e): an entry added,
// removed, renamed or laid as another kind there moves its time, and only its own, while an edit to a file beneath it,
// a new blob under the same name, or its executable bit moves no directory's time, the root's included. A stat of a
// directory then keys a test on what the directory holds, and a listing's order is not a name. The kind is there for
// a file swapped for a directory of its name, which keeps the names and their count, and which Go rechecks through
// the parent's stat alone when the last run never read the file (#grd6pka).
func TestADirectorysTimeFollowsTheNamesAndKindsInIt(test *testing.T) {
	test.Parallel()
	blob := func(name string, id string) string { return "100644 blob " + strings.Repeat(id, 40) + "\t" + name }
	tree := func(name string) string { return "040000 tree " + strings.Repeat("e", 40) + "\t" + name }
	timesOf := func(lines ...string) map[string]time.Time {
		test.Helper()
		times, timesError := directoryTimes(strings.Join(lines, "\x00") + "\x00")
		if timesError != nil {
			test.Fatal(timesError)
		}
		return times
	}
	executable := func(name string, id string) string { return "100755 blob " + strings.Repeat(id, 40) + "\t" + name }
	link := func(name string) string { return "120000 blob " + strings.Repeat("f", 40) + "\t" + name }
	base := []string{tree("source"), blob("source/a.go", "1"), blob("source/b.go", "2"), blob("go.mod", "3")}
	before := timesOf(base...)
	if len(before) != 2 {
		test.Fatalf("the listing gave times for %d directories, want the root and source: %v", len(before), before)
	}
	for name, listing := range map[string][]string{
		"a file edited":    {tree("source"), blob("source/a.go", "9"), blob("source/b.go", "2"), blob("go.mod", "3")},
		"listed reordered": {blob("go.mod", "3"), tree("source"), blob("source/b.go", "2"), blob("source/a.go", "1")},
		"made executable": {tree("source"), executable("source/a.go", "1"), blob("source/b.go", "2"),
			blob("go.mod", "3")},
	} {
		if after := timesOf(listing...); !after["."].Equal(before["."]) || !after["source"].Equal(before["source"]) {
			test.Errorf("%s moved a directory's time: %v, then %v", name, before, after)
		}
	}
	for name, listing := range map[string][]string{
		"a file added": {tree("source"), blob("source/a.go", "1"), blob("source/b.go", "2"), blob("source/c.go", "4"),
			blob("go.mod", "3")},
		"a file removed": {tree("source"), blob("source/a.go", "1"), blob("go.mod", "3")},
		"a file renamed": {tree("source"), blob("source/a.go", "1"), blob("source/c.go", "2"), blob("go.mod", "3")},
		"a file made a directory": {tree("source"), blob("source/a.go", "1"), tree("source/b.go"),
			blob("source/b.go/c.go", "2"), blob("go.mod", "3")},
		"a file made a link": {tree("source"), blob("source/a.go", "1"), link("source/b.go"), blob("go.mod", "3")},
	} {
		after := timesOf(listing...)
		if after["source"].Equal(before["source"]) {
			test.Errorf("%s in source left its time %v", name, before["source"])
		}
		if !after["."].Equal(before["."]) {
			test.Errorf("%s in source moved the root's time, whose names are the same", name)
		}
	}
	// A swap, one file gone and another come, keeps the count, which is all an APFS directory's size says.
	swapped := timesOf(tree("source"), blob("source/a.go", "1"), blob("source/z.go", "2"), blob("go.mod", "3"))
	if swapped["source"].Equal(before["source"]) {
		test.Error("a file swapped for another of a new name left source's time, so a stat of it reads the same")
	}
}

// An integrate job stamps the tree it lays by content (#e94a6r4): every tracked file carries the time its blob's id
// gives, so the same content laid in another job reads the same to Go's test cache, every directory and the root carry
// the time the names in it give (directoryTimes), so a change beneath one moves no listing above it (#ntrewm3), and a
// file the tree doesn't track keeps the time it was written.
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
	directoryStamps, directoriesError := directoryTimes(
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
			stamp, wantError := objectTime(id)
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
	// The tree's own .git, the worktree's file naming its git directory, written when the lay made the tree, is at
	// gitEntryTime: a job that lays its tree afresh writes it anew, and a test listing the root reads its stat.
	gitFile, gitError := os.Lstat(filepath.Join(tree, ".git"))
	if gitError != nil {
		test.Fatalf("the copied tree has no .git: %v", gitError)
	}
	if !gitFile.ModTime().Equal(gitEntryTime) {
		test.Errorf("the copied tree's .git is stamped %v, want gitEntryTime %v", gitFile.ModTime(), gitEntryTime)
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
	unstamped, stampError := stampTreeTimes(tree)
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
		stamp, timeError := objectTime(blob)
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
