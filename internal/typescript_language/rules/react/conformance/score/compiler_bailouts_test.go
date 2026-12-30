package react_conformance_score

// Whether the port reaches upstream's compile-or-bail verdict, function by function, over the corpus.
//
// The per-rule score in this package asks whether a rule reports what a fixture's golden expects. It never
// asks whether a function compiles, and that is the question a rule judging compiled code depends on: a
// finding inside a function upstream gives up on is a finding about code the compiler never touches. So
// this joins two answers for every function upstream considered:
//
//   - upstream's, from babel-plugin-react-compiler 1.0.0 run over each fixture with its pragmas in the
//     harness's `all` mode, vendored in testdata/compiler_verdicts.tsv. The installed plugin, not the
//     goldens, is the truth: the goldens come from an earlier commit of React and disagree with 1.0.0 on
//     25 fixtures.
//   - the port's: a function bails when a react-hooks rule whose validator upstream runs by default
//     reports inside it, or when `FindCompilerBailouts` names a reason.
//
// The count of functions upstream bails on and the port calls compiled is pinned as a ceiling. Each one is
// a function a rule judging compiled code would wrongly judge, so the number may only fall; when it does,
// the pin moves down with it.

import (
	"context"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"testing"

	"github.com/microsoft/TypeScript/tsc/shim/ast"
	"github.com/microsoft/TypeScript/tsc/shim/scanner"
	"github.com/system-inc/cohere/internal/typescript_language/ecmascript/high_level_intermediate_representation"
	"github.com/system-inc/cohere/internal/typescript_language/program"
	"github.com/system-inc/cohere/internal/typescript_language/rule"
	"github.com/system-inc/cohere/internal/typescript_language/rules/react"
	"github.com/system-inc/cohere/internal/typescript_language/rules/react/conformance"
)

// compilerVerdictsPath is upstream's per-function verdicts for the corpus, one function to a line: the
// fixture, the function's first and last lines as Babel counts them from one, the verdict, and then one
// column per bailout. A bailout is its category, followed by `: ` and upstream's reason for the `Todo` and
// `Suppression` categories this test compares by reason. A fixture Babel could not parse has no line.
const compilerVerdictsPath = "testdata/compiler_verdicts.tsv"

// upstreamFixtureVerdict is one fixture's functions in compilerVerdictsPath.
type upstreamFixtureVerdict struct {
	Fixture   string
	Functions []upstreamFunctionVerdict
}

// upstreamFunctionVerdict is one function upstream considered.
type upstreamFunctionVerdict struct {
	StartLine int
	EndLine   int
	// Verdict is `Compiled`, `Bailed`, or `Skipped` for an opt-out directive.
	Verdict  string
	Bailouts []upstreamBailout
}

type upstreamBailout struct {
	Category string
	// Reason is upstream's reason, kept for the `Todo` and `Suppression` categories only.
	Reason string
}

// readCompilerVerdicts reads compilerVerdictsPath, grouped by fixture in file order.
func readCompilerVerdicts(test *testing.T) []upstreamFixtureVerdict {
	test.Helper()
	contents, readError := os.ReadFile(compilerVerdictsPath)
	if readError != nil {
		test.Fatal(readError)
	}
	var verdicts []upstreamFixtureVerdict
	for _, line := range strings.Split(strings.TrimSuffix(string(contents), "\n"), "\n") {
		columns := strings.Split(line, "\t")
		if len(columns) < 4 {
			test.Fatalf("a verdict line has %d columns, want at least 4: %q", len(columns), line)
		}
		startLine, startError := strconv.Atoi(columns[1])
		endLine, endError := strconv.Atoi(columns[2])
		if startError != nil || endError != nil {
			test.Fatalf("a verdict line has no line numbers: %q", line)
		}
		function := upstreamFunctionVerdict{StartLine: startLine, EndLine: endLine, Verdict: columns[3]}
		for _, column := range columns[4:] {
			category, reason, _ := strings.Cut(column, ": ")
			function.Bailouts = append(function.Bailouts, upstreamBailout{Category: category, Reason: reason})
		}
		if len(verdicts) == 0 || verdicts[len(verdicts)-1].Fixture != columns[0] {
			verdicts = append(verdicts, upstreamFixtureVerdict{Fixture: columns[0]})
		}
		verdicts[len(verdicts)-1].Functions = append(verdicts[len(verdicts)-1].Functions, function)
	}
	return verdicts
}

