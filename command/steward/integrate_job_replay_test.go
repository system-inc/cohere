package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

// The replay store (integrateJobReplay): a pass is recorded under its key and replayed on a matching key without
// running, a key that misses runs, a failure is never recorded, a step with no key always runs and records nothing, and
// a store with no directory always runs.
func TestTheIntegrateJobsReplayStoreReplaysOnlyAPass(test *testing.T) {
	test.Parallel()
	store := integrateJobReplay{directory: test.TempDir()}
	key := ""
	keyed := func(string) (string, []string, error) { return key, []string{"internal/a.go", "internal/b.go"}, nil }
	runs := 0
	passing := func() (int, string) { runs++; return 0, "the documentation" }
	// A failure that checked something, as a stale documentation check is, so only its exit keeps it unrecorded.
	failing := func() (int, string) { runs++; return 1, "the documentation" }
	for _, row := range []struct {
		name     string
		key      string
		store    integrateJobReplay
		work     func() (int, string)
		wantRuns int
		wantCode int
		wantSaid string
	}{
		{"a failure runs", "1111", store, failing, 1, 1, "the documentation"},
		{"a failure was never recorded, so it runs again", "1111", store, passing, 2, 0, "the documentation"},
		{"a pass on that key replays", "1111", store, failing, 2, 0,
			"the documentation, replayed from a pass at key 1111"},
		{"a miss runs", "2222", store, passing, 3, 0, "the documentation"},
		{"no key runs", "", store, passing, 4, 0, "the documentation"},
		{"no store runs", "1111", integrateJobReplay{}, passing, 5, 0, "the documentation"},
		{"a key that is a path runs", "../1111", store, passing, 6, 0, "the documentation"},
	} {
		key = row.key
		code, said := row.store.run(discarded(), "documentation", keyed, "root", row.work)
		if runs != row.wantRuns || code != row.wantCode || said != row.wantSaid {
			test.Errorf("%s: ran %d times in all, exit %d, said %q; want %d, %d, %q", row.name, runs, code, said,
				row.wantRuns, row.wantCode, row.wantSaid)
		}
	}
	records := listMaybeMissing(test, filepath.Join(store.directory, "steps", "documentation"))
	names := []string{}
	for _, record := range records {
		names = append(names, record.Name())
	}
	if strings.Join(names, " ") != "1111 2222" {
		test.Errorf("the store holds %q, want the two passes' keys alone", names)
	}
	recorded := string(readMaybeMissing(test, filepath.Join(store.directory, "steps", "documentation", "1111")))
	if recorded != "the documentation\nrecorded by \ninternal/a.go\ninternal/b.go\n" {
		test.Errorf("the record reads %q, want what was said and the inputs", recorded)
	}
}

// A step that misses says in the account which of its inputs moved since its last pass recorded (#51pncv9), named by
// each line's first word so a directory's object and what a build of it reads are one part: none kept says so, a pass
// names itself the step's last, a failure never does, and a miss of many parts counts those past replayMovedShown.
func TestAStepThatMissesSaysWhatMovedSinceItsLastPass(test *testing.T) {
	test.Parallel()
	said := []string{}
	store := integrateJobReplay{directory: test.TempDir(), by: "1234567890abcdef1234567890abcdef12345678",
		say: func(line string) { said = append(said, line) }}
	key, inputs := "", []string{}
	keyed := func(string) (string, []string, error) { return key, inputs, nil }
	passing := func() (int, string) { return 0, "the documentation" }
	failing := func() (int, string) { return 1, "the documentation" }
	// many moves replayMovedShown and 3 more parts against the pass at 3333, which also held 2 this one doesn't.
	many, shown := []string{}, []string{}
	for index := range replayMovedShown + 3 {
		many = append(many, "internal/package"+strings.Repeat("s", index)+" built h2")
		if index < replayMovedShown {
			shown = append(shown, replayInputPart(many[index]))
		}
	}
	for _, row := range []struct {
		name   string
		key    string
		inputs []string
		work   func() (int, string)
		want   string
	}{
		{"no pass kept", "1111", []string{"go.mod m1", "internal/a a1", "internal/a built h1"}, passing,
			"no pass of it kept to compare"},
		{
			"a directory moved, and a tool",
			"2222",
			[]string{"go.mod m1", "internal/a a2", "internal/a built h2",
				"toolchain Apple Swift 6.2"},
			failing,
			"moved since its last pass (key 1111, 12345678): internal/a, toolchain",
		},
		{"a failure is never the last pass", "3333", []string{"go.mod m2", "internal/a a1", "internal/a built h1"},
			passing, "moved since its last pass (key 1111, 12345678): go.mod"},
		{"many parts moved", "4444", many, passing, "moved since its last pass (key 3333, 12345678): " +
			strings.Join(shown, ", ") + ", and 5 more"},
	} {
		key, inputs, said = row.key, row.inputs, nil
		store.run(discarded(), "documentation", keyed, "root", row.work)
		want := "documentation runs: no pass at key " + row.key + "; " + row.want
		if len(said) != 1 || said[0] != want {
			test.Errorf("%s: the account said %q, want %q", row.name, said, want)
		}
	}
}

// A pass replayed is marked used, and the step's last name with it, so a runner that removes the oldest files first
// keeps what its jobs replay. A step that runs since its key misses, here one that then fails and so writes nothing,
// leaves the records of other keys and the last name at the times they had, and so does asking whether a pass is held.
func TestOnlyAReplayedPassIsMarkedUsed(test *testing.T) {
	test.Parallel()
	store := integrateJobReplay{directory: test.TempDir()}
	key := ""
	keyed := func(string) (string, []string, error) { return key, []string{"internal/a.go"}, nil }
	passing := func() (int, string) { return 0, "the documentation" }
	failing := func() (int, string) { return 1, "the documentation" }
	other, replayed := store.recordPath("documentation", "1111"), store.recordPath("documentation", "2222")
	last := store.recordPath(replayLastStep, "documentation")
	for _, key = range []string{"1111", "2222"} {
		store.run(discarded(), "documentation", keyed, "root", passing)
	}
	lastUsed := time.Now().Add(-72 * time.Hour).Truncate(time.Second)
	for _, path := range []string{other, replayed, last} {
		if changeTimesError := os.Chtimes(path, lastUsed, lastUsed); changeTimesError != nil {
			test.Fatal(changeTimesError)
		}
	}
	isMarked := func(path string) bool {
		test.Helper()
		information, statError := os.Stat(path)
		if statError != nil {
			test.Fatal(statError)
		}
		return !information.ModTime().Equal(lastUsed)
	}

	key = "3333"
	if code, _ := store.run(discarded(), "documentation", keyed, "root", failing); code != 1 {
		test.Fatalf("a key no pass was recorded at exited %d, so it was not run", code)
	}
	if _, _, found := store.recorded("documentation", "2222"); !found {
		test.Fatal("the store holds no pass at the key just recorded")
	}
	for _, path := range []string{other, replayed, last} {
		if isMarked(path) {
			test.Errorf("%s was marked used by a step that ran, or by asking for it", path)
		}
	}

	key = "2222"
	if code, _ := store.run(discarded(), "documentation", keyed, "root", failing); code != 0 {
		test.Fatalf("a key a pass was recorded at exited %d, so it was not replayed", code)
	}
	for _, path := range []string{replayed, last} {
		if !isMarked(path) {
			test.Errorf("%s was replayed and not marked used", path)
		}
	}
	if isMarked(other) {
		test.Errorf("%s was marked used by a replay of another key's pass", other)
	}
}
