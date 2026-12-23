//go:build unix

package main

import (
	"fmt"
	"maps"
	"os"
	"os/exec"
	"path"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/system-inc/cohere/command/steward/internal/whole_tree_readers"
	"github.com/system-inc/cohere/internal/git_tree"
	"github.com/system-inc/cohere/internal/go_language/load/build"
	"github.com/system-inc/cohere/internal/testing/own_go_cache"
	"github.com/system-inc/cohere/internal/testing/temporary_links"
	"github.com/system-inc/steward-go/source/gotest"
)

// committedTree commits files, each made executable when its name ends in .sh and executables holds it, into a
// repository of its own, and returns its root and the listing of its `HEAD`: a copied tree as the integrate job's is,
// its working tree what `HEAD` holds.
func committedTree(test *testing.T, files map[string]string, executables ...string) (string, *treeListing) {
	test.Helper()
	return committedTreeWith(test, files, executables, nil, nil)
}

// committedTreeWith is committedTree with a gitlink at each path of gitlinks, pinned at its commit, as a submodule's
// is recorded with no checkout, and a symbolic link at each path of links to its target, read from the link's
// directory, which git records with its own mode, 120000. Each link is made through temporary_links, after the
// files, so its target is there to resolve and stays inside the test's root.
func committedTreeWith(
	test *testing.T,
	files map[string]string,
	executables []string,
	gitlinks map[string]string,
	links map[string]string,
) (string, *treeListing) {
	test.Helper()
	root := resolvedTemporary(test)
	git := func(arguments ...string) {
		test.Helper()
		command := exec.Command("git", arguments...)
		command.Dir = root
		command.Env = append(os.Environ(), "GIT_AUTHOR_NAME=test", "GIT_AUTHOR_EMAIL=test@example.com",
			"GIT_COMMITTER_NAME=test", "GIT_COMMITTER_EMAIL=test@example.com", "GIT_CONFIG_GLOBAL=/dev/null",
			"GIT_CONFIG_NOSYSTEM=1")
		if output, runError := command.CombinedOutput(); runError != nil {
			test.Fatalf("git %s: %v\n%s", strings.Join(arguments, " "), runError, output)
		}
	}
	git("init", "-q", "-b", "main")
	// Written in reverse order, so of two folders that differ in case alone the lowercase one is made first: on a Mac
	// they are one folder, and git lists every file in it under the name it was made with.
	for _, name := range slices.Backward(slices.Sorted(maps.Keys(files))) {
		mode := os.FileMode(0o644)
		if slices.Contains(executables, name) {
			mode = 0o755
		}
		writeFixtureFile(test, filepath.Join(root, filepath.FromSlash(name)), files[name])
		if chmodError := os.Chmod(filepath.Join(root, filepath.FromSlash(name)), mode); chmodError != nil {
			test.Fatal(chmodError)
		}
	}
	for link, target := range links {
		temporary_links.Make(test, target, filepath.Join(root, filepath.FromSlash(link)))
	}
	git("add", "-A")
	for gitlink, commit := range gitlinks {
		git("update-index", "--add", "--cacheinfo", "160000,"+commit+","+gitlink)
	}
	git("commit", "-q", "-m", "tree")
	listing, listError := readTreeListing(root, "HEAD")
	if listError != nil {
		test.Fatal(listError)
	}
	return root, listing
}

// resolvedTemporary is a temporary directory by its real path, so a path a log names under it reads as under it.
func resolvedTemporary(test *testing.T) string {
	test.Helper()
	resolved, resolveError := filepath.EvalSymlinks(test.TempDir())
	if resolveError != nil {
		test.Fatal(resolveError)
	}
	return resolved
}

// keyedTree is a tree a reader of internal/reader judges: Go files, a module, a document, a script, and a data file
// the reader's own judges name.
var keyedTree = map[string]string{
	"go.mod":                            "module example.com/keyed\n\ngo 1.27\n",
	"top.go":                            "package top\n",
	"internal/reader/reader_test.go":    "package reader\n",
	"documentation/guide.md":            "# guide\n",
	"scripts/run.sh":                    "#!/bin/sh\necho run\n",
	"internal/reader/testdata/data.txt": "data\n",
}

var keyedReader = whole_tree_readers.Reader{
	Directory:   "internal/reader",
	Keyed:       true,
	Judges:      []string{"**/*.go", "internal/reader/testdata/**"},
	Environment: []string{"PWD"},
	Reason:      "a fixture",
}

// A reader's key moves with what it judges and with no other change (#zwaj870): an edit to a document or a script
// leaves it, and an edit to a file it judges, a file added or a mode changed anywhere, a variable it reads, another
// binary, which every build input moves, another way of running it, or another reader each moves it.
func TestAWholeTreeKeyMovesOnlyWithWhatItJudges(test *testing.T) {
	test.Parallel()
	value := func(name string) string { return "the " + name }
	type keyed struct {
		reader         whole_tree_readers.Reader
		value          func(string) string
		binary, runner string
	}
	base := keyed{reader: keyedReader, value: value, binary: "b1", runner: "r1"}
	key := func(test *testing.T, files map[string]string, executables []string, with keyed) string {
		test.Helper()
		root, listing := committedTree(test, files, executables...)
		key, _, keyError := wholeTreeKey(root, listing, with.reader, with.value, with.binary, with.runner, nil, nil,
			nil, nil, nil, "26B131")
		if keyError != nil {
			test.Fatal(keyError)
		}
		return key
	}
	baseKey := key(test, keyedTree, nil, base)
	edited := func(name string, contents string) map[string]string {
		files := maps.Clone(keyedTree)
		files[name] = contents
		return files
	}
	another := func(change func(*keyed)) keyed {
		with := base
		change(&with)
		return with
	}
	renamed := keyedReader
	renamed.Directory = "internal/another"
	for _, change := range []struct {
		name        string
		files       map[string]string
		executables []string
		with        keyed
		moves       bool
	}{
		{name: "a document edited", files: edited("documentation/guide.md", "# a better guide\n"), with: base},
		{name: "a script edited", files: edited("scripts/run.sh", "#!/bin/sh\necho ran\n"), with: base},
		{name: "a Go file edited", files: edited("top.go", "package top\n\n// Top is.\n"), with: base, moves: true},
		{name: "a file its judges name edited", files: edited("internal/reader/testdata/data.txt", "more\n"),
			with: base, moves: true},
		{name: "a document added", files: edited("documentation/new.md", "# new\n"), with: base, moves: true},
		{name: "a script made executable", files: keyedTree, executables: []string{"scripts/run.sh"}, with: base,
			moves: true},
		{name: "a variable it reads", files: keyedTree, with: another(func(with *keyed) {
			with.value = func(name string) string { return "another " + name }
		}), moves: true},
		{name: "another binary", files: keyedTree, with: another(func(with *keyed) { with.binary = "b2" }),
			moves: true},
		{name: "another way of running it", files: keyedTree, with: another(func(with *keyed) { with.runner = "r2" }),
			moves: true},
		{name: "another reader", files: keyedTree, with: another(func(with *keyed) { with.reader = renamed }),
			moves: true},
	} {
		test.Run(change.name, func(test *testing.T) {
			test.Parallel()
			if moved := key(test, change.files, change.executables, change.with) != baseKey; moved != change.moves {
				test.Errorf("the key moved: %t, want %t", moved, change.moves)
			}
		})
	}
}

