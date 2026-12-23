package main

import (
	"flag"
	"fmt"
	"go/parser"
	"go/token"
	"io"
	"os"
	"os/exec"
	"path"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"testing"

	"golang.org/x/mod/modfile"

	"github.com/system-inc/cohere/internal/testing/package_closure"
	"github.com/system-inc/cohere/internal/testing/repository"
)

// stewardImportPath is this package's own import path, its row's in boxShardTable.
const stewardImportPath = repository.Module + "/command/steward"

// plantedReadVariable, set in a child of this package's test binary, names the path TestAPlantedReadOfTheLiveTree
// stats.
const plantedReadVariable = "STEWARD_TEST_PLANTED_READ"

// moduleFileNames are the files go resolves a module through, which every go command run from this module reads, at
// whatever directory it looks for one.
var moduleFileNames = []string{"go.mod", "go.sum", "go.work", "go.work.sum"}

// liveTreeTests are the tests of this package that judge the live tree itself, a file steward isn't built from: those
// its row of boxShardTable pins to one shard.
func liveTreeTests() []string {
	for line := range strings.SplitSeq(boxShardTable, "\n") {
		if fields := strings.Fields(line); len(fields) > 2 && fields[0] == stewardImportPath {
			return strings.Split(fields[2], "+")
		}
	}
	return nil
}

// selectsAny is whether run, a -test.run pattern, selects a top-level test of names, as testing reads it: the part
// before its first slash, matched anywhere in the name, every test selected when it is empty. A pattern that is no
// regular expression selects none, since testing refuses the run.
func selectsAny(run string, names []string) bool {
	top, _, _ := strings.Cut(run, "/")
	selects, compileError := regexp.Compile(top)
	return compileError == nil && slices.ContainsFunc(names, selects.MatchString)
}

// testsBuild is what the tests of this package are built from, by its place below the module's root, slash separated:
// the directory of each package of ours its test binary links on any platform, and the patterns of the files those
// packages embed.
type testsBuild struct {
	directories map[string]bool
	embedded    []string
}

// holds is whether a change to relative, a path below the root, can change the tests' binary, so go reruns them for it
// whatever they read: a directory of the build, a source file in one, or a file one embeds, alone or below a directory
// it embeds.
func (build testsBuild) holds(relative string) bool {
	if build.directories[relative] {
		return true
	}
	isSource := slices.ContainsFunc(append([]string{".go"}, package_closure.BuildSourceSuffixes...),
		func(suffix string) bool { return strings.HasSuffix(relative, suffix) })
	return isSource && build.directories[path.Dir(relative)] ||
		slices.ContainsFunc(build.embedded, func(pattern string) bool {
			// Ignored: go refuses to build a pattern that doesn't read, so none here is one.
			matches, _ := path.Match(pattern, relative)
			return matches || strings.HasPrefix(relative, pattern+"/")
		})
}

// liveTreeReads are the reads of log, a test log of a binary started in directory, that go keys the run on and that its
// build doesn't explain: each open or stat of a path below root, outside directory, that is no module file
// (moduleFileNames) and that build doesn't hold. Each is said once, as `<operation> <path from root>`, sorted. A stat
// of root itself is among them.
func liveTreeReads(log string, directory string, root string, build testsBuild) []string {
	working := directory
	found := []string{}
	for line := range strings.SplitSeq(log, "\n") {
		operation, name, isRead := strings.Cut(line, " ")
		if !isRead || (operation != "open" && operation != "stat" && operation != "chdir") {
			continue
		}
		if !filepath.IsAbs(name) {
			name = filepath.Join(working, name)
		}
		name = filepath.Clean(name)
		if operation == "chdir" {
			working = name
			continue
		}
		relative, relativeError := filepath.Rel(root, name)
		if relativeError != nil || !filepath.IsLocal(relative) || build.holds(filepath.ToSlash(relative)) ||
			slices.Contains(moduleFileNames, filepath.Base(name)) {
			continue
		}
		if below, belowError := filepath.Rel(directory, name); belowError == nil && filepath.IsLocal(below) {
			continue
		}
		found = append(found, operation+" "+filepath.ToSlash(relative))
	}
	slices.Sort(found)
	return slices.Compact(found)
}

