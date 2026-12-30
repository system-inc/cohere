package go_language

import (
	"encoding/json"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"testing"

	"golang.org/x/tools/go/packages"

	"github.com/system-inc/cohere/internal/disk_reads"
	"github.com/system-inc/cohere/internal/go_language/contract"
	"github.com/system-inc/cohere/internal/go_language/load"
	"github.com/system-inc/cohere/internal/go_language/project"
	"github.com/system-inc/cohere/internal/go_language/rules"
	"github.com/system-inc/cohere/internal/settings/settings_file"
)

// describedAt is the project at root as describing one reads it for the inputs record: its workspace read and its
// census taken through one set of reads.
func describedAt(test *testing.T, root string) *describedProject {
	test.Helper()
	reads := disk_reads.New()
	workspace, workspaceError := project.ReadWorkspaceThrough(reads, root)
	if workspaceError != nil {
		test.Fatal(workspaceError)
	}
	census, censusError := project.TakeCensus(workspace, settings_file.IgnoreScope{})
	if censusError != nil {
		test.Fatal(censusError)
	}
	return &describedProject{workspace: workspace, census: census, diskReads: reads}
}

// watchesForAbsent reports whether record misses a replay once path appears: it names path absent, or lists the
// directory path would appear in.
func watchesForAbsent(record contract.InputsRecord, path string) bool {
	return slices.Contains(record.Absent, path) || slices.Contains(record.Directories, filepath.Dir(path))
}

// The inputs record adds what describing the project read to the load's: the ignore files of the nearest repository
// above the root, there or absent from the repository down to the root, and in each directory of a module; no `.git`
// between the root and the repository, whose own is only probed; the repository's info/exclude, and its index, which
// the census reads at any root since a tracked path is never ignored; the settings file; a file of ours nobody could
// read; and a staticcheck.conf in an analyzed package's directory and every one above it. A path absent from a
// directory whose listing is named needs no entry of its own, and one absent anywhere else has one. Nothing is said of
// the ignore files above the repository, which git never reads.
func TestTheInputsRecordNamesWhatDescribingTheProjectRead(test *testing.T) {
	test.Parallel()

	base, resolveError := filepath.EvalSymlinks(test.TempDir())
	if resolveError != nil {
		test.Fatal(resolveError)
	}
	repository := filepath.Join(base, "repository")
	root := filepath.Join(repository, "between", "project")
	for file, contents := range map[string]string{
		filepath.Join(repository, ".gitignore"):       "x\n",
		filepath.Join(root, "go.mod"):                 "module example.com/project\n",
		filepath.Join(root, "sub", ".gitignore"):      "x\n",
		filepath.Join(repository, ".git", "index"):    "x\n",
		filepath.Join(repository, "staticcheck.conf"): "x\n",
	} {
		if makeError := os.MkdirAll(filepath.Dir(file), 0o755); makeError != nil {
			test.Fatal(makeError)
		}
		if writeError := os.WriteFile(file, []byte(contents), 0o644); writeError != nil {
			test.Fatal(writeError)
		}
	}
	unreadable := filepath.Join(root, "sub", "unreadable.go")
	described := describedAt(test, root)
	described.unreadable = []contract.UnreadableRecord{{File: unreadable, Error: "permission denied"}}
	pipeline := &pipeline{request: invocation{root: root}, described: described}
	loaded := &load.Loaded{
		Packages: []*packages.Package{{Dir: filepath.Join(root, "sub")}},
		Inputs:   func() load.Inputs { return load.Inputs{} },
	}

	record := pipeline.inputsRecord(loaded)

	for _, want := range []string{
		filepath.Join(repository, ".gitignore"),
		filepath.Join(root, "sub", ".gitignore"),
		filepath.Join(root, "go.mod"),
		filepath.Join(repository, ".git", "index"),
		filepath.Join(repository, "staticcheck.conf"),
		unreadable,
	} {
		if !slices.Contains(record.Files, want) {
			test.Errorf("the files do not name %s: %q", want, record.Files)
		}
	}
	between := filepath.Join(repository, "between")
	for _, want := range []string{
		filepath.Join(between, ".gitignore"),
		filepath.Join(between, ".git"),
		filepath.Join(repository, ".git", "info", "exclude"),
		filepath.Join(between, "staticcheck.conf"),
		filepath.Join(base, "staticcheck.conf"),
		string(filepath.Separator) + "staticcheck.conf",
	} {
		if !slices.Contains(record.Absent, want) {
			test.Errorf("the absent paths do not name %s: %q", want, record.Absent)
		}
	}
	if want := []string{root, filepath.Join(root, "sub")}; !slices.Equal(record.Directories, want) {
		test.Errorf("the directories are %q, want the module's own, %q", record.Directories, want)
	}
	for _, absent := range record.Absent {
		if slices.Contains(record.Directories, filepath.Dir(absent)) {
			test.Errorf("%s is named absent beside its directory's listing, which says so already", absent)
		}
	}
	if !slices.Contains(record.Probed, filepath.Join(repository, ".git")) {
		test.Errorf("the probed directories do not name the repository's .git: %q", record.Probed)
	}
	for _, unwanted := range []string{filepath.Join(base, ".git"), filepath.Join(base, ".gitignore")} {
		if slices.Contains(record.Absent, unwanted) || slices.Contains(record.Files, unwanted) {
			test.Errorf("the record names %s, which the census never reads", unwanted)
		}
	}
	if !slices.IsSorted(record.Files) || !slices.IsSorted(record.Absent) {
		test.Errorf("the lists are not sorted: %q, %q", record.Files, record.Absent)
	}
	// The index is named again with what the census read it for, the walk of the root below its repository, so the
	// driver keys it on that rather than on its bytes (#m1daxxk).
	wantTracked := []contract.TrackedIgnoredScope{
		{Index: filepath.Join(repository, ".git", "index"), Root: repository, Scope: "between/project"},
	}
	if !slices.Equal(record.TrackedIgnored, wantTracked) {
		test.Errorf("the record's trackedIgnored is %+v, want %+v", record.TrackedIgnored, wantTracked)
	}
}

