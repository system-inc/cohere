//go:build unix

package main

import (
	"errors"
	"maps"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/system-inc/cohere/command/steward/internal/whole_tree_readers"
	"github.com/system-inc/cohere/internal/testing/temporary_links"
)

// raceNamesTree is a tree whose consumer package holds a fixture folder, with a package and a document beside it that a
// reader raced apart from the tree never reads.
var raceNamesTree = map[string]string{
	"go.mod":                       "module example.com/names\n\ngo 1.27\n",
	"plain/plain.go":               "package plain\n",
	"documentation/guide.md":       "# guide\n",
	"consumer/consumer_test.go":    "package consumer\n",
	"consumer/testdata/one/one.go": "package one\n",
}

// raceNamesReader is a reader that judges every Go file and names every path in its plain run, and whose -race run
// judges raceJudges alone, held apart from the rest of the tree.
func raceNamesReader(raceJudges ...string) whole_tree_readers.Reader {
	return whole_tree_readers.Reader{Directory: "consumer", Keyed: true, Judges: []string{"**/*.go"},
		Environment: []string{"PWD"}, RaceTree: "a fixture whose -race run is held apart from the tree",
		RaceJudges: raceJudges, Reason: "a fixture"}
}

// A -race run held apart from the tree is keyed on no name of it but what RaceJudges match (#5ym5e6a): a file added,
// removed or made executable anywhere else moves the reader's plain key and leaves its -race key, so a change to code
// the reader never runs replays the race. What the race does run on still moves it: a file added to a folder
// RaceJudges match, in whatever case it is spelled, or edited there, another test binary, and another way of running
// it.
func TestARaceHeldApartIsKeyedOnNoOtherName(test *testing.T) {
	test.Parallel()
	type keyed struct {
		files          map[string]string
		executables    []string
		binary, runner string
	}
	key := func(test *testing.T, reader whole_tree_readers.Reader, with keyed) string {
		test.Helper()
		root, listing := committedTree(test, with.files, with.executables...)
		key, _, keyError := wholeTreeKey(root, listing, reader, func(string) string { return "v" }, with.binary,
			with.runner, nil, nil, nil, nil, nil, "26B131")
		if keyError != nil {
			test.Fatal(keyError)
		}
		return key
	}
	base := keyed{files: raceNamesTree, binary: "b", runner: "r"}
	// with is raceNamesTree with name holding contents, or without name when contents is empty.
	with := func(name string, contents string) keyed {
		files := maps.Clone(raceNamesTree)
		if contents == "" {
			delete(files, name)
		} else {
			files[name] = contents
		}
		return keyed{files: files, binary: "b", runner: "r"}
	}
	readingNothing, readingItsFixtures := raceNamesReader(), raceNamesReader("consumer/testdata/**")
	for _, change := range []struct {
		name string
		to   keyed
		// plain, nothing and fixtures are whether the change moves the plain key, the -race key of a reader that
		// judges nothing there, and that of one that judges its fixtures.
		plain, nothing, fixtures bool
	}{
		{name: "a Go file added elsewhere", to: with("rules/added/added.go", "package added\n"), plain: true},
		{name: "a document added elsewhere", to: with("documentation/more.md", "# more\n"), plain: true},
		{name: "a Go file removed elsewhere", to: with("plain/plain.go", ""), plain: true},
		{name: "a file made executable elsewhere", to: keyed{files: raceNamesTree,
			executables: []string{"documentation/guide.md"}, binary: "b", runner: "r"}, plain: true},
		{name: "a fixture added", to: with("consumer/testdata/two/two.go", "package two\n"), plain: true,
			fixtures: true},
		{name: "a fixture added in another case", to: with("consumer/Testdata/two/two.go", "package two\n"),
			plain: true, fixtures: true},
		{name: "a fixture edited", to: with("consumer/testdata/one/one.go", "package one // edited\n"), plain: true,
			fixtures: true},
		{name: "another binary", to: keyed{files: raceNamesTree, binary: "c", runner: "r"}, plain: true, nothing: true,
			fixtures: true},
		{name: "another way of running it", to: keyed{files: raceNamesTree, binary: "b", runner: "s"}, plain: true,
			nothing: true, fixtures: true},
	} {
		test.Run(change.name, func(test *testing.T) {
			test.Parallel()
			for _, run := range []struct {
				name   string
				reader whole_tree_readers.Reader
				moves  bool
			}{
				{name: "the plain run", reader: readingNothing, moves: change.plain},
				{name: "a race that reads nothing", reader: readingNothing.ForRace(), moves: change.nothing},
				{name: "a race that reads its fixtures", reader: readingItsFixtures.ForRace(), moves: change.fixtures},
			} {
				if moved := key(test, run.reader, change.to) != key(test, run.reader, base); moved != run.moves {
					test.Errorf("%s's key moved %t, want %t", run.name, moved, run.moves)
				}
			}
		})
	}
}

