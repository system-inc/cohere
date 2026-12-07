package go_language

import (
	"bytes"
	"errors"
	"fmt"
	"io/fs"
	"maps"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"golang.org/x/tools/go/analysis"

	"github.com/system-inc/cohere/internal/go_language/contract"
	"github.com/system-inc/cohere/internal/go_language/load"
	"github.com/system-inc/cohere/internal/go_language/rule"
	"github.com/system-inc/cohere/internal/go_language/rules"
	"github.com/system-inc/cohere/internal/go_language/rules/consistency_no_long_line"
)

// placedFixture is the placed-packages case's fixture: two oracles placed in its tool module (#hkd0np1).
var placedFixture = filepath.Join("testdata", "placed-packages")

// treeBytes is every file below directory, by its path there, with its bytes.
func treeBytes(test *testing.T, directory string) map[string]string {
	test.Helper()
	files := map[string]string{}
	walkError := filepath.WalkDir(directory, func(path string, entry fs.DirEntry, pathError error) error {
		if pathError != nil || entry.IsDir() {
			return pathError
		}
		contents, readError := os.ReadFile(path)
		files[path] = string(contents)
		return readError
	})
	if walkError != nil {
		test.Fatal(walkError)
	}
	return files
}

// A placed package's files are checked at their own paths, each counted as built by its placed package's build for
// types and lint, so a summary reads them as covered there rather than as a gap; and the run writes nothing below the
// module it places them in, whose tree is byte for byte what it was, with no directory at the place the package was
// placed (#hkd0np1).
func TestAPlacedPackageIsCheckedAtItsOwnPathsAndItsModuleIsNeverWritten(test *testing.T) {
	test.Parallel()
	root := copyFixture(test, placedFixture)
	module := filepath.Join(root, "tool")
	before := treeBytes(test, module)
	ran, standardError := runNoting(test, root, standardLibrarySource{}, rules.All(), nil)
	if standardError != "" {
		test.Errorf("the run said on stderr:\n%s", standardError)
	}
	for _, oracle := range []string{"alpha", "beta", "gamma"} {
		reason := `{"file":"` + filepath.Join(root, "oracles", "rules", oracle, "oracle.go") +
			`","reason":"checked by the placed package tool/placed_oracle build for types and lint, and not for ` +
			`formatting"}`
		if !strings.Contains(ran.stream, reason) {
			test.Errorf("the project record holds no %s, so the %s oracle is not counted as built", reason, oracle)
		}
	}
	finding := `"file":"` + filepath.Join(root, "oracles", "rules", "alpha", "oracle.go") + `","line":8`
	if !strings.Contains(ran.stream, finding) {
		test.Errorf("the planted initialism is not reported at its own path, %s:\n%s", finding, ran.stream)
	}
	// The harness is placed for the package to compile and is not ours, so its planted initialism is never written; and
	// gamma's one type is judged against oracle.go, its own name. The inputs record names the harness, which the
	// placed load read, and is held to its own reads in TestTheInputsRecordOfAPlacedRunNamesWhatItsLoadRead.
	var records strings.Builder
	for line := range strings.Lines(ran.stream) {
		if !strings.HasPrefix(line, `{"kind":"inputs"`) {
			records.WriteString(line)
		}
	}
	for _, absent := range []string{"harnessURL", "/placed_oracle/", filepath.Join(root, "oracles", "testdata")} {
		if strings.Contains(records.String(), absent) {
			test.Errorf("the stream names %q, which no record of a placed package's should:\n%s", absent, ran.stream)
		}
	}
	if strings.Contains(ran.stream, "/placed_oracle/") {
		test.Errorf("the inputs record names a path below the package's directory, which no disk holds:\n%s",
			ran.stream)
	}
	if after := treeBytes(test, module); !maps.Equal(before, after) {
		test.Errorf("the module's tree moved under the run:\nbefore %v\nafter  %v", before, after)
	}
	if _, statError := os.Lstat(filepath.Join(module, "placed_oracle")); !errors.Is(statError, fs.ErrNotExist) {
		test.Errorf("the run left the placed package's directory on the disk (%v)", statError)
	}
}

// gofmt reads no placed file of ours, so no record reads as if it had (#wb98e07): the fix record says formatting was
// not checked, which the driver marks on the footer and as gaps.formattingNotChecked, its format scope names the
// placed files gofmt leaves out, and the project record says their build checks them for types and lint alone.
func TestAPlacedFileIsNamedAsNotFormatChecked(test *testing.T) {
	test.Parallel()
	root := copyFixture(test, placedFixture)
	ran, _ := runNoting(test, root, standardLibrarySource{}, rules.All(), nil)
	for _, said := range []string{
		`"formatScope":"every Go file in the module, but not the 5 placed files of ours, which gofmt does not check"`,
		`"formattingNotChecked":"gofmt does not check the 5 placed files of ours, which only a placed package's ` +
			`build reads"`,
		`{"file":"` + filepath.Join(root, "oracles", "rules", "alpha", "oracle.go") + `","reason":"checked by the ` +
			`placed package tool/placed_oracle build for types and lint, and not for formatting"}`,
	} {
		if !strings.Contains(ran.stream, said) {
			test.Errorf("the run holds no %s:\n%s", said, ran.stream)
		}
	}
}

