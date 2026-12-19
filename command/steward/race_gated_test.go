package main

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"go/ast"
	"go/build"
	"go/parser"
	"go/printer"
	"go/token"
	"os"
	"path/filepath"
	"reflect"
	"regexp"
	"slices"
	"strings"
	"sync"
	"testing"
	"unicode"

	"github.com/system-inc/cohere/internal/testing/concurrency_tests"
)

// Every entry on the -race list is a package of the module that says why it is there. Each is read on its own, so
// this test reruns only when the list or one of its directories changes. The guard that every package holding a
// concurrency test is on the list walks the whole module, so it lives in internal/testing/guard, whose tests read the
// whole tree by design (#0zdyk51).
func TestEveryRaceGatedEntryIsAPackageThatSaysWhy(test *testing.T) {
	test.Parallel()
	root := filepath.Join("..", "..")
	for _, entry := range raceGated {
		if strings.TrimSpace(entry.reason) == "" {
			test.Errorf("%s is on the -race list with no reason", entry.directory)
		}
		if information, statError := os.Stat(filepath.Join(root, entry.directory)); statError != nil ||
			!information.IsDir() {
			test.Errorf("%s is on the -race list and is no directory of the module (%v)", entry.directory, statError)
		}
	}
}

// The -race list internal/testing/guard reads by parsing race_gated.go is the list the gate runs: raceGated as this
// binary holds it, in order, and racePatterns' tokens one for each, so an init or another file that changed the list
// at run time would leave the guard reading one list while the gate ran another (the Go Square's S1 on #0zdyk51).
func TestTheParsedRaceListIsTheOneTheGateRuns(test *testing.T) {
	test.Parallel()
	parsed, parseError := concurrency_tests.RaceGatedDirectories("race_gated.go", nil)
	if parseError != nil {
		test.Fatal(parseError)
	}
	running := []string{}
	for _, entry := range raceGated {
		running = append(running, entry.directory)
	}
	if !slices.Equal(parsed, running) {
		test.Errorf("race_gated.go's raceGated parses as %q, and the gate runs %q", parsed, running)
	}
	tokens := []string{}
	for _, token := range racePatterns(filepath.Join("..", ".."), raceChange{}) {
		directory, _, _ := strings.Cut(strings.TrimPrefix(token, "./"), raceRunSeparator)
		tokens = append(tokens, directory)
	}
	if !slices.Equal(tokens, running) {
		test.Errorf("racePatterns names %q, and raceGated %q", tokens, running)
	}
}

// racePatterns writes a token for each raceGated directory the tree holds, in the list's order: `./<directory>` for an
// entry whose -race run is its whole package, and `./<directory>@<run>` for one whose run, or kept list, narrows it.
// Without its run, the integrate job's -race run of internal/go_language runs the whole package, about 28 minutes
// under -race and past the box's timeout. A directory off the list gives no token, nor does a listed path that is a
// file.
func TestRacePatternsCarryEachNarrowedEntrysRun(test *testing.T) {
	test.Parallel()
	entryOf := func(directory string) raceEntry {
		test.Helper()
		index := slices.IndexFunc(raceGated, func(entry raceEntry) bool { return entry.directory == directory })
		if index < 0 {
			test.Fatalf("%s is not on the -race list", directory)
		}
		return raceGated[index]
	}
	goLanguage, check := entryOf("internal/go_language"), entryOf("internal/go_language/check")
	if goLanguage.run == "" || check.kept == nil {
		test.Fatal("internal/go_language names no run or internal/go_language/check keeps no list, so no token here " +
			"carries one")
	}
	root := test.TempDir()
	for _, directory := range []string{"internal/edit", "internal/go_language/check", "internal/unlisted"} {
		if makeError := os.MkdirAll(filepath.Join(root, filepath.FromSlash(directory)), 0o755); makeError != nil {
			test.Fatal(makeError)
		}
	}
	// internal/driver is on the list, and here a file rather than a package.
	if writeError := os.WriteFile(filepath.Join(root, "internal", "driver"), nil, 0o644); writeError != nil {
		test.Fatal(writeError)
	}
	want := []string{
		"./internal/edit",
		"./internal/go_language@" + goLanguage.run,
		"./internal/go_language/check@" + check.keptRun(),
	}
	if got := racePatterns(root, raceChange{}); !slices.Equal(got, want) {
		test.Errorf("racePatterns writes %q, want %q", got, want)
	}
}

// raceGateContext is the build a gate's -race run compiles a package's tests under: macBoxPlatform, the platform of
// the toolchain the integrate job's script pins, with cgo on and the race tag the race detector sets.
var raceGateContext = func() build.Context {
	context := build.Default
	operatingSystem, architecture, _ := strings.Cut(macBoxPlatform, "/")
	context.GOOS, context.GOARCH, context.CgoEnabled = operatingSystem, architecture, true
	context.BuildTags = []string{"race"}
	return context
}()

// raceGateCompiles is whether the gate's -race run compiles the file name of directory: not one go ignores by its
// name's leading underscore or dot, nor one whose name or build constraints leave out darwin/arm64 or the race tag. A
// test in a file it doesn't compile is no test the run can select, so it is never held, kept or called concurrent by
// the readers of test files (#q1v0ern, the Go Square's S7). A file that can't be read counts as compiled, so the
// reader that parses it next fails on it.
func raceGateCompiles(directory string, name string) bool {
	matches, matchError := raceGateContext.MatchFile(directory, name)
	return matches || matchError != nil
}

// concurrencyTestsInDirectory is every test the guard calls concurrent in the test files of directory itself, its
// subdirectories left out, since go test runs a package by its directory alone.
func concurrencyTestsInDirectory(test *testing.T, directory string) []string {
	test.Helper()
	entries, readError := os.ReadDir(directory)
	if readError != nil {
		test.Fatal(readError)
	}
	tests := []string{}
	for _, entry := range entries {
		if entry.IsDir() || !strings.HasSuffix(entry.Name(), "_test.go") || !raceGateCompiles(directory, entry.Name()) {
			continue
		}
		found, foundError := concurrency_tests.InFile(filepath.Join(directory, entry.Name()))
		if foundError != nil {
			test.Fatal(foundError)
		}
		tests = append(tests, found...)
	}
	return tests
}

// raceRunRefusal is why the -race list can't carry run, a go test -run pattern, for its package's concurrency tests,
// empty when it can: a run the wire or the shell can't carry, one that isn't a regular expression, or one that leaves
// out any of tests, matched as go test matches a top-level test's name.
func raceRunRefusal(run string, tests []string) string {
	// The scripts take the races comma-separated, split a token's run off at its at sign, and hand it single-quoted
	// to the box's shell and double-quoted to go test, and a run with a space would split there.
	if strings.ContainsAny(run, ",@'\"`") || strings.ContainsFunc(run, unicode.IsSpace) {
		return fmt.Sprintf("its run %q holds a comma, an at sign, a quote or a space, which the gate's scripts can't "+
			"carry", run)
	}
	selects, compileError := regexp.Compile(run)
	if compileError != nil {
		return fmt.Sprintf("its run %q is no regular expression: %v", run, compileError)
	}
	missed := []string{}
	for _, name := range tests {
		if !selects.MatchString(name) {
			missed = append(missed, name)
		}
	}
	if len(missed) > 0 {
		return fmt.Sprintf("its run %q leaves out %s, which the guard calls concurrent", run,
			strings.Join(missed, ", "))
	}
	return ""
}