// A path that is absent from a directory the run only probed keeps its own entry, though the directory is named:
// nothing there watches a listing. A repository with no index and no exclude file is where both hold: git writes
// either into a `.git` whose identity never moves. An index that is not there has nothing to key, so it is never named
// under trackedIgnored.
func TestAPathAbsentFromAProbedDirectoryKeepsItsEntry(test *testing.T) {
	test.Parallel()
	root, resolveError := filepath.EvalSymlinks(test.TempDir())
	if resolveError != nil {
		test.Fatal(resolveError)
	}
	if makeError := os.MkdirAll(filepath.Join(root, ".git"), 0o755); makeError != nil {
		test.Fatal(makeError)
	}
	if writeError := os.WriteFile(filepath.Join(root, "go.mod"), []byte("module example.com/m\n"),
		0o644); writeError != nil {
		test.Fatal(writeError)
	}
	pipeline := &pipeline{request: invocation{root: root}, described: describedAt(test, root)}
	record := pipeline.inputsRecord(&load.Loaded{Inputs: func() load.Inputs { return load.Inputs{} }})
	if git := filepath.Join(root, ".git"); !slices.Equal(record.Probed, []string{git}) ||
		slices.Contains(record.Directories, git) {
		test.Fatalf("want %s probed and never listed, got probed %q, listed %q", git, record.Probed,
			record.Directories)
	}
	if index := filepath.Join(root, ".git", "index"); !slices.Contains(record.Absent, index) {
		test.Errorf("the absent paths do not name %s, below a directory only probed: %q", index, record.Absent)
	}
	if len(record.TrackedIgnored) != 0 {
		test.Errorf("a repository with no index names one to key on: %+v", record.TrackedIgnored)
	}
}

// A file only another build compiles is read for where its package clause says it is as the host's are, so the
// staticcheck.conf beside a grammar that a platform's parser names is an input of the run, there or absent.
func TestTheInputsRecordFollowsAnotherBuildsClauses(test *testing.T) {
	test.Parallel()
	root, resolveError := filepath.EvalSymlinks(test.TempDir())
	if resolveError != nil {
		test.Fatal(resolveError)
	}
	if writeError := os.WriteFile(filepath.Join(root, "go.mod"), []byte("module example.com/m\n"),
		0o644); writeError != nil {
		test.Fatal(writeError)
	}
	parser := filepath.Join(root, "parser", "parser_windows.go")
	grammar := filepath.Join(root, "grammar")
	described := describedAt(test, root)
	described.contents = map[string][]byte{parser: []byte("//line " + grammar + "/grammar.y:1\npackage parser\n")}
	pipeline := &pipeline{
		request:   invocation{root: root},
		described: described,
		clauses:   newClauseFiles(described.contents, false),
		buildRuns: []buildRun{{compiled: map[string]bool{parser: true}}},
	}
	record := pipeline.inputsRecord(&load.Loaded{Inputs: func() load.Inputs { return load.Inputs{} }})
	if configuration := filepath.Join(grammar, "staticcheck.conf"); !slices.Contains(record.Absent, configuration) {
		test.Errorf("the absent paths do not name %s, beside the grammar the windows file names: %q", configuration,
			record.Absent)
	}
}