// headerTree is a tree of Go files a reader judges by their go/build headers (#11p0bcc): a plain file, one that
// imports "embed", which readGoInfo reads whole, one that imports "C" below its cgo preamble, never built, only read,
// a fixture under testdata, which tests read whole, a file in the fixture readers' own directory, consumer, which
// the key holds whole (#7b9japd), and the source declaring the span's rule at this steward's version, which a key
// of headers reads from the copied tree.
var headerTree = map[string]string{
	"go.mod":         "module example.com/headers\n\ngo 1.27\n",
	headerSpanSource: fmt.Sprintf("package build\n\nconst HeaderSpanVersion = %d\n", build.HeaderSpanVersion),
	"plain/plain.go": "package plain\n\nimport \"strings\"\n\nvar Separator = \",\"\n\n// Upper is upper.\n" +
		"func Upper(text string) string {\n\treturn strings.ToUpper(text)\n}\n",
	"embedding/embedding.go": "package embedding\n\nimport _ \"embed\"\n\n//go:embed data.txt\nvar data string\n\n" +
		"func Data() string {\n\treturn data\n}\n",
	"native/native.go": "package native\n\n/*\nstatic int answer(void) { return 42; }\n*/\nimport \"C\"\n\n" +
		"func Answer() int {\n\treturn int(C.answer())\n}\n",
	"plain/testdata/fixture.go": "package fixture\n\nfunc Fixture() int {\n\treturn 1\n}\n",
	"consumer/consumer.go":      "package consumer\n\nfunc Consume() int {\n\treturn 1\n}\n",
}

// A reader that judges Go files by their headers is keyed on each one's header span (#11p0bcc): an edit to a
// function's body or to a comment past the span leaves its key, and an edit to the header, a build constraint, the
// package clause or a cgo preamble, an edit anywhere in a file that imports "embed" or below testdata, and the same
// body edit for a reader that judges the file whole each move it. The same holds for a reader whose go child alone
// reads the files.
func TestAGoHeaderKeyMovesOnlyWithTheHeader(test *testing.T) {
	test.Parallel()
	judging := whole_tree_readers.Reader{Directory: "consumer", Keyed: true, Judges: []string{"**/*.go"},
		JudgesGoHeaders: []string{"**/*.go"}, Environment: []string{"PWD"}, Reason: "a fixture"}
	startsGo := whole_tree_readers.Reader{Directory: "consumer", Keyed: true, Judges: []string{"go.mod"},
		JudgesGoHeaders: []string{"**/*.go"}, Environment: []string{"PWD"},
		StartsGo: "a fixture that lists its packages", Reason: "a fixture"}
	child := &wholeTreeGo{
		root:          "/go",
		toolchain:     "t",
		settingValues: map[string]string{},
		variables:     map[string]string{},
	}
	key := func(test *testing.T, files map[string]string, reader whole_tree_readers.Reader) (string, []string) {
		test.Helper()
		root, listing := committedTree(test, files)
		key, inputs, keyError := wholeTreeKey(root, listing, reader, func(string) string { return "v" }, "b", "r",
			child, nil, nil, nil, func(entryPath string) bool { return strings.HasSuffix(entryPath, ".go") }, "26B131")
		if keyError != nil {
			test.Fatal(keyError)
		}
		return key, inputs
	}
	// edited is headerTree with old replaced by new in name, which must hold old, so no edit is quietly none.
	edited := func(test *testing.T, name string, old string, new string) map[string]string {
		test.Helper()
		if !strings.Contains(headerTree[name], old) {
			test.Fatalf("%s holds no %q", name, old)
		}
		files := maps.Clone(headerTree)
		files[name] = strings.Replace(files[name], old, new, 1)
		return files
	}
	for _, reader := range []whole_tree_readers.Reader{judging, startsGo} {
		whole := reader
		whole.JudgesGoHeaders = nil
		for _, change := range []struct {
			name           string
			file, old, new string
			reader         whole_tree_readers.Reader
			moves          bool
		}{
			{name: "a body edited", file: "plain/plain.go", old: "ToUpper", new: "ToLower", reader: reader},
			{name: "a comment past the span edited", file: "plain/plain.go", old: "Upper is upper",
				new: "Upper is louder", reader: reader},
			{name: "an import added", file: "plain/plain.go", old: "import \"strings\"",
				new: "import (\n\t\"strings\"\n\t\"unicode\"\n)", reader: reader, moves: true},
			{name: "a build constraint added", file: "plain/plain.go", old: "package plain",
				new: "//go:build unix\n\npackage plain", reader: reader, moves: true},
			{name: "the package clause renamed", file: "plain/plain.go", old: "package plain", new: "package flat",
				reader: reader, moves: true},
			{name: "the cgo preamble edited", file: "native/native.go", old: "return 42", new: "return 43",
				reader: reader, moves: true},
			{name: "a body edited in a file that imports embed", file: "embedding/embedding.go", old: "return data",
				new: "return data + data", reader: reader, moves: true},
			{name: "a body edited below testdata", file: "plain/testdata/fixture.go", old: "return 1",
				new: "return 2", reader: reader, moves: true},
			{name: "a body edited in the reader's own directory", file: "consumer/consumer.go", old: "return 1",
				new: "return 2", reader: reader, moves: true},
			{name: "a body edited and judged whole", file: "plain/plain.go", old: "ToUpper", new: "ToLower",
				reader: whole, moves: true},
		} {
			test.Run(fmt.Sprintf("%s starting go %t", change.name, reader.StartsGo != ""), func(test *testing.T) {
				test.Parallel()
				base, _ := key(test, headerTree, change.reader)
				moved, _ := key(test, edited(test, change.file, change.old, change.new), change.reader)
				if (moved != base) != change.moves {
					test.Errorf("the key moved: %t, want %t", moved != base, change.moves)
				}
			})
		}
		// The rule a span is cut by is an input of its own, with the files keyed by their headers counted: the plain,
		// embedding and cgo files and the rule's source, and never the fixture. A reader that judges no header names no
		// rule.
		_, inputs := key(test, headerTree, reader)
		if version := fmt.Sprintf("go headers version %d, 4 files", build.HeaderSpanVersion); !slices.Contains(inputs,
			version) {
			test.Errorf("starting go %t: the inputs %q hold no %q", reader.StartsGo != "", inputs, version)
		}
		_, inputs = key(test, headerTree, whole)
		if slices.ContainsFunc(inputs, func(input string) bool { return strings.HasPrefix(input, "go headers") }) {
			test.Errorf("starting go %t: a reader judging no header names a rule: %q", reader.StartsGo != "", inputs)
		}
	}
}

