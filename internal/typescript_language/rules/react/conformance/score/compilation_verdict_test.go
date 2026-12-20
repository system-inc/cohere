package react_conformance_score

// hir.Compilation's verdict against upstream's, function by function, over the corpus.
//
// compiler_bailouts_test.go joins upstream's verdicts to the union of the walk and the default-on rules. This
// joins them to the verdict a rule reads, hir.CompilationOfRoot, which composes the same inputs in upstream's
// order and says where it can't tell. Upstream compiled each fixture in its harness's `all` mode, which compiles
// every function it considered, so each is asked about as a root, past the infer gate.
//
// Each count is pinned exactly. Upstream bailing where the verdict says compiled is the ceiling: each is a
// function a rule judging compiled code would wrongly judge, so it may only fall, and its partition by upstream's
// category is pinned beside it so a fall in one cannot hide a rise in another. The undecided counts are pinned
// too: one moving up is a verdict the port gave up on that it used to give.

import (
	"context"
	"slices"
	"testing"

	hir "github.com/system-inc/cohere/internal/typescript_language/ecmascript/high_level_intermediate_representation"
	"github.com/system-inc/cohere/internal/typescript_language/rule"
	"github.com/system-inc/cohere/internal/typescript_language/rules/react/conformance"
)

// The pins, each a count of functions upstream considered. A function upstream bails on for two categories
// counts once in a total and once under each.
//
// The ceiling is compiler_bailouts_test.go's 108 and one more, the Gating fixture: its pragma turns on
// `dynamicGating`, which Next never passes, so the verdict composes no gating validator. The rest are the
// validators' own misses, which no order of composing them can recover. The 12 bailed for another category are
// the same kind: a validator of the port's reporting where upstream's stayed quiet and a later one failed
// (Immutability where upstream says Refs, 4), or one staying quiet where upstream's failed first (Hooks where
// upstream says UseMemo, 3). The rows in rules/react pin the order itself.
//
// Ten of the Hooks bailouts went from compiled to undecided when the verdict began reading a hook read as a value
// as a reason it can't tell (hooksReadAsValues, #7c2y6ad): the ceiling fell from 109 to 99, and no function
// upstream compiles became undecided. Two of the Todo bailouts went the same way when it began reading a function
// read before its declaration as one (hoistedFunctionReads): the ceiling fell to 97, again with none upstream
// compiles moving.
const (
	verdictCompiledUpstreamBails    = 97
	verdictUndecidedUpstreamBails   = 12
	verdictBailedUpstreamCompiles   = 3
	verdictUndecidedUpstreamCompile = 0
	verdictBailedForAnotherCategory = 12
)

var verdictCompiledUpstreamBailsByCategory = map[string]int{
	"Immutability":             36,
	"Hooks":                    4,
	"RenderSetState":           12,
	"Globals":                  11,
	"Invariant":                8,
	"Refs":                     7,
	"PreserveManualMemo":       6,
	"CapitalizedCalls":         3,
	"Todo":                     2,
	"Purity":                   2,
	"Gating":                   1,
	"Suppression":              1,
	"Syntax":                   1,
	"UnsupportedSyntax":        1,
	"EffectDerivationsOfState": 1,
	"PipelineError":            1,
}

// compilationVerdictHarness is the rule the verdict is asked under, declaring the reads hir.Compilation makes.
var compilationVerdictHarness = rule.Traits{
	Name:         "compilation-verdict-ceiling",
	ProgramReads: rule.ReadsCompilerOptions | rule.ReadsModuleResolution | rule.ReadsOtherFiles,
}

