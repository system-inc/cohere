package recorded_reads

import (
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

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

// opened opens the file or directory at path and closes it, so the test's log holds it.
func opened(path string) error {
	file, openError := os.Open(path)
	if openError != nil {
		return openError
	}
	return file.Close()
}

// Every rule makes a finding over the rules' own fixtures while its reads are heard, so a rule is heard from the day it
// is added, with the fixture every rule brings: one that makes none fails here by name, and so does one that crashes on
// a package that type-checks, whose reads there are lost. And every way of hearing is used, every kind of read and
// every reason an action's reads are left for, so an overlay whose lines are never reached can't pass for one with
// nothing to say.
func TestEveryRuleIsHeardMakingAFinding(test *testing.T) {
	test.Parallel()
	trees := fixtureTrees(test, coheresRoot(test))
	heard := hear(test, request{Trees: trees, Options: fixtureOptions})
	for _, failure := range heard.Failures {
		test.Errorf("not heard whole: %s", failure)
	}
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
	if heard.Kept != 0 || len(heard.Uncounted) != 0 {
		test.Errorf("once every tree had run, %d things heard of them were still held, and no tree took the reads of "+
			"%v: each tree is let go as it ends, or a run holds them all at once", heard.Kept, heard.Uncounted)
	}
	for _, kind := range []string{kindContent, kindUnderlying, kindMethods, kindMethod, kindLookup, kindMethodSet,
		kindAlias, kindParameters, kindConstraint} {
		if heard.Heard[kind] == 0 {
			test.Errorf("no read of kind %s was recorded of any rule", kind)
		}
	}
	for _, reason := range []string{enteredHome, enteredNamed, enteredLookup, enteredAnswered} {
		if heard.Entered[reason] == 0 {
			test.Errorf("no action's reads were ever left for %s, so the lines that say so are never reached", reason)
		}
	}
	test.Logf("%d rules over %d packages of %d trees, %d with type errors; reads recorded %v; left for %v",
		len(heard.Findings), heard.Packages, len(trees), heard.IllTyped, heard.Heard, heard.Entered)
	if len(heard.Findings) != len(rules.All()) {
		test.Errorf("the child ran %d rules, want the registry's %d", len(heard.Findings), len(rules.All()))
	}
}