// defaultOnRules are the react-hooks rules whose validators upstream runs with the options Next passes,
// so a finding from one is a bailout. The rest are validators the build leaves off, whose findings
// would count bailouts the build never has.
var defaultOnRules = []rule.Bound{
	unconfigured(react.RulesOfHooks),
	unconfigured(react.Refs),
	unconfigured(react.SetStateInRender),
	unconfigured(react.PreserveManualMemoization),
	unconfigured(react.Immutability),
	unconfigured(react.Globals),
	unconfigured(react.UnsupportedSyntax),
	unconfigured(react.UseMemo),
	unconfigured(react.IncompatibleLibrary),
	unconfigured(react.Gating),
	unconfigured(react.Configuration),
}

// The pins. upstreamBailsPortCompiles is the ceiling, and its partition by upstream's category is pinned
// beside it so a fall in one category cannot hide a rise in another. A function upstream bails on for
// two categories counts once in the total and once under each.
const (
	upstreamBailsPortCompiles = 108
	upstreamCompilesPortBails = 3
)

var upstreamBailsPortCompilesByCategory = map[string]int{
	"Immutability":             36,
	"Hooks":                    14,
	"RenderSetState":           12,
	"Globals":                  11,
	"Invariant":                8,
	"Refs":                     7,
	"PreserveManualMemo":       6,
	"CapitalizedCalls":         3,
	"Todo":                     4,
	"Purity":                   2,
	"Suppression":              1,
	"Syntax":                   1,
	"UnsupportedSyntax":        1,
	"EffectDerivationsOfState": 1,
	"PipelineError":            1,
}

// compilerBailoutControls names, for each kind of bailout the walk finds, an upstream fixture where
// upstream gives that reason, and the reason. Each is checked against the same function here.
var compilerBailoutControls = map[string]string{
	"error._todo.computed-lval-in-destructure.js": "(BuildHIR::lowerAssignment) Handle computed properties in ObjectPattern",
	"error.default-param-accesses-local.js": "(BuildHIR::node.lowerReorderableExpression) Expression type " +
		"`ArrowFunctionExpression` cannot be safely reordered",
	"error.todo-hoist-function-decls.js":                       "Support functions with unreachable code that may contain hoisted declarations",
	"error.mutate-global-increment-op-invalid-react.js":        "(BuildHIR::lowerExpression) Support UpdateExpression where argument is a global",
	"error.todo-for-await-loops.js":                            "(BuildHIR::lowerStatement) Handle for-await loops",
	"error.todo-for-in-loop-with-context-variable-iterator.js": "Support non-trivial for..in inits",
	"error.todo-for-of-loop-with-context-variable-iterator.js": "Support non-trivial for..of inits",
	"error.todo-handle-update-context-identifiers.js":          "(BuildHIR::lowerExpression) Handle UpdateExpression to variables captured within lambdas.",
	"error.todo-hir_unsupported_node_format.js":                "(BuildHIR::lowerExpression) Handle Import expressions",
	"error.todo-hoisting-simple-var-declaration.js":            "(BuildHIR::lowerStatement) Handle var kinds in VariableDeclaration",
	"error.todo-invalid-jsx-in-try-with-finally.js":            "(BuildHIR::lowerStatement) Handle TryStatement without a catch clause",
	"error.todo-new-target-meta-property.js":                   "(BuildHIR::lowerExpression) Handle MetaProperty expressions other than import.meta",
	"error.todo-object-expression-get-syntax.js":               "(BuildHIR::lowerExpression) Handle get functions in ObjectExpression",
	"error.todo-object-expression-set-syntax.js":               "(BuildHIR::lowerExpression) Handle set functions in ObjectExpression",
	"error.todo-rust-as-expression-assignment-target.tsx":      "[FindContextIdentifiers] Cannot handle Object destructuring assignment target TSAsExpression",
	"error.todo.try-catch-with-throw.js":                       "(BuildHIR::lowerStatement) Support ThrowStatement inside of try/catch",
	"fbt/error.todo-fbt-as-local.js":                           "Support local variables named `fbt`",
	"fbt/error.todo-multiple-fbt-plural.tsx":                   "Support duplicate fbt tags",
	"error.sketchy-code-rules-of-hooks.js": "React Compiler has skipped optimizing this component " +
		"because one or more React ESLint rules were disabled",
	"error.bailout-on-flow-suppression.js": "React Compiler has skipped optimizing this component " +
		"because one or more React rule violations were reported by Flow",
}

// functionJoin is what the two sides say about one function.
type functionJoin struct {
	fixture  string
	upstream upstreamFunctionVerdict
	// ruleBails is whether a default-on rule reported inside the function.
	ruleBails bool
	bailouts  []high_level_intermediate_representation.CompilerBailout
}