// A reader whose -race run reads apart from the tree (RaceTree) keys that run as ForRace's reader, its go child held to
// read nothing of the tree (raceChildReads), as the job's -race loop keys it (#8036dsv): an import added to a Go file
// moves its plain key and leaves its -race key, and an edit to a file its RaceJudges name moves the -race key.
func TestARaceTreeReadersRaceKeyLeavesAHeaderEdit(test *testing.T) {
	test.Parallel()
	// As load declares it: every Go file judged by its header, a go child, and a -race run that reads no file.
	loadLike := whole_tree_readers.Reader{Directory: "consumer", Keyed: true, Judges: []string{"**/*.go"},
		JudgesGoHeaders: []string{"**/*.go"}, Environment: []string{"PWD"},
		StartsGo: "a fixture that lists its packages", RaceTree: "a fixture whose -race run reads no file of the tree",
		Reason: "a fixture"}
	judgingTheModule := loadLike
	judgingTheModule.RaceJudges = []string{"go.mod"}
	child := &wholeTreeGo{
		root:          "/go",
		toolchain:     "t",
		settingValues: map[string]string{},
		variables:     map[string]string{},
	}
	// What the plain run's go child reads, every Go file, as goChildReads says of a tree of packages.
	childReads := func(entryPath string) bool { return strings.HasSuffix(entryPath, ".go") }
	key := func(test *testing.T, files map[string]string, reader whole_tree_readers.Reader, race bool) string {
		test.Helper()
		root, listing := committedTree(test, files)
		// The reader and the go child's reads its run is keyed by: its own, or under -race ForRace's, as the job's
		// -race loop keys it.
		keyedAs, reads := reader, childReads
		if race {
			keyedAs = reader.ForRace()
			reads = raceChildReads(keyedAs, childReads)
		}
		key, _, keyError := wholeTreeKey(root, listing, keyedAs, func(string) string { return "v" }, "b", "r", child,
			nil, nil, nil, reads, "26B131")
		if keyError != nil {
			test.Fatal(keyError)
		}
		return key
	}
	// edited is headerTree with old replaced by new in name, which must hold old, so no edit is quietly none.
	edited := func(test *testing.T, name string, old string, new string) map[string]string {
		test.Helper()
		if !strings.Contains(headerTree[name], old) {
			test.Fatalf("%s holds no %q", name, old)
		}
		files := maps.Clone(headerTree)
		files[name] = strings.Replace(files[name], old, new, 1)
		return files
	}
	importAdded := func(test *testing.T) map[string]string {
		test.Helper()
		return edited(test, "plain/plain.go", "import \"strings\"", "import (\n\t\"strings\"\n\t\"unicode\"\n)")
	}
	for _, change := range []struct {
		name   string
		files  func(*testing.T) map[string]string
		reader whole_tree_readers.Reader
		race   bool
		moves  bool
	}{
		{name: "an import added under the plain run", files: importAdded, reader: loadLike, moves: true},
		{name: "an import added under -race", files: importAdded, reader: loadLike, race: true},
		{
			name:   "an import added under -race judging the module",
			files:  importAdded,
			reader: judgingTheModule,
			race:   true,
		},
		{name: "the module its raceJudges name edited under -race", files: func(test *testing.T) map[string]string {
			return edited(test, "go.mod", "go 1.27", "go 1.28")
		}, reader: judgingTheModule, race: true, moves: true},
	} {
		test.Run(change.name, func(test *testing.T) {
			test.Parallel()
			base := key(test, headerTree, change.reader, change.race)
			if moved := key(test, change.files(test), change.reader, change.race) != base; moved != change.moves {
				test.Errorf("the key moved: %t, want %t", moved, change.moves)
			}
		})
	}
}

// skippedTree is a tree of Go files a reader judges by their headers, one with a comment between its last import and
// its first declaration, which go/build skips to find the byte that ends its imports, and one with no import, whose
// package clause holds an import comment.
var skippedTree = map[string]string{
	"go.mod":         "module example.com/headers\n\ngo 1.27\n",
	headerSpanSource: fmt.Sprintf("package build\n\nconst HeaderSpanVersion = %d\n", build.HeaderSpanVersion),
	"skipped/skipped.go": "package skipped // import \"example.com/headers/skipped\"\n\nimport \"strings\"\n\n" +
		"// Separator is a comma.\nvar Separator = strings.ToUpper(\",\")\n",
	"bare/bare.go":         "package bare // import \"example.com/headers/bare\"\n\nvar Bare = 1\n",
	"consumer/consumer.go": "package consumer\n\nfunc Consume() int {\n\treturn 1\n}\n",
}

// A key of headers leaves out the comments and spaces skipped between the last import and the first declaration
// (#24pasb6): a comment there edited or added leaves it, and one there that go/build's parse reports an error in, an
// invalid UTF-8 encoding, moves it, as does an import edited, the byte that ends the imports changed, and the package
// clause's import comment edited, in a file with an import and in one with none, whose skipped run is keyed whole.
func TestAGoHeaderKeyLeavesOutTheRunSkippedAfterTheImports(test *testing.T) {
	test.Parallel()
	reader := whole_tree_readers.Reader{Directory: "consumer", Keyed: true, Judges: []string{"**/*.go"},
		JudgesGoHeaders: []string{"**/*.go"}, Environment: []string{"PWD"}, Reason: "a fixture"}
	key := func(test *testing.T, files map[string]string) string {
		test.Helper()
		root, listing := committedTree(test, files)
		key, _, keyError := wholeTreeKey(root, listing, reader, func(string) string { return "v" }, "b", "r", nil,
			nil, nil, nil, nil, "26B131")
		if keyError != nil {
			test.Fatal(keyError)
		}
		return key
	}
	base := key(test, skippedTree)
	for _, change := range []struct {
		name           string
		file, old, new string
		moves          bool
	}{
		{name: "the comment below the imports edited", file: "skipped/skipped.go", old: "is a comma",
			new: "is one comma"},
		{name: "a comment added below the imports", file: "skipped/skipped.go", old: "// Separator",
			new: "/* a block */\n\n// Separator"},
		{name: "invalid UTF-8 in the comment below the imports", file: "skipped/skipped.go", old: "is a comma",
			new: "is a \xff", moves: true},
		{name: "an import edited", file: "skipped/skipped.go", old: "import \"strings\"",
			new: "import \"unicode\"", moves: true},
		// `c` ends the imports as `v` does, so only the byte itself moves the key; an `i` would read on as an import.
		{name: "the byte that ends the imports changed", file: "skipped/skipped.go", old: "var Separator",
			new: "const Separator", moves: true},
		{name: "the byte that ends the imports made an import's", file: "skipped/skipped.go", old: "var Separator",
			new: "ivar Separator", moves: true},
		{name: "the import comment edited, with an import", file: "skipped/skipped.go",
			old: "example.com/headers/skipped", new: "example.com/headers/moved", moves: true},
		{name: "the import comment edited, with no import", file: "bare/bare.go", old: "example.com/headers/bare",
			new: "example.com/headers/moved", moves: true},
	} {
		test.Run(change.name, func(test *testing.T) {
			test.Parallel()
			if !strings.Contains(skippedTree[change.file], change.old) {
				test.Fatalf("%s holds no %q", change.file, change.old)
			}
			files := maps.Clone(skippedTree)
			files[change.file] = strings.Replace(files[change.file], change.old, change.new, 1)
			if moved := key(test, files) != base; moved != change.moves {
				test.Errorf("the key moved: %t, want %t", moved, change.moves)
			}
		})
	}
}

