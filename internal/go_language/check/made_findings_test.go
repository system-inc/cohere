package check

import (
	"go/ast"
	"go/parser"
	"go/token"
	"maps"
	"slices"
	"testing"

	"golang.org/x/tools/go/analysis"
	"golang.org/x/tools/go/packages"

	"github.com/system-inc/cohere/internal/go_language/cache"
	"github.com/system-inc/cohere/internal/go_language/findings_account"
	"github.com/system-inc/cohere/internal/go_language/load"
	"github.com/system-inc/cohere/internal/go_language/rule"
	"github.com/system-inc/cohere/internal/go_language/rules/dispatch"
)

// settledRun is result's account with every finding the run kept counted as printed, settled over a census that holds
// every file, as a run whose every file is the project's settles it.
func settledRun(result *Result) findings_account.Settlement {
	account := findings_account.New()
	account.Join(result.Account)
	for _, finding := range result.Findings {
		account.Printed(finding.Rule, finding.File, 1)
	}
	return account.Settle(func(string) bool { return true })
}

// requireAccounted fails test unless result's account settled as wanted, which the test counted by hand.
func requireAccounted(test *testing.T, name string, result *Result, wanted findings_account.Settlement) {
	test.Helper()
	settled := settledRun(result)
	if settled.Made != wanted.Made || settled.Taken != wanted.Taken || settled.Printed != wanted.Printed ||
		!maps.Equal(settled.Dropped, wanted.Dropped) || !slices.Equal(settled.Unaccounted, wanted.Unaccounted) {
		test.Errorf("%s: the account settled as\n%+v\nwant\n%+v", name, settled, wanted)
	}
}

// Every finding of every kind of rule is counted where it's made, and every one the gather drops is explained
// (#p34jyy2): two syntax-only rules, one that walks its files itself and one dispatched, and one that reports each
// finding twice, over a package and its test variant, which hold two files between them and a third the variant holds
// alone. That's five files heard and four findings on each, and each finding is kept once, so three for each of three
// files are. A cold run with the cache, the warm run that restores it and a run without one count alike.
func TestEveryFindingARunMakesIsAccountedFor(test *testing.T) {
	test.Parallel()
	root := test.TempDir()
	writeFiles(test, root, inheritFiles)
	rules := append(inheritRules(&inheritCounts{calls: map[string]map[string]int{}}), packageClauseRule)
	loadAgain := func() *load.Loaded {
		// Only windows builds the package's last file, so no build this test runs under compiles it.
		loaded, loadError := load.Packages(root, []string{"./..."}, []string{"GOWORK=off", "GOOS=linux"}, nil)
		if loadError != nil || len(loaded.Diagnostics) > 0 {
			test.Fatalf("loading the module: %v %+v", loadError, loaded)
		}
		return loaded
	}
	wanted := findings_account.Settlement{Made: 20, Printed: 9,
		Dropped: map[findings_account.Reason]int{findings_account.Duplicate: 11}}
	caching := testCaching(test, rules)
	requireAccounted(test, "cold", runCached(test, loadAgain().Packages, caching, rules), wanted)
	warm := runCached(test, loadAgain().Packages, caching, rules)
	if warm.Cache.Missed != 0 || warm.Cache.Hit == 0 {
		test.Fatalf("want the warm run to restore every package, got %+v", warm.Cache)
	}
	requireAccounted(test, "warm", warm, wanted)
	uncached, runError := Run(loadAgain().Packages, rules, Options{})
	if runError != nil {
		test.Fatalf("running without the cache: %v", runError)
	}
	requireAccounted(test, "without the cache", uncached, wanted)
}

// A finding of one of our own rules in a generated file is counted as dropped for that, beside the count the lint
// record writes, and one of another origin there is kept.
func TestAFindingWithheldInAGeneratedFileIsAccountedFor(test *testing.T) {
	test.Parallel()
	loadedFixtures(test)
	result, runError := Run(fixtures.generated.Packages, []rule.Rule{ownRule(targetAnalyzer), packageClauseRule},
		Options{})
	if runError != nil {
		test.Fatalf("running over the generated module: %v", runError)
	}
	// target finds one function in each of the two files, and packageClause reports each file's clause twice.
	requireAccounted(test, "generated", result, findings_account.Settlement{Made: 6, Printed: 3,
		Dropped: map[findings_account.Reason]int{findings_account.Generated: 1, findings_account.Duplicate: 2}})
}

