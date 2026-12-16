package staticcheck_code_test

import (
	"fmt"
	"go/ast"
	"go/parser"
	"go/token"
	"go/types"
	"os"
	"path/filepath"
	"reflect"
	"runtime"
	"testing"

	"golang.org/x/tools/go/analysis"
	"honnef.co/go/tools/analysis/facts/generated"
	"honnef.co/go/tools/analysis/facts/tokenfile"

	"github.com/system-inc/cohere/internal/go_language/check/analysistest"
	"github.com/system-inc/cohere/internal/go_language/check/checker"
	"github.com/system-inc/cohere/internal/go_language/load"
	"github.com/system-inc/cohere/internal/go_language/rule"
	"github.com/system-inc/cohere/internal/go_language/rules/staticcheck_report"
)

// comparisonMismatchesShown is how many mismatches a failing comparison prints, the rest counted, since a broken
// helper answers thousands of nodes alike.
const comparisonMismatchesShown = 25

// question is one question asked of both sides, and what each answered, spelled to compare.
type question struct {
	// name is the helper asked, and what it was asked about, such as "IsCallTo fmt.Println".
	name     string
	position token.Position
	// label is the shape the question met, which the test requires the fixture to hold.
	label    string
	upstream string
	port     string
}

// fixtureLoad is one load of a fixture: the directory it is loaded from, its patterns and its environment, or, when
// handChecked, the directory of the one package it parses and type-checks itself, under the path its one pattern names.
type fixtureLoad struct {
	directory   string
	patterns    []string
	environment []string
	handChecked bool
}

// helperComparer asks both sides its questions of the nodes of one pass's package.
type helperComparer func(pass *analysis.Pass, context *rule.Context) []question

// pathFixture is the load of a fixture package under testdata/src in `GOPATH` mode, a package in no module, whose
// files are of the go command's own language version unless a `//go:build` line names another.
func pathFixture(name string) fixtureLoad {
	directory := analysistest.TestData()
	return fixtureLoad{
		directory:   directory,
		patterns:    []string{name},
		environment: []string{"GOPATH=" + directory, "GO111MODULE=off", "GOWORK=off"},
	}
}

// moduleFixture is the load of a fixture module under testdata/src in module mode with nothing fetched, so its go
// line gives its files a language version.
func moduleFixture(name string) fixtureLoad {
	return fixtureLoad{
		directory:   filepath.Join(analysistest.TestData(), "src", name),
		patterns:    []string{"./..."},
		environment: []string{"GO111MODULE=on", "GOPROXY=off", "GOWORK=off"},
	}
}

// handCheckedFixture is the fixture package under testdata/src named name, parsed and type-checked by the test itself
// through go/types with no GoVersion, as no loader of ours checks a package, so a file with no `//go:build` line naming
// a version is of none, the version a type checker records where it is told nothing.
func handCheckedFixture(name string) fixtureLoad {
	return fixtureLoad{
		directory:   filepath.Join(analysistest.TestData(), "src", name),
		patterns:    []string{name},
		handChecked: true,
	}
}

// kindOf is the name of node's type in go/ast, such as "CallExpr", which labels the shape a question met.
func kindOf(node ast.Node) string {
	return reflect.TypeOf(node).Elem().Name()
}

// ask asks one question of both sides, at position, of the shape label names.
func ask[Answer any](name string, position token.Position, label string, upstream, port func() Answer) question {
	return question{name, position, label, answerOf(upstream), answerOf(port)}
}

// answerOf is what asking did, spelled to compare: its answer, or what it panicked with, since a helper that panics
// where staticcheck's does is answering alike.
func answerOf[Answer any](asking func() Answer) (answer string) {
	defer func() {
		if recovered := recover(); recovered != nil {
			answer = fmt.Sprintf("a panic, %v", recovered)
		}
	}()
	return fmt.Sprintf("%#v", asking())
}