// A JudgesGoHeaders pattern that keys no header gives no key, one matching no Go file or only fixtures under
// testdata, and neither does a header the copied tree no longer holds to read.
func TestAGoHeaderKeyWithNothingToReadIsRefused(test *testing.T) {
	test.Parallel()
	root, listing := committedTree(test, headerTree)
	reader := whole_tree_readers.Reader{Directory: "consumer", Keyed: true, Judges: []string{"**/*.go"},
		JudgesGoHeaders: []string{"**/*.go"}, Environment: []string{"PWD"}, Reason: "a fixture"}
	for name, patterns := range map[string][]string{
		"a pattern matching no Go file":    {"**/*.go", "nowhere/**/*.go"},
		"a pattern matching only fixtures": {"**/testdata/*.go"},
	} {
		with := reader
		with.JudgesGoHeaders = patterns
		if key, _, keyError := wholeTreeKey(root, listing, with, func(string) string { return "" }, "b", "r", nil,
			nil, nil, nil, nil, "26B131"); keyError == nil {
			test.Errorf("%s keyed %s", name, key)
		}
	}
	if removeError := os.Remove(filepath.Join(root, "plain", "plain.go")); removeError != nil {
		test.Fatal(removeError)
	}
	if key, _, keyError := wholeTreeKey(root, listing, reader, func(string) string { return "" }, "b", "r", nil, nil,
		nil, nil, nil, "26B131"); keyError == nil {
		test.Errorf("a header the copied tree doesn't hold keyed %s", key)
	}
}

// A judges pattern that matches no path of the tree gives no key, and neither does an empty binary, which names no
// build, so the reader runs in Tests and says why.
func TestAKeyWithNothingToVouchForIsRefused(test *testing.T) {
	test.Parallel()
	root, listing := committedTree(test, keyedTree)
	matchingNothing := keyedReader
	matchingNothing.Judges = append(slices.Clone(matchingNothing.Judges), "nowhere/**")
	for name, keyed := range map[string]struct {
		reader whole_tree_readers.Reader
		binary string
	}{
		"a pattern matching nothing": {matchingNothing, "b"},
		"no binary":                  {keyedReader, ""},
		"a blank binary":             {keyedReader, " "},
	} {
		if key, _, keyError := wholeTreeKey(root, listing, keyed.reader, func(string) string { return "" },
			keyed.binary, "r", nil, nil, nil, nil, nil, "26B131"); keyError == nil {
			test.Errorf("%s keyed %s", name, key)
		}
	}
}

// The proof holds a test's log to its key (#zwaj870): each read its key vouches for passes, and each it can't is
// refused, so a key that misses what its test reads never records a pass. A read below a file the tree holds, as go's
// module probe stats `<file>/go.mod`, is an absence (#tbhxvrw), though the disk answers it with `ENOTDIR`.
func TestTheProofRefusesEveryReadItsKeyCantVouchFor(test *testing.T) {
	test.Parallel()
	// The script is executable, and documentation/linked a link to a directory of the tree, so a read below each is
	// held to the mode git records for it.
	root, listing := committedTreeWith(test, keyedTree, []string{"scripts/run.sh"}, nil,
		map[string]string{"documentation/linked": "../internal/reader"})
	if listing.modes["documentation/linked"] != git_tree.ModeSymbolicLink || listing.modes["scripts/run.sh"] !=
		git_tree.ModeExecutable {
		test.Fatalf("the tree records the link as %s and the script as %s", listing.modes["documentation/linked"],
			listing.modes["scripts/run.sh"])
	}
	stated := keyedReader
	stated.StatedByName = []string{"documentation/**"}
	for _, read := range []struct {
		name    string
		reader  whole_tree_readers.Reader
		log     []string
		refused bool
	}{
		{name: "a variable it declares", log: []string{"getenv PWD"}},
		{name: "a variable it doesn't", log: []string{"getenv HOME"}, refused: true},
		{name: "the root's listing", log: []string{"open ../.."}},
		{name: "a directory's listing", log: []string{"open ../../documentation"}},
		{name: "a Go file", log: []string{"open ../../top.go"}},
		{name: "a file its judges name", log: []string{"open testdata/data.txt"}},
		{name: "a document it doesn't judge", log: []string{"open ../../documentation/guide.md"}, refused: true},
		{name: "a stat of a document", log: []string{"stat ../../documentation/guide.md"}, refused: true},
		{name: "a stat it states by name", reader: stated, log: []string{"stat ../../documentation/guide.md"}},
		{name: "an open of a path it states by name", reader: stated,
			log: []string{"open ../../documentation/guide.md"}, refused: true},
		{name: "an absence", log: []string{"stat ../../internal/go.work"}},
		{name: "a probe below a file of the tree", log: []string{"stat ../../documentation/guide.md/go.mod"}},
		{name: "an open below a file of the tree", log: []string{"open ../../top.go/go.work"}},
		{name: "a probe below a file its judges name", log: []string{"stat testdata/data.txt/go.mod"}},
		{name: "a probe below an executable file of the tree", log: []string{"stat ../../scripts/run.sh/go.mod"}},
		{name: "a read below a link to a directory, which exists", log: []string{
			"stat ../../documentation/linked/reader_test.go"}, refused: true},
		{name: "a path the disk holds and the tree doesn't", log: []string{"stat ../../.git"}, refused: true},
		{name: "outside the tree", log: []string{"open /etc/hosts"}, refused: true},
		{name: "a chdir followed", log: []string{"chdir ../..", "open documentation/guide.md"}, refused: true},
		{name: "a chdir followed to a judged file", log: []string{"chdir ../..", "open top.go"}},
		{name: "a kind of read no key names", log: []string{"exec /bin/sh"}, refused: true},
	} {
		test.Run(read.name, func(test *testing.T) {
			test.Parallel()
			reader := read.reader
			if reader.Directory == "" {
				reader = keyedReader
			}
			outside := wholeTreeReadsOutside(root, listing, reader, wholeTreeOutside{},
				append([]string{gotest.LogHeaderLine}, read.log...))
			if refused := len(outside) > 0; refused != read.refused {
				test.Errorf("refused %t, want %t: %q", refused, read.refused, outside)
			}
		})
	}
}

