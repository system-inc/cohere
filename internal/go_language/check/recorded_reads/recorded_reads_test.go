package recorded_reads

import (
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/system-inc/cohere/internal/go_language/check/recorded_reads/tree_tests"
	"github.com/system-inc/cohere/internal/go_language/rules"
)

// Each planted read is heard as what it reads and nothing else: a read a helper of go/types makes for its caller, and
// one on a goroutine the pass starts, are the pass's, and what the type checker fills in or asks for itself on the
// way is no one's. Red with any of silencings left out that a planted read reaches, as hasInvalidEmbeddedFields.
func TestEachPlantedReadIsHeardWhole(test *testing.T) {
	test.Parallel()
	heard := hear(test, request{Planted: true})
	if len(heard.Planted) != len(plantedReads) {
		test.Fatalf("the child made %d reads, want the %d planted", len(heard.Planted), len(plantedReads))
	}
	for _, planted := range plantedReads {
		if read := heard.Planted[planted.name]; read != planted.want {
			test.Errorf("%s: heard %q, want %q", planted.name, read, planted.want)
		}
	}
}

// fixtureOptions are the options the rules that make no finding without one run with over the fixtures: no other rule
// reads them, and a rule named here still fails when it makes none.
var fixtureOptions = map[string]map[string]string{
	// The cure its fixtures' stand-in is.
	"cohere-go/concurrency-no-buffered-wait-delay": {"cure": "cure/child_guard"},
	// Its fixtures grow their files past the limit as its own tests run, so a file of two lines is long here.
	"cohere-go/consistency-no-long-file": {"max": "1"},
	// The rule is off until it is told where the reads lines are, and never reads that file.
	"cohere-go/correctness-require-declared-walk": {"readsFile": "reads.txt"},
}

// wordFixtures are the fixtures, below internal/go_language/rules, of the rules that find nothing on a 64-bit target,
// which are run for a 32-bit one too: a field read and written atomically is misaligned only there.
var wordFixtures = []string{"misaligned_atomic_field/testdata/src"}

// fixtureTrees are the trees of the rules' fixtures under root, cohere's: each rule's testdata laid out by import path
// under src, each module of its own among them that holds a Go file past its vendor folder, since a rule's own test may
// write the rest as it runs, and wordFixtures for a 32-bit target. Each file of theirs is opened,
// since the child's own reads leave no log for the proof of what this test reads.
func fixtureTrees(test *testing.T, root string) []tree {
	test.Helper()
	rulesDirectory := filepath.Join(root, "internal", "go_language", "rules")
	every := []string{"./..."}
	byImportPath := func(source string, target ...string) tree {
		return tree{Root: source, Patterns: every, Environment: append([]string{"GO111MODULE=off", "GOWORK=off",
			"GOPATH=" + filepath.Dir(source)}, target...)}
	}
	var trees []tree
	// goFiles is how many Go files lie below each directory of the walk, vendored ones left out.
	goFiles := map[string]int{}
	walkError := filepath.WalkDir(rulesDirectory, func(path string, entry fs.DirEntry, walkError error) error {
		switch {
		case walkError != nil:
			return walkError
		case entry.Type().IsRegular() && strings.Contains(filepath.ToSlash(path), "/testdata/"):
			if openError := opened(path); openError != nil {
				return openError
			}
			if strings.HasSuffix(path, ".go") && !strings.Contains(filepath.ToSlash(path), "/vendor/") {
				for directory := filepath.Dir(path); directory != rulesDirectory; directory = filepath.Dir(directory) {
					goFiles[directory]++
				}
			}
			if entry.Name() == "go.mod" {
				trees = append(trees, tree{Root: filepath.Dir(path), Patterns: every,
					Environment: []string{"GO111MODULE=on", "GOPROXY=off", "GOWORK=off"}})
			}
		case entry.IsDir() && entry.Name() == "src" && filepath.Base(filepath.Dir(path)) == "testdata":
			trees = append(trees, byImportPath(path))
		}
		return nil
	})
	if walkError != nil {
		test.Fatal(walkError)
	}
	trees = slices.DeleteFunc(trees, func(each tree) bool { return goFiles[each.Root] == 0 })
	// The child looks for a staticcheck.conf in each directory above a tree, and leaves no log of it either.
	for directory := rulesDirectory; ; directory = filepath.Dir(directory) {
		if openError := opened(directory); openError != nil {
			test.Fatal(openError)
		}
		if directory == root {
			break
		}
	}
	for _, fixture := range wordFixtures {
		source := filepath.Join(rulesDirectory, filepath.FromSlash(fixture))
		if _, statError := os.Stat(source); statError != nil {
			test.Fatal(statError)
		}
		trees = append(trees, byImportPath(source, "GOOS=linux", "GOARCH=386", "CGO_ENABLED=0"))
	}
	return trees
}