// buildOfTests is testsBuild for the module at root, read from the source itself: this package's files, its tests among
// them, and each package of ours they import, however deep, every file whatever its build constraints, since a test may
// read what another platform's build does (build_inputs.RecordFor). It starts no go command, so nothing it answers from
// is read outside this process.
func buildOfTests(root string) (testsBuild, error) {
	modules, modulesError := workspaceModules(root)
	if modulesError != nil {
		return testsBuild{}, modulesError
	}
	const start = "command/steward"
	build := testsBuild{directories: map[string]bool{start: true}}
	for reached := []string{start}; len(reached) > 0; reached = reached[1:] {
		directory := reached[0]
		sources, globError := filepath.Glob(filepath.Join(root, filepath.FromSlash(directory), "*.go"))
		if globError != nil {
			return testsBuild{}, globError
		}
		for _, source := range sources {
			if directory != start && strings.HasSuffix(source, "_test.go") {
				continue
			}
			contents, readError := os.ReadFile(source)
			if readError != nil {
				return testsBuild{}, readError
			}
			file, parseError := parser.ParseFile(token.NewFileSet(), source, contents, parser.ImportsOnly)
			if parseError != nil {
				return testsBuild{}, parseError
			}
			for _, imported := range file.Imports {
				importPath, unquoteError := strconv.Unquote(imported.Path.Value)
				if unquoteError != nil {
					return testsBuild{}, unquoteError
				}
				below, isOurs := package_closure.OurDirectory(modules, importPath)
				if isOurs && !build.directories[below] {
					build.directories[below] = true
					reached = append(reached, below)
				}
			}
			for line := range strings.Lines(string(contents)) {
				patterns, embeds := strings.CutPrefix(line, "//go:embed ")
				if !embeds {
					continue
				}
				for _, pattern := range strings.Fields(patterns) {
					build.embedded = append(build.embedded, path.Join(directory, strings.TrimPrefix(
						strings.Trim(pattern, "\"`"), "all:")))
				}
			}
		}
	}
	return build, nil
}

// workspaceModules maps the path of the module at root, and of each one its go.work uses, to its directory below root.
func workspaceModules(root string) (map[string]string, error) {
	contents, readError := os.ReadFile(filepath.Join(root, "go.work"))
	if readError != nil {
		return nil, readError
	}
	work, parseError := modfile.ParseWork("go.work", contents, nil)
	if parseError != nil {
		return nil, parseError
	}
	modules := map[string]string{}
	for _, use := range work.Use {
		directory := path.Clean(use.Path)
		module, moduleError := os.ReadFile(filepath.Join(root, filepath.FromSlash(directory), "go.mod"))
		if moduleError != nil {
			return nil, moduleError
		}
		modules[modfile.ModulePath(module)] = directory
	}
	return modules, nil
}

// heldToItsShard is code, what this process's tests returned, or 1 when they passed and one of them read the live tree
// outside the shard those tests share (#73spc1r). Go reruns a whole test process when any file it read has moved, so
// one such test dealt among the others takes a shard of about a minute with it on every change to the file it read, as
// the changelog's did. It reads the process's own test log, the one go keys the run on, so it sees every read, by
// whatever helper it was made. A process that runs any of liveTreeTests, the shard's or one running the whole package,
// isn't held, nor is one go hands no log, whose result it doesn't keep. Why it refuses is written to said.
func heldToItsShard(code int, said io.Writer) int {
	logFile, run := flag.Lookup("test.testlogfile"), flag.Lookup("test.run")
	if code != 0 || logFile == nil || logFile.Value.String() == "" || selectsAny(run.Value.String(), liveTreeTests()) {
		return code
	}
	reads, readError := unexplainedReads(logFile.Value.String())
	if readError != nil {
		// Ignored: the exit code says the run failed even when its writer can't.
		_, _ = fmt.Fprintf(said, "steward's tests read what this process read of the live tree: %v\n", readError)
		return 1
	}
	if len(reads) == 0 {
		return code
	}
	// Ignored: the exit code says the run failed even when its writer can't.
	_, _ = fmt.Fprintf(said, "a test here read the live tree, so a change to what it read would rerun this whole "+
		"shard: %s. Read a fixture of that shape instead, or, if the test judges the live file itself, add it to "+
		"steward's pin in boxShardTable (sharded_run.go), whose shard takes seconds\n", strings.Join(reads, ", "))
	return 1
}

// unexplainedReads are liveTreeReads of the test log at logPath. It reads what the tests are built from only when a
// read needs it.
func unexplainedReads(logPath string) ([]string, error) {
	contents, readError := os.ReadFile(logPath)
	if readError != nil {
		return nil, readError
	}
	directory, workingDirectoryError := os.Getwd()
	if workingDirectoryError != nil {
		return nil, workingDirectoryError
	}
	root := filepath.Join(directory, "..", "..")
	if len(liveTreeReads(string(contents), directory, root, testsBuild{})) == 0 {
		return nil, nil
	}
	build, buildError := buildOfTests(root)
	if buildError != nil {
		return nil, buildError
	}
	return liveTreeReads(string(contents), directory, root, build), nil
}