// A placed package whose module fails to type-check under its tags fails its build in words, at the first of its
// files, and the run is incomplete, never a green over a package that never type-checked: the module's own type
// error is never dropped as a dependency's findings are.
func TestAPlacedPackageWhoseModuleFailsToTypeCheckFailsInWords(test *testing.T) {
	test.Parallel()
	root := copyFixture(test, placedFixture)
	thing := filepath.Join(root, "tool", "internal", "thing", "thing.go")
	contents, readError := os.ReadFile(thing)
	if readError != nil {
		test.Fatal(readError)
	}
	broken := string(contents) + "\n// broken is a type error in the module's own package.\nvar broken int = \"text\"\n"
	if writeError := os.WriteFile(thing, []byte(broken), 0o644); writeError != nil {
		test.Fatal(writeError)
	}
	ran, _ := runNoting(test, root, standardLibrarySource{}, rules.All(), nil)
	failure := `"file":"` + filepath.Join(root, "oracles", "rules", "alpha", "oracle.go") + `","line":1`
	if !strings.Contains(ran.stream, failure) ||
		!strings.Contains(ran.stream, "the placed package tool/placed_oracle was not checked: 1 type errors outside "+
			"its files") {
		test.Errorf("the module's type error did not fail the placed build in words:\n%s", ran.stream)
	}
	if !strings.Contains(ran.stream, `"complete":false`) {
		test.Errorf("the run called itself complete over a placed package that never type-checked:\n%s", ran.stream)
	}
	if strings.Contains(ran.stream, "alphaURL") {
		test.Errorf("a placed package that never type-checked was linted:\n%s", ran.stream)
	}
	// The summary names the placed package the run checked, though its build failed.
	if !strings.Contains(ran.stream, `"placedPackages":["tool/placed_oracle"]`) {
		test.Errorf("the summary names no placed package:\n%s", ran.stream)
	}
}

// A placed package whose module is missing, as a submodule not checked out, leaves its files a gap the project record
// names, never skipped in silence and never read as checked, and the rest of the project is checked (#hkd0np1).
func TestAPlacedPackageWhoseModuleIsMissingIsANamedGap(test *testing.T) {
	test.Parallel()
	root := copyFixture(test, placedFixture)
	if removeError := os.Remove(filepath.Join(root, "tool", "go.mod")); removeError != nil {
		test.Fatal(removeError)
	}
	ran, _ := runNoting(test, root, standardLibrarySource{}, rules.All(), nil)
	reason := `{"file":"` + filepath.Join(root, "oracles", "rules", "alpha", "oracle.go") +
		`","reason":"not checked: its placed package tool/placed_oracle compiles in tool, which holds no go.mod"}`
	if !strings.Contains(ran.stream, reason) {
		test.Errorf("the project record holds no %s:\n%s", reason, ran.stream)
	}
	if !strings.Contains(ran.stream, `"placedPackages":["tool/placed_oracle"]`) {
		test.Errorf("the summary names no placed package:\n%s", ran.stream)
	}
}

// A run that lints nothing never loads a placed package, so it never calls a placed file checked: under --types the
// placed files are a gap that says why, and the summary still names the placed package (#hkd0np1).
func TestARunThatLintsNothingCallsNoPlacedFileChecked(test *testing.T) {
	test.Parallel()
	root := copyFixture(test, placedFixture)
	arguments := []string{"--contract", fmt.Sprint(contract.Version), "--root", root, "--types"}
	var standardOutput bytes.Buffer
	var standardError bytes.Buffer
	if exitCode := runOverlapping(arguments, nil, &standardOutput, &standardError, rules.All(), nil,
		isolatedSource(test, standardLibrarySource{}), true, nil); exitCode != exitClean && exitCode != exitFindings {
		test.Fatalf("exit %d; stderr:\n%s", exitCode, standardError.String())
	}
	ran := cachedRun{stream: standardOutput.String()}
	reason := `{"file":"` + filepath.Join(root, "oracles", "rules", "alpha", "oracle.go") +
		`","reason":"not checked: its placed package tool/placed_oracle is checked only by the lint phase, which ` +
		`this run does not run"}`
	if !strings.Contains(ran.stream, reason) {
		test.Errorf("the project record holds no %s:\n%s", reason, ran.stream)
	}
	if strings.Contains(ran.stream, "checked by the placed package") {
		test.Errorf("a run that linted nothing calls a placed file checked:\n%s", ran.stream)
	}
	if !strings.Contains(ran.stream, `"placedPackages":["tool/placed_oracle"]`) {
		test.Errorf("the summary names no placed package:\n%s", ran.stream)
	}
}

