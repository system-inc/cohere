package generated_project

import (
	"fmt"
	"maps"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

// seriesOf is the project of size files from seed 1 and count commits after it, failing test when there is none.
func seriesOf(test *testing.T, size int, count int) []Commit {
	test.Helper()
	commits, seriesError := Series(size, 1, count)
	if seriesError != nil {
		test.Fatal(seriesError)
	}
	if len(commits) != count+1 {
		test.Fatalf("a series of %d has %d commits, want the project's own before them", count, len(commits))
	}
	return commits
}

// after is byPath once commit is made over it.
func after(byPath map[string]string, commit Commit) map[string]string {
	made := maps.Clone(byPath)
	for _, file := range commit.Files {
		made[file.Path] = file.Text
	}
	for _, path := range commit.Removed {
		delete(made, path)
	}
	return made
}

// Every commit's tree type-checks, over two of each kind, since a type error ends a run before lint and a walk of such
// a commit would prove nothing.
func TestEveryCommitOfASeriesTypeChecks(test *testing.T) {
	test.Parallel()
	byPath := map[string]string{}
	for number, commit := range seriesOf(test, 120, 2*kindsOfCommit) {
		byPath = after(byPath, commit)
		tree := byPath
		test.Run(fmt.Sprintf("%d %s", number, commit.Message), func(test *testing.T) {
			test.Parallel()
			for _, found := range typeErrors(test, tree) {
				test.Error(found)
			}
		})
	}
}

// Each commit changes something, and a series of one of each kind holds what a cache is tried by: one file, a hub's
// type that readers far from it are judged by, nine files at once, and files that come and go. Files have a fix waiting
// at every one.
func TestASeriesHoldsOneOfEachKind(test *testing.T) {
	test.Parallel()
	commits := seriesOf(test, 400, 2*kindsOfCommit)
	byPath := after(map[string]string{}, commits[0])
	for number, commit := range commits[1:] {
		byPath = after(byPath, commit)
		changed, removed := len(commit.Files), len(commit.Removed)
		isKind := false
		switch number % kindsOfCommit {
		case 0:
			isKind = changed == 1 && removed == 0
		case 1:
			isKind = changed == 1 && commit.Files[0].Path == hubPath
		case 2:
			isKind = changed == 9 && removed == 0
		case 3:
			isKind = number == 3 && changed == 2 && removed == 3 || number == 7 && changed == 4 && removed == 1
		}
		if !isKind {
			test.Errorf("commit %d, %s, changes %d files and removes %d", number, commit.Message, changed, removed)
		}
		readers, loose := 0, 0
		for path, text := range byPath {
			if strings.HasPrefix(path, "source/waiting/Reader") && strings.Contains(text, "pinned === true") {
				readers++
			}
			if strings.HasPrefix(path, "source/waiting/Loose") && strings.Contains(text, "let held") {
				loose++
			}
		}
		if readers != 10 || loose != 10 {
			test.Errorf("commit %d leaves %d readers and %d loose files with a fix waiting, want 10 of each", number,
				readers, loose)
		}
	}
}

// A reader reaches the hub and never names it, so its finding moves with a file it doesn't import.
func TestAReaderReachesTheHubWithoutNamingIt(test *testing.T) {
	test.Parallel()
	byPath := after(map[string]string{}, seriesOf(test, 120, 1)[0])
	for reader, way := range map[string]string{
		"source/waiting/Reader001.ts": passagePath,
		"source/waiting/Reader002.ts": "source/foundation/HubEntry.ts",
	} {
		if !reaching(byPath, hubPath)[reader] || !reaching(byPath, way)[reader] {
			test.Errorf("%s doesn't reach the hub through %s", reader, way)
		}
		if strings.Contains(byPath[reader], "foundation/Hub'") {
			test.Errorf("%s imports the hub itself", reader)
		}
	}
	if strings.Contains(byPath["tsconfig.json"], "shared") {
		test.Errorf("the tsconfig names %s, so no reader's way is outside it", passagePath)
	}
}

// The project a measurement runs over holds nothing of a series.
func TestASeriesAddsNothingToAProject(test *testing.T) {
	test.Parallel()
	for path, text := range texts(generated(test, 200, 1).Files) {
		if strings.HasPrefix(path, "source/waiting/") || path == "Cohere.ts" || strings.Contains(text, "pinned") {
			test.Errorf("%s is a series' own", path)
		}
	}
}

// The same series written twice has the same last commit, so what a walk found can be made again by its size, its seed
// and its count.
func TestOneSeriesMakesOneRepository(test *testing.T) {
	test.Parallel()
	heads := map[string]bool{}
	for turn := range 2 {
		folder := filepath.Join(test.TempDir(), fmt.Sprint(turn))
		if writeError := WriteRepository(folder, seriesOf(test, SmallestSize, kindsOfCommit)); writeError != nil {
			test.Fatal(writeError)
		}
		head, headError := exec.Command("git", "-C", folder, "rev-parse", "HEAD").Output()
		if headError != nil {
			test.Fatal(headError)
		}
		status, statusError := exec.Command("git", "-C", folder, "status", "--porcelain").Output()
		if statusError != nil || len(status) != 0 {
			test.Errorf("the repository's tree isn't its last commit's (%v):\n%s", statusError, status)
		}
		heads[string(head)] = true
	}
	if len(heads) != 1 {
		test.Errorf("one series made two repositories, at %v", heads)
	}
}