func TestCompilationVerdictCeiling(test *testing.T) {
	test.Parallel()
	if testing.Short() {
		test.Skip("builds a TypeScript program per fixture")
	}
	fixtures := loadFixturesByName(test)

	compiledUpstreamBails := 0
	compiledUpstreamBailsByCategory := map[string]int{}
	undecidedUpstreamBails := 0
	bailedUpstreamCompiles := 0
	undecidedUpstreamCompiles := 0
	bailedForAnotherCategory := 0
	joined := 0
	for _, verdict := range readCompilerVerdicts(test) {
		fixture, found := fixtures[verdict.Fixture]
		if !found {
			test.Errorf("the verdicts name %s, which the corpus does not hold", verdict.Fixture)
			continue
		}
		graph, sourceFile := buildFixture(test, fixture)
		if sourceFile == nil {
			continue
		}
		fileChecker, release := graph.CheckerForFile(context.Background(), sourceFile)
		ruleContext := rule.Context{
			SourceFile:  sourceFile,
			Program:     rule.ViewProgram(graph.Program, sourceFile, compilationVerdictHarness),
			TypeChecker: fileChecker,
			FileCache:   rule.NewFileCache(),
		}
		for _, function := range verdict.Functions {
			if function.Verdict == "Skipped" {
				continue
			}
			node := functionAt(sourceFile, function)
			if node == nil {
				test.Errorf("%s: no function on lines %d to %d", fixture.Name, function.StartLine, function.EndLine)
				continue
			}
			joined++
			port := hir.CompilationOfRoot(ruleContext, ruleContext.Program, node)
			upstreamBails := function.Verdict == "Bailed"
			categories := []string{}
			for _, bailout := range function.Bailouts {
				if !slices.Contains(categories, bailout.Category) {
					categories = append(categories, bailout.Category)
				}
			}
			switch {
			case upstreamBails && port.State == hir.CompilationCompiled:
				compiledUpstreamBails++
				for _, category := range categories {
					compiledUpstreamBailsByCategory[category]++
				}
				test.Logf("compiled where upstream bails for %v: %s:%d", categories, fixture.Name, function.StartLine)
			case upstreamBails && port.State == hir.CompilationUndecided:
				undecidedUpstreamBails++
			case upstreamBails && port.State == hir.CompilationBailed:
				if category := port.Reasons[0].Category.String(); !slices.Contains(categories, category) &&
					!(category == "OptOut" && slices.Contains(categories, "Todo")) {
					bailedForAnotherCategory++
					test.Logf("bailed for %s where upstream bails for %v: %s:%d", category, categories,
						fixture.Name, function.StartLine)
				}
			case !upstreamBails && port.State == hir.CompilationBailed:
				bailedUpstreamCompiles++
				test.Logf("bailed for %s where upstream compiles: %s:%d: %s", port.Reasons[0].Category,
					fixture.Name, function.StartLine, port.Reasons[0].Reason)
			case !upstreamBails && port.State == hir.CompilationUndecided:
				undecidedUpstreamCompiles++
				test.Logf("undecided where upstream compiles: %s:%d: %s", fixture.Name, function.StartLine,
					port.Reasons[0].Reason)
			case port.State == hir.CompilationNotConsidered:
				test.Errorf("%s:%d: a root read as not considered: %+v", fixture.Name, function.StartLine,
					port.Reasons)
			}
		}
		release()
	}
	if joined < 300 {
		test.Fatalf("joined %d functions, too few for the corpus to have been read", joined)
	}

	test.Logf("over %d functions: compiled where upstream bails %d %v; undecided where upstream bails %d; bailed "+
		"where upstream compiles %d; undecided where upstream compiles %d; bailed for another category %d", joined,
		compiledUpstreamBails, compiledUpstreamBailsByCategory, undecidedUpstreamBails, bailedUpstreamCompiles,
		undecidedUpstreamCompiles, bailedForAnotherCategory)
	for _, pin := range []struct {
		name   string
		got    int
		pinned int
	}{
		{"compiled where upstream bails, the ceiling", compiledUpstreamBails, verdictCompiledUpstreamBails},
		{"undecided where upstream bails", undecidedUpstreamBails, verdictUndecidedUpstreamBails},
		{"bailed where upstream compiles", bailedUpstreamCompiles, verdictBailedUpstreamCompiles},
		{"undecided where upstream compiles", undecidedUpstreamCompiles, verdictUndecidedUpstreamCompile},
		{"bailed for a category upstream doesn't give", bailedForAnotherCategory, verdictBailedForAnotherCategory},
	} {
		if pin.got != pin.pinned {
			test.Errorf("%s: %d, pinned %d", pin.name, pin.got, pin.pinned)
		}
	}
	for category := range mergedKeys(compiledUpstreamBailsByCategory, verdictCompiledUpstreamBailsByCategory) {
		if compiledUpstreamBailsByCategory[category] != verdictCompiledUpstreamBailsByCategory[category] {
			test.Errorf("compiled where upstream bails for %s: %d, pinned %d", category,
				compiledUpstreamBailsByCategory[category], verdictCompiledUpstreamBailsByCategory[category])
		}
	}
}

// loadFixturesByName is the corpus, keyed by each fixture's name as the verdicts file writes it.
func loadFixturesByName(test *testing.T) map[string]react_conformance.Fixture {
	test.Helper()
	fixtures, loadError := react_conformance.Load(fixtureRoot)
	if loadError != nil {
		test.Fatal(loadError)
	}
	byName := map[string]react_conformance.Fixture{}
	for _, fixture := range fixtures {
		byName[fixture.Name] = fixture
	}
	return byName
}