// An entry of the -race list that runs only some of its package's tests runs every one the guard calls concurrent,
// by its name, its file or its own body, so a test that says it runs code at once is caught by the race detector at
// the gate however its package's entry narrows the run (#e8w514b), and its run is one the gate's scripts carry whole.
func TestEveryRaceRunSelectsItsPackagesConcurrencyTests(test *testing.T) {
	test.Parallel()
	root := filepath.Join("..", "..")
	for _, entry := range raceGated {
		if entry.run == "" {
			continue
		}
		directory := filepath.Join(root, entry.directory)
		tests := concurrencyTestsInDirectory(test, directory)
		// A test that starts goroutines in its own body runs code at once whatever its name says (#q1v0ern).
		byBody, bodyError := bodyConcurrentTests(directory)
		if bodyError != nil {
			test.Fatal(bodyError)
		}
		if refusal := raceRunRefusal(entry.run, append(tests, byBody...)); refusal != "" {
			test.Errorf("%s is on the -race list, and %s", entry.directory, refusal)
		}
	}
}

// An entry of the -race list that narrows to ruleOnly tests when only rules and sets changed runs every test the guard
// calls concurrent in its package, by its name, its file or its own body, and each test it names is a top-level test
// the gate's -race run compiles, so a test renamed or taken out can't leave the narrowed run selecting nothing of it
// (#ed15d0h). The run it makes is one the gate's scripts carry whole.
func TestEveryRuleOnlyRunKeepsItsPackagesConcurrencyTests(test *testing.T) {
	test.Parallel()
	root := filepath.Join("..", "..")
	narrowed := 0
	for _, entry := range raceGated {
		if len(entry.ruleOnly) == 0 {
			continue
		}
		narrowed++
		directory := filepath.Join(root, entry.directory)
		tests := concurrencyTestsInDirectory(test, directory)
		byBody, bodyError := bodyConcurrentTests(directory)
		if bodyError != nil {
			test.Fatal(bodyError)
		}
		if refusal := raceRunRefusal(ruleOnlyRun(entry.ruleOnly), append(tests, byBody...)); refusal != "" {
			test.Errorf("%s narrows to its ruleOnly tests, and %s", entry.directory, refusal)
		}
		held := testsOfDirectory(test, directory)
		for _, name := range entry.ruleOnly {
			if !slices.Contains(held, name) {
				test.Errorf("%s narrows to %s, which is no top-level test of the package", entry.directory, name)
			}
		}
		if len(slices.Compact(slices.Sorted(slices.Values(entry.ruleOnly)))) != len(entry.ruleOnly) {
			test.Errorf("%s names a ruleOnly test twice, so the count the race step says is wrong", entry.directory)
		}
	}
	if narrowed == 0 {
		test.Fatal("no entry of the -race list narrows to ruleOnly tests, so nothing was checked")
	}
}

// raceRunRefusal refuses each run the wire, the shell or go test can't take, and one that leaves out a concurrency
// test, and takes one that selects every one.
func TestARaceRunIsRefusedWhenItCantBeCarriedOrLeavesATestOut(test *testing.T) {
	test.Parallel()
	tests := []string{"TestExtraBuildsSideBySideWriteWhatOneAtATimeWrites", "TestTheLintBesideTheLoadLeavesNoTrace"}
	for run, refusal := range map[string]string{
		"SideBySide|BesideTheLoad":  "",
		"SideBySide":                "leaves out TestTheLintBesideTheLoadLeavesNoTrace",
		"SideBySide,BesideTheLoad":  "the gate's scripts can't carry",
		"SideBySide@BesideTheLoad":  "the gate's scripts can't carry",
		"SideBySide|'Beside'":       "the gate's scripts can't carry",
		"SideBySide|\"Beside\"":     "the gate's scripts can't carry",
		"SideBySide| BesideTheLoad": "the gate's scripts can't carry",
		"SideBySide|(BesideTheLoad": "is no regular expression",
	} {
		got := raceRunRefusal(run, tests)
		if (refusal == "") != (got == "") || !strings.Contains(got, refusal) {
			test.Errorf("the run %q is refused as %q, want %q", run, got, refusal)
		}
	}
}

// The guard's two patterns read as intended: a name or a file that says it runs at once is found, and a test that
// merely mentions parallel or race in a rule's name is not.
func TestConcurrencyTestsAreFoundByNameAndFile(test *testing.T) {
	test.Parallel()
	for name, want := range map[string]bool{
		"TestConcurrentReadersNeverSeeAPartialFile":                             true,
		"TestDependenceSetsComputedAtOnceOverOneHostAgree":                      true,
		"TestRunCacheRecordsInParallelInTheSerialOrder":                         true,
		"TestBuildConcurrently":                                                 true,
		"TestExtraBuildsSideBySideWriteWhatOneAtATimeWrites":                    true,
		"TestTheLintBesideTheLoadLeavesNoTraceWhenALatePackageDoesNotTypeCheck": true,
		"TestNoUnclearedRaceTimeout":                                            false,
		"TestRequireParallelFlagsASerialTest":                                   false,
		"TestTheParallelRuleNamesItsCategory":                                   false,
		"TestTheBuildsWidthIsReadFromTheMachine":                                false,
	} {
		if got := concurrency_tests.Name.MatchString(name); got != want {
			test.Errorf("%s reads as a concurrency test: %t, want %t", name, got, want)
		}
	}
	for name, want := range map[string]bool{
		"dependence_concurrency_test.go":                true,
		"parallel_build_test.go":                        true,
		"fix_parallel_test.go":                          true,
		"concurrency_no_lost_update_test.go":            false,
		"correctness_no_uncleared_race_timeout_test.go": false,
		"analyzer_test.go":                              false,
	} {
		if got := concurrency_tests.File.MatchString(name); got != want {
			test.Errorf("%s reads as a concurrency test file: %t, want %t", name, got, want)
		}
	}
	for directory, home := range map[string]string{
		"internal/go_language/check": "TestDependenceSetsComputedAtOnceOverOneHostAgree",
		// Its test of the early start's handoff can fail only under -race (#e8w514b), and the package's entry runs
		// only the tests the guard calls concurrent, so the test's name says it runs code at once.
		"internal/go_language": "TestTheHostsGoEnvironmentIsWholeWhenALoadReadsItAtOnceWithTheEarlyStart",
	} {
		index := slices.IndexFunc(raceGated, func(entry raceEntry) bool { return entry.directory == directory })
		if index < 0 {
			test.Errorf("%s, home of %s, is not on the -race list", directory, home)
			continue
		}
		// Read from the package itself, so a home renamed or moved away is caught here rather than left named.
		if !slices.Contains(concurrencyTestsInDirectory(test, filepath.Join("..", "..", directory)), home) {
			test.Errorf("%s is no test of %s the guard calls concurrent", home, directory)
		}
		if run := raceGated[index].keptRun(); run != "" && !regexp.MustCompile(run).MatchString(home) {
			test.Errorf("%s's run on the -race list, %q, leaves out %s", directory, run, home)
		}
	}
}

// goroutineStartersDirectory is the package whose exported functions are the house's ways to start goroutines.
var goroutineStartersDirectory = filepath.Join("..", "..", "internal", "go_language", "bounded")

// skippersDirectories are the packages whose exported functions are the house's ways for a test to skip: the needs a
// test states (needs.Tool, OptIn, NoRace, Platform), cgo translation's requirement, and a tree test's gate
// (tree_gate.SkipUnlessOpen), closed in every -race run.
var skippersDirectories = []string{
	filepath.Join("..", "..", "internal", "testing", "needs"),
	filepath.Join("..", "..", "internal", "go_language", "cgo_testing"),
	filepath.Join("..", "..", "internal", "testing", "tree_gate"),
}