func TestCompilerBailoutCeiling(test *testing.T) {
	test.Parallel()
	if testing.Short() {
		test.Skip("builds a TypeScript program per fixture")
	}
	joins := joinCompilerVerdicts(test)

	missed := 0
	missedByCategory := map[string]int{}
	falseBailouts := 0
	rulesOnlyMissed := 0
	rulesOnlyMissedTodo := 0
	var walkOnlyFalse []string
	var reasonDisagreements []string
	for _, join := range joins {
		walkBails := len(join.bailouts) > 0
		portBails := join.ruleBails || walkBails
		upstreamBails := join.upstream.Verdict == "Bailed"
		categories := map[string]bool{}
		upstreamReasons := map[string]bool{}
		for _, bailout := range join.upstream.Bailouts {
			categories[bailout.Category] = true
			upstreamReasons[bailout.Reason] = true
		}
		if upstreamBails && !join.ruleBails {
			rulesOnlyMissed++
			if categories["Todo"] {
				rulesOnlyMissedTodo++
			}
			if walkBails && !categories["Todo"] && !categories["Suppression"] {
				test.Logf("caught for upstream's %s by the walk's own reason, %s: %s",
					join.upstream.Bailouts[0].Category, join.fixture, join.bailouts[0].Reason)
			}
		}
		switch {
		case upstreamBails && !portBails:
			missed++
			for category := range categories {
				missedByCategory[category]++
			}
			if categories["Todo"] || categories["Suppression"] {
				test.Logf("missed %s: %s", join.fixture, join.upstream.Bailouts[0].Reason)
			}
		case !upstreamBails && portBails:
			falseBailouts++
			if walkBails {
				walkOnlyFalse = append(walkOnlyFalse, join.fixture+": "+join.bailouts[0].Reason)
			}
		}
		// Where both give up, the walk's reason should be one upstream gives, unless upstream gave up for
		// a validator's reason first, which the walk does not model.
		if upstreamBails && walkBails && (categories["Todo"] || categories["Suppression"]) {
			agrees := false
			for _, bailout := range join.bailouts {
				if upstreamReasons[bailout.Reason] {
					agrees = true
				}
			}
			if !agrees {
				reasonDisagreements = append(reasonDisagreements, join.fixture+": "+join.bailouts[0].Reason)
			}
		}
	}

	test.Logf("upstream bails, port compiles: %d (rules alone: %d, of them Todo %d); by category %v",
		missed, rulesOnlyMissed, rulesOnlyMissedTodo, missedByCategory)
	test.Logf("upstream compiles, port bails: %d", falseBailouts)
	if missed > upstreamBailsPortCompiles {
		test.Errorf("upstream bails and the port compiles %d functions, above the ceiling of %d",
			missed, upstreamBailsPortCompiles)
	}
	if missed < upstreamBailsPortCompiles {
		test.Errorf("upstream bails and the port compiles %d functions, below the ceiling of %d: lower the pin",
			missed, upstreamBailsPortCompiles)
	}
	for category := range mergedKeys(missedByCategory, upstreamBailsPortCompilesByCategory) {
		if missedByCategory[category] != upstreamBailsPortCompilesByCategory[category] {
			test.Errorf("category %s: %d missed, pinned %d", category, missedByCategory[category],
				upstreamBailsPortCompilesByCategory[category])
		}
	}
	if falseBailouts != upstreamCompilesPortBails {
		test.Errorf("upstream compiles and the port bails on %d functions, pinned %d",
			falseBailouts, upstreamCompilesPortBails)
	}
	for _, line := range walkOnlyFalse {
		test.Errorf("the walk names a bailout upstream does not have: %s", line)
	}
	for _, line := range reasonDisagreements {
		test.Errorf("the walk and upstream both bail, for different reasons: %s", line)
	}

	for fixture, reason := range compilerBailoutControls {
		found := false
		for _, join := range joins {
			if join.fixture != fixture {
				continue
			}
			for _, bailout := range join.bailouts {
				if bailout.Reason == reason {
					found = true
				}
			}
		}
		if !found {
			test.Errorf("control %s: the walk does not give upstream's reason %q", fixture, reason)
		}
	}
}

// joinCompilerVerdicts builds each fixture and pairs every function upstream considered with the port's
// answer for it.
func joinCompilerVerdicts(test *testing.T) []functionJoin {
	test.Helper()
	verdicts := readCompilerVerdicts(test)
	fixtures, loadError := react_conformance.Load(fixtureRoot)
	if loadError != nil {
		test.Fatal(loadError)
	}
	byName := map[string]react_conformance.Fixture{}
	for _, fixture := range fixtures {
		byName[fixture.Name] = fixture
	}

	var joins []functionJoin
	for _, verdict := range verdicts {
		fixture, found := byName[verdict.Fixture]
		if !found {
			test.Errorf("the verdicts name %s, which the corpus does not hold", verdict.Fixture)
			continue
		}
		joins = append(joins, joinFixture(test, fixture, verdict)...)
	}
	if len(joins) < 300 {
		test.Fatalf("joined %d functions, too few for the corpus to have been read", len(joins))
	}
	return joins
}