// What lets a race's key leave the tree's names out is that its proof refuses every read those names would answer
// (#5ym5e6a): the tree's root and any folder listed or stated, and a path that isn't there, each of which a file added
// or removed could change with the key unmoved. Where RaceJudges match every name in a folder, a read of that folder,
// of a file in it and of a name missing from it are vouched, since the key holds them; a folder they match only some
// names of is refused, and so is one whose own name they match and nothing that could arrive in it. The plain run's key
// holds every name, so its proof vouches for each listing and absence.
func TestARaceHeldApartIsRefusedWhatItsKeyLeavesOut(test *testing.T) {
	test.Parallel()
	root, listing := committedTree(test, raceNamesTree)
	readingNothing, readingItsFixtures := raceNamesReader(), raceNamesReader("consumer/testdata/**")
	readingGoFixtures := raceNamesReader("consumer/testdata/**/*.go")
	readingFixtureNames := raceNamesReader("consumer/testdata/*")
	for _, read := range []struct {
		line string
		// plain, nothing, fixtures, goFixtures and fixtureNames are whether the read is vouched for the plain run, a
		// race that judges nothing, one that judges its whole fixture folder, one that judges only the Go files there,
		// and one that judges what the folder holds itself and nothing deeper.
		plain, nothing, fixtures, goFixtures, fixtureNames bool
	}{
		{line: "open ../", plain: true},
		{line: "stat ../", plain: true},
		{line: "open ../plain", plain: true},
		{line: "stat ../plain", plain: true},
		{line: "stat .", plain: true},
		{line: "stat ../go.work", plain: true},
		{line: "stat ../plain/plain.go/go.mod", plain: true},
		{line: "open ../plain/plain.go", plain: true},
		{line: "open testdata", plain: true, fixtures: true, fixtureNames: true},
		{line: "open testdata/one", plain: true, fixtures: true},
		{line: "stat testdata/one/go.mod", plain: true, fixtures: true},
		{line: "stat testdata/one/two.go", plain: true, fixtures: true, goFixtures: true},
		{line: "open testdata/one/one.go", plain: true, fixtures: true, goFixtures: true},
	} {
		for _, run := range []struct {
			name    string
			reader  whole_tree_readers.Reader
			vouched bool
		}{
			{name: "the plain run", reader: readingNothing, vouched: read.plain},
			{name: "a race that reads nothing", reader: readingNothing.ForRace(), vouched: read.nothing},
			{name: "a race that reads its fixtures", reader: readingItsFixtures.ForRace(), vouched: read.fixtures},
			{name: "a race that reads its Go fixtures", reader: readingGoFixtures.ForRace(), vouched: read.goFixtures},
			{name: "a race that reads its fixtures' names", reader: readingFixtureNames.ForRace(),
				vouched: read.fixtureNames},
		} {
			refused := wholeTreeReadsOutside(root, listing, run.reader, wholeTreeOutside{}, []string{read.line})
			if vouched := len(refused) == 0; vouched != run.vouched {
				test.Errorf("%q in %s: vouched %t, want %t: %q", read.line, run.name, vouched, run.vouched, refused)
			}
		}
	}
}

