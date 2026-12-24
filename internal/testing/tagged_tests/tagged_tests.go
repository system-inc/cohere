// Package tagged_tests is the table of packages whose tests behind a build tag run as jobs of their own, and what a
// tagged job runs. steward's two roads (its gate script and its library plan) read the table to start the jobs, and
// internal/testing/guard reads it to hold every custom tag of a test file to a row, so it imports nothing of steward.
package tagged_tests

import (
	"errors"
	"fmt"
	"go/ast"
	"go/build"
	"go/parser"
	"go/token"
	"io/fs"
	"os"
	"path"
	"path/filepath"
	"slices"
	"strings"
)

// Row is a package whose tests behind a build tag run as a job of their own, beside the package's untagged run. The
// tagged tests don't compile in the plain binary, so the plain run (its shards and its race entry) is unchanged, and
// the tagged binary, which links what the tag brings in, runs only the tests of the files that need the tag. Each row
// makes one plain job and, when Race is set, one -race job, unsharded, named so the tag is part of the name.
type Row struct {
	// Directory is the package's directory from the module's root.
	Directory string
	// Tag is the build tag its tagged files are built with, passed to go test as -tags.
	Tag string
	// EveryTest runs every test of the package with the tag, for a tag that changes what the package's untagged tests
	// do as well as adding tests, where the default is exactly the tests only the tag builds.
	EveryTest bool
	// Race is whether the package has a whole-package -race entry in steward's race list, so the row has a -race job
	// too, which selects tests like the plain one and is refused when it selects none.
	Race bool
	// Reason is why the tests are tagged.
	Reason string
}

// Rows is every package that has a tagged binary. A custom build tag in a test file with no row here is refused
// (guard's TestEveryCustomTestTagHasATaggedJob), since a test behind a tag no job passes never runs.
var Rows = []Row{
	{
		Directory: "internal/driver",
		Tag:       "cohere_rules",
		Race:      true,
		Reason: "its tests that need a real TypeScript rule link every rule, so they run in a binary of their own, " +
			"and a change to a rule reruns that binary and not the driver's plain tests, which run on stub rules",
	},
	{
		Directory: "command/cohere-dispatch",
		Tag:       "cohere_rules",
		Reason: "its early-return test on a lint rule's finding starts the real cohere, with every rule linked, " +
			"while the rest start the cohere on stub rules, so a change to a rule reruns that one test and not " +
			"the dispatcher's plain tests",
	},
	{
		Directory: "internal/go_language/rename/global_rename",
		Tag:       "rename_differential",
		EveryTest: true,
		Race:      true,
		Reason: "a build with the tag proves every platform expectation it builds from a stored difference, and " +
			"loads every stored proof's before side too, so the package's own tests run under it as well " +
			"(platform_differential.go)",
	},
}

// JobStep is the step of the plain job of a tagged binary, `tagged:<directory>:<tag>`, and RaceJobStep its -race job's.
// The tag is in the name so two tags of one package are two steps, and no step name holds a space, which the readers
// of step lines split on.
func JobStep(row Row) string { return "tagged:" + row.Directory + ":" + row.Tag }

// RaceJobStep is the step of a tagged binary's -race job.
func RaceJobStep(row Row) string { return "race-tagged:" + row.Directory + ":" + row.Tag }

// Run is go test's -run for a tagged binary, plain or under -race: exactly the tests declared in the package's _test.go
// files that build with the row's tag and not without it, as a real build of this machine judges the files, read from
// the files themselves each time, so a test moved behind the tag or out from behind it changes the run with no list to
// edit. A row that runs every test runs `.`. A row whose tag selects no test is an error naming the row, since a job
// that selects nothing passes.
func Run(root string, row Row, race bool) (string, error) {
	if row.EveryTest {
		return ".", nil
	}
	names, namesError := Names(filepath.Join(root, filepath.FromSlash(row.Directory)), row.Tag, race)
	if namesError != nil {
		return "", fmt.Errorf("the tagged tests of %s under the tag %s: %w", row.Directory, row.Tag, namesError)
	}
	if len(names) == 0 {
		kind := "plain"
		if race {
			kind = "-race"
		}
		return "", fmt.Errorf("the %s job of %s under the tag %s selects no test: no _test.go file there builds only "+
			"with the tag on this machine, so the job would pass having run nothing", kind, row.Directory, row.Tag)
	}
	return "^(" + strings.Join(names, "|") + ")$", nil
}

