package guard

import (
	"go/ast"
	"go/build"
	"go/build/constraint"
	"go/parser"
	"go/token"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/system-inc/cohere/internal/testing/repository"
	"github.com/system-inc/cohere/internal/testing/tagged_tests"
)

// A test behind a custom build tag that no job passes never runs, and its file reads as covered. Every custom tag in
// the //go:build line of any _test.go file of the module therefore has a row in tagged_tests.Rows, whose jobs run the
// tests it builds. The tags that are not custom are the toolchain's: an operating system, an architecture, `unix`, the
// release tags go1.N, the compiler, cgo and the sanitizers.
func TestEveryCustomTestTagHasATaggedJob(test *testing.T) {
	test.Parallel()
	root, rootError := repository.Root()
	if rootError != nil {
		test.Fatal(rootError)
	}
	known := toolchainTags(test)
	rowTags := map[string]bool{}
	for _, row := range tagged_tests.Rows {
		rowTags[row.Tag] = true
	}
	files, seen := 0, map[string]bool{}
	for _, path := range repository.OurTestFiles(test, root) {
		parsed, parseError := parser.ParseFile(
			token.NewFileSet(),
			path,
			nil,
			parser.ParseComments|parser.PackageClauseOnly,
		)
		if parseError != nil {
			test.Fatalf("reading %s: %v", path, parseError)
		}
		expression := buildConstraintOf(test, parsed.Comments, parsed.Package)
		if expression == nil {
			continue
		}
		files++
		for _, name := range tagsOf(expression) {
			if !known[name] {
				seen[name] = true
				if !rowTags[name] {
					relative, relativeError := filepath.Rel(root, path)
					if relativeError != nil {
						relative = path
					}
					test.Errorf("%s is built with the tag %q, which no job in tagged_tests.Rows passes to go test, so "+
						"its tests never run: add a row for it", relative, name)
				}
			}
		}
	}
	// The controls: constraints were found, and the tag this guard exists for is among the custom ones.
	if files < 100 || !seen["cohere_rules"] {
		test.Fatalf("read %d constraints and found the custom tags %v, so this test compared nothing it knows", files,
			slices.Sorted(func(yield func(string) bool) {
				for name := range seen {
					if !yield(name) {
						return
					}
				}
			}))
	}
}

// Every tagged row selects tests in the tree: its plain job, and its -race job when it has one, each with a run that
// names at least one test, since a job that selects nothing passes.
func TestEveryTaggedRowSelectsTests(test *testing.T) {
	test.Parallel()
	root, rootError := repository.Root()
	if rootError != nil {
		test.Fatal(rootError)
	}
	for _, row := range tagged_tests.Rows {
		if _, runError := tagged_tests.Run(root, row, false); runError != nil {
			test.Error(runError)
		}
		if row.Race {
			if _, runError := tagged_tests.Run(root, row, true); runError != nil {
				test.Error(runError)
			}
		}
	}
}

// The real tree's tagged run holds the driver's tagged tests, and no plain one: the control for the probe beside the
// table, which plants its files.
func TestTheDriversTaggedJobRunsOnlyItsTaggedTests(test *testing.T) {
	test.Parallel()
	root, rootError := repository.Root()
	if rootError != nil {
		test.Fatal(rootError)
	}
	run, runError := tagged_tests.Run(root, tagged_tests.Rows[0], false)
	if runError != nil {
		test.Fatal(runError)
	}
	if !strings.Contains(run, "|TestPrintConfigExplainsAFile|") &&
		!strings.HasPrefix(run, "^(TestPrintConfigExplainsAFile|") {
		test.Errorf("the driver's tagged run does not hold a test that names a rule: %.200s", run)
	}
	for _, plain := range []string{
		"TestARunOverNoLinkedRulesIsRefusedByName",
		"TestRulesFlagListsEveryRegisteredRule",
	} {
		if strings.Contains(run, plain) {
			test.Errorf("the driver's tagged run holds the plain test %s", plain)
		}
	}
}

// buildConstraintOf is the //go:build expression among the comments before the package clause, nil when there is none.
func buildConstraintOf(test *testing.T, comments []*ast.CommentGroup, packageClause token.Pos) constraint.Expr {
	test.Helper()
	for _, group := range comments {
		if group.Pos() > packageClause {
			break
		}
		for _, comment := range group.List {
			if constraint.IsGoBuild(comment.Text) {
				expression, parseError := constraint.Parse(comment.Text)
				if parseError != nil {
					test.Fatalf("reading %q: %v", comment.Text, parseError)
				}
				return expression
			}
		}
	}
	return nil
}

// toolchainTags are the tags go itself defines: every operating system and architecture its `go tool dist list`
// names, the release and tool tags of go/build's default context, and the build tags the context sets, with the ones
// go/build documents but no list holds: unix, the compiler, cgo and the sanitizers.
func toolchainTags(test *testing.T) map[string]bool {
	test.Helper()
	output, listError := exec.Command("go", "tool", "dist", "list").Output()
	if listError != nil {
		test.Fatalf("go tool dist list: %v", listError)
	}
	known := map[string]bool{"unix": true, "cgo": true, "race": true, "msan": true, "asan": true, "gc": true,
		"gccgo": true}
	for _, platform := range strings.Fields(string(output)) {
		operatingSystem, architecture, _ := strings.Cut(platform, "/")
		known[operatingSystem], known[architecture] = true, true
	}
	for _, tags := range [][]string{build.Default.ReleaseTags, build.Default.ToolTags, build.Default.BuildTags} {
		for _, name := range tags {
			known[name] = true
		}
	}
	if len(known) < 20 {
		test.Fatalf("the toolchain's tags came to %d, so this test compared nothing it knows", len(known))
	}
	return known
}

// tagsOf are the tags a build constraint names.
func tagsOf(expression constraint.Expr) []string {
	switch typed := expression.(type) {
	case *constraint.TagExpr:
		return []string{typed.Tag}
	case *constraint.NotExpr:
		return tagsOf(typed.X)
	case *constraint.AndExpr:
		return append(tagsOf(typed.X), tagsOf(typed.Y)...)
	case *constraint.OrExpr:
		return append(tagsOf(typed.X), tagsOf(typed.Y)...)
	}
	return nil
}
