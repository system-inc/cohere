package main

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"testing"
	"time"
)

// plantedInputs is the planted inventory table: alpha a rule of our own, SA0001 gamma's port and delta delta's in the
// registry's ports table, and U9999 zeta's, which only zeta's code spells.
const plantedInputs = "# The planted inventory.\n" +
	"cohere-go/SA0001 Composes\n" +
	"cohere-go/U9999 Composes\n" +
	"cohere-go/alpha PerUnit\n" +
	"cohere-go/delta Composes\n"

// plantedRules is a module's rules as the isolation step reads them: alpha and beta import shared, which imports
// deep; gamma imports nothing; delta's fixture is a module of its own; registry.go sits in the rules directory itself,
// importing gamma and delta for its ports table, with the inventory's table and a fixture of its own in its testdata,
// and other.go outside it. Each rule directory has a testdata directory, and shared and deep have none. notes is a
// helper whose testdata holds data for its own tests, no fixture, as staticcheck_wants' does. Outside the rules, deep
// imports rule, which imports fact_resolver, which imports modules/listing/reader, a package of a module nested below
// the root under the module's own path, as modules/jsonc is, which imports inner there, and gamma imports
// composition. libraries/typescript_go/tsc is a module
// of its own under another path, and .build and node_modules hold no package, so each holds a file that is no Go,
// which reading it would refuse.
var plantedRules = map[string]string{
	"internal/go_language/rules/rule_inputs.txt":                              plantedInputs,
	"internal/go_language/rules/testdata/src/unused_fixture/fixture.go":       "package unused_fixture\n",
	"internal/go_language/rules/epsilon_rule/analyzer.go":                     "package epsilon_rule\n",
	"internal/go_language/rules/epsilon_rule/testdata/src/flagged/flagged.go": "package flagged\n",
	"internal/go_language/rules/zeta/analyzer.go":                             "package zeta\n\nconst Name = \"U9999\"\n",
	"internal/go_language/rules/zeta/testdata/src/flagged/flagged.go":         "package flagged\n",
	"go.mod": "module example.com/planted\n\ngo 1.24\n",
	"internal/go_language/rules/alpha/analyzer.go": "package alpha\n\n" +
		"import _ \"example.com/planted/internal/go_language/rules/shared\"\n",
	"internal/go_language/rules/alpha/testdata/src/flagged/flagged.go": "package flagged\n",
	"internal/go_language/rules/beta/analyzer.go": "package beta\n\n" +
		"import _ \"example.com/planted/internal/go_language/rules/shared\"\n",
	"internal/go_language/rules/beta/testdata/src/flagged/flagged.go": "package flagged\n",
	"internal/go_language/rules/gamma/analyzer.go": "package gamma\n\n" +
		"import _ \"example.com/planted/internal/go_language/composition\"\n",
	"internal/go_language/rules/gamma/analyzer_test.go":                "package gamma\n",
	"internal/go_language/rules/gamma/testdata/src/flagged/flagged.go": "package flagged\n",
	"internal/go_language/rules/vet/delta/analyzer.go":                 "package delta\n",
	"internal/go_language/rules/vet/delta/testdata/parity/go.mod":      "module example.com/parity\n",
	"internal/go_language/rules/vet/delta/testdata/parity/parity.go":   "package parity\n",
	"internal/go_language/rules/shared/shared.go": "package shared\n\n" +
		"import _ \"example.com/planted/internal/go_language/rules/deep\"\n",
	"internal/go_language/rules/deep/deep.go": "package deep\n\n" +
		"import _ \"example.com/planted/internal/go_language/rule\"\n",
	"internal/go_language/rule/rule.go": "package rule\n\n" +
		"import _ \"example.com/planted/internal/go_language/fact_resolver\"\n",
	"internal/go_language/fact_resolver/resolver.go": "package fact_resolver\n\n" +
		"import _ \"example.com/planted/modules/listing/reader\"\n",
	"modules/listing/go.mod":                                  "module example.com/planted/modules/listing\n",
	"modules/listing/reader/reader.go":                        "package reader\n\nimport _ \"example.com/planted/modules/listing/inner\"\n",
	"modules/listing/inner/inner.go":                          "package inner\n",
	"internal/go_language/fact_resolver/resolver_test.go":     "package fact_resolver\n",
	"internal/go_language/composition/composition.go":         "package composition\n",
	"libraries/typescript_go/tsc/go.mod":                      "module github.com/microsoft/TypeScript/tsc\n",
	"libraries/typescript_go/tsc/broken.go":                   "this is no Go\n",
	".build/broken.go":                                        "this is no Go\n",
	"editors/node_modules/broken/broken.go":                   "this is no Go\n",
	"internal/go_language/rules/notes/notes.go":               "package notes\n",
	"internal/go_language/rules/notes/testdata/read/case.txt": "a note\n",
	"internal/go_language/rules/registry.go": "package rules\n\nimport (\n" +
		"\t\"example.com/planted/internal/go_language/rules/gamma\"\n" +
		"\t\"example.com/planted/internal/go_language/rules/vet/delta\"\n)\n\n" +
		"var ports = map[string]port{\n\t\"SA0001\": {analyzer: gamma.Analyzer, listener: &gamma.Listener},\n" +
		"\t\"delta\": {analyzer: delta.Analyzer},\n}\n",
	"internal/other/other.go": "package other\n",
}