// concurrencyCallNames are the calls the guard reads as starting goroutines: an errgroup's or a WaitGroup's Go, and
// every exported function or method of the bounded package that starts one, read from that package's code
// (goroutineStarters), so a new way to start goroutines there is a site wherever it is called (#q1v0ern).
var concurrencyCallNames = sync.OnceValues(func() ([]string, error) {
	starters, startersError := goroutineStarters(goroutineStartersDirectory)
	return append([]string{"Go"}, starters...), startersError
})

// skipCallNames are the calls the guard reads as a test skipping: testing's own, and every exported function of the
// skippers' packages that skips, read from their code (skippers), so a claimant that skips through a need doesn't
// count toward a site's claims (#q1v0ern, the Go Square's S6).
var skipCallNames = sync.OnceValues(func() ([]string, error) {
	names := []string{"Skip", "Skipf", "SkipNow"}
	for _, directory := range skippersDirectories {
		found, foundError := skippers(directory)
		if foundError != nil {
			return nil, foundError
		}
		names = append(names, found...)
	}
	return names, nil
})

// goroutineStarters is every exported function and method of the non-test Go files of directory that starts a
// goroutine, by a go statement or a Go call, itself or through the package's own functions.
func goroutineStarters(directory string) ([]string, error) {
	return exportedReaching(directory, func(node ast.Node) bool {
		if _, isGo := node.(*ast.GoStmt); isGo {
			return true
		}
		call, isCall := node.(*ast.CallExpr)
		return isCall && calleeName(call) == "Go"
	})
}

// skippers is every exported function and method of the non-test Go files of directory that skips its test, by a
// Skip, Skipf or SkipNow call, itself or through the package's own functions.
func skippers(directory string) ([]string, error) {
	return exportedReaching(directory, func(node ast.Node) bool {
		call, isCall := node.(*ast.CallExpr)
		if !isCall {
			return false
		}
		name := calleeName(call)
		return name == "Skip" || name == "Skipf" || name == "SkipNow"
	})
}

// exportedReaching is every exported function and method of the non-test Go files of directory whose body holds a
// node matches is true of, or calls a function or method of the package that does, followed to a fixed point, by its
// bare name. Every file is read, whatever its build constraints, so a function that does so under one build counts.
func exportedReaching(directory string, matches func(ast.Node) bool) ([]string, error) {
	entries, readError := os.ReadDir(directory)
	if readError != nil {
		return nil, readError
	}
	reaches := map[string]bool{}
	calls := map[string][]string{}
	for _, entry := range entries {
		name := entry.Name()
		if entry.IsDir() || !strings.HasSuffix(name, ".go") || strings.HasSuffix(name, "_test.go") {
			continue
		}
		parsed, parseError := parser.ParseFile(token.NewFileSet(), filepath.Join(directory, name), nil,
			parser.SkipObjectResolution)
		if parseError != nil {
			return nil, parseError
		}
		for _, declaration := range parsed.Decls {
			function, isFunction := declaration.(*ast.FuncDecl)
			if !isFunction || function.Body == nil {
				continue
			}
			caller := function.Name.Name
			ast.Inspect(function.Body, func(node ast.Node) bool {
				if node == nil {
					return true
				}
				if matches(node) {
					reaches[caller] = true
				}
				if call, isCall := node.(*ast.CallExpr); isCall {
					if callee := calleeName(call); callee != "" {
						calls[caller] = append(calls[caller], callee)
					}
				}
				return true
			})
		}
	}
	for changed := true; changed; {
		changed = false
		for caller, callees := range calls {
			if !reaches[caller] && slices.ContainsFunc(callees, func(callee string) bool { return reaches[callee] }) {
				reaches[caller] = true
				changed = true
			}
		}
	}
	exported := []string{}
	for name := range reaches {
		if token.IsExported(name) {
			exported = append(exported, name)
		}
	}
	slices.Sort(exported)
	if len(exported) == 0 {
		return nil, fmt.Errorf("%s exports no function the guard is reading for, so it would read no call as one",
			directory)
	}
	return exported, nil
}

// calleeName is the bare name a call calls, its selector's or its identifier's, looking through parentheses and the
// type arguments of a generic call, empty for a call of anything else.
func calleeName(call *ast.CallExpr) string {
	function := call.Fun
	for {
		switch unwrapped := function.(type) {
		case *ast.ParenExpr:
			function = unwrapped.X
			continue
		case *ast.IndexExpr:
			function = unwrapped.X
			continue
		case *ast.IndexListExpr:
			function = unwrapped.X
			continue
		case *ast.SelectorExpr:
			return unwrapped.Sel.Name
		case *ast.Ident:
			return unwrapped.Name
		}
		return ""
	}
}

// startsGoroutines is whether node is a go statement or a call the guard reads as starting goroutines.
func startsGoroutines(node ast.Node) bool {
	switch node := node.(type) {
	case *ast.GoStmt:
		return true
	case *ast.CallExpr:
		// Ignored: concurrencySites and bodyConcurrentTests, the guard's only ways here, return the error of a bounded
		// package they can't read before anything reaches this.
		names, _ := concurrencyCallNames()
		return slices.Contains(names, calleeName(node))
	}
	return false
}

// declarationName is a function declaration's name as a site names it, `Type.Method` for a method.
func declarationName(function *ast.FuncDecl) string {
	if function.Recv == nil || len(function.Recv.List) == 0 {
		return function.Name.Name
	}
	receiver := function.Recv.List[0].Type
	if star, isStar := receiver.(*ast.StarExpr); isStar {
		receiver = star.X
	}
	// A generic receiver, `Set[T]`, is named by its type alone.
	if index, isIndex := receiver.(*ast.IndexExpr); isIndex {
		receiver = index.X
	}
	if index, isIndex := receiver.(*ast.IndexListExpr); isIndex {
		receiver = index.X
	}
	if identifier, isIdentifier := receiver.(*ast.Ident); isIdentifier {
		return identifier.Name + "." + function.Name.Name
	}
	return function.Name.Name
}

// concurrencySites is every place the non-test Go files of directory itself start goroutines, each
// `<file>:<function>#<ordinal>` with the ordinal counting the function's sites in source order from 1, and a site
// outside any function, a package variable's literal, named for the file's package scope. Every file is read,
// whatever its build constraints, so a site only another platform compiles still needs its claims.
func concurrencySites(directory string) ([]string, error) {
	sites, _, sitesError := readConcurrencySites(directory)
	return sites, sitesError
}

// readConcurrencySites is concurrencySites, each with the digest of its own launching code (siteDigest), by key.
func readConcurrencySites(directory string) ([]string, map[string]string, error) {
	if _, namesError := concurrencyCallNames(); namesError != nil {
		return nil, nil, namesError
	}
	entries, readError := os.ReadDir(directory)
	if readError != nil {
		return nil, nil, readError
	}
	sites := []string{}
	digests := map[string]string{}
	for _, entry := range entries {
		name := entry.Name()
		if entry.IsDir() || !strings.HasSuffix(name, ".go") || strings.HasSuffix(name, "_test.go") {
			continue
		}
		fileSet := token.NewFileSet()
		parsed, parseError := parser.ParseFile(fileSet, filepath.Join(directory, name), nil,
			parser.SkipObjectResolution)
		if parseError != nil {
			return nil, nil, parseError
		}
		// Counted per owner across the file's declarations, so two of one name, two init functions or two package
		// variables' literals, still give each site a key of its own.
		ordinals := map[string]int{}
		for _, declaration := range parsed.Decls {
			owner := "package"
			if function, isFunction := declaration.(*ast.FuncDecl); isFunction {
				owner = declarationName(function)
			}
			ast.Inspect(declaration, func(node ast.Node) bool {
				if node != nil && startsGoroutines(node) {
					ordinals[owner]++
					key := fmt.Sprintf("%s:%s#%d", name, owner, ordinals[owner])
					sites = append(sites, key)
					digests[key] = siteDigest(fileSet, node)
				}
				return true
			})
		}
	}
	return sites, digests, nil
}