// TestTheInputsRecordNamesAWorktreesSharedExclude: a root whose `.git` is a worktree's file names the info/exclude in
// the common directory its git directory shares, there or absent, since the census reads it (#vdbcswp).
func TestTheInputsRecordNamesAWorktreesSharedExclude(test *testing.T) {
	test.Parallel()
	base, resolveError := filepath.EvalSymlinks(test.TempDir())
	if resolveError != nil {
		test.Fatal(resolveError)
	}
	main, root := filepath.Join(base, "main"), filepath.Join(base, "tree")
	gitDirectory := filepath.Join(main, ".git", "worktrees", "tree")
	for _, directory := range []string{gitDirectory, root} {
		if makeError := os.MkdirAll(directory, 0o755); makeError != nil {
			test.Fatal(makeError)
		}
	}
	for file, contents := range map[string]string{
		filepath.Join(root, ".git"):              "gitdir: " + gitDirectory + "\n",
		filepath.Join(gitDirectory, "commondir"): "../..\n",
	} {
		if writeError := os.WriteFile(file, []byte(contents), 0o644); writeError != nil {
			test.Fatal(writeError)
		}
	}
	if writeError := os.WriteFile(filepath.Join(root, "go.mod"), []byte("module example.com/tree\n"),
		0o644); writeError != nil {
		test.Fatal(writeError)
	}
	pipeline := &pipeline{request: invocation{root: root}, described: describedAt(test, root)}
	record := pipeline.inputsRecord(&load.Loaded{Inputs: func() load.Inputs { return load.Inputs{} }})
	shared := filepath.Join(main, ".git", "info", "exclude")
	if !slices.Contains(record.Absent, shared) {
		test.Errorf("the absent paths do not name the shared exclude %s: %q", shared, record.Absent)
	}
	if worktreeOwn := filepath.Join(root, ".git", "info", "exclude"); slices.Contains(record.Absent, worktreeOwn) ||
		slices.Contains(record.Files, worktreeOwn) {
		test.Errorf("the record names %s, below a `.git` that is a file", worktreeOwn)
	}
}

// The inputs record of a run that checked a placed package names what the package's load and its resolution read
// (#hkd0np1): every placed file at its path on the disk, the module's go.mod and go.sum, there or absent, its own
// package's file, the directories the package's patterns listed and the module's, and the package's directory as
// absent, never listed. It names no virtual name, which no disk holds, and nothing in the temporary directory the
// overlay was written to, which the run removes.
func TestTheInputsRecordOfAPlacedRunNamesWhatItsLoadRead(test *testing.T) {
	test.Parallel()
	root := copyFixture(test, placedFixture)
	// Made a generated file, so the placed package's check looks for its generator, which no other check does.
	generatedOracle := filepath.Join(root, "oracles", "rules", "alpha", "oracle.go")
	oracle, readError := os.ReadFile(generatedOracle)
	if readError != nil {
		test.Fatal(readError)
	}
	if writeError := os.WriteFile(generatedOracle, append([]byte("// Code generated by make_oracle. DO NOT EDIT.\n\n"),
		oracle...), 0o644); writeError != nil {
		test.Fatal(writeError)
	}
	ran, _ := runNoting(test, root, standardLibrarySource{}, rules.All(), nil)
	var record contract.InputsRecord
	for line := range strings.Lines(ran.stream) {
		if !strings.HasPrefix(line, `{"kind":"inputs"`) {
			continue
		}
		if decodeError := json.Unmarshal([]byte(line), &record); decodeError != nil {
			test.Fatalf("the inputs record does not decode: %v\n%s", decodeError, line)
		}
	}
	module := filepath.Join(root, "tool")
	placedDirectory := filepath.Join(module, "placed_oracle")
	oracles := filepath.Join(root, "oracles")
	for _, want := range []string{
		filepath.Join(oracles, "testdata", "main.go"),
		filepath.Join(oracles, "rules", "alpha", "oracle.go"),
		filepath.Join(oracles, "rules", "delta", "plan9.go"),
		filepath.Join(module, "go.mod"),
		filepath.Join(module, "internal", "thing", "thing.go"),
	} {
		if !slices.Contains(record.Files, want) {
			test.Errorf("the files do not name %s: %q", want, record.Files)
		}
	}
	if sum := filepath.Join(module, "go.sum"); !slices.Contains(record.Files, sum) &&
		!watchesForAbsent(record, sum) {
		test.Errorf("the record names %s neither as a file nor as absent", sum)
	}
	for _, want := range []string{
		filepath.Join(oracles, "rules"),
		filepath.Join(oracles, "rules", "alpha"),
		filepath.Join(oracles, "rules", "delta"),
		module,
		filepath.Join(module, "internal", "thing"),
	} {
		if !slices.Contains(record.Directories, want) {
			test.Errorf("the directories do not name %s: %q", want, record.Directories)
		}
	}
	if generator := filepath.Join(oracles, "rules", "alpha", "tools", "make_oracle"); !slices.Contains(record.Absent,
		generator) {
		test.Errorf("the absent paths do not name %s, where the placed package's check looked for a generator: %q",
			generator, record.Absent)
	}
	if !watchesForAbsent(record, placedDirectory) {
		test.Errorf("the record would replay once the package's directory %s appears: absent %q, listed %q",
			placedDirectory, record.Absent, record.Directories)
	}
	virtualName := regexp.MustCompile(`^placed\d+_.*_placed\.go$`)
	for _, paths := range [][]string{record.Files, record.Directories, record.Absent} {
		for _, path := range paths {
			if virtualName.MatchString(filepath.Base(path)) || strings.Contains(path, "cohere-placed-") {
				test.Errorf("the record names %s, a virtual name or a path in the overlay's temporary directory", path)
			}
		}
	}
	for _, paths := range [][]string{record.Files, record.Directories} {
		for _, path := range paths {
			if insideScope(path, []string{placedDirectory}) {
				test.Errorf("the record names %s, at or below the package's directory, which no disk holds", path)
			}
		}
	}
}