// compareHelper asks compare's questions of every package of each load inside a real analysis pass, so staticcheck's
// helper reads the pass it was written for and the port the context built from it, or, for a hand-checked load, inside
// a pass built over the test's own type check (see handCheckedQuestions), and fails on each question the two answer
// differently and on a run that asked nothing. It returns how often each label was met, for the test to require.
func compareHelper(test *testing.T, name string, loads []fixtureLoad, compare helperComparer) map[string]int {
	test.Helper()
	// The analyzer requires the generated pass, which PassContext reads, and the tokenfile pass, which staticcheck's
	// code.File reads for a node's language version.
	analyzer := &analysis.Analyzer{
		Name:     name,
		Doc:      "asks staticcheck's helper and the port the same questions, and records both answers",
		Requires: []*analysis.Analyzer{generated.Analyzer, tokenfile.Analyzer},
		Run: func(pass *analysis.Pass) (any, error) {
			context, contextError := staticcheck_report.PassContext(pass)
			if contextError != nil {
				return nil, contextError
			}
			return compare(pass, context), nil
		},
		ResultType: reflect.TypeFor[[]question](),
	}
	asked := 0
	mismatches := []string{}
	met := map[string]int{}
	record := func(asking question) {
		asked++
		met[asking.label]++
		if asking.upstream != asking.port {
			mismatches = append(mismatches, fmt.Sprintf("%s at %s: staticcheck answered %s, the port %s",
				asking.name, asking.position, asking.upstream, asking.port))
		}
	}
	for _, each := range loads {
		if each.handChecked {
			for _, asking := range handCheckedQuestions(test, analyzer, each, compare) {
				record(asking)
			}
			continue
		}
		loaded, loadError := load.Packages(each.directory, each.patterns, each.environment, nil)
		if loadError != nil {
			test.Fatalf("loading %v from %s: %v", each.patterns, each.directory, loadError)
		}
		for _, loadedPackage := range loaded.Roots {
			if len(loadedPackage.Errors) > 0 {
				test.Fatalf("loading %s: %v", loadedPackage.PkgPath, loadedPackage.Errors)
			}
		}
		graph, analyzeError := checker.Analyze([]*analysis.Analyzer{analyzer}, loaded.Roots, &checker.Options{})
		if analyzeError != nil {
			test.Fatalf("analyzing %v: %v", each.patterns, analyzeError)
		}
		for _, action := range graph.Roots {
			if action.Err != nil {
				test.Fatalf("running %s: %v", action, action.Err)
			}
			questions, isQuestions := action.Result.([]question)
			if !isQuestions {
				test.Fatalf("running %s: its result is %T, where questions were expected", action, action.Result)
			}
			for _, asking := range questions {
				record(asking)
			}
		}
	}
	test.Logf("%d questions asked of each side, %d answered differently", asked, len(mismatches))
	if asked == 0 {
		test.Error("no question was asked, so the comparison proves nothing")
	}
	for _, mismatch := range mismatches[:min(len(mismatches), comparisonMismatchesShown)] {
		test.Error(mismatch)
	}
	if len(mismatches) > comparisonMismatchesShown {
		test.Errorf("and %d more mismatches", len(mismatches)-comparisonMismatchesShown)
	}
	return met
}

// handCheckedQuestions asks compare's questions of fixture's package, parsed and type-checked here through go/types
// with no GoVersion, over a pass built by hand for analyzer: staticcheck's helper reads that pass, and the port the
// context PassContext builds from it, so both read the one types.Info. The pass holds the results of the two analyzers
// analyzer requires as they would come out for this package: tokenfile's map of each file, and generated's of none,
// since no fixture file is generated.
func handCheckedQuestions(
	test *testing.T,
	analyzer *analysis.Analyzer,
	fixture fixtureLoad,
	compare helperComparer,
) []question {
	test.Helper()
	names, globError := filepath.Glob(filepath.Join(fixture.directory, "*.go"))
	if globError != nil || len(names) == 0 {
		test.Fatalf("listing the Go files of %s found %d: %v", fixture.directory, len(names), globError)
	}
	fileSet := token.NewFileSet()
	files := []*ast.File{}
	tokenFiles := map[*token.File]*ast.File{}
	for _, name := range names {
		file, parseError := parser.ParseFile(fileSet, name, nil, parser.ParseComments|parser.SkipObjectResolution)
		if parseError != nil {
			test.Fatalf("parsing %s: %v", name, parseError)
		}
		files = append(files, file)
		tokenFiles[fileSet.File(file.FileStart)] = file
	}
	typeInformation := &types.Info{
		Types:        map[ast.Expr]types.TypeAndValue{},
		Instances:    map[*ast.Ident]types.Instance{},
		Defs:         map[*ast.Ident]types.Object{},
		Uses:         map[*ast.Ident]types.Object{},
		Implicits:    map[ast.Node]types.Object{},
		Selections:   map[*ast.SelectorExpr]*types.Selection{},
		Scopes:       map[ast.Node]*types.Scope{},
		FileVersions: map[*ast.File]string{},
	}
	configuration := types.Config{Sizes: types.SizesFor("gc", runtime.GOARCH)}
	checked, checkError := configuration.Check(fixture.patterns[0], fileSet, files, typeInformation)
	if checkError != nil {
		test.Fatalf("type-checking %s: %v", fixture.directory, checkError)
	}
	pass := &analysis.Pass{
		Analyzer:   analyzer,
		Fset:       fileSet,
		Files:      files,
		Pkg:        checked,
		TypesInfo:  typeInformation,
		TypesSizes: configuration.Sizes,
		ReadFile:   os.ReadFile,
		ResultOf: map[*analysis.Analyzer]any{
			generated.Analyzer: map[string]generated.Generator{},
			tokenfile.Analyzer: tokenFiles,
		},
		Report: func(diagnostic analysis.Diagnostic) {
			test.Errorf("the comparison reported %q, where it only asks", diagnostic.Message)
		},
	}
	context, contextError := staticcheck_report.PassContext(pass)
	if contextError != nil {
		test.Fatalf("building the port's context over %s: %v", fixture.directory, contextError)
	}
	return compare(pass, context)
}

// requireMet fails for each label the fixture never met, logging how often it met each, so a fixture that stops
// holding a shape cannot pass by asking nothing of it.
func requireMet(test *testing.T, met map[string]int, labels []string) {
	test.Helper()
	for _, label := range labels {
		test.Logf("%s: %d", label, met[label])
		if met[label] == 0 {
			test.Errorf("the fixture never met %s, so the comparison proves nothing of it", label)
		}
	}
}