// siteDigest is the first eight hex digits of the sha256 of a site's launching code as go/printer prints it, a go
// statement's call or a call's own, with the body of every function literal it is handed left out (#ta06ckf). A site's
// claims name it by its ordinal in its function, which moves when a site is taken out and another put in, so a claim
// also holds the digest of the code it was counted at: a site replaced reads red, and editing what a goroutine does
// inside its literal leaves its claims standing. The trade: two literal launches digest alike, so one replaced by
// another in the same function keeps the claims the first was counted at.
func siteDigest(fileSet *token.FileSet, node ast.Node) string {
	launch := node
	if statement, isGo := node.(*ast.GoStmt); isGo {
		launch = statement.Call
	}
	call, isCall := launch.(*ast.CallExpr)
	if !isCall {
		return ""
	}
	// A shallow copy, so the file's own syntax keeps its literals' bodies.
	headless := *call
	headless.Fun = withoutLiteralBody(call.Fun)
	headless.Args = make([]ast.Expr, len(call.Args))
	for index, argument := range call.Args {
		headless.Args[index] = withoutLiteralBody(argument)
	}
	var printed bytes.Buffer
	// Ignored: printing an expression to a buffer fails only on a node the printer doesn't know, which a parsed call
	// never holds, and an empty print digests as it is.
	_ = printer.Fprint(&printed, fileSet, &headless)
	sum := sha256.Sum256(printed.Bytes())
	return hex.EncodeToString(sum[:4])
}

// withoutLiteralBody is expression with the body of a function literal emptied, its signature kept, and expression
// itself when it is no literal.
func withoutLiteralBody(expression ast.Expr) ast.Expr {
	literal, isLiteral := expression.(*ast.FuncLit)
	if !isLiteral {
		return expression
	}
	return &ast.FuncLit{Type: literal.Type, Body: &ast.BlockStmt{}}
}

// bodyConcurrentTests is every top-level test of directory's test files that starts goroutines itself: a go statement
// or a call the guard reads as starting goroutines in its own body, or a call of a function of the package's test
// files that does, followed through such functions however deep. A test whose concurrency lives in its own file
// reaches no site of the package's code, so the sites alone would leave it out (#q1v0ern).
func bodyConcurrentTests(directory string) ([]string, error) {
	if _, namesError := concurrencyCallNames(); namesError != nil {
		return nil, namesError
	}
	return testsReaching(directory, startsGoroutines, wholeBody)
}

// skippingTestsRead holds each directory's skippingTests, read once a process: the guard asks it of a claimant's
// package for every claim it reads, and its answer moves with no claim, since it reads only the package's test files
// and skipCallNames.
var skippingTestsRead sync.Map

// skippingTests is every top-level test of directory's test files that may skip: a call skipCallNames reads as one,
// testing's own or a need's that skips when the box lacks what it needs (needs.OptIn, cgo_testing.RequireTranslation),
// in its own body or a function of the package's test files it calls. A claimant that may skip on a gate box may run
// nothing there, so it never counts toward a site's claims (#q1v0ern, the Go Square's S6). Its body is what the race
// build runs of it (raceBranch), since a claim is a -race run's.
func skippingTests(directory string) ([]string, error) {
	reading, _ := skippingTestsRead.LoadOrStore(directory, sync.OnceValues(func() ([]string, error) {
		names, namesError := skipCallNames()
		if namesError != nil {
			return nil, namesError
		}
		raceTrue, raceTrueError := raceTrueConstants(directory)
		if raceTrueError != nil {
			return nil, raceTrueError
		}
		return testsReaching(directory, func(node ast.Node) bool {
			call, isCall := node.(*ast.CallExpr)
			return isCall && slices.Contains(names, calleeName(call))
		}, func(function *ast.FuncDecl) ast.Node { return raceBranch(function, raceTrue) })
	}))
	// Stored only here, and only as this function's type.
	read, _ := reading.(func() ([]string, error))
	return read()
}

// raceTestFilesRead holds each directory's raceTestFiles, read once a process. Every reader of a package's test files
// here, testsReaching for each claim's skips and for the bodies that start goroutines, and testsOfDirectory, reads the
// same files, and each read opened every file twice, once for its build constraints and once to parse it: about 120
// files a package, again for each of the narrowed entries' 58 claims. Most of the guard's test went to those opens and
// parses, which a loaded box stretches most: on a Mac, 1.6 s alone and 12.6 s with the package's tests 16 wide, and
// 74.2 s on Shackler beside a whole gate (J-wtaf7fz, #stewtest). The files are the tree's own and the fixtures',
// which no test writes, and a parsed file is only ever read.
var raceTestFilesRead sync.Map

// raceTestFiles is every test file of directory itself that the gate's -race run compiles, parsed, in the order
// os.ReadDir lists them, read once a process (raceTestFilesRead).
func raceTestFiles(directory string) ([]*ast.File, error) {
	reading, _ := raceTestFilesRead.LoadOrStore(directory, sync.OnceValues(func() ([]*ast.File, error) {
		entries, readError := os.ReadDir(directory)
		if readError != nil {
			return nil, readError
		}
		files := []*ast.File{}
		for _, entry := range entries {
			name := entry.Name()
			if entry.IsDir() || !strings.HasSuffix(name, "_test.go") || !raceGateCompiles(directory, name) {
				continue
			}
			parsed, parseError := parser.ParseFile(token.NewFileSet(), filepath.Join(directory, name), nil,
				parser.SkipObjectResolution)
			if parseError != nil {
				return nil, parseError
			}
			files = append(files, parsed)
		}
		return files, nil
	}))
	// Stored only here, and only as this function's type.
	read, _ := reading.(func() ([]*ast.File, error))
	return read()
}

// testingMethodNames is the method set of testing's *T, *B and *F, read from the package itself, so testsReaching
// never follows test.Run to a test-file method that happens to share its name (#943pf72, the Go Square's should).
var testingMethodNames = sync.OnceValue(func() map[string]bool {
	names := map[string]bool{}
	for _, kind := range []reflect.Type{reflect.TypeFor[*testing.T](), reflect.TypeFor[*testing.B](),
		reflect.TypeFor[*testing.F]()} {
		for method := range kind.Methods() {
			names[method.Name] = true
		}
	}
	return names
})

// wholeBody is a test's whole body, which testsReaching reads unless a reader narrows it.
func wholeBody(function *ast.FuncDecl) ast.Node { return function.Body }