// buildFixture builds one fixture as `Analyze` does: its program and its file, or nil after reporting why not.
func buildFixture(test *testing.T, fixture react_conformance.Fixture) (*program.Graph, *ast.SourceFile) {
	test.Helper()
	directory := test.TempDir()
	path := filepath.Join(directory, filepath.Base(fixture.Name))
	if writeError := os.WriteFile(path, []byte(fixture.Source), 0o644); writeError != nil {
		test.Fatal(writeError)
	}
	configurationPath := filepath.Join(directory, "tsconfig.json")
	if writeError := os.WriteFile(configurationPath, []byte(tsConfigurationText), 0o644); writeError != nil {
		test.Fatal(writeError)
	}
	graph, buildError := program.Build(program.Options{
		ConfigurationFileName: configurationPath,
		CurrentDirectory:      directory,
		SingleThreaded:        true,
	})
	if buildError != nil {
		test.Errorf("%s does not build: %v", fixture.Name, buildError)
		return nil, nil
	}
	for _, candidate := range graph.ProjectFiles() {
		if filepath.ToSlash(candidate.FileName().AsString()) == filepath.ToSlash(path) {
			return graph, candidate
		}
	}
	test.Errorf("%s is not in its program", fixture.Name)
	return nil, nil
}

// joinFixture builds one fixture and answers for each function upstream considered.
func joinFixture(test *testing.T, fixture react_conformance.Fixture, verdict upstreamFixtureVerdict) []functionJoin {
	test.Helper()
	graph, sourceFile := buildFixture(test, fixture)
	if sourceFile == nil {
		return nil
	}
	fileChecker, release := graph.CheckerForFile(context.Background(), sourceFile)
	defer release()

	var findingLines []int
	for _, subject := range defaultOnRules {
		ruleContext := rule.Context{
			SourceFile:  sourceFile,
			Program:     rule.ViewProgram(graph.Program, sourceFile, subject.Traits),
			TypeChecker: fileChecker,
			FileCache:   rule.NewFileCache(),
			Report: func(diagnostic rule.Diagnostic) {
				line, _ := lineAndCharacterOfPosition(sourceFile, diagnostic.Range.Pos())
				findingLines = append(findingLines, line+1)
			},
		}
		if listeners := subject.Run(ruleContext); listeners != nil {
			walk(sourceFile.AsNode(), listeners)
		}
	}

	walkContext := rule.Context{SourceFile: sourceFile, TypeChecker: fileChecker, FileCache: rule.NewFileCache()}
	var joins []functionJoin
	for _, function := range verdict.Functions {
		if function.Verdict == "Skipped" {
			continue
		}
		node := functionAt(sourceFile, function)
		if node == nil {
			test.Errorf("%s: no function on lines %d to %d", fixture.Name, function.StartLine, function.EndLine)
			continue
		}
		ruleBails := slices.ContainsFunc(findingLines, func(line int) bool {
			return function.StartLine <= line && line <= function.EndLine
		})
		joins = append(joins, functionJoin{
			fixture:   fixture.Name,
			upstream:  function,
			ruleBails: ruleBails,
			bailouts:  high_level_intermediate_representation.CompilerBailoutsFor(walkContext, node),
		})
	}
	return joins
}

// functionAt finds the outermost function whose first token and end sit on upstream's lines.
//
// Lines rather than offsets, because Babel counts in UTF-16 units and the checker in bytes. A
// FunctionDeclaration under `export` starts at the `export` keyword here and at `function` in Babel,
// which is the same line.
func functionAt(sourceFile *ast.SourceFile, function upstreamFunctionVerdict) *ast.Node {
	var found *ast.Node
	var visit func(node *ast.Node)
	visit = func(node *ast.Node) {
		if found != nil {
			return
		}
		if ast.IsFunctionLike(node) && node.Body() != nil {
			firstToken := scanner.GetTokenPosOfNode(node, sourceFile, false)
			startLine, _ := scanner.GetECMALineAndByteOffsetOfPosition(sourceFile, firstToken)
			endLine, _ := scanner.GetECMALineAndByteOffsetOfPosition(sourceFile, node.End())
			if startLine+1 == function.StartLine && endLine+1 == function.EndLine {
				found = node
				return
			}
		}
		node.ForEachChild(func(child *ast.Node) bool {
			visit(child)
			return found != nil
		})
	}
	visit(sourceFile.AsNode())
	return found
}

// mergedKeys is the union of two maps' keys, sorted.
func mergedKeys(first map[string]int, second map[string]int) map[string]bool {
	keys := map[string]bool{}
	for key := range first {
		keys[key] = true
	}
	for key := range second {
		keys[key] = true
	}
	return keys
}