// A reader that keeps verdicts (VerdictStore) may read the two variables its folders are handed in, anything under the
// pending folder its wrapper made, and in its own store folder that folder's listing and the files named for its own
// binary (verdictsVouched, #8036dsv). A reader that keeps none reading either variable is refused, as any variable it
// doesn't declare is, and so is another binary's file in its folder, a file below it, a file of a sibling folder of the
// store, one beside the store, and any of the store's for a reader handed no store.
func TestTheVerdictStoresReadsAreVouchedForItsReaderAlone(test *testing.T) {
	test.Parallel()
	root, listing := committedTree(test, keyedTree)
	temporary := resolvedTemporary(test)
	store := filepath.Join(temporary, verdictStoreName)
	folder, sibling := filepath.Join(store, strings.Repeat("1", 64)), filepath.Join(store, strings.Repeat("2", 64))
	pending := filepath.Join(temporary, wholeTreeBinariesName,
		"keyed"+wholeTreeBinarySuffix+wholeTreeVerdictsPendingName)
	for _, directory := range []string{folder, sibling, pending} {
		if makeError := os.MkdirAll(directory, 0o755); makeError != nil {
			test.Fatal(makeError)
		}
	}
	binary, another := strings.Repeat("a", 64), strings.Repeat("f", 64)
	handed := wholeTreeOutside{verdicts: folder, verdictsPending: pending, verdictsBinary: binary}
	keeping := keyedReader
	keeping.VerdictStore = "a fixture that keeps a verdict per file"
	for _, read := range []struct {
		name    string
		reader  whole_tree_readers.Reader
		outside wholeTreeOutside
		log     string
		refused bool
	}{
		{name: "the store's variable, kept", reader: keeping, outside: handed, log: "getenv " + verdictStoreVariable},
		{name: "the pending variable, kept", reader: keeping, outside: handed, log: "getenv " + verdictPendingVariable},
		{name: "the store's variable, kept by none", reader: keyedReader, log: "getenv " + verdictStoreVariable,
			refused: true},
		{name: "the pending variable, kept by none", reader: keyedReader, log: "getenv " + verdictPendingVariable,
			refused: true},
		{name: "its folder's listing", reader: keeping, outside: handed, log: "open " + folder},
		{name: "an open of its binary's file", reader: keeping, outside: handed,
			log: "open " + filepath.Join(folder, binary+"-headers.verdicts")},
		{name: "a stat of its binary's file", reader: keeping, outside: handed,
			log: "stat " + filepath.Join(folder, binary+"-headers.verdicts")},
		{name: "another binary's file", reader: keeping, outside: handed,
			log: "open " + filepath.Join(folder, another+"-headers.verdicts"), refused: true},
		{name: "a file below its folder", reader: keeping, outside: handed,
			log: "open " + filepath.Join(folder, "below", binary+"-headers.verdicts"), refused: true},
		{name: "an open under the pending folder", reader: keeping, outside: handed,
			log: "open " + filepath.Join(pending, another+"-headers.verdicts.1.temporary")},
		{name: "a stat under the pending folder", reader: keeping, outside: handed,
			log: "stat " + filepath.Join(pending, "below", "anything")},
		{name: "a sibling folder of the store", reader: keeping, outside: handed,
			log: "open " + filepath.Join(sibling, binary+"-headers.verdicts"), refused: true},
		{name: "the store's own listing", reader: keeping, outside: handed, log: "open " + store, refused: true},
		{name: "beside the store", reader: keeping, outside: handed,
			log: "stat " + filepath.Join(temporary, "beside", binary+"-headers.verdicts"), refused: true},
		{name: "its folder, handed no store", reader: keeping,
			log: "open " + filepath.Join(folder, binary+"-headers.verdicts"), refused: true},
	} {
		test.Run(read.name, func(test *testing.T) {
			test.Parallel()
			outside := wholeTreeReadsOutside(root, listing, read.reader, read.outside,
				[]string{gotest.LogHeaderLine, read.log})
			if refused := len(outside) > 0; refused != read.refused {
				test.Errorf("refused %t, want %t: %q", refused, read.refused, outside)
			}
		})
	}
}

// A tree reached through a link above it is the tree its log reads by its real path (#c0kw096): on macOS a tree copied
// under /var, a link to /private/var, is named by the job as /var and read by its tests at /private/var, so every
// file of the tree read outside it and main's judge refused load on Shackler. Here the root is given through a link
// to the committed tree, and the log names each file by the tree's real path, as a test's working directory reads.
func TestATreeReachedThroughALinkIsReadByItsRealPath(test *testing.T) {
	test.Parallel()
	real, listing := committedTree(test, keyedTree)
	through := filepath.Join(resolvedTemporary(test), "through")
	temporary_links.Make(test, real, through)
	for _, read := range []struct {
		name    string
		log     []string
		refused bool
	}{
		{name: "a judged file by its real path", log: []string{"open " + filepath.Join(real, "top.go")}},
		{name: "a directory's listing by its real path", log: []string{"open " + filepath.Join(real, "documentation")}},
		{name: "a judged file through the link", log: []string{"open " + filepath.Join(through, "top.go")}},
		{name: "a file it doesn't judge by its real path", log: []string{
			"open " + filepath.Join(real, "documentation", "guide.md")}, refused: true},
		{name: "a file beside the tree", log: []string{"open " + filepath.Join(filepath.Dir(real), "beside.go")},
			refused: true},
	} {
		test.Run(read.name, func(test *testing.T) {
			test.Parallel()
			outside := wholeTreeReadsOutside(through, listing, keyedReader, wholeTreeOutside{},
				append([]string{gotest.LogHeaderLine}, read.log...))
			if refused := len(outside) > 0; refused != read.refused {
				test.Errorf("refused %t, want %t: %q", refused, read.refused, outside)
			}
		})
	}
}

// A read inside a submodule is refused, since its gitlink's commit is all the tree says of what it holds, while a
// read of a directory of the tree named like one is not. A reader that judges the gitlink holds that commit in its key,
// so a read inside it is vouched (#a7n5308).
func TestAReadInsideASubmoduleIsRefusedUnlessItsGitlinkIsJudged(test *testing.T) {
	test.Parallel()
	root, listing := committedTreeWith(test, keyedTree, nil,
		map[string]string{"vendor/library": strings.Repeat("5", 40)}, nil)
	judging := keyedReader
	judging.Judges = append(slices.Clone(keyedReader.Judges), "vendor/library")
	for _, read := range []struct {
		line            string
		refused, judged bool
	}{
		{"open ../../vendor/library/answer.go", true, false},
		{"stat ../../vendor/library/go.mod", true, false},
		{"stat ../../vendor/go.work", false, false},
	} {
		outside := wholeTreeReadsOutside(root, listing, keyedReader, wholeTreeOutside{}, []string{read.line})
		if refused := len(outside) > 0; refused != read.refused {
			test.Errorf("%s: refused %t, want %t: %q", read.line, refused, read.refused, outside)
		}
		outside = wholeTreeReadsOutside(root, listing, judging, wholeTreeOutside{}, []string{read.line})
		if refused := len(outside) > 0; refused != read.judged {
			test.Errorf("%s by a reader judging the gitlink: refused %t, want %t: %q", read.line, refused,
				read.judged, outside)
		}
	}
}