// plantedTree writes plantedRules into a directory of the test's own, the tree after a change as the isolation step
// reads it: an edit that appends a comment changes no import and no fixture, so every case below reads one tree.
func plantedTree(test *testing.T) string {
	test.Helper()
	tree := test.TempDir()
	for name, contents := range plantedRules {
		path := filepath.Join(tree, filepath.FromSlash(name))
		if createError := os.MkdirAll(filepath.Dir(path), 0o755); createError != nil {
			test.Fatal(createError)
		}
		if writeError := os.WriteFile(path, []byte(contents), 0o644); writeError != nil {
			test.Fatal(writeError)
		}
	}
	return tree
}

// plantedChange commits plantedRules in a repository of its own, then writes each of edits' files with its contents,
// and commits that too, as a landing's merge: the repository, and the second commit.
func plantedChange(test *testing.T, edits map[string]string) (string, string) {
	test.Helper()
	repository := plantedTree(test)
	run := func(arguments ...string) string {
		command := exec.Command("git", arguments...)
		command.Dir = repository
		output, runError := command.CombinedOutput()
		if runError != nil {
			test.Fatalf("git %s: %v\n%s", strings.Join(arguments, " "), runError, output)
		}
		return strings.TrimSpace(string(output))
	}
	run("init", "-q")
	run("-c", "user.name=planted", "-c", "user.email=planted@example.com", "add", ".")
	run("-c", "user.name=planted", "-c", "user.email=planted@example.com", "commit", "-q", "-m", "base")
	for file, contents := range edits {
		changed := filepath.Join(repository, filepath.FromSlash(file))
		if writeError := os.WriteFile(changed, []byte(contents), 0o644); writeError != nil {
			test.Fatal(writeError)
		}
	}
	run("-c", "user.name=planted", "-c", "user.email=planted@example.com", "commit", "-q", "-a", "-m", "change")
	return repository, run("rev-parse", "HEAD")
}