// Names are the Test functions of the _test.go files in directory that build with tag and not without it, sorted, as
// go/build judges each file for this machine's operating system, architecture, cgo and release tags, with race set as
// the job's.
func Names(directory string, tag string, race bool) ([]string, error) {
	files, globError := filepath.Glob(filepath.Join(directory, "*_test.go"))
	if globError != nil {
		return nil, globError
	}
	names := []string{}
	for _, path := range files {
		directoryOfFile, name := filepath.Split(path)
		withTag, withTagError := builds(directoryOfFile, name, tag, race, true)
		if withTagError != nil {
			return nil, withTagError
		}
		without, withoutError := builds(directoryOfFile, name, tag, race, false)
		if withoutError != nil {
			return nil, withoutError
		}
		if !withTag || without {
			continue
		}
		parsed, parseError := parser.ParseFile(token.NewFileSet(), path, nil, parser.SkipObjectResolution)
		if parseError != nil {
			return nil, fmt.Errorf("reading %s: %w", path, parseError)
		}
		for _, declaration := range parsed.Decls {
			function, isFunction := declaration.(*ast.FuncDecl)
			if isFunction && function.Recv == nil && strings.HasPrefix(function.Name.Name, "Test") &&
				function.Name.Name != "TestMain" {
				names = append(names, function.Name.Name)
			}
		}
	}
	slices.Sort(names)
	return names, nil
}

// builds reports whether go/build matches the file for this machine with the tag set or not, and race as given.
func builds(directory string, name string, tag string, race bool, withTag bool) (bool, error) {
	context := build.Default
	context.BuildTags = slices.Clone(build.Default.BuildTags)
	if withTag {
		context.BuildTags = append(context.BuildTags, tag)
	}
	if race {
		context.BuildTags = append(context.BuildTags, "race")
	}
	return context.MatchFile(directory, name)
}

// Unbuilt are the _test.go files among files, named from root with slashes, that no plain run compiles on a machine of
// the operating system and architecture: neither the untagged run nor one under a tag its directory has in rows. No
// test in one runs there, and go test says nothing of it. A file that isn't there is no file to run.
func Unbuilt(root string, files []string, rows []Row, system string, architecture string) ([]string, error) {
	context := build.Default
	context.GOOS, context.GOARCH = system, architecture
	unbuilt := []string{}
	for _, file := range files {
		if !strings.HasSuffix(file, "_test.go") {
			continue
		}
		place := filepath.Join(root, filepath.FromSlash(file))
		// Asked first, since go/build judges a name such as a_darwin_test.go without opening the file.
		if _, statError := os.Lstat(place); errors.Is(statError, fs.ErrNotExist) {
			continue
		}
		directory, name := filepath.Split(place)
		isBuilt := false
		for _, tags := range tagsOf(rows, path.Dir(file)) {
			context.BuildTags = tags
			matches, matchError := context.MatchFile(directory, name)
			if matchError != nil {
				return nil, fmt.Errorf("reading what builds %s: %w", file, matchError)
			}
			isBuilt = isBuilt || matches
		}
		if !isBuilt {
			unbuilt = append(unbuilt, file)
		}
	}
	return unbuilt, nil
}

// tagsOf are the build tags of each plain run of directory's tests: none, and then each row's.
func tagsOf(rows []Row, directory string) [][]string {
	runs := [][]string{nil}
	for _, row := range rows {
		if row.Directory == directory {
			runs = append(runs, []string{row.Tag})
		}
	}
	return runs
}

// NeedsTag reports whether the _test.go file builds with tag and not without it on this machine, in the plain job or in
// the -race one: a test in it runs in the tagged binary and in no other.
func NeedsTag(directory string, name string, tag string) (bool, error) {
	for _, race := range []bool{false, true} {
		withTag, withTagError := builds(directory, name, tag, race, true)
		if withTagError != nil {
			return false, withTagError
		}
		without, withoutError := builds(directory, name, tag, race, false)
		if withoutError != nil {
			return false, withoutError
		}
		if withTag && !without {
			return true, nil
		}
	}
	return false, nil
}