// Whatever a rule reported on a package before it stopped there is counted as lost to the crash the run records,
// whether the rule walks the package itself or its dispatcher does, while what it reported on a package it finished on
// is kept.
func TestWhatACrashedRuleReportedIsAccountedFor(test *testing.T) {
	test.Parallel()
	walking := ownRule(&analysis.Analyzer{
		Name: "reportingThenPanicking",
		Doc:  "reports every file's package clause, then panics on user",
		Run: func(pass *analysis.Pass) (any, error) {
			for _, file := range pass.Files {
				pass.Reportf(file.Name.Pos(), "package %s", file.Name.Name)
			}
			if pass.Pkg.Name() == "user" {
				panic("planted panic after a finding")
			}
			return nil, nil
		},
	})
	listener := &rule.Listener{
		FileEnter: func(context *rule.Context, file *ast.File) {
			context.Reportf(file.Name.Pos(), "package %s", file.Name.Name)
			context.Reportf(file.Package, "a clause")
		},
		FileExit: func(context *rule.Context, _ *ast.File) {
			if context.Package.Name() == "user" {
				panic("planted panic after two findings")
			}
		},
	}
	listening := ownRule(dispatch.NewSyntax().RuleAnalyzer(rule.Namespace+"test-stopping", "stopping",
		"reports every file twice, then panics on user", listener))
	listening.Listener = listener
	result := runRules(test, Options{}, walking, listening)
	if len(result.Crashes) != 2 {
		test.Fatalf("want each rule to crash on user, got %+v", result.Crashes)
	}
	requireAccounted(test, "crashed", result, findings_account.Settlement{Made: 6, Printed: 3,
		Dropped: map[findings_account.Reason]int{findings_account.Crashed: 3}})
}

// A rule that learns facts runs on what a given package imports, and what it reports there was never asked for, so
// it's no part of the account: over user alone, a rule that reports every package clause is counted on user, not base.
func TestWhatARuleReportsOnADependencyIsNotCounted(test *testing.T) {
	test.Parallel()
	loadedFixtures(test)
	learning := ownRule(&analysis.Analyzer{
		Name:      "learningAndReporting",
		Doc:       "learns facts, so it runs on dependencies, and reports every package clause",
		FactTypes: []analysis.Fact{new(markedFact)},
		Run: func(pass *analysis.Pass) (any, error) {
			for _, file := range pass.Files {
				pass.Reportf(file.Name.Pos(), "package %s", file.Name.Name)
			}
			return nil, nil
		},
	})
	analyzed := ownLoad(test, ".")
	user := slices.IndexFunc(analyzed, func(each *packages.Package) bool { return each.Name == "user" })
	if user < 0 {
		test.Fatal("the fixtures hold no package user")
	}
	result, runError := Run(analyzed[user:user+1], []rule.Rule{learning}, Options{})
	if runError != nil {
		test.Fatalf("running over user: %v", runError)
	}
	requireAccounted(test, "over user alone", result, findings_account.Settlement{Made: 1, Printed: 1,
		Dropped: map[findings_account.Reason]int{}})
}

// What an extra build shows of the host's run is taken, never made, so the host's account alone holds it as made. The
// package windows's build checks from source inherits both rules' findings on the three files the host compiled, two of
// them in the test variant too, and makes its own on the file only windows compiles, in both. The package it restores
// whole from the host, one file no build tells apart, is taken whole.
func TestAFindingTakenFromTheHostIsCountedAsTaken(test *testing.T) {
	test.Parallel()
	root := test.TempDir()
	files := maps.Clone(inheritFiles)
	files["alike/alike.go"] = "// Package alike is one every build compiles alike.\npackage alike\n\nfunc Alike() {}\n"
	writeFiles(test, root, files)
	rules := inheritRules(&inheritCounts{calls: map[string]map[string]int{}})
	host := inheritHost(test, root, rules)
	build := inheritBuildResult(test, root, rules, host, host.Inheritance(rules), true)
	if !slices.Equal(build.FromHost.Restored, []string{"example.com/inherit/alike"}) {
		test.Fatalf("want alike alone restored from the host, got %+v", build.FromHost)
	}
	requireAccounted(test, "windows", build, findings_account.Settlement{Made: 4, Taken: 12, Printed: 10,
		Dropped: map[findings_account.Reason]int{findings_account.Duplicate: 6}})
}

// An entry says how many findings its analysis made in each file apart from the findings, so one it no longer holds is
// named by the run that restores it, by its rule and file: the entry of base is written again without the one finding
// target made there, and a warm run names it as lost.
func TestAFindingAStoredEntryLostIsNamed(test *testing.T) {
	test.Parallel()
	root := loadedFixtures(test)
	rules := []rule.Rule{ownRule(targetAnalyzer), packageClauseRule}
	caching := testCaching(test, rules)
	cold := runCached(test, ownLoad(test, "."), caching, rules)
	if settled := settledRun(cold); len(settled.Unaccounted) != 0 || settled.Made == 0 {
		test.Fatalf("want the cold run's findings accounted for, got %+v", settled)
	}
	baseKey := keyOf(test, caching, "example.com/fixture/base")
	loseStoredFindings(test, caching, baseKey, rules[0].Name)

	warm := runCached(test, ownLoad(test, "."), caching, rules)
	if warm.Cache.Hit != 2 || warm.Cache.Missed != 0 {
		test.Fatalf("want both packages restored, got %+v", warm.Cache)
	}
	lost := []findings_account.Unaccounted{{Rule: rules[0].Name, File: fixturePath(root, "base/base.go"), Count: 1}}
	if settled := settledRun(warm); !slices.Equal(settled.Unaccounted, lost) {
		test.Errorf("the warm run names %+v, want the finding its entry lost, %+v", settled.Unaccounted, lost)
	}
}