// A landing isolates the rule directories its diff against main touches: a rule's own file, test file included, and
// a file of its fixtures each isolate that rule; a shared helper under the rules isolates every rule that imports
// it, through another helper too; and a file outside the rules, or the registry in the rules directory itself,
// isolates none, leaving the module's tests their core of the isolation. The registry imports gamma, and gamma's
// change isolates gamma alone. A change to the inventory's table isolates each rule whose declaration it widens: a
// port's line flipped to PerUnit or FileSyntax, found through the registry's ports table, our own rule's new line,
// found by its name, and a rule only its own code spells; a flip to Composes isolates nothing. Each case hands
// changeRuleDirectories its diff as a list over one planted tree, as landingRuleDirectories hands it what git read
// (TestALandingReadsItsDiffAndTheTableFromGit).
func TestALandingIsolatesTheRuleDirectoriesItsDiffTouches(test *testing.T) {
	test.Parallel()
	tree := plantedTree(test)
	rules := "internal/go_language/rules/"
	inputsFile := rules + "rule_inputs.txt"
	// changed is a diff of file alone, the table unchanged; flipped is a diff of the table alone, from to to.
	type change struct {
		files []string
		after string
	}
	changed := func(file string) change { return change{files: []string{file}, after: plantedInputs} }
	flipped := func(from string, to string) change {
		return change{files: []string{inputsFile}, after: strings.Replace(plantedInputs, from, to, 1)}
	}
	for _, planted := range []struct {
		name  string
		edits change
		want  []string
	}{
		{"a rule's file", changed(rules + "gamma/analyzer.go"), []string{rules + "gamma"}},
		{"a rule's test file", changed(rules + "gamma/analyzer_test.go"), []string{rules + "gamma"}},
		{"a fixture's file", changed(rules + "alpha/testdata/src/flagged/flagged.go"), []string{rules + "alpha"}},
		{"a module fixture's file", changed(rules + "vet/delta/testdata/parity/go.mod"), []string{rules + "vet/delta"}},
		{"a shared helper", changed(rules + "shared/shared.go"), []string{rules + "alpha", rules + "beta"}},
		{"a helper's helper", changed(rules + "deep/deep.go"), []string{rules + "alpha", rules + "beta"}},
		{"the registry", changed(rules + "registry.go"), nil},
		{"a helper whose testdata is no fixture", changed(rules + "notes/notes.go"), nil},
		{"that helper's test data", changed(rules + "notes/testdata/read/case.txt"), nil},
		{"a file outside the rules", changed("internal/other/other.go"), nil},
		{"a port flipped to PerUnit", flipped("SA0001 Composes", "SA0001 PerUnit"), []string{rules + "gamma"}},
		{"a port flipped to FileSyntax", flipped("delta Composes", "delta FileSyntax"), []string{rules + "vet/delta"}},
		{"our own rule's new line", flipped("cohere-go/alpha PerUnit\n",
			"cohere-go/alpha PerUnit\ncohere-go/epsilon-rule PerUnit\n"), []string{rules + "epsilon_rule"}},
		{"a spelled rule flipped", flipped("U9999 Composes", "U9999 PerUnit"), []string{rules + "zeta"}},
		{"a flip to Composes", flipped("alpha PerUnit", "alpha Composes"), nil},
	} {
		isolated, isolatedError := changeRuleDirectories(tree, planted.edits.files, plantedInputs, planted.edits.after)
		if isolatedError != nil || !slices.Equal(isolated, planted.want) {
			test.Errorf("%s: want %q isolated, got %q (%v)", planted.name, planted.want, isolated, isolatedError)
		}
	}
}

// A landing reads its diff against main and the inventory's table on each side from git, the one real-git proof of
// the isolation step: a merge that changes a shared helper and flips a port to PerUnit isolates the helper's two
// importers and the port's rule, so both the diff's two files and both sides of the table reached the list.
func TestALandingReadsItsDiffAndTheTableFromGit(test *testing.T) {
	test.Parallel()
	rules := "internal/go_language/rules/"
	shared := rules + "shared/shared.go"
	repository, commit := plantedChange(test, map[string]string{
		shared:                    plantedRules[shared] + "// changed\n",
		rules + "rule_inputs.txt": strings.Replace(plantedInputs, "SA0001 Composes", "SA0001 PerUnit", 1),
	})
	isolated, isolatedError := landingRuleDirectories(repository, commit)
	want := []string{rules + "alpha", rules + "beta", rules + "gamma"}
	if isolatedError != nil || !slices.Equal(isolated, want) {
		test.Errorf("want %q isolated, got %q (%v)", want, isolated, isolatedError)
	}
}

// A merge that moves a rule's file out of the rules lists both of its paths, the old deleted and the new added, so the
// rule it left is isolated: git finding the rename would list only the new path, which isolates nothing, and would read
// the blobs of the pair, which a job's parents, copied as commits and trees alone, don't hold.
func TestALandingThatMovesARulesFileIsolatesTheRuleItLeft(test *testing.T) {
	test.Parallel()
	rules := "internal/go_language/rules/"
	repository := plantedTree(test)
	run := func(arguments ...string) string {
		identity := []string{"-c", "user.name=planted", "-c", "user.email=planted@example.com"}
		command := exec.Command("git", append(identity, arguments...)...)
		command.Dir = repository
		output, runError := command.CombinedOutput()
		if runError != nil {
			test.Fatalf("git %s: %v\n%s", strings.Join(arguments, " "), runError, output)
		}
		return strings.TrimSpace(string(output))
	}
	run("init", "-q")
	run("add", ".")
	run("commit", "-q", "-m", "base")
	run("mv", rules+"gamma/analyzer.go", "internal/other/analyzer.go")
	run("commit", "-q", "-m", "move")
	commit := run("rev-parse", "HEAD")
	changed, changedError := changedAgainstMain(repository, commit)
	want := []string{"internal/go_language/rules/gamma/analyzer.go", "internal/other/analyzer.go"}
	if changedError != nil || !slices.Equal(changed, want) {
		test.Errorf("want %q listed, got %q (%v)", want, changed, changedError)
	}
	isolated, isolatedError := landingRuleDirectories(repository, commit)
	if isolatedError != nil || !slices.Contains(isolated, rules+"gamma") {
		test.Errorf("want %q among the isolated, got %q (%v)", rules+"gamma", isolated, isolatedError)
	}
}