// A race held apart from the tree reads no repository, whatever its plain run reads there (#5ym5e6a): the index lists
// every name of the tree, which the plain run's names part answers for and the race's leaves out. So its proof refuses
// the `.git` marker and the index both, and its key says no repository.
func TestARaceHeldApartReadsNoRepository(test *testing.T) {
	test.Parallel()
	root, listing := committedTree(test, raceNamesTree)
	reader := raceNamesReader()
	reader.ReadsRepository = "a fixture whose plain run matches the tree through gitignore"
	repository, repositoryError := readWholeTreeRepository(root, listing)
	if repositoryError != nil {
		test.Fatal(repositoryError)
	}
	log := []string{"stat " + filepath.Join(root, ".git"), "open " + filepath.Join(root, ".git", "index")}
	if refused := wholeTreeReadsOutside(root, listing, reader, wholeTreeOutside{repository: repository},
		log); len(refused) != 0 {
		test.Errorf("the plain run's reads of the repository were refused: %q", refused)
	}
	raced := reader.ForRace()
	if raced.ReadsRepository != "" {
		test.Errorf("the race says it reads the repository: %s", raced.ReadsRepository)
	}
	if refused := wholeTreeReadsOutside(root, listing, raced, wholeTreeOutside{}, log); len(refused) != len(log) {
		test.Errorf("the race's reads of the repository were refused %q, want each of %q", refused, log)
	}
	_, inputs, keyError := wholeTreeKey(root, listing, raced, func(string) string { return "v" }, "b", "r", nil, nil,
		nil, repository, nil, "26B131")
	if keyError != nil {
		test.Fatal(keyError)
	}
	if said := strings.Join(inputs, "\n"); strings.Contains(said, "repository ") {
		test.Errorf("the race's key holds the repository:\n%s", said)
	}
}

