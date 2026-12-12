//go:build unix

package main

import (
	"slices"
	"strings"
	"testing"

	"github.com/system-inc/cohere/command/steward/internal/whole_tree_readers"
)

// wholeTreeKeyInputs are a key's inputs with every part wholeTreeKey writes, each a line as it writes it.
var wholeTreeKeyInputs = []string{
	"reader internal/reader",
	"binary b1",
	"run r1",
	"names n1",
	"contents c1, 2 files",
	"go headers version 2, 2 files",
	"environment PWD=/the/PWD",
	"environment GOFLAGS=",
	"verdict store kept",
	"go root /go",
	"go settings s1",
	"go variables v1",
	"git path /git",
	"git version git version 2.50.0",
	"git digest d1",
	"git script s1",
	"cc name clang",
	"cc path /cc",
	"cc digest d1",
	"cc script s1",
	"cc developer /developer",
	"cc sdk path /sdk",
	"cc sdk version 26.0",
	"repository object format sha1",
	"repository exclude e1",
}

// A miss names each part of the key that moved, and only those (#xqz5c5p): each line moved alone names its own part,
// an environment input by its variable, a part added or dropped is named, a contents count says its files beside the
// part, and the same inputs name none.
func TestEachPartOfAWholeTreeKeyIsNamedWhenItMoves(test *testing.T) {
	test.Parallel()
	if moved := keyInputsMoved(wholeTreeKeyInputs, wholeTreeKeyInputs, wholeTreeKeyPart); len(moved) != 0 {
		test.Errorf("the same inputs named %v as moved", moved)
	}
	for index, input := range wholeTreeKeyInputs {
		want := wholeTreeKeyPart(input)
		// Not parallel: each reads the shared inputs only, and the whole table is a few microseconds.
		test.Run(want, func(test *testing.T) {
			current := slices.Clone(wholeTreeKeyInputs)
			current[index] = input + "-moved"
			if moved := keyInputsMoved(
				wholeTreeKeyInputs,
				current,
				wholeTreeKeyPart,
			); !slices.Equal(moved, []string{want}) {
				test.Errorf("%q moved alone, and the parts named are %v, want %q", input, moved, want)
			}
		})
	}
	for _, row := range []struct {
		name              string
		previous, current []string
		want              []string
	}{
		{"a count of files moved with contents", []string{"names n1", "contents c1, 2 files"},
			[]string{"names n2", "contents c2, 3 files"}, []string{"names", "contents (3 files, was 2)"}},
		{"a part added", []string{"binary b1"}, []string{"binary b1", "environment HOME=/home"},
			[]string{"environment HOME"}},
		{"a part dropped", []string{"binary b1", "verdict store kept"}, []string{"binary b1"},
			[]string{"verdict store"}},
	} {
		// Not parallel: each is a few microseconds over its own literals.
		test.Run(row.name, func(test *testing.T) {
			if moved := keyInputsMoved(row.previous, row.current, wholeTreeKeyPart); !slices.Equal(moved, row.want) {
				test.Errorf("named %v, want %v", moved, row.want)
			}
		})
	}
}

// Every line wholeTreeKey writes, for a reader that reads everything a reader can, is named by a part of the table,
// never by the first word a line no part begins with, so an input added to the key without its part fails here.
func TestEveryInputOfAWholeTreeKeyIsAPartItNames(test *testing.T) {
	test.Parallel()
	reader := whole_tree_readers.Reader{Directory: "consumer", Keyed: true, Judges: []string{"**/*.go"},
		JudgesGoHeaders: []string{"**/*.go"}, Environment: []string{"PWD"}, StartsGo: "a fixture",
		StartsGit: "a fixture", GitArguments: [][]string{{"ls-files"}}, StartsCc: "a fixture",
		ReadsRepository: "a fixture", Reason: "a fixture"}
	root, listing := committedTree(test, headerTree)
	_, inputs, keyError := wholeTreeKey(root, listing, reader, func(string) string { return "v" }, "b", "r",
		&wholeTreeGo{root: "/go", toolchain: "t", settingValues: map[string]string{}, variables: map[string]string{}},
		&wholeTreeGit{path: "/git", version: "git version 2.50.0", digest: "d"},
		&wholeTreeCc{name: "clang", path: "/cc", digest: "d"},
		&wholeTreeRepository{objectFormat: "sha1", exclude: "e"},
		func(entryPath string) bool { return strings.HasSuffix(entryPath, ".go") }, "26B131")
	if keyError != nil {
		test.Fatal(keyError)
	}
	named := []string{}
	for _, input := range inputs {
		part := wholeTreeKeyPart(input)
		if !slices.Contains(wholeTreeKeyParts, part) && !strings.HasPrefix(part, "environment ") {
			test.Errorf("the key's input %q is named %q, no part of wholeTreeKeyParts", input, part)
		}
		named = append(named, part)
	}
	for _, part := range wholeTreeKeyParts {
		// The one part this reader can't declare: keeping verdicts is #8036dsv's, which adds it to the key.
		if part != "verdict store" && !slices.Contains(named, part) {
			test.Errorf("no input of the key is named %q, so the table names a part the key no longer writes", part)
		}
	}
}

// A run that misses says what moved since its last pass, read from the store: the parts, the pass's key and the
// merge that kept it. A run with no pass kept says so, and a reader's -race run is named apart from its plain one,
// so neither compares against the other's pass.
func TestAMissSaysWhatMovedSinceTheLastPass(test *testing.T) {
	test.Parallel()
	store := integrateJobReplay{directory: test.TempDir(), by: "1234567890abcdef1234567890abcdef12345678"}
	passed := dueWholeTreeReader{
		reader: whole_tree_readers.Reader{Directory: "internal/reader"},
		key:    strings.Repeat("a", 64),
		inputs: []string{"reader internal/reader", "binary b1", "names n1", "contents c1, 2 files"},
	}
	if said := store.wholeTreeMissed(passed); said != "; no pass of it kept to compare" {
		test.Errorf("a reader with no pass kept said %q", said)
	}
	if recordError := store.record(wholeTreeStep, passed.key, "passed", passed.inputs); recordError != nil {
		test.Fatal(recordError)
	}
	if lastError := store.keepWholeTreeLast(passed); lastError != nil {
		test.Fatal(lastError)
	}
	missed := passed
	missed.key = strings.Repeat("b", 64)
	missed.inputs = []string{"reader internal/reader", "binary b2", "names n2", "contents c1, 2 files"}
	want := "; moved since its last pass (key aaaaaaaaaaaa, " + shortCommit(store.by) + "): binary, names"
	if said := store.wholeTreeMissed(missed); said != want {
		test.Errorf("the miss said %q, want %q", said, want)
	}
	raced := missed
	raced.race, raced.token = true, "./internal/reader"
	if said := store.wholeTreeMissed(raced); said != "; no pass of it kept to compare" {
		test.Errorf("a -race run compared against its plain run's pass: %q", said)
	}
	if said := (integrateJobReplay{}).wholeTreeMissed(missed); said !=
		"; no replay store, so no pass of it to compare" {
		test.Errorf("a job with no store said %q", said)
	}
}