// raceTrueConstants are the package-level constants of directory's test files declared `true`, alone in their spec,
// in a file the race build compiles and the plain build doesn't, as a `//go:build race` file is (load's race_test.go):
// a name that is true exactly where the race detector is on.
func raceTrueConstants(directory string) ([]string, error) {
	plain := raceGateContext
	plain.BuildTags = nil
	entries, readError := os.ReadDir(directory)
	if readError != nil {
		return nil, readError
	}
	names := []string{}
	for _, entry := range entries {
		name := entry.Name()
		if entry.IsDir() || !strings.HasSuffix(name, "_test.go") {
			continue
		}
		raced, racedError := raceGateContext.MatchFile(directory, name)
		plainly, plainError := plain.MatchFile(directory, name)
		if racedError != nil || plainError != nil || !raced || plainly {
			continue
		}
		parsed, parseError := parser.ParseFile(token.NewFileSet(), filepath.Join(directory, name), nil,
			parser.SkipObjectResolution)
		if parseError != nil {
			return nil, parseError
		}
		for _, declaration := range parsed.Decls {
			general, isGeneral := declaration.(*ast.GenDecl)
			if !isGeneral || general.Tok != token.CONST {
				continue
			}
			for _, specification := range general.Specs {
				values, isValues := specification.(*ast.ValueSpec)
				if !isValues || len(values.Names) != 1 || len(values.Values) != 1 {
					continue
				}
				if value, isName := values.Values[0].(*ast.Ident); isName && value.Name == "true" {
					names = append(names, values.Names[0].Name)
				}
			}
		}
	}
	return names, nil
}

// raceBranch is what the race build runs of function's body: for a test whose body opens, after an optional
// test.Parallel(), with `if <name> { ...; return }`, name one of raceTrue and the branch ending in its return, the
// Parallel call and that branch alone, since under -race the condition is the constant true and the branch returns
// before the rest of the body; for any other function its whole body. So a skip the plain build alone reaches, as
// load's tree tests' gate in coheresRoot after such a branch, is no skip of a -race claim, while one in the branch,
// or after a branch that doesn't return, or behind a name that isn't a race build's true constant, counts as before.
func raceBranch(function *ast.FuncDecl, raceTrue []string) ast.Node {
	if function.Recv != nil || !strings.HasPrefix(function.Name.Name, "Test") {
		return function.Body
	}
	statements := function.Body.List
	opening := 0
	if len(statements) > 0 {
		if expression, isExpression := statements[0].(*ast.ExprStmt); isExpression {
			if call, isCall := expression.X.(*ast.CallExpr); isCall &&
				calleeName(call) == "Parallel" &&
				len(call.Args) == 0 {
				opening = 1
			}
		}
	}
	if len(statements) <= opening {
		return function.Body
	}
	branch, isBranch := statements[opening].(*ast.IfStmt)
	if !isBranch || branch.Init != nil || branch.Else != nil || len(branch.Body.List) == 0 {
		return function.Body
	}
	condition, isName := branch.Cond.(*ast.Ident)
	if !isName || !slices.Contains(raceTrue, condition.Name) {
		return function.Body
	}
	if _, returns := branch.Body.List[len(branch.Body.List)-1].(*ast.ReturnStmt); !returns {
		return function.Body
	}
	return &ast.BlockStmt{List: append(slices.Clone(statements[:opening]), branch.Body.List...)}
}

// testsReaching is every top-level test of directory's test files whose body, as bodyOf reads it, holds a node matches
// is true of, or calls a function or method of the package's test files that does, followed to a fixed point, by its
// bare name. bodyOf is handed every function, and narrows a test's body to what a build runs of it, or is wholeBody.
func testsReaching(directory string, matches func(ast.Node) bool, bodyOf func(*ast.FuncDecl) ast.Node) ([]string,
	error) {
	files, filesError := raceTestFiles(directory)
	if filesError != nil {
		return nil, filesError
	}
	reaches := map[string]bool{}
	calls := map[string][]string{}
	tests := []string{}
	for _, file := range files {
		for _, declaration := range file.Decls {
			function, isFunction := declaration.(*ast.FuncDecl)
			if !isFunction || function.Body == nil {
				continue
			}
			// A method is keyed by its bare name, as a call reaches it through a selector (calleeName), so a method
			// helper of the test files that starts goroutines marks every test that calls a method of that name, which
			// fails toward keeping more.
			caller := function.Name.Name
			if function.Recv == nil && strings.HasPrefix(caller, "Test") && caller != "TestMain" {
				tests = append(tests, caller)
			}
			ast.Inspect(bodyOf(function), func(node ast.Node) bool {
				if node == nil {
					return true
				}
				if matches(node) {
					reaches[caller] = true
				}
				if call, isCall := node.(*ast.CallExpr); isCall {
					// A call named as a method of testing's own is never followed to a test-file method of that name:
					// every test calls test.Run or test.Helper, and a helper named so would mark them all.
					if callee := calleeName(call); callee != "" && !testingMethodNames()[callee] {
						calls[caller] = append(calls[caller], callee)
					}
				}
				return true
			})
		}
	}
	for changed := true; changed; {
		changed = false
		for caller, callees := range calls {
			if !reaches[caller] && slices.ContainsFunc(callees, func(callee string) bool { return reaches[callee] }) {
				reaches[caller] = true
				changed = true
			}
		}
	}
	found := []string{}
	for _, test := range tests {
		if reaches[test] {
			found = append(found, test)
		}
	}
	return found, nil
}

// testsOfDirectory is every top-level test of directory's own test files.
func testsOfDirectory(test *testing.T, directory string) []string {
	test.Helper()
	files, filesError := raceTestFiles(directory)
	if filesError != nil {
		test.Fatal(filesError)
	}
	tests := []string{}
	for _, file := range files {
		for _, declaration := range file.Decls {
			if function, isFunction := declaration.(*ast.FuncDecl); isFunction && function.Recv == nil &&
				strings.HasPrefix(function.Name.Name, "Test") && function.Name.Name != "TestMain" {
				tests = append(tests, function.Name.Name)
			}
		}
	}
	return tests
}