// The step runs the isolation test by name and hands it its directories by variable, so the test must have that name
// and read both variables: a -run that names no test runs none and passes. And the step reads the tree pass's line of
// what it compared, so the test must log it in the format the step reads.
func TestTheGateRunsTheIsolationTestThatExists(test *testing.T) {
	test.Parallel()
	source, readError := os.ReadFile(filepath.Join("..", "..", filepath.FromSlash(unitIsolationFile)))
	if readError != nil {
		test.Fatal(readError)
	}
	for _, wanted := range []string{"func " + unitIsolationTest + "(test *testing.T)", `"COHERE_UNIT_ISOLATION"`,
		`"COHERE_UNIT_ISOLATION_RULES"`, `setting != "rules"`, "func " + unitIsolationTreeTest + "(test *testing.T)",
		`!= "tree"`, `unitIsolationVariable+"_SEED"`, strconv.Quote(treeSampleLine)} {
		if !strings.Contains(string(source), wanted) {
			test.Errorf("%s holds no %s, which the gate's step relies on", unitIsolationFile, wanted)
		}
	}
}

// The sampled pass over cohere's packages runs only when a change reaches what a per-unit declaration depends on
// (#fx2d2ht): the isolation package itself, the inventory's table, a rule directory whose rule declares PerUnit or
// FileSyntax, alpha's here, or a package outside the rules alpha's package imports through others, rule and
// fact_resolver, and through those a package of a module nested under the module's own path, the reason naming the
// package and alpha. A change reaching only a Composes rule's directory, gamma's
// (SA0001), or a package only gamma imports, one outside the rules no declaring rule imports, the registry alone, a
// test's file of a package alpha imports, or a nested module's file skips it. The tree's nested module and the
// directories go ignores hold files that are no Go, so a pass that read them would fail here. Each case hands
// treeSampleReason what changeRuleDirectories reached over one planted tree.
func TestTheTreeSampleRunsWhenAPerUnitDeclarationsInputsChange(test *testing.T) {
	test.Parallel()
	tree := plantedTree(test)
	rules := "internal/go_language/rules/"
	resolver := "internal/go_language/fact_resolver"
	// says is the reason a case that runs the sample must give, any when empty.
	for _, planted := range []struct {
		name    string
		changed []string
		runs    bool
		says    string
	}{
		{"the isolation package", []string{unitIsolationPackage + "/unit_isolation_test.go"}, true, ""},
		{"the inventory's table", []string{rules + "rule_inputs.txt"}, true, ""},
		{"a PerUnit rule's file", []string{rules + "alpha/analyzer.go"}, true, ""},
		{"a helper a PerUnit rule imports", []string{rules + "shared/shared.go"}, true, ""},
		{"a package outside the rules a PerUnit rule imports", []string{resolver + "/resolver.go"}, true,
			"the change reaches " + resolver + ", which cohere-go/alpha's package imports"},
		{"the package between", []string{"internal/go_language/rule/rule.go"}, true, ""},
		{"a package of a nested module of the module's own", []string{"modules/listing/reader/reader.go"}, true,
			"the change reaches modules/listing/reader, which cohere-go/alpha's package imports"},
		{"a package that nested module's package imports", []string{"modules/listing/inner/inner.go"}, true,
			"the change reaches modules/listing/inner, which cohere-go/alpha's package imports"},
		{"a test's file of that package", []string{resolver + "/resolver_test.go"}, false, ""},
		{"a package only a Composes rule imports", []string{"internal/go_language/composition/composition.go"}, false,
			""},
		{"a nested module's file", []string{"libraries/typescript_go/tsc/broken.go"}, false, ""},
		{"a Composes rule's file", []string{rules + "gamma/analyzer.go"}, false, ""},
		{"the registry", []string{rules + "registry.go"}, false, ""},
		{"a file outside the rules", []string{"internal/other/other.go"}, false, ""},
	} {
		directories, directoriesError := changeRuleDirectories(tree, planted.changed, plantedInputs, plantedInputs)
		if directoriesError != nil {
			test.Fatalf("%s: %v", planted.name, directoriesError)
		}
		reason, reasonError := treeSampleReason(tree, planted.changed, directories, plantedInputs)
		if reasonError != nil {
			test.Fatalf("%s: %v", planted.name, reasonError)
		}
		if (reason != "") != planted.runs || (planted.says != "" && reason != planted.says) {
			test.Errorf("%s: want the tree's sample run %t, got reason %q", planted.name, planted.runs, reason)
		}
	}
}

