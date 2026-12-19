package main

import (
	"fmt"
	"go/ast"
	"go/build/constraint"
	"go/parser"
	"go/token"
	"os"
	"path/filepath"
	"slices"
	"strings"
)

// taggedTest is a package whose tests behind a build tag run as a job of their own, beside the package's untagged run.
// The tagged tests don't compile in the plain binary, so the plain run (its shards and its race entry) is unchanged,
// and the tagged binary, which links what the tag brings in, runs only the tests of the files that need the tag. Each
// row makes one plain job and one -race job, unsharded, named so the tag is part of the name.
type taggedTest struct {
	// directory is the package's directory from the module's root.
	directory string
	// tag is the build tag its tagged files are built with, passed to go test as -tags.
	tag string
	// everyTest runs every test of the package with the tag, for a tag that changes what the package's untagged tests
	// do as well as adding tests, where the default is exactly the tests only the tag builds.
	everyTest bool
	// reason is why the tests are tagged.
	reason string
}

// taggedTests is every package that has a tagged binary. A custom build tag in a test file with no row here is
// refused (TestEveryCustomTestTagHasATaggedJob), since a test behind a tag no job passes never runs.
var taggedTests = []taggedTest{
	{
		directory: "internal/driver",
		tag:       "cohere_rules",
		reason: "its tests that need a real TypeScript rule link every rule, so they run in a binary of their own, " +
			"and " +
			"a change to a rule reruns that binary and not the driver's plain tests, which run on stub rules",
	},
	{
		directory: "internal/go_language/rename/global_rename",
		tag:       "rename_differential",
		everyTest: true,
		reason: "a build with the tag proves every platform expectation it builds from a stored difference, and " +
			"loads " +
			"every stored proof's before side too, so the package's own tests run under it as well (platform_differential.go)",
	},
}

// taggedJobStep is the step of the plain job of a tagged binary, `tagged:<directory>:<tag>`, and taggedRaceJobStep its
// -race job's. The tag is in the name so two tags of one package are two steps, and no step name holds a space, which
// the readers of step lines split on.
func taggedJobStep(test taggedTest) string { return "tagged:" + test.directory + ":" + test.tag }

func taggedRaceJobStep(test taggedTest) string {
	return "race-tagged:" + test.directory + ":" + test.tag
}

// taggedRun is go test's -run for a tagged binary: exactly the tests declared in the package's _test.go files whose
// build constraint holds with the tag and fails without it, read from the files themselves each time, so a test moved
// behind the tag or out from behind it changes the run with no list to edit. Empty when the package holds none. A row
// that runs every test runs `.`.
func taggedRun(root string, test taggedTest) (string, error) {
	if test.everyTest {
		return ".", nil
	}
	names, namesError := taggedTestNames(filepath.Join(root, filepath.FromSlash(test.directory)), test.tag)
	if namesError != nil || len(names) == 0 {
		return "", namesError
	}
	return "^(" + strings.Join(names, "|") + ")$", nil
}

// taggedTestNames are the Test functions of the _test.go files in directory that are built only with tag, sorted.
func taggedTestNames(directory string, tag string) ([]string, error) {
	files, globError := filepath.Glob(filepath.Join(directory, "*_test.go"))
	if globError != nil {
		return nil, globError
	}
	names := []string{}
	for _, path := range files {
		parsed, parseError := parser.ParseFile(token.NewFileSet(), path, nil, parser.ParseComments)
		if parseError != nil {
			return nil, fmt.Errorf("reading %s for its build constraint: %w", path, parseError)
		}
		requires, requiresError := constraintRequires(parsed, tag)
		if requiresError != nil {
			return nil, fmt.Errorf("%s: %w", path, requiresError)
		}
		if !requires {
			continue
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

// constraintRequires reports whether the file's //go:build line holds with tag set and fails with it unset, every
// other tag taken as set, so `cohere_rules && unix` is judged by the tag alone.
func constraintRequires(parsed *ast.File, tag string) (bool, error) {
	for _, group := range parsed.Comments {
		if group.Pos() > parsed.Package {
			break
		}
		for _, comment := range group.List {
			if !constraint.IsGoBuild(comment.Text) {
				continue
			}
			expression, parseError := constraint.Parse(comment.Text)
			if parseError != nil {
				return false, fmt.Errorf("reading %q: %w", comment.Text, parseError)
			}
			holds := func(set bool) bool {
				return expression.Eval(func(name string) bool { return name != tag || set })
			}
			return holds(true) && !holds(false), nil
		}
	}
	return false, nil
}

// taggedJobsLine is the script's line for the tagged jobs (macBoxTaggedLine): a row a line, the directory, the tag and
// the run, which hold no space, for each tagged package of the tree at root that has tagged tests.
func taggedJobsLine(root string) (string, error) {
	rows := []string{}
	for _, test := range taggedTests {
		if information, statError := os.Stat(
			filepath.Join(root, filepath.FromSlash(test.directory)),
		); statError != nil ||
			!information.IsDir() {
			continue
		}
		run, runError := taggedRun(root, test)
		if runError != nil {
			return "", runError
		}
		if run != "" {
			rows = append(rows, test.directory+" "+test.tag+" "+run)
		}
	}
	if len(rows) == 0 {
		return macBoxTaggedLine, nil
	}
	return "taggedJobs=" + shellQuoted(strings.Join(rows, "\n")), nil
}