// narrowedRaceRunRefusals is every way entry's kept list fails the package at directory: a concurrent test the
// guard sees that the list leaves out or one it lists that isn't, a site of the package's code with fewer than
// minimumSiteClaims claims at least two goroutines wide or one the code no longer holds, a site recorded as reached
// only by a child that a test reaches, that main doesn't, or that is also claimed (childOnlyRefusals), a kept test the
// package doesn't hold, and a run the gate's scripts can't carry.
func narrowedRaceRunRefusals(test *testing.T, entry raceEntry, root string) []string {
	test.Helper()
	directory := filepath.Join(root, filepath.FromSlash(entry.directory))
	if _, namesError := concurrencyCallNames(); namesError != nil {
		test.Fatalf("reading the bounded package's ways to start goroutines: %v", namesError)
	}
	refusals := []string{}
	kept := entry.kept
	if len(kept.tests()) == 0 {
		refusals = append(refusals, "its kept list keeps no test, so its run selects nothing and passes")
	}
	if entry.run != "" {
		refusals = append(refusals, "it names a run beside its kept list, and the list is the run")
	}
	if !regexp.MustCompile(`^J-[0-9a-z]{7}$`).MatchString(kept.census) {
		refusals = append(refusals, fmt.Sprintf("its census %q is no Loom job's id", kept.census))
	}
	held := testsOfDirectory(test, directory)
	for _, name := range kept.tests() {
		if !slices.Contains(held, name) {
			refusals = append(refusals, fmt.Sprintf("it keeps %s, which the package doesn't hold", name))
		}
	}
	concurrent := concurrencyTestsInDirectory(test, directory)
	byBody, bodyError := bodyConcurrentTests(directory)
	if bodyError != nil {
		test.Fatal(bodyError)
	}
	concurrent = append(concurrent, byBody...)
	slices.Sort(concurrent)
	concurrent = slices.Compact(concurrent)
	listed := []string{}
	for _, keptTest := range kept.concurrent {
		listed = append(listed, keptTest.test)
		if strings.TrimSpace(keptTest.reason) == "" {
			refusals = append(refusals, fmt.Sprintf("it keeps %s with no reason", keptTest.test))
		}
		if !slices.Contains(concurrent, keptTest.test) {
			refusals = append(refusals, fmt.Sprintf("it lists %s as concurrent, which the guard doesn't call "+
				"concurrent: claim it at a site instead", keptTest.test))
		}
	}
	for _, name := range concurrent {
		if !slices.Contains(listed, name) {
			refusals = append(refusals, fmt.Sprintf("it leaves out %s, which the guard calls concurrent", name))
		}
	}
	sites, digests, sitesError := readConcurrencySites(directory)
	if sitesError != nil {
		test.Fatal(sitesError)
	}
	claimed := map[string]bool{}
	for _, site := range kept.sites {
		claimed[site.site] = true
		if !slices.Contains(sites, site.site) {
			refusals = append(refusals, fmt.Sprintf("it claims %s, which the package's code no longer holds",
				site.site))
		} else if site.digest != digests[site.site] {
			refusals = append(refusals, fmt.Sprintf("its code at %s is not the code its claims were counted at "+
				"(digest %q, now %q): count them again, as %s did", site.site, site.digest, digests[site.site],
				kept.census))
		}
		wide := []string{}
		for _, claim := range site.claims {
			if claim.width < 2 {
				refusals = append(refusals, fmt.Sprintf("its claim of %s by %s is %d wide, and a site one "+
					"goroutine wide can't race", site.site, claim.test, claim.width))
				continue
			}
			skips, refusal := claimSkips(test, entry, root, claim)
			if refusal != "" {
				refusals = append(refusals, fmt.Sprintf("its claim of %s %s", site.site, refusal))
				continue
			}
			if !skips {
				wide = append(wide, claim.from+":"+claim.test)
			}
		}
		slices.Sort(wide)
		if len(slices.Compact(wide)) < minimumSiteClaims {
			refusals = append(refusals, fmt.Sprintf("%s has %d kept tests at least two goroutines wide that never "+
				"skip, fewer than %d", site.site, len(wide), minimumSiteClaims))
		}
	}
	// A site only the package's binary run as a child reaches is recorded instead of claimed (childOnlyRefusals).
	for _, record := range kept.childOnly {
		if claimed[record.site] {
			refusals = append(refusals, fmt.Sprintf("it both claims %s and records it as reached only by a child",
				record.site))
		}
	}
	for _, record := range kept.childOnly {
		claimed[record.site] = true
	}
	for _, site := range sites {
		if !claimed[site] {
			refusals = append(refusals, fmt.Sprintf("its code starts goroutines at %s, which no kept test claims",
				site))
		}
	}
	refusals = append(refusals, childOnlyRefusals(test, entry, directory, sites, digests)...)
	if refusal := raceRunRefusal(entry.keptRun(), kept.tests()); refusal != "" {
		refusals = append(refusals, refusal)
	}
	return refusals
}

// claimSkips is whether claim's test may skip on a gate box (skippingTests), read in entry's own package, or, for a
// claim from another narrowed entry, in that entry's package under root, which must keep the test itself, so the
// -race run that holds the site to the claim is that entry's. Its refusal names a claim from no other narrowed entry,
// or of a test the claiming entry doesn't keep.
func claimSkips(test *testing.T, entry raceEntry, root string, claim raceClaim) (bool, string) {
	test.Helper()
	claimingDirectory := filepath.Join(root, filepath.FromSlash(entry.directory))
	if claim.from != "" {
		if claim.from == entry.directory {
			return false, fmt.Sprintf("names its own entry, %s, as another's", claim.from)
		}
		if !regexp.MustCompile(`^J-[0-9a-z]{7}$`).MatchString(claim.census) {
			return false, fmt.Sprintf("from %s names its census as %q, no Loom job's id: a claim from another entry "+
				"is counted by that entry's census", claim.from, claim.census)
		}
		index := slices.IndexFunc(raceGated, func(other raceEntry) bool { return other.directory == claim.from })
		if index < 0 || raceGated[index].kept == nil {
			return false, fmt.Sprintf("names %s, which is no other narrowed entry of the -race list", claim.from)
		}
		if !slices.Contains(raceGated[index].kept.tests(), claim.test) {
			return false, fmt.Sprintf("by %s's %s, which %s's run doesn't keep", claim.from, claim.test, claim.from)
		}
		claimingDirectory = filepath.Join(root, filepath.FromSlash(claim.from))
	}
	skipping, skippingError := skippingTests(claimingDirectory)
	if skippingError != nil {
		test.Fatal(skippingError)
	}
	return slices.Contains(skipping, claim.test), ""
}

// raceBranchFiles are a package's test files whose tests skip, or not, under -race: a race build's true constant, a
// false one and a variable in a `//go:build race` file, its plain build's false, a constant true in every build, and a
// test of each shape raceBranch reads.
var raceBranchFiles = map[string]string{
	"race_test.go": "//go:build race\n\npackage fixture\n\nconst raceDetector = true\n\nconst raceOff = false\n\n" +
		"var raceVariable = true\n",
	"no_race_test.go": "//go:build !race\n\npackage fixture\n\nconst raceDetector = false\n\nvar raceVariable = false\n",
	"fixture_test.go": `package fixture

import "testing"

const alwaysTrue = true

func gate(test *testing.T) { test.Skip("the gate is closed") }

func TestTheBranchReturnsBeforeTheGate(test *testing.T) {
	test.Parallel()
	if raceDetector {
		return
	}
	gate(test)
}

func TestTheBranchAloneReturnsBeforeTheGate(test *testing.T) {
	if raceDetector {
		_ = test.Name()
		return
	}
	gate(test)
}

func TestABranchWithNoReturn(test *testing.T) {
	test.Parallel()
	if raceDetector {
		_ = test.Name()
	}
	gate(test)
}

func TestAVariablesBranch(test *testing.T) {
	if raceVariable {
		return
	}
	gate(test)
}

func TestAConstantTrueInEveryBuild(test *testing.T) {
	if alwaysTrue {
		return
	}
	gate(test)
}

func TestASkipInTheBranch(test *testing.T) {
	if raceDetector {
		gate(test)
		return
	}
}

func TestABranchWithAnInit(test *testing.T) {
	if gate(test); raceDetector {
		return
	}
}

func TestARaceFalseBranch(test *testing.T) {
	if raceOff {
		return
	}
	gate(test)
}

func TestNoBranch(test *testing.T) { gate(test) }
`,
}