// loseStoredFindings writes the entry caching's store holds under key again without the findings of the rule named
// ruleName, and with everything else as it was, the count of them included.
func loseStoredFindings(test *testing.T, caching *Caching, key cache.Key, ruleName string) {
	test.Helper()
	contents, isStored := caching.Store.Get(key)
	if !isStored {
		test.Fatal("the store holds no entry to lose a finding of")
	}
	record, recordError := decodeRecord(contents)
	if recordError != nil {
		test.Fatal(recordError)
	}
	entry, entryError := entryOf(record.Inline, record)
	if entryError != nil {
		test.Fatal(entryError)
	}
	index := slices.IndexFunc(entry.Analyzers, func(each storedSlotAnalysis) bool { return each.Slot == ruleName })
	if index < 0 || len(entry.Analyzers[index].Analysis.Findings) != 1 {
		test.Fatalf("want the entry to hold one finding of %s, got %+v", ruleName, entry.Analyzers)
	}
	entry.Analyzers[index].Analysis.Findings = nil
	body, bodyError := encodeBody(entry)
	if bodyError != nil {
		test.Fatal(bodyError)
	}
	record.Inline, record.Body = body, contentDigest(body)
	encoded, encodeError := encodeRecord(record)
	if encodeError != nil {
		test.Fatal(encodeError)
	}
	if putError := caching.Store.Put(key, encoded); putError != nil {
		test.Fatal(putError)
	}
}

// cgoOutputs are the outputs of the cgo tool for a package of one file, native.go, by the names go gives them in the
// build cache, with what tells them apart as cgo writes it: its own file's header, below the flags it passes the
// linker, and a translation's directive naming the file it translates, ahead of the package clause. Cgo's own file
// names native.go in a directive too, past its clause, as it does for a function native.go exports.
var cgoOutputs = map[string]string{
	"/cache/7f/7f1483-d": "//go:cgo_ldflag \"-O2\"\n// Code generated by cmd/cgo; DO NOT EDIT.\n\npackage native\n\n" +
		"import \"unsafe\"\n\n//line /project/native.go:9\nfunc exported() unsafe.Pointer { return nil }\n",
	"/cache/cb/cb69e8-d": "// Code generated by cmd/cgo; DO NOT EDIT.\n\n//line /project/native.go:1:1\n" +
		"package native\n\nfunc Absolute() {}\n",
	"/cache/2d/2dda22-d": "package native\n//go:cgo_import_dynamic _ _ \"/usr/lib/libSystem.B.dylib\"\n",
}

// The file cgo writes of its own for a package is known by what it holds, since go names every output of cgo by its
// hash, and it alone: cgo's translation of the project's file beside it is not, nor the file that names the libraries
// linked, which has no header, nor a file of the package's own however it's headed. What is dropped in cgo's own file
// is then explained, and what is dropped in the translation named.
func TestOnlyCgosOwnFileIsKnownAsWrittenByCgo(test *testing.T) {
	test.Parallel()
	const own, translation, written = "/cache/7f/7f1483-d", "/cache/cb/cb69e8-d", "/project/plain.go"
	sources := maps.Clone(cgoOutputs)
	sources[written] = "// Code generated by cmd/cgo; DO NOT EDIT.\n\npackage native\n"
	translated := &packages.Package{ID: "native", Fset: token.NewFileSet(), GoFiles: []string{written}}
	for _, name := range slices.Sorted(maps.Keys(sources)) {
		file, parseError := parser.ParseFile(translated.Fset, name, sources[name], parser.ParseComments)
		if parseError != nil {
			test.Fatal(parseError)
		}
		translated.Syntax = append(translated.Syntax, file)
	}
	files := map[*packages.Package][]storedFile{translated: storedFiles(translated)}
	account := madeFindings(nil, nil, []*packages.Package{translated}, make([]gatheredPackage, 1), nil, nil, files)
	for name := range sources {
		account.Made("nilness", name, 1)
		account.Dropped(findings_account.Generated, "nilness", name, 1)
	}
	settled := account.Settle(func(file string) bool { return file == written })
	unexplained := []findings_account.Unaccounted{
		{Rule: "nilness", File: "/cache/2d/2dda22-d", Count: 1}, {Rule: "nilness", File: translation, Count: 1},
	}
	if settled.Dropped[findings_account.WrittenByCgo] != 1 || settled.Dropped[findings_account.Generated] != 1 ||
		!slices.Equal(settled.Unaccounted, unexplained) {
		test.Errorf("the account settled as %+v, want %s explained as cgo's own and %+v named", settled, own,
			unexplained)
	}
}