// engineTree is the tree of the engine's own packages (tree_tests.EnginePatterns) under root, cohere's. Each directory
// that may hold one is opened, since the child looks for a staticcheck.conf in it and leaves no log.
func engineTree(test *testing.T, root string) tree {
	test.Helper()
	for _, pattern := range tree_tests.EnginePatterns {
		below := filepath.Join(root, filepath.FromSlash(strings.TrimSuffix(pattern, "/...")))
		walkError := filepath.WalkDir(below, func(path string, entry fs.DirEntry, walkError error) error {
			switch {
			case walkError != nil:
				return walkError
			case !entry.IsDir():
				return nil
			case entry.Name() == "testdata":
				return fs.SkipDir
			}
			return opened(path)
		})
		if walkError != nil {
			test.Fatal(walkError)
		}
	}
	return tree{Root: root, Patterns: tree_tests.EnginePatterns}
}

// openEach opens each file and directory below root.
func openEach(test *testing.T, root string) {
	test.Helper()
	walkError := filepath.WalkDir(root, func(path string, _ fs.DirEntry, walkError error) error {
		if walkError != nil {
			return walkError
		}
		return opened(path)
	})
	if walkError != nil {
		test.Fatal(walkError)
	}
}

// opened opens the file or directory at path and closes it, so the test's log holds it.
func opened(path string) error {
	file, openError := os.Open(path)
	if openError != nil {
		return openError
	}
	return file.Close()
}

// Every read a rule or the type checker makes of another package, over the rules' own fixtures and the engine's
// packages, is one a verdict compares (requireHeld), and so is all a rule may ask of any expression there (askingRule).
//
// And every rule makes a finding over the fixtures while its reads are heard, so a rule is heard from the day it
// is added, with the fixture every rule brings: one that makes none fails here by name, and so does one that crashes on
// a package that type-checks, whose reads there are lost. And every way of hearing is used, every kind of read and
// every reason an action's reads are left for, so an overlay whose lines are never reached can't pass for one with
// nothing to say.
func TestEveryRuleIsHeardMakingAFinding(test *testing.T) {
	test.Parallel()
	root := coheresRoot(test)
	trees := append(fixtureTrees(test, root), engineTree(test, root))
	heard := hear(test, request{Trees: trees, Options: fixtureOptions, Asking: true})
	requireHeld(test, heard)
	for _, each := range rules.All() {
		if heard.Findings[each.Name] == 0 {
			test.Errorf("%s makes no finding over the rules' fixtures, so nothing shows its reads were heard: give it "+
				"a fixture it finds something in, or the option it needs in fixtureOptions", each.Name)
		}
	}
	for name := range fixtureOptions {
		if _, isRule := heard.Findings[name]; !isRule {
			test.Errorf("fixtureOptions names %s, which is no rule", name)
		}
	}
	if heard.Packages == 0 {
		test.Error("the trees hold no package")
	}
	if heard.IllTyped[root] != 0 {
		test.Errorf("%d of the engine's own packages have type errors, so nothing they read is judged",
			heard.IllTyped[root])
	}
	illTyped := 0
	for _, count := range heard.IllTyped {
		illTyped += count
	}
	for _, kind := range []string{kindContent, kindUnderlying, kindMethods, kindMethod, kindLookup, kindMethodSet,
		kindAlias, kindParameters, kindConstraint} {
		if heard.Heard[kind] == 0 {
			test.Errorf("no read of kind %s was recorded of any rule", kind)
		}
	}
	for _, reason := range []string{enteredHome, enteredNamed, enteredLookup, enteredAnswered, enteredAsked} {
		if heard.Entered[reason] == 0 {
			test.Errorf("no action's reads were ever left for %s, so the lines that say so are never reached", reason)
		}
	}
	test.Logf("%d rules over %d packages of %d trees, %d with type errors; reads recorded %v; left for %v",
		len(rules.All()), heard.Packages, len(trees), illTyped, heard.Heard, heard.Entered)
}