// A read is unexplained when a change to it alone would rerun a process whose build it is no part of: a file or a
// directory of the module that no package of the build holds, by a relative path, an absolute one or one after a
// chdir, each said once, and a file of another kind in a package's directory or a package below it. What the build
// holds, a file it embeds among it, a module file, this package's own files and anything outside the module are none.
func TestTheReadsStewardsBuildDoesntExplainAreFound(test *testing.T) {
	test.Parallel()
	root := filepath.FromSlash("/tree")
	build := testsBuild{directories: map[string]bool{"internal/edit": true},
		embedded: []string{"internal/edit/words/*.json", "internal/edit/data"}}
	log := strings.Join([]string{"# test log", "getenv PATH", "stat ../../CHANGELOG.md", "stat ../../CHANGELOG.md",
		"open /tree/internal/driver/run.go", "stat ../../internal/edit", "open /tree/internal/edit/edit.go",
		"open ../../internal/edit/notes.txt", "open ../../internal/edit/words/en.json",
		"open ../../internal/edit/data/deep/one.bin", "open ../../internal/edit/below/below.go", "open ../../go.mod",
		"stat /tree/command/go.mod", "open testdata/a.txt", "stat .", "open /elsewhere/CHANGELOG.md",
		"stat /treehouse", "chdir /tree/internal", "stat driver", ""}, "\n")
	want := []string{"open internal/driver/run.go", "open internal/edit/below/below.go", "open internal/edit/notes.txt",
		"stat CHANGELOG.md", "stat internal/driver"}
	if found := liveTreeReads(log, filepath.Join(root, "command", "steward"), root, build); !slices.Equal(found, want) {
		test.Errorf("the reads found are %q, want %q", found, want)
	}
}

// A run is told from the live tree's shard by the tests its pattern selects, as testing selects them.
func TestAPatternSelectsTheTestsTestingDoes(test *testing.T) {
	test.Parallel()
	names := []string{"TestAlpha", "TestBeta"}
	for run, want := range map[string]bool{"": true, "^(TestGamma|TestBeta)$": true, "Alpha/row": true, "^Alpha": false,
		"^(TestGamma)$": false, "TestGamma/TestBeta": false, "(": false} {
		if selects := selectsAny(run, names); selects != want {
			test.Errorf("%q selects one of %q: %t, want %t", run, names, selects, want)
		}
	}
	if pinned := liveTreeTests(); len(pinned) == 0 || !strings.HasPrefix(pinned[0], "Test") {
		test.Errorf("steward's row of the shard table pins %q, no tests of the live tree", pinned)
	}
}

// TestAPlantedReadOfTheLiveTree stats the path its variable names, in a child
// TestAShardThatReadsTheLiveTreeIsRefused starts.
func TestAPlantedReadOfTheLiveTree(test *testing.T) {
	test.Parallel()
	planted := os.Getenv(plantedReadVariable)
	if planted == "" {
		test.Skip("it plants a read only in a child of TestAShardThatReadsTheLiveTreeIsRefused")
	}
	if _, statError := os.Stat(planted); statError != nil {
		test.Fatal(statError)
	}
}

// A process of this package's tests that passes and read a file steward isn't built from fails, naming the file, and
// one that read a file of a package its build holds passes. Each is this test binary run as go test runs a shard, with
// a test log, which the child's reads are in and this process's are not.
func TestAShardThatReadsTheLiveTreeIsRefused(test *testing.T) {
	test.Parallel()
	executable, executableError := os.Executable()
	if executableError != nil {
		test.Fatal(executableError)
	}
	for _, row := range []struct {
		name, planted, refusal string
	}{
		{name: "the changelog", planted: "../../CHANGELOG.md", refusal: "stat CHANGELOG.md"},
		{name: "the driver", planted: "../../internal/driver", refusal: "stat internal/driver"},
		{name: "a package steward is built from", planted: "../../internal/command_line/streams"},
	} {
		test.Run(row.name, func(test *testing.T) {
			test.Parallel()
			shard := exec.Command(executable, "-test.run", "^(TestAPlantedReadOfTheLiveTree)$", "-test.testlogfile",
				filepath.Join(test.TempDir(), "log"))
			shard.Env = append(os.Environ(), plantedReadVariable+"="+row.planted)
			output, runError := shard.CombinedOutput()
			if refused := runError != nil; refused != (row.refusal != "") ||
				!strings.Contains(string(output), row.refusal) {
				test.Errorf("a shard that stats %s ended %v, want it refused: %t, saying %q:\n%s", row.planted,
					runError, row.refusal != "", row.refusal, output)
			}
		})
	}
}
