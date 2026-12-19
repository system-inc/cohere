package main

import (
	"go/ast"
	"go/build"
	"go/build/constraint"
	"go/parser"
	"go/token"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/system-inc/cohere/internal/testing/repository"
)

// A test behind a custom build tag that no job passes never runs, and its file reads as covered. Every custom tag in
// the //go:build line of any _test.go file of the module therefore has a row in taggedTests, whose jobs run the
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
	for _, row := range taggedTests {
		rowTags[row.tag] = true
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
		expression := buildConstraintOf(test, parsed)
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
					test.Errorf("%s is built with the tag %q, which no job in taggedTests passes to go test, so its "+
						"tests never run: add a row for it", relative, name)
				}
			}
		}
	}
	// The controls: constraints were found, and the tag this guard exists for is among the custom ones.
	if files < 100 || !seen["cohere_rules"] {
		test.Fatalf("read %d constraints and found the custom tags %v, so this test compared nothing it knows", files,
			slices.Sorted(mapsKeys(seen)))
	}
}

// A tagged job runs exactly the tests of the files built only with its tag: a Test function of a file whose constraint
// holds with the tag and fails without it, whatever else the constraint says, and none of an untagged file's.
func TestATaggedJobRunsExactlyTheTestsOfTheTaggedFiles(test *testing.T) {
	test.Parallel()
	directory := test.TempDir()
	files := map[string]string{
		"tagged_test.go": "//go:build mytag\n\npackage probe\n\nimport \"testing\"\n\n" +
			"func TestTagged(t *testing.T) {}\n\nfunc helper() {}\n",
		"both_test.go":          "//go:build mytag && unix\n\npackage probe\n\nimport \"testing\"\n\nfunc TestBoth(t *testing.T) {}\n",
		"plain_test.go":         "package probe\n\nimport \"testing\"\n\nfunc TestPlain(t *testing.T) {}\n",
		"other_test.go":         "//go:build unix\n\npackage probe\n\nimport \"testing\"\n\nfunc TestOther(t *testing.T) {}\n",
		"untagged_main_test.go": "//go:build !mytag\n\npackage probe\n\nimport \"testing\"\n\nfunc TestUntaggedOnly(t *testing.T) {}\n",
		"main_test.go":          "//go:build mytag\n\npackage probe\n\nimport \"testing\"\n\nfunc TestMain(m *testing.M) {}\n",
	}
	for name, source := range files {
		if writeError := os.WriteFile(filepath.Join(directory, name), []byte(source), 0o644); writeError != nil {
			test.Fatal(writeError)
		}
	}
	names, namesError := taggedTestNames(directory, "mytag")
	if namesError != nil {
		test.Fatal(namesError)
	}
	if want := []string{"TestBoth", "TestTagged"}; !slices.Equal(names, want) {
		test.Fatalf("the tagged job runs %v, want %v", names, want)
	}
	run, runError := taggedRun(filepath.Dir(directory), taggedTest{directory: filepath.Base(directory), tag: "mytag"})
	if runError != nil {
		test.Fatal(runError)
	}
	if run != "^(TestBoth|TestTagged)$" {
		test.Fatalf("the run is %q", run)
	}
}

// The real tree's tagged run holds the driver's tagged tests, and no plain one: the control for the probe above.
func TestTheDriversTaggedJobRunsOnlyItsTaggedTests(test *testing.T) {
	test.Parallel()
	root, rootError := repository.Root()
	if rootError != nil {
		test.Fatal(rootError)
	}
	run, runError := taggedRun(root, taggedTests[0])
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

// buildConstraintOf is the file's //go:build expression, nil when it has none.
func buildConstraintOf(test *testing.T, parsed *ast.File) constraint.Expr {
	test.Helper()
	for _, group := range parsed.Comments {
		if group.Pos() > parsed.Package {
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

// mapsKeys is the keys of seen, for a failure's message.
func mapsKeys(seen map[string]bool) func(yield func(string) bool) {
	return func(yield func(string) bool) {
		for name := range seen {
			if !yield(name) {
				return
			}
		}
	}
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