// A package whose test reads the repository's root, a stat of it or an open, is on the list, and a listed reader whose
// test ran still reads it (#zwaj870): one off the list is refused, and so is a listed one that stopped walking, while a
// package that never reads the root says nothing. A stat alone is a read, since go's test cache keys it on the root's
// size and time, which an entry's arrival moves (#y9x94tc). A -race log is held as a plain one is, but alone never
// says a listed reader stopped walking, and a gated reader's runs with its gate unset, its -race run's among them, must
// read no root.
func TestAWalkerOffTheListIsRefused(test *testing.T) {
	test.Parallel()
	root := resolvedTemporary(test)
	readers := []whole_tree_readers.Reader{
		{Directory: "keyed", Keyed: true, Reason: "a fixture"},
		{Directory: "kept", Reason: "a fixture"},
		{Directory: "gated", Keyed: true, Gate: fixtureGate, Reason: "a fixture"},
	}
	directoryOf := func(importPath string) (string, bool) {
		return strings.CutPrefix(importPath, "example.com/")
	}
	for _, log := range []struct {
		name      string
		reads     map[string][]string
		raceReads map[string][]string
		refused   int
	}{
		{name: "a listed walker", reads: map[string][]string{"example.com/keyed": {"open .."}}},
		{name: "an unlisted walker", reads: map[string][]string{"example.com/other": {"stat ../go.work", "open .."}},
			refused: 1},
		{name: "an unlisted walker after a chdir", reads: map[string][]string{"example.com/other": {"chdir ..",
			"open ."}}, refused: 1},
		{name: "a keyed reader that stopped walking", reads: map[string][]string{"example.com/keyed": {"open a.go"}},
			refused: 1},
		{name: "a reader kept in Tests that stopped walking", reads: map[string][]string{"example.com/kept": {}},
			refused: 1},
		{name: "a second log of a package, read from its directory again", reads: map[string][]string{
			"example.com/other": {gotest.LogHeaderLine, "chdir /", gotest.LogHeaderLine, "open .."}}, refused: 1},
		{name: "an unlisted package that only stats the root", reads: map[string][]string{"example.com/other": {
			"stat .."}}, refused: 1},
		{name: "a listed reader that only stats the root", reads: map[string][]string{"example.com/keyed": {
			"stat ../go.work", "stat .."}}},
		{name: "a package that never reads the root", reads: map[string][]string{"example.com/other": {
			"open ../go.work", "stat ../go.work"}}},
		{name: "a package of another module", reads: map[string][]string{"golang.org/x/other": {"open /"}}},
		{name: "a package of another module that stats the root", reads: map[string][]string{"golang.org/x/other": {
			"stat " + root}}},
		{name: "an unlisted package that stats the root in its -race run", raceReads: map[string][]string{
			"example.com/other": {"stat .."}}, refused: 1},
		{name: "an unlisted package that reads the root in both runs", reads: map[string][]string{
			"example.com/other": {"stat .."}}, raceReads: map[string][]string{"example.com/other": {"stat .."}},
			refused: 1},
		{name: "a listed reader whose -race run alone reads no root", raceReads: map[string][]string{
			"example.com/keyed": {"open a.go"}}},
		{name: "a listed reader whose plain run walks and whose -race run doesn't", reads: map[string][]string{
			"example.com/keyed": {"open .."}}, raceReads: map[string][]string{"example.com/keyed": {"open a.go"}}},
		{name: "a gated reader whose -race run reads the root", raceReads: map[string][]string{
			"example.com/gated": {"stat .."}}, refused: 1},
		{name: "a gated reader whose runs read no root", reads: map[string][]string{"example.com/gated": {
			"open a.go"}}, raceReads: map[string][]string{"example.com/gated": {"open a.go"}}},
	} {
		test.Run(log.name, func(test *testing.T) {
			test.Parallel()
			said := wholeTreeWalkersUnlisted(root, log.reads, log.raceReads, readers, directoryOf)
			if len(said) != log.refused {
				test.Errorf("said %q, want %d refusals", said, log.refused)
			}
		})
	}
}

// A root reached through a link is opened by its real path when a test resolves it, as own_census's census does
// (#hd5bsqh) under a tree copied in macOS's /var (J-t7es39m): that open is the root's, for a listed reader and an
// unlisted one alike.
func TestAWalkerThatOpensTheRootsRealPathWalks(test *testing.T) {
	test.Parallel()
	real := resolvedTemporary(test)
	root := filepath.Join(resolvedTemporary(test), "link")
	if linkError := os.Symlink(real, root); linkError != nil {
		test.Fatal(linkError)
	}
	readers := []whole_tree_readers.Reader{{Directory: "kept", Reason: "a fixture"}}
	directoryOf := func(importPath string) (string, bool) {
		return strings.CutPrefix(importPath, "example.com/")
	}
	for _, log := range []struct {
		name    string
		reads   map[string][]string
		refused int
	}{
		{name: "a listed walker", reads: map[string][]string{"example.com/kept": {"open " + real}}},
		{name: "an unlisted walker", reads: map[string][]string{"example.com/other": {"open " + real}}, refused: 1},
		{name: "a listed walker through the link", reads: map[string][]string{"example.com/kept": {"open " + root}}},
		{name: "an unlisted package that stats the real path", reads: map[string][]string{"example.com/other": {
			"stat " + real}}, refused: 1},
	} {
		test.Run(log.name, func(test *testing.T) {
			test.Parallel()
			if said := wholeTreeWalkersUnlisted(root, log.reads, nil, readers, directoryOf); len(said) != log.refused {
				test.Errorf("said %q, want %d refusals", said, log.refused)
			}
		})
	}
}

// An unlisted package whose log stats or opens the root is refused naming the package, each read and the cure, since
// go's test cache would rerun it on every new top-level entry (#z15hs2d): a stat of the root, in a plain or a -race
// log, and `.` stat'd after a chdir to it. A listed reader's read of the root is the list's to hold, and a file at the
// root read by name, a directory below the root, or a chdir to the root alone, which go's key reads nothing of, read
// no entry of the root's, so none of them refuses.
func TestAnUnlistedRootReadIsRefusedNamingTheReadAndTheCure(test *testing.T) {
	test.Parallel()
	root := resolvedTemporary(test)
	readers := []whole_tree_readers.Reader{{Directory: "internal/reader", Keyed: true, Reason: "a fixture"}}
	directoryOf := func(importPath string) (string, bool) {
		return strings.CutPrefix(importPath, "example.com/")
	}
	for _, row := range []struct {
		name       string
		importPath string
		log        []string
		race       bool
		refused    string
	}{
		{"a stat of the root", "example.com/internal/ordinary", []string{gotest.LogHeaderLine, "stat " + root}, false,
			"stat " + root},
		{"a stat of the root in a -race log", "example.com/internal/ordinary",
			[]string{gotest.LogHeaderLine, "stat " + root}, true, "stat " + root},
		{"a stat of the root by a listed reader", "example.com/internal/reader",
			[]string{gotest.LogHeaderLine, "stat " + root}, false, ""},
		{"a stat of a file at the root by name", "example.com/internal/ordinary",
			[]string{gotest.LogHeaderLine, "stat " + filepath.Join(root, "go.mod")}, false, ""},
		{"a stat of a directory below the root", "example.com/internal/ordinary",
			[]string{gotest.LogHeaderLine, "stat " + filepath.Join(root, "internal")}, false, ""},
		{"a stat of . after a chdir to the root", "example.com/internal/ordinary",
			[]string{gotest.LogHeaderLine, "chdir " + root, "stat ."}, false, "stat " + root + ", the log's stat ."},
		{"a chdir to the root alone", "example.com/internal/ordinary",
			[]string{gotest.LogHeaderLine, "chdir " + root}, false, ""},
		{"a stat of . from the package's directory, after an earlier log's chdir to the root",
			"example.com/internal/ordinary",
			[]string{gotest.LogHeaderLine, "chdir " + root, gotest.LogHeaderLine, "stat ."}, false, ""},
	} {
		test.Run(row.name, func(test *testing.T) {
			test.Parallel()
			reads, raceReads := map[string][]string{row.importPath: row.log}, map[string][]string(nil)
			if row.race {
				reads, raceReads = nil, reads
			}
			refusals := wholeTreeWalkersUnlisted(root, reads, raceReads, readers, directoryOf)
			if row.refused == "" {
				if len(refusals) > 0 {
					test.Errorf("refused %q, want no refusal", refusals)
				}
				return
			}
			want := row.importPath + " reads `" + row.refused + "`: " + rootReadCure
			if len(refusals) != 1 || refusals[0] != want {
				test.Errorf("refused %q, want one refusal %q", refusals, want)
			}
		})
	}
}