// A race held apart from the tree is held out of it in the git it starts too, since git lists the index's every name
// and no test log shows that it did (#5ym5e6a): the script its `PATH` finds git as runs git outside the tree, /bin/echo
// in its place, and refuses, exit 97, a git run at the tree's root or below it, and one handed a repository, a work
// tree or an index in the tree, however its path is spelled. The job names its tree through a link here, as a Mac's
// scratch under /var is, and git is held by where the link leads. Its plain run's script runs git in the tree, and the
// two are keyed apart.
func TestARaceHeldApartRunsItsGitOutsideTheTree(test *testing.T) {
	test.Parallel()
	needsTools(test, "sh")
	parent := resolvedTemporary(test)
	tree, outside := filepath.Join(parent, "tree"), filepath.Join(parent, "outside")
	for _, directory := range []string{filepath.Join(tree, "internal"), outside} {
		if makeError := os.MkdirAll(directory, 0o755); makeError != nil {
			test.Fatal(makeError)
		}
	}
	reader := raceNamesReader()
	reader.StartsGit = "a fixture that lists its own repositories"
	reader.GitArguments = [][]string{{"ls-files"}}
	through := filepath.Join(parent, "through")
	temporary_links.Make(test, tree, through)
	indexLink := filepath.Join(outside, "index")
	writeFixtureFile(test, filepath.Join(tree, "internal", "index"), "an index\n")
	temporary_links.Make(test, filepath.Join(tree, "internal", "index"), indexLink)
	job := &integrateJobRun{tree: through, scratch: resolvedTemporary(test), errorStream: discarded()}
	job.readers = job.newWholeTreeStage()
	job.readers.git = &wholeTreeGit{path: "/bin/echo", version: "v", digest: "d", run: "exec /bin/echo \"$@\"\n",
		keyedRun: "exec " + keyedGitTool + " \"$@\"\n"}
	// script is where the git script of the run of reader, raced or plain, is written, as the job writes it.
	script := func(reader whole_tree_readers.Reader, race bool) string {
		test.Helper()
		tools := job.readers.wholeTreeTools(reader, race)
		for place, contents := range tools {
			if filepath.Base(place) == "git" {
				writeExecutableFixture(test, place, contents)
				return place
			}
		}
		test.Fatalf("the run was given no git: %v", tools)
		return ""
	}
	raced, plain := script(reader.ForRace(), true), script(reader, false)
	for _, call := range []struct {
		name        string
		script      string
		directory   string
		environment []string
		refused     bool
	}{
		{name: "the race's git outside the tree", script: raced, directory: outside},
		{name: "the race's git at the tree's root", script: raced, directory: tree, refused: true},
		{name: "the race's git below the root", script: raced, directory: filepath.Join(tree, "internal"),
			refused: true},
		{name: "the race's git reaching the tree through a link", script: raced, directory: through, refused: true},
		{name: "the race's git handed the tree's repository", script: raced, directory: outside,
			environment: []string{"GIT_DIR=" + filepath.Join(tree, ".git")}, refused: true},
		{name: "the race's git handed the tree as its work tree", script: raced, directory: outside,
			environment: []string{"GIT_WORK_TREE=" + tree}, refused: true},
		{name: "the race's git handed an index in the tree", script: raced, directory: outside,
			environment: []string{"GIT_INDEX_FILE=" + filepath.Join(tree, "internal", "index")}, refused: true},
		{name: "the race's git handed a link to an index in the tree", script: raced, directory: outside,
			environment: []string{"GIT_INDEX_FILE=" + indexLink}, refused: true},
		{name: "the race's git handed the tree through a link", script: raced, directory: outside,
			environment: []string{"GIT_DIR=" + filepath.Join(through, ".git")}, refused: true},
		{name: "the race's git handed the tree by a relative path", script: raced, directory: outside,
			environment: []string{"GIT_WORK_TREE=../tree"}, refused: true},
		{name: "the race's git handed a repository of its own", script: raced, directory: outside,
			environment: []string{"GIT_DIR=" + filepath.Join(outside, ".git"), "GIT_WORK_TREE=."}},
		{name: "the plain run's git at the tree's root", script: plain, directory: tree},
	} {
		run := exec.Command("/bin/sh", call.script, "ls-files")
		run.Dir = call.directory
		run.Env = append([]string{"PATH="}, call.environment...)
		output, runError := run.CombinedOutput()
		if call.refused {
			var exited *exec.ExitError
			if !errors.As(runError, &exited) || exited.ExitCode() != 97 {
				test.Errorf("%s ended %v, want exit 97:\n%s", call.name, runError, output)
			}
			continue
		}
		if runError != nil || string(output) != "ls-files\n" {
			test.Errorf("%s ended %v and said %q, want git run", call.name, runError, output)
		}
	}

	root, listing := committedTree(test, raceNamesTree)
	scriptInput := func(reader whole_tree_readers.Reader) string {
		test.Helper()
		_, inputs, keyError := wholeTreeKey(root, listing, reader, func(string) string { return "v" }, "b", "r", nil,
			job.readers.git, nil, nil, nil, "26B131")
		if keyError != nil {
			test.Fatal(keyError)
		}
		for _, input := range inputs {
			if strings.HasPrefix(input, "git script ") {
				return input
			}
		}
		test.Fatalf("the key names no git script: %q", inputs)
		return ""
	}
	if scriptInput(reader.ForRace()) == scriptInput(reader) {
		test.Error("the race's git script is keyed as the plain run's, so dropping its rule would replay the race")
	}
}

// partialWildcards is each segment of patterns that matches some names and not others, `a*`, `*.go`, `?` or `[ab]`
// among them: every segment holding a character path.Match reads as more than itself, but a whole `*` or `**`.
func partialWildcards(patterns []string) []string {
	partial := []string{}
	for _, pattern := range patterns {
		for segment := range strings.SplitSeq(pattern, "/") {
			if segment != "*" && segment != "**" && strings.ContainsAny(segment, `*?[\`) {
				partial = append(partial, segment)
			}
		}
	}
	return partial
}

// The check every reader's RaceJudges pass finds a wildcard that matches only some names wherever it stands, and none
// in a pattern of whole segments (#5ym5e6a).
func TestAPartialWildcardIsFoundInRaceJudges(test *testing.T) {
	test.Parallel()
	if partial := partialWildcards([]string{"check/testdata/**", "check/*/go.mod", "go.mod"}); len(partial) != 0 {
		test.Errorf("whole segments were read as partial: %q", partial)
	}
	patterns := []string{"check/testdata/a*", "**/*.go", "check/te?t/**", "check/[ab]/one"}
	if partial := partialWildcards(patterns); !slices.Equal(partial, []string{"a*", "*.go", "te?t", "[ab]"}) {
		test.Errorf("the partial wildcards of %q were read as %q", patterns, partial)
	}
}