// placedNote is the note a run that fixes writes for the placed findings of the kinds its fix phase fixes in the
// workspace's own files (lintPlaced).
const placedNote = "findings in placed files are renames or long lines, which a run fixes in the workspace's own " +
	"files, and stay findings: a run writes no placed file"

// A run that fixes writes no placed file, and says so for each placed finding of a kind it fixes in the workspace's own
// files: the fixture's three initialisms of ours, renames, and a planted long line, but neither the beta oracle's,
// which its //cohere:ignore withholds, nor the harness's, which is not ours. Every placed file and the module's tree
// are byte for byte what they were. A run under `--no-fix` fixes nothing anywhere, so it says nothing (#m551fmc).
func TestARunThatFixesSaysWhichPlacedFindingsItWouldHaveFixed(test *testing.T) {
	test.Parallel()
	root := copyFixture(test, placedFixture)
	epsilon := filepath.Join(root, "oracles", "rules", "epsilon", "oracle.go")
	if makeError := os.MkdirAll(filepath.Dir(epsilon), 0o755); makeError != nil {
		test.Fatal(makeError)
	}
	long := "//go:build placedoracle\n\npackage main\n\n// epsilonName is the epsilon oracle's name, and this " +
		"comment runs past the line's limit on purpose, so the placed file holds a long line.\nvar epsilonName = " +
		"\"epsilon\"\n\nfunc init() {\n\t_ = epsilonName\n}\n"
	if writeError := os.WriteFile(epsilon, []byte(long), 0o644); writeError != nil {
		test.Fatal(writeError)
	}
	before := treeBytes(test, root)
	for _, fixing := range []bool{true, false} {
		arguments := []string{"--contract", fmt.Sprint(contract.Version), "--root", root}
		if !fixing {
			arguments = append(arguments, "--no-fix")
		}
		var standardOutput bytes.Buffer
		var standardError bytes.Buffer
		if exitCode := runOverlapping(arguments, nil, &standardOutput, &standardError, rules.All(), nil,
			isolatedSource(test, standardLibrarySource{}), true, nil); exitCode != exitFindings {
			test.Fatalf("exit %d, want %d; stderr:\n%s", exitCode, exitFindings, standardError.String())
		}
		if !strings.Contains(standardOutput.String(), `"file":"`+epsilon+`","line":5`) ||
			!strings.Contains(standardOutput.String(), consistency_no_long_line.Name) {
			test.Fatalf("the planted long line is no finding:\n%s", standardOutput.String())
		}
		noted := strings.Contains(standardError.String(), "cohere-go: 4 "+placedNote+"\n")
		if fixing && !noted {
			test.Errorf("a run that fixes did not say its 4 placed renames and long lines stay findings:\n%s",
				standardError.String())
		}
		if !fixing && strings.Contains(standardError.String(), placedNote) {
			test.Errorf("a run under --no-fix said a placed finding stays one, though it fixes nothing:\n%s",
				standardError.String())
		}
		// The run's own store is below the root's .cache, which no placed file or module file is.
		after := treeBytes(test, root)
		for path, contents := range before {
			if after[path] != contents {
				test.Errorf("%s moved under a run (fixing %t)", path, fixing)
			}
		}
	}
}

// A placed file its own build constraints leave out under the package's tags, as a mistyped tag would, is a gap that
// says so, never counted as checked by a build that never compiled it (#hkd0np1).
func TestAPlacedFileItsConstraintsLeaveOutIsAGap(test *testing.T) {
	test.Parallel()
	root := copyFixture(test, placedFixture)
	mistyped := filepath.Join(root, "oracles", "rules", "delta", "oracle.go")
	if makeError := os.MkdirAll(filepath.Dir(mistyped), 0o755); makeError != nil {
		test.Fatal(makeError)
	}
	if writeError := os.WriteFile(mistyped, []byte("//go:build placedoraclee\n\npackage main\n"),
		0o644); writeError != nil {
		test.Fatal(writeError)
	}
	ran, _ := runNoting(test, root, standardLibrarySource{}, rules.All(), nil)
	reason := `{"file":"` + mistyped + `","reason":"not checked: its placed package tool/placed_oracle leaves it ` +
		`out by its build constraints under `
	if !strings.Contains(ran.stream, reason) {
		test.Errorf("the project record holds no %s...:\n%s", reason, ran.stream)
	}
	if !strings.Contains(ran.stream, `"file":"`+filepath.Join(root, "oracles", "rules", "alpha", "oracle.go")+
		`","line":8`) {
		test.Errorf("the placed package's other files were not checked:\n%s", ran.stream)
	}
}