// A claimant's skips are what the race build runs of it (raceBranch): a test whose body opens with a branch on a race
// build's true constant that returns skips under -race only as that branch does, so a skip after it, which the plain
// build alone reaches, is none. A branch with no return, one with a statement before its condition, a variable's, a
// constant false under race, a constant true in every build, and a skip inside the branch are read as every other test
// is. Of load's tree tests,
// TestEveryDirectoryReadsAsGoBuildReadsItOnCoheresBuilds, whose body opens with such a branch, doesn't skip there;
// TestATakenReadIsGoBuildsOwn, which writes its fixture before its branch, is read as before, and so is one with no
// branch.
func TestASkipAfterARaceBranchThatReturnsIsNoneUnderRace(test *testing.T) {
	test.Parallel()
	directory := test.TempDir()
	for name, contents := range raceBranchFiles {
		if writeError := os.WriteFile(filepath.Join(directory, name), []byte(contents), 0o644); writeError != nil {
			test.Fatal(writeError)
		}
	}
	skipping, skippingError := skippingTests(directory)
	if skippingError != nil {
		test.Fatal(skippingError)
	}
	slices.Sort(skipping)
	want := []string{"TestABranchWithAnInit", "TestABranchWithNoReturn", "TestAConstantTrueInEveryBuild",
		"TestARaceFalseBranch", "TestASkipInTheBranch", "TestAVariablesBranch", "TestNoBranch"}
	if !slices.Equal(skipping, want) {
		test.Errorf("the tests read as skipping under -race are %q, want %q", skipping, want)
	}
	load, loadError := skippingTests(filepath.Join("..", "..", "internal", "go_language", "load"))
	if loadError != nil {
		test.Fatal(loadError)
	}
	for name, skips := range map[string]bool{
		"TestEveryDirectoryReadsAsGoBuildReadsItOnCoheresBuilds": false,
		"TestATakenReadIsGoBuildsOwn":                            true,
		"TestInProcessListingIsGoListsAnswerOnCohere":            true,
	} {
		if slices.Contains(load, name) != skips {
			test.Errorf("load's %s is read as skipping under -race: %t, want %t", name, !skips, skips)
		}
	}
}

// An entry of the -race list that keeps a list runs exactly that list, and the list holds every test of its package
// the guard calls concurrent, by name, file or own body, and two tests for every place the package's own code starts
// goroutines, each at least two goroutines wide there. So a new go statement in a narrowed package, or a kept test
// dropped from its list, reads red here (#q1v0ern).
func TestEveryNarrowedRaceRunKeepsItsPackagesConcurrency(test *testing.T) {
	test.Parallel()
	narrowed := 0
	for _, entry := range raceGated {
		if entry.kept == nil {
			continue
		}
		narrowed++
		for _, refusal := range narrowedRaceRunRefusals(test, entry, filepath.Join("..", "..")) {
			test.Errorf("%s is on the -race list, and %s", entry.directory, refusal)
		}
	}
	if narrowed == 0 {
		test.Fatal("no entry of the -race list keeps a list, so nothing was checked")
	}
}

// The guard reads a package's sites and the tests that start goroutines themselves from the code: a go statement,
// a Go and a ForEach call each make a site, numbered within their function, and a test that starts goroutines through
// helpers is found as one that does so directly, while one that calls package code that does is not.
func TestConcurrencySitesAndBodyConcurrentTestsAreReadFromTheCode(test *testing.T) {
	test.Parallel()
	directory := filepath.Join("testdata", "race_sites")
	sites, sitesError := concurrencySites(directory)
	if sitesError != nil {
		test.Fatal(sitesError)
	}
	if want := []string{"sites.go:fanOut#1", "sites.go:fanOut#2", "sites.go:pool.run#1", "sites.go:besides#1",
		"sites.go:init#1", "sites.go:init#2", "sites.go:set.walk#1", "sites.go:package#1"}; !slices.Equal(sites, want) {
		test.Errorf("the fixture's sites read %v, want %v", sites, want)
	}
	byBody, bodyError := bodyConcurrentTests(directory)
	if bodyError != nil {
		test.Fatal(bodyError)
	}
	if want := []string{"TestDirect", "TestThroughHelpers", "TestThroughAMethod"}; !slices.Equal(byBody, want) {
		test.Errorf("the fixture's tests that start goroutines themselves read %v, want %v", byBody, want)
	}
}

// The guard reads the bounded package's ways to start goroutines, and the needs' ways to skip, by following each
// exported function through the package's own calls: an exported function that starts or skips only through an
// unexported helper is one, the helper itself is not, and one that does neither is not.
func TestStartersAndSkippersAreFollowedThroughTheirPackagesHelpers(test *testing.T) {
	test.Parallel()
	directory := filepath.Join("testdata", "race_starters")
	starters, startersError := goroutineStarters(directory)
	if startersError != nil {
		test.Fatal(startersError)
	}
	if want := []string{"Start"}; !slices.Equal(starters, want) {
		test.Errorf("the fixture's starters read %v, want %v", starters, want)
	}
	found, skippersError := skippers(directory)
	if skippersError != nil {
		test.Fatal(skippersError)
	}
	if want := []string{"Needs"}; !slices.Equal(found, want) {
		test.Errorf("the fixture's skippers read %v, want %v", found, want)
	}
}