// The tree pass's account is what its -v output says it compared, read from its one line wherever go test's file and
// line put it: a pass that says nothing of what it compared, says it under another seed, or says it twice is refused,
// exit code 1 and nothing to account, rather than read as green, and a line of 0 findings still reads, its counts the
// test's to judge. A sample past its first batch says it sampled on to the floor; one batch says nothing of it.
func TestTheTreeSampleSaysWhatItCompared(test *testing.T) {
	test.Parallel()
	seed := uint64(0x0123456789abcde)
	said := func(under uint64, packages int, batches int, findings int) string {
		return "    unit_isolation_test.go:1117: " + fmt.Sprintf(treeSampleLine, under, packages, batches, findings)
	}
	output := "=== RUN   " + unitIsolationTreeTest + "\n=== PAUSE " + unitIsolationTreeTest + "\n=== CONT  " +
		unitIsolationTreeTest + "\n    unit_isolation_test.go:1102: seed 81985529216486878: isolating 8 of cohere's " +
		"400 packages\n" + said(seed, 11, 2, 143) + "\n--- PASS: " + unitIsolationTreeTest + " (24.01s)\nPASS\n" +
		"ok  \tgithub.com/system-inc/cohere/internal/go_language/check\t24.312s\n"
	sample, sampleError := treeSampleCompared(output, seed)
	if want := (treeSample{packages: 11, batches: 2, findings: 143}); sampleError != nil || sample != want {
		test.Errorf("want %+v read, got %+v (%v)", want, sample, sampleError)
	}
	if code, account := treeSamplePassed(output, seed, time.Second, discarded()); code != 0 || account != fmt.Sprintf(
		"the tree's sampled isolation, seed %d: 11 packages, 143 findings compared (sampled on past the first "+
			"batch to reach the floor)", seed) {
		test.Errorf("a pass that says what it compared: got %d and the account %q", code, account)
	}
	if account, want := treeSampleAccount(treeSample{packages: 8, batches: 1, findings: 90}, seed), fmt.Sprintf(
		"the tree's sampled isolation, seed %d: 8 packages, 90 findings compared", seed); account != want {
		test.Errorf("want the account %q, got %q", want, account)
	}
	empty, emptyError := treeSampleCompared(said(seed, 8, 1, 0)+"\n", seed)
	if want := (treeSample{packages: 8, batches: 1}); emptyError != nil || empty != want {
		test.Errorf("a line of 0 findings: want %+v read, got %+v (%v)", want, empty, emptyError)
	}
	for _, refused := range []struct {
		name   string
		output string
	}{
		{"no line", strings.Replace(output, said(seed, 11, 2, 143), "", 1)},
		{"another seed's line", strings.Replace(output, said(seed, 11, 2, 143), said(seed+1, 11, 2, 143), 1)},
		{"two lines", output + said(seed, 8, 1, 90) + "\n"},
		{"no output", ""},
	} {
		if sample, sampleError := treeSampleCompared(refused.output, seed); sampleError == nil {
			test.Errorf("%s: want it refused, got %+v read", refused.name, sample)
		}
		if code, account := treeSamplePassed(refused.output, seed, time.Second, discarded()); code == 0 ||
			account != "" {
			test.Errorf("%s: want the pass refused, got %d and the account %q", refused.name, code, account)
		}
	}
}

// A landing's seed is its commit read as a number, so two landings sample differently and one is run again from the
// seed its account names; a commit that is no hexadecimal is refused rather than read as a seed of 0.
func TestATreeSampleSeedIsTheCommitsOwn(test *testing.T) {
	test.Parallel()
	first, firstError := treeSampleSeed("0123456789abcdef0123456789abcdef01234567")
	second, secondError := treeSampleSeed("fedcba9876543210fedcba9876543210fedcba98")
	if firstError != nil || secondError != nil || first == second || first != 0x0123456789abcde {
		test.Errorf("seeds %d and %d (%v, %v)", first, second, firstError, secondError)
	}
	if _, refused := treeSampleSeed("not a commit"); refused == nil {
		test.Error("a commit that is no hexadecimal was read as a seed")
	}
}