// The root reached through a link is the root, as a tree copied under macOS's /var is reached through /private: a
// stat of its real path, or of the link it was copied by, refuses an unlisted package alike, each named as it was
// read.
func TestAnUnlistedRootReadThroughALinkIsNamedAsItWasRead(test *testing.T) {
	test.Parallel()
	real := resolvedTemporary(test)
	root := filepath.Join(resolvedTemporary(test), "link")
	if linkError := os.Symlink(real, root); linkError != nil {
		test.Fatal(linkError)
	}
	directoryOf := func(importPath string) (string, bool) {
		return strings.CutPrefix(importPath, "example.com/")
	}
	for _, read := range []string{"stat " + real, "stat " + root, "open " + real} {
		refusals := wholeTreeWalkersUnlisted(root,
			map[string][]string{"example.com/ordinary": {gotest.LogHeaderLine, read}}, nil, nil, directoryOf)
		if len(refusals) != 1 || !strings.Contains(refusals[0], "`"+read+"`") {
			test.Errorf("%s: refused %q, want one refusal naming it", read, refusals)
		}
	}
}

// dotDirectoryGuard is the test a reader that says its walks skip dot directories holds in its package, which plants
// files in dot directories and shows its walks pass them by (whole_tree_readers.Reader.SkipsDotDirectories).
const dotDirectoryGuard = "TestItsWalkEntersNoDotDirectory"

// skippedDirectoryGuard is the test a reader that says its walks skip directories by name holds in its package, which
// plants a file in each and shows its walks pass them by (whole_tree_readers.Reader.SkipsDirectories).
const skippedDirectoryGuard = "TestItsWalkEntersNoSkippedDirectory"

// goChildPackagesGuard is the test a reader that names the packages its go child starts from holds in its package,
// which holds the closure of those to what go list says go reads (whole_tree_readers.Reader.GoChildPackages).
const goChildPackagesGuard = "TestItsGoReadsNoPackageItsKeyLeavesOut"

// guardsMissing is why reader's narrowings stand unproven by tests, its package's test files, one line each, empty
// when they stand: a reader whose walks skip dot directories holds dotDirectoryGuard, one whose walks skip directories
// by name holds skippedDirectoryGuard, and one that names the packages its go child starts from starts go and holds
// goChildPackagesGuard, among its gated tests when it has a gate, so it runs whenever the key it judges moves; since
// its key trusts each word only as far as those tests show it. Its
// NamesJudged is held to its own test by steward-go (gotest.NamesJudged.Unproven).
func guardsMissing(reader whole_tree_readers.Reader, tests []string) []string {
	holds := func(guard string) bool {
		return slices.ContainsFunc(tests, func(file string) bool {
			contents, readError := os.ReadFile(file)
			return readError == nil && strings.Contains(string(contents), "func "+guard+"(")
		})
	}
	var missing []string
	if reader.SkipsDotDirectories && !holds(dotDirectoryGuard) {
		missing = append(missing, "says its walks skip dot directories, and none of its tests is "+dotDirectoryGuard+
			", which shows they do")
	}
	if len(reader.SkipsDirectories) > 0 && !holds(skippedDirectoryGuard) {
		missing = append(missing, fmt.Sprintf(
			"says its walks skip %q, and none of its tests is %s, which shows they do", reader.SkipsDirectories,
			skippedDirectoryGuard))
	}
	if len(reader.GoChildPackages) > 0 && (reader.StartsGo == "" || !holds(goChildPackagesGuard) ||
		(reader.Gate != "" && !slices.Contains(reader.GatedTests, goChildPackagesGuard))) {
		missing = append(missing, fmt.Sprintf("names the packages %q its go child starts from, and either starts no "+
			"go or runs no test %s, which shows go reads no other", reader.GoChildPackages, goChildPackagesGuard))
	}
	return missing
}

// A reader's skips are refused until its package holds the test that proves each: one skipping dot directories
// without dotDirectoryGuard or directories by name without skippedDirectoryGuard is refused, while one holding the
// tests, or declaring nothing, stands.
func TestADeclaringReaderWithoutItsGuardIsRefused(test *testing.T) {
	test.Parallel()
	directory := test.TempDir()
	written := func(name string, contents string) string {
		file := filepath.Join(directory, name)
		writeFixtureFile(test, file, "package reader\n\n"+contents)
		return file
	}
	without := written("without_test.go", "func TestItReads(test *testing.T) {}\n")
	with := written("with_test.go", "func "+dotDirectoryGuard+"(test *testing.T) {}\n\nfunc "+skippedDirectoryGuard+
		"(test *testing.T) {}\n\nfunc "+goChildPackagesGuard+"(test *testing.T) {}\n")
	starting := whole_tree_readers.Reader{Directory: "reader", StartsGo: "a fixture",
		GoChildPackages: []string{"./reader"}, Reason: "a fixture"}
	startingNoGo := starting
	startingNoGo.StartsGo = ""
	gated := starting
	gated.Gate, gated.GatedTests = "COHERE_FIXTURE_TESTS", []string{"TestItReads"}
	gatedWhole := gated
	gatedWhole.GatedTests = []string{goChildPackagesGuard, "TestItReads"}
	skipping := whole_tree_readers.Reader{Directory: "reader", SkipsDotDirectories: true, Reason: "a fixture"}
	skippingByName := whole_tree_readers.Reader{
		Directory:        "reader",
		SkipsDirectories: []string{"adamic"},
		Reason:           "a fixture",
	}
	for _, row := range []struct {
		name    string
		reader  whole_tree_readers.Reader
		tests   []string
		missing int
	}{
		{name: "dot directories skipped, its test absent", reader: skipping, tests: []string{without}, missing: 1},
		{name: "dot directories skipped, its test held", reader: skipping, tests: []string{with}},
		{name: "directories skipped by name, its test absent", reader: skippingByName, tests: []string{without},
			missing: 1},
		{name: "directories skipped by name, its test held", reader: skippingByName, tests: []string{with}},
		{name: "its go child's packages named, its test absent", reader: starting, tests: []string{without},
			missing: 1},
		{name: "its go child's packages named, its test held", reader: starting, tests: []string{with}},
		{name: "its go child's packages named, starting no go", reader: startingNoGo, tests: []string{with},
			missing: 1},
		{name: "its go child's packages named, its test ungated", reader: gated, tests: []string{with}, missing: 1},
		{name: "its go child's packages named, its test gated", reader: gatedWhole, tests: []string{with}},
		{name: "nothing declared", reader: whole_tree_readers.Reader{Directory: "reader", Reason: "a fixture"},
			tests: []string{without}},
	} {
		test.Run(row.name, func(test *testing.T) {
			test.Parallel()
			if missing := guardsMissing(row.reader, row.tests); len(missing) != row.missing {
				test.Errorf("said %q, want %d refusals", missing, row.missing)
			}
		})
	}
}