// A narrowed entry's list is refused for each way it can fail its package, and a whole list is taken: so dropping a
// claimed test, a site claimed once or one goroutine wide, a claimant that may skip counted as one of the two, a new
// site, a stale one, a concurrent test left out, a run beside the list, an empty list, a claim from no other narrowed
// entry, and a claimant in a test file the gate's -race run doesn't compile each read red, while a test that starts
// goroutines in such a file is never asked for. The fixture's sites include a call of a starter by its bounded name,
// two init functions, a method of a generic type and a package variable's literal, each keyed apart.
func TestANarrowedRaceRunIsRefusedForEachWayItFailsItsPackage(test *testing.T) {
	test.Parallel()
	// Read from the module root, as the guard reads the list, so a claim from check reads check's own package.
	directory := "command/steward/testdata/race_sites"
	claimedTwice := func(site string) raceSite {
		return raceSite{site: site, claims: []raceClaim{{test: "TestFansOut", width: 2},
			{test: "TestDirect", width: 2}}}
	}
	whole := func() *raceKept {
		return &raceKept{
			census: "J-0000000",
			concurrent: []raceKeptTest{
				{test: "TestDirect", reason: "starts a goroutine"},
				{test: "TestThroughHelpers", reason: "starts one through helpers"},
				{test: "TestThroughAMethod", reason: "starts one through a method of the test files"},
			},
			sites: []raceSite{
				{site: "sites.go:fanOut#1", claims: []raceClaim{{test: "TestFansOut", width: 2},
					{test: "TestDirect", width: 3}}},
				{site: "sites.go:fanOut#2", claims: []raceClaim{{test: "TestFansOut", width: 2},
					{test: "TestThroughHelpers", width: 2}}},
				{site: "sites.go:pool.run#1", claims: []raceClaim{{test: "TestRuns", width: 2},
					{test: "TestFansOut", width: 2}}},
				{site: "sites.go:besides#1", claims: []raceClaim{{test: "TestBesides", width: 2},
					{test: "TestFansOut", width: 2}}},
				claimedTwice("sites.go:init#1"),
				claimedTwice("sites.go:init#2"),
				claimedTwice("sites.go:set.walk#1"),
				claimedTwice("sites.go:package#1"),
			},
		}
	}
	// Each site's digest as its code reads now, so the whole list is one its claims were counted at.
	_, digests, digestsError := readConcurrencySites(filepath.Join("..", "..", directory))
	if digestsError != nil {
		test.Fatal(digestsError)
	}
	for name, change := range map[string]struct {
		change  func(entry *raceEntry)
		refusal string
	}{
		"whole": {func(*raceEntry) { /* The whole list, unchanged, which nothing refuses. */ }, ""},
		"a site whose code is not what its claims were counted at": {func(entry *raceEntry) {
			entry.kept.sites[1].digest = "00000000"
		}, "its code at sites.go:fanOut#2 is not the code its claims were counted at"},
		"a claimed test dropped": {func(entry *raceEntry) {
			entry.kept.sites[2].claims = entry.kept.sites[2].claims[:1]
		}, "sites.go:pool.run#1 has 1 kept tests"},
		"a claim one goroutine wide": {func(entry *raceEntry) { entry.kept.sites[0].claims[0].width = 1 },
			"can't race"},
		"a claimant that may skip": {func(entry *raceEntry) {
			entry.kept.sites[2].claims[0].test = "TestSkips"
		}, "sites.go:pool.run#1 has 1 kept tests at least two goroutines wide that never skip"},
		"a claimant that may skip through a need": {func(entry *raceEntry) {
			entry.kept.sites[2].claims[0].test = "TestOptsIn"
		}, "sites.go:pool.run#1 has 1 kept tests at least two goroutines wide that never skip"},
		"a claim from another entry that it doesn't keep": {func(entry *raceEntry) {
			entry.kept.sites[0].claims[0] = raceClaim{test: "TestDirect", width: 2, from: "internal/go_language/check",
				census: "J-0000000"}
		}, "which internal/go_language/check's run doesn't keep"},
		"a claim from the entry's own directory": {func(entry *raceEntry) {
			entry.kept.sites[0].claims[0].from = directory
		}, "names its own entry"},
		"a claim from another entry with no census": {func(entry *raceEntry) {
			entry.kept.sites[0].claims[0] = raceClaim{test: "TestDirect", width: 2, from: "internal/go_language/check"}
		}, "no Loom job's id: a claim from another entry"},
		"a site no test claims": {func(entry *raceEntry) {
			entry.kept.sites = slices.Delete(entry.kept.sites, 3, 4)
		}, "starts goroutines at sites.go:besides#1, which no kept test claims"},
		"a stale site": {func(entry *raceEntry) {
			entry.kept.sites = append(entry.kept.sites, claimedTwice("sites.go:gone#1"))
		}, "no longer holds"},
		"a concurrent test left out": {func(entry *raceEntry) { entry.kept.concurrent = entry.kept.concurrent[:1] },
			"leaves out TestThroughHelpers"},
		"a test the package lacks": {func(entry *raceEntry) {
			entry.kept.sites[0].claims = append(entry.kept.sites[0].claims, raceClaim{test: "TestGone", width: 2})
		}, "doesn't hold"},
		"a census that is no job": {func(entry *raceEntry) { entry.kept.census = "by hand" }, "no Loom job's id"},
		"a claimant only linux compiles": {func(entry *raceEntry) {
			entry.kept.sites[0].claims = append(entry.kept.sites[0].claims, raceClaim{test: "TestOnLinux", width: 2})
		}, "it keeps TestOnLinux, which the package doesn't hold"},
		"a claimant the race tag leaves out": {func(entry *raceEntry) {
			entry.kept.sites[0].claims = append(entry.kept.sites[0].claims, raceClaim{test: "TestNotUnderRace",
				width: 2})
		}, "it keeps TestNotUnderRace, which the package doesn't hold"},
		"a claimant go ignores": {func(entry *raceEntry) {
			entry.kept.sites[0].claims = append(entry.kept.sites[0].claims, raceClaim{test: "TestIgnored", width: 2})
		}, "it keeps TestIgnored, which the package doesn't hold"},
		"a run beside the list": {func(entry *raceEntry) { entry.run = "Direct" }, "names a run beside"},
		"an empty list": {func(entry *raceEntry) { entry.kept = &raceKept{census: "J-0000000"} },
			"keeps no test"},
		"a claim from no other narrowed entry": {func(entry *raceEntry) {
			entry.kept.sites[0].claims[0].from = "internal/edit"
			entry.kept.sites[0].claims[0].census = "J-0000000"
		}, "names internal/edit, which is no other narrowed entry"},
	} {
		entry := raceEntry{directory: directory, kept: whole()}
		for index := range entry.kept.sites {
			entry.kept.sites[index].digest = digests[entry.kept.sites[index].site]
		}
		change.change(&entry)
		refusals := strings.Join(narrowedRaceRunRefusals(test, entry, filepath.Join("..", "..")), "; ")
		if (change.refusal == "") != (refusals == "") || !strings.Contains(refusals, change.refusal) {
			test.Errorf("%s: the list is refused as %q, want %q", name, refusals, change.refusal)
		}
	}
}

// The race guard reads test files under the platform the gate's -race run compiles for, macBoxPlatform, and that is
// the platform of the run only while the integrate job's tests step runs macBoxScript, through gateScript and its
// builder gateScriptOf, which its build step shares, and that script pins macBoxToolchainDigest, whose platform
// macBoxPlatform names (#f3m0x6j). Moving the race run to another script or another toolchain reads red here until
// macBoxPlatform moves with it.
func TestTheRaceGuardsPlatformIsTheGateScriptsToolchain(test *testing.T) {
	test.Parallel()
	if !strings.Contains(macBoxScript, `digest="`+macBoxToolchainDigest+`"`) {
		test.Errorf("macBoxScript pins no toolchain by macBoxToolchainDigest, so macBoxPlatform may not be its " +
			"platform")
	}
	parsed, parseError := parser.ParseFile(token.NewFileSet(), "integrate_job_run.go", nil, parser.SkipObjectResolution)
	if parseError != nil {
		test.Fatal(parseError)
	}
	// declared is integrate_job_run.go's function named name, the integrate job's method when method is set.
	declared := func(name string, method bool) ast.Decl {
		test.Helper()
		index := slices.IndexFunc(parsed.Decls, func(declaration ast.Decl) bool {
			function, isFunction := declaration.(*ast.FuncDecl)
			return isFunction && (function.Recv != nil) == method && function.Name.Name == name
		})
		if index < 0 {
			test.Fatalf("integrate_job_run.go holds no %s function, method %t", name, method)
		}
		return parsed.Decls[index]
	}
	method := func(name string) ast.Decl { return declared(name, true) }
	scriptCalls := 0
	ast.Inspect(method("tests"), func(node ast.Node) bool {
		if call, isCall := node.(*ast.CallExpr); isCall && calleeName(call) == "gateScript" {
			scriptCalls++
		}
		return true
	})
	if scriptCalls != 1 {
		test.Errorf("the integrate job's tests step calls gateScript %d times, want once", scriptCalls)
	}
	builds := 0
	ast.Inspect(method("gateScript"), func(node ast.Node) bool {
		if call, isCall := node.(*ast.CallExpr); isCall && calleeName(call) == "gateScriptOf" {
			builds++
		}
		return true
	})
	if builds != 1 {
		test.Errorf("the integrate job's gateScript calls gateScriptOf %d times, want once", builds)
	}
	scripts := []string{}
	// The tests' script's own builder, which steward whole-tree shares: the script it starts from is the one
	// replacedOnce first reads, every later call reading the function's own `script`.
	ast.Inspect(declared("gateScriptOf", false), func(node ast.Node) bool {
		if call, isCall := node.(*ast.CallExpr); isCall && calleeName(call) == "replacedOnce" && len(call.Args) > 0 {
			script, isIdentifier := call.Args[0].(*ast.Ident)
			switch {
			case !isIdentifier:
				scripts = append(scripts, "an expression")
			case script.Name != "script":
				scripts = append(scripts, script.Name)
			}
		}
		return true
	})
	if !slices.Equal(scripts, []string{"macBoxScript"}) {
		test.Errorf("the integrate job's tests step runs %v, want macBoxScript alone, whose toolchain macBoxPlatform "+
			"names", scripts)
	}
	if operatingSystem, architecture, _ := strings.Cut(macBoxPlatform, "/"); raceGateContext.GOOS != operatingSystem ||
		raceGateContext.GOARCH != architecture {
		test.Errorf("the race guard reads test files as %s/%s, want macBoxPlatform, %s", raceGateContext.GOOS,
			raceGateContext.GOARCH, macBoxPlatform)
	}
}