// mainPanicRule is a planted rule that panics on a package named main alone, which in the placed fixture is the placed
// package and never the workspace's own.
var mainPanicRule = rule.Rule{
	Name:   rule.Namespace + "correctness-panics-on-main",
	Origin: rule.OriginHouse,
	Analyzer: &analysis.Analyzer{
		Name: "panicsonmain",
		Doc:  "panicsonmain panics on a package named main, so a placed package's crash has a rule to come from.",
		Run: func(pass *analysis.Pass) (any, error) {
			if pass.Pkg.Name() == "main" {
				// Invariant: this rule exists to panic on the placed package; cohere-go must turn it into a crash.
				panic("planted")
			}
			return nil, nil
		},
	},
}

// A rule that crashes on a placed package is a crash the lint record names, and the run is incomplete, as one on the
// workspace's own packages is: the placed files never read as clean under a rule that never finished (#hkd0np1).
func TestARuleThatCrashesOnAPlacedPackageLeavesTheRunIncomplete(test *testing.T) {
	test.Parallel()
	root := copyFixture(test, placedFixture)
	ran, _ := runNoting(test, root, standardLibrarySource{}, []rule.Rule{mainPanicRule}, nil)
	if !strings.Contains(ran.stream, `"crashes":[{"file":"`+filepath.Join(root, "oracles", "rules")) ||
		!strings.Contains(ran.stream, `"complete":false`) {
		test.Errorf("the placed package's crash is not on the lint record, or the run reads complete:\n%s", ran.stream)
	}
}

// A file of ours the placed build never compiled fails the build by name, though the description judged it built: the
// run is incomplete, no rule runs, and nothing reads as checked by a build that never saw it (#hkd0np1). The seam
// drops alpha from what go list compiled, as a disagreement between the two judgments would.
func TestAPlacedFileTheBuildNeverCompiledFailsItByName(test *testing.T) {
	test.Parallel()
	root := copyFixture(test, placedFixture)
	alpha := filepath.Join(root, "oracles", "rules", "alpha", "oracle.go")
	arguments := []string{"--contract", fmt.Sprint(contract.Version), "--root", root, "--no-fix"}
	request, parseError := parseInvocation(arguments)
	if parseError != nil {
		test.Fatal(parseError)
	}
	_, ran, _, _ := runOverRequest(test, request, rules.All(), func(pipeline *pipeline) {
		pipeline.placedLoaded = func(loaded *load.Loaded) {
			for _, each := range loaded.Packages {
				// The load names each placed file at its path on the disk (load.Caching.FileNames).
				each.GoFiles = slices.DeleteFunc(slices.Clone(each.GoFiles), func(file string) bool {
					return file == alpha
				})
			}
		}
	})
	if !strings.Contains(ran, alpha+" is placed in it, and its build never compiled it") ||
		!strings.Contains(ran, `"complete":false`) || strings.Contains(ran, "alphaUrl") {
		test.Errorf("a file the placed build never compiled did not fail it by name:\n%s", ran)
	}
}

// go list's own error in a placed file, an import nothing provides, is a compiler finding at the file's own path, and
// the package is not failed as though the error were outside its files of ours, though go prints the error's position
// relative to the module's directory, where it runs (#hkd0np1, #b5shc3f).
func TestGoListsErrorInAPlacedFileIsAtItsOwnPath(test *testing.T) {
	test.Parallel()
	root := copyFixture(test, placedFixture)
	alpha := filepath.Join(root, "oracles", "rules", "alpha", "oracle.go")
	contents, readError := os.ReadFile(alpha)
	if readError != nil {
		test.Fatal(readError)
	}
	missing := strings.Replace(string(contents), `import "example.com/tool/internal/thing"`,
		"import (\n\t\"example.com/tool/internal/missing\"\n\t\"example.com/tool/internal/thing\"\n)", 1) +
		"\n// missingName reads the package nothing provides.\nvar missingName = missing.Name\n"
	if writeError := os.WriteFile(alpha, []byte(missing), 0o644); writeError != nil {
		test.Fatal(writeError)
	}
	ran, noted := runNoting(test, root, standardLibrarySource{}, rules.All(), nil)
	if !strings.Contains(ran.stream, `"source":"compiler","file":"`+alpha+`","line":6`) {
		test.Errorf("go list's error is not a compiler finding at %s:6:\n%s\n%s", alpha, ran.stream, noted)
	}
	said := ran.stream + noted
	if strings.Contains(said, "outside its files of ours") || strings.Contains(said, "placed0_") {
		test.Errorf("the error was read as outside the placed files, or named at a virtual name:\n%s\n%s", ran.stream,
			noted)
	}
}