// Every entry of the list is a test package of the repository that says why it reads the whole tree, once, and a
// keyed one's patterns, its RaceJudges among them, are each one path.Match can read. A reader naming RaceJudges says
// why its -race run reads apart from the tree (RaceTree), since ForRace reads them for no other, and one that declares
// a walk's reach holds the test that shows it: its skips (guardsMissing), and the names its walks act on, which say
// why, read as patterns, and are proven by its TestItsWalkPassesByUnjudgedNames planting its judgedControls, each a
// name they keep (gotest.NamesJudged.Unproven). Each directory skipped by name is a clean slash path below the root,
// as BelowSkipped reads it. RaceJudges hold no wildcard but a whole segment (partialWildcards), as the race's proof
// reads one that matches a name it can't spell as matching every name (whole_tree_readers.Reader.ApartReadKeyed).
func TestEveryWholeTreeReaderIsATestPackageThatSaysWhy(test *testing.T) {
	test.Parallel()
	seen := map[string]bool{}
	for _, reader := range whole_tree_readers.Readers {
		if strings.TrimSpace(reader.Reason) == "" || seen[reader.Directory] {
			test.Errorf("%s: says no why, or is listed twice", reader.Directory)
		}
		seen[reader.Directory] = true
		tests, globError := filepath.Glob(filepath.Join("..", "..", filepath.FromSlash(reader.Directory), "*_test.go"))
		if globError != nil || len(tests) == 0 {
			test.Errorf("%s holds no test: %v", reader.Directory, globError)
		}
		for _, missing := range slices.Concat(guardsMissing(reader, tests), reader.JudgedNames().Unproven(tests)) {
			test.Errorf("%s: %s", reader.Directory, missing)
		}
		for _, directory := range reader.SkipsDirectories {
			if directory == "" || path.Clean(directory) != directory || path.IsAbs(directory) || directory == "." ||
				directory == ".." || strings.HasPrefix(directory, "../") {
				test.Errorf("%s: skips %q, which is no clean slash path below the root", reader.Directory, directory)
			}
		}
		if len(reader.RaceJudges) > 0 && strings.TrimSpace(reader.RaceTree) == "" {
			test.Errorf("%s: names raceJudges and says no raceTree, so its -race run never reads by them",
				reader.Directory)
		}
		for _, segment := range partialWildcards(reader.RaceJudges) {
			test.Errorf("%s: raceJudges hold the segment %q, which matches some names and not others, so a folder's "+
				"listing could change with its -race key unmoved; only a whole * or ** may stand for a name",
				reader.Directory, segment)
		}
		for _, pattern := range slices.Concat(reader.Judges, reader.JudgesGoHeaders, reader.StatedByName,
			reader.RaceJudges) {
			for segment := range strings.SplitSeq(pattern, "/") {
				if _, matchError := path.Match(segment, ""); matchError != nil {
					test.Errorf("%s: the pattern %q doesn't read: %v", reader.Directory, pattern, matchError)
				}
			}
		}
	}
}

// A key of headers is refused over a copied tree whose rule for the span isn't this steward's (#11p0bcc): the
// integrate job runs main's steward over a merge's tree, so a merge that moves the rule, or a tree that declares
// none, would otherwise be keyed by spans cut under the rule it replaced.
func TestAGoHeaderKeyIsRefusedOverATreeAtAnotherRule(test *testing.T) {
	test.Parallel()
	reader := whole_tree_readers.Reader{Directory: "consumer", Keyed: true, Judges: []string{"**/*.go"},
		JudgesGoHeaders: []string{"**/*.go"}, Environment: []string{"PWD"}, Reason: "a fixture"}
	keyOver := func(test *testing.T, files map[string]string) error {
		test.Helper()
		root, listing := committedTree(test, files)
		_, _, keyError := wholeTreeKey(root, listing, reader, func(string) string { return "" }, "b", "r", nil, nil,
			nil, nil, nil, "26B131")
		return keyError
	}
	if keyError := keyOver(test, headerTree); keyError != nil {
		test.Fatalf("a tree at this steward's rule gave no key: %v", keyError)
	}
	moved := maps.Clone(headerTree)
	moved[headerSpanSource] = fmt.Sprintf("package build\n\nconst HeaderSpanVersion = %d\n", build.HeaderSpanVersion+1)
	declaresNone := maps.Clone(headerTree)
	declaresNone[headerSpanSource] = "package build\n\nconst HeaderSpan = 1\n"
	for name, files := range map[string]map[string]string{"a moved rule": moved, "no rule declared": declaresNone} {
		if keyError := keyOver(test, files); keyError == nil {
			test.Errorf("%s gave a key", name)
		}
	}
}

// A reader that declares the tests' Go cache (own_go_cache.TestsGoCacheVariable) is keyed by its role wherever the job
// keeps that cache, as `GOCACHE` is, since a content-addressed build cache moves no answer of its test's: the integrate
// job's at a scratch path outside the tree gives it a key whose inputs name the role, another path the same key. Red
// with the role taken out of wholeTreeRoles, when each reader that declared it ran in Tests without its verdict store
// (J-5bfy113).
func TestATestsGoCacheOutsideTheTreeKeysByItsRole(test *testing.T) {
	test.Parallel()
	root, listing := committedTree(test, keyedTree)
	reader := keyedReader
	reader.Environment = []string{"PWD", own_go_cache.TestsGoCacheVariable}
	keyAt := func(cache string) (string, []string) {
		test.Helper()
		value := func(name string) string {
			if name == own_go_cache.TestsGoCacheVariable {
				return cache
			}
			return "the " + name
		}
		key, inputs, keyError := wholeTreeKey(root, listing, reader, value, "b1", "r1", nil, nil, nil, nil, nil,
			"26B131")
		if keyError != nil {
			test.Fatalf("a tests' Go cache at %s gave no key: %v", cache, keyError)
		}
		return key, inputs
	}
	shackler, inputs := keyAt("/var/lib/loom/jobs/integrate/home/scratch/system_cohere_tools/tests-go-cache")
	if want := "environment " + own_go_cache.TestsGoCacheVariable + "=" +
		wholeTreeRoles[own_go_cache.TestsGoCacheVariable]; !slices.Contains(inputs, want) {
		test.Errorf("the key's inputs %q don't hold %q", inputs, want)
	}
	if mac, _ := keyAt("/elsewhere/scratch/system_cohere_tools/tests-go-cache"); mac != shackler {
		test.Errorf("the tests' Go cache at two places keyed %s and %s, want one key", shackler, mac)
	}
}
