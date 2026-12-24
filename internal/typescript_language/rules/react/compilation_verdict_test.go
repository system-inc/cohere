package react

// Rows for hir.Compilation: one per verdict and reason, each read through a real next.config by a rule that
// declares the reads the verdict makes.
//
// Every row with a component in it was run through babel-plugin-react-compiler 1.0.0 with the options Next hands
// it (infer mode, panicThreshold none) before its answer was pinned. `upstream` says what 1.0.0 logs for the
// function where the verdict names something else, which each such row's comment explains.

import (
	"slices"
	"strings"
	"testing"

	"github.com/microsoft/TypeScript/tsc/shim/ast"
	hir "github.com/system-inc/cohere/internal/typescript_language/ecmascript/high_level_intermediate_representation"
	"github.com/system-inc/cohere/internal/typescript_language/rule"
	"github.com/system-inc/cohere/internal/typescript_language/rule_testing"
)

// compilerOn is a next.config turning the compiler on as Structure's NextConfiguration does, `reactCompiler: true`.
const compilerOn = "export default { reactCompiler: true };\n"

// noConfiguration is a row's configuration when the project has no next.config at all, as a server has none.
const noConfiguration = "-"

// compilationRowFile is where each row's component lives.
const compilationRowFile = "app/Row.tsx"

// compilationRow is one function and the verdict on it.
type compilationRow struct {
	name string
	// configuration is next.config.ts's text: compilerOn when empty, none at all for noConfiguration.
	configuration string
	source        string
	// function names the function asked about; empty asks about the first function in the file.
	function string
	state    hir.CompilationState
	// root names the function the verdict holds as the compilation root, when it is not the one asked about.
	root string
	// categories are the reasons' categories, in order.
	categories []string
	// reason is text the first reason holds.
	reason string
}

var compilationRows = []compilationRow{
	// The configuration and the mode.
	{
		name:          "off when the project has no next.config",
		configuration: noConfiguration,
		source:        "export function Meter(props) {\n  return <p>{props.label}</p>;\n}\n",
		state:         hir.CompilationNotConsidered,
		categories:    []string{"Unknown"},
		reason:        "the project has no next.config",
	},
	{
		name:          "off when next.config turns it off",
		configuration: "export default { reactCompiler: false };\n",
		source:        "export function Meter(props) {\n  return <p>{props.label}</p>;\n}\n",
		state:         hir.CompilationNotConsidered,
		categories:    []string{"Unknown"},
		reason:        "reactCompiler is false",
	},
	{
		name:          "off for a file importing server-only",
		configuration: compilerOn,
		source:        "import 'server-only';\nexport function Meter(props) {\n  return <p>{props.label}</p>;\n}\n",
		state:         hir.CompilationNotConsidered,
		categories:    []string{"Unknown"},
		reason:        "server-only",
	},
	{
		name:          "undecided configuration",
		configuration: "declare const flag: boolean;\nexport default { reactCompiler: flag };\n",
		source:        "export function Meter(props) {\n  return <p>{props.label}</p>;\n}\n",
		state:         hir.CompilationUndecided,
		categories:    []string{"Unmodelled"},
		reason:        "the React Compiler configuration can't be settled",
	},
	{
		name:          "annotation mode",
		configuration: "export default { reactCompiler: { compilationMode: 'annotation' } };\n",
		source:        "export function Meter(props) {\n  return <p>{props.label}</p>;\n}\n",
		state:         hir.CompilationUndecided,
		categories:    []string{"Unmodelled"},
		reason:        "compilationMode `annotation`",
	},
	{
		name:          "all mode",
		configuration: "export default { reactCompiler: { compilationMode: 'all' } };\n",
		source:        "export function Meter(props) {\n  return <p>{props.label}</p>;\n}\n",
		state:         hir.CompilationUndecided,
		categories:    []string{"Unmodelled"},
		reason:        "compilationMode `all`",
	},
	{
		name:          "a panic threshold",
		configuration: "export default { reactCompiler: { panicThreshold: 'critical_errors' } };\n",
		source:        "export function Meter(props) {\n  return <p>{props.label}</p>;\n}\n",
		state:         hir.CompilationUndecided,
		categories:    []string{"Unmodelled"},
		reason:        "panicThreshold `critical_errors`",
	},

	// The infer gate.
	{
		name:   "compiled",
		source: "import { useState } from 'react';\nexport function Basket(props) {\n  const [count] = useState(0);\n  return <ul>{count + props.items.length}</ul>;\n}\n",
		state:  hir.CompilationCompiled,
	},
	{
		name: "a nested function asks for its component",
		source: `import { useState } from 'react';
export function Basket(props) {
  const [count, setCount] = useState(0);
  const add = () => setCount(count + 1);
  return <button onClick={add}>{count + props.items.length}</button>;
}
`,
		function: "add",
		state:    hir.CompilationCompiled,
		root:     "Basket",
	},
	{
		name:       "a function infer mode doesn't compile",
		source:     "export function scale(value: number) {\n  return value * 2;\n}\n",
		state:      hir.CompilationNotConsidered,
		categories: []string{"Unknown"},
		reason:     "infer mode compiles no component or hook",
	},
	{
		// Upstream compiles the callback, as a component; the shared gate doesn't reach it.
		name:       "a memo callback",
		source:     "import { memo } from 'react';\nexport const Card = memo((props) => {\n  return <div>{props.label}</div>;\n});\n",
		state:      hir.CompilationUndecided,
		categories: []string{"Unmodelled"},
		reason:     "a callback handed to `memo` or `forwardRef`",
	},
	{
		name:       "a forwardRef callback",
		source:     "import { forwardRef } from 'react';\nexport const Field = forwardRef((props, ref) => {\n  return <input ref={ref} value={props.value} />;\n});\n",
		state:      hir.CompilationUndecided,
		categories: []string{"Unmodelled"},
		reason:     "a callback handed to `memo` or `forwardRef`",
	},

	// The bailouts the walk finds.
	{
		name:       "a directive",
		source:     "export function Basket(props) {\n  'use no memo';\n  return <ul>{props.items.length}</ul>;\n}\n",
		state:      hir.CompilationBailed,
		categories: []string{"OptOut"},
		reason:     "Skipped due to 'use no memo' directive.",
	},
	{
		name:       "a suppression",
		source:     "export function Basket(props) {\n  // eslint-disable-next-line react-hooks/rules-of-hooks\n  const count = props.items.length;\n  return <ul>{count}</ul>;\n}\n",
		state:      hir.CompilationBailed,
		categories: []string{"Suppression"},
		reason:     "one or more React ESLint rules were disabled",
	},
	{
		name: "a Todo",
		source: `export function Receipt(props) {
  let total = 0;
  try {
    total = props.compute();
  } finally {
    props.done();
  }
  return <p>{total}</p>;
}
`,
		state:      hir.CompilationBailed,
		categories: []string{"Todo"},
		reason:     "Handle TryStatement without a catch clause",
	},
	{
		// Upstream logs the Todo alone; the directive is kept first, as FindCompilerBailouts orders it, since
		// the function is declined either way.
		name:       "a directive before a Todo",
		source:     "export function Meter(props) {\n  'use no memo';\n  var scale = 2;\n  return <p>{props.base * scale}</p>;\n}\n",
		state:      hir.CompilationBailed,
		categories: []string{"OptOut", "Todo"},
		reason:     "Skipped due to 'use no memo' directive.",
	},

	// The validators.
	{
		name:       "a Hooks failure",
		source:     "export function Meter(props) {\n  const value = props.form.useValue();\n  return <p>{value}</p>;\n}\n",
		state:      hir.CompilationBailed,
		categories: []string{"Hooks"},
	},
	{
		name:       "a Refs failure",
		source:     "import { useRef } from 'react';\nexport function Meter(props) {\n  const count = useRef(0);\n  return <p>{count.current + props.base}</p>;\n}\n",
		state:      hir.CompilationBailed,
		categories: []string{"Refs"},
	},
	{
		name:       "a RenderSetState failure",
		source:     "import { useState } from 'react';\nexport function Meter(props) {\n  const [count, setCount] = useState(0);\n  setCount(props.base);\n  return <p>{count}</p>;\n}\n",
		state:      hir.CompilationBailed,
		categories: []string{"RenderSetState"},
	},
	{
		name:       "an Immutability failure",
		source:     "import { useEffect } from 'react';\nexport function Meter(props) {\n  let total = 0;\n  useEffect(() => { total = props.base; });\n  return <p>{total}</p>;\n}\n",
		state:      hir.CompilationBailed,
		categories: []string{"Immutability", "Immutability"},
	},
	{
		name:       "a Globals failure",
		source:     "let renders = 0;\nexport function Meter(props) {\n  renders = props.base;\n  return <p>{props.base}</p>;\n}\n",
		state:      hir.CompilationBailed,
		categories: []string{"Globals"},
	},
	{
		name:       "a UseMemo failure",
		source:     "import { useMemo } from 'react';\nexport function Meter(props) {\n  const total = useMemo(() => props.base * 2, props.dependencies);\n  return <p>{total}</p>;\n}\n",
		state:      hir.CompilationBailed,
		categories: []string{"UseMemo"},
	},
	{
		name:       "an UnsupportedSyntax failure",
		source:     "export function Meter(props) {\n  const total = eval(props.source);\n  return <p>{total}</p>;\n}\n",
		state:      hir.CompilationBailed,
		categories: []string{"UnsupportedSyntax"},
	},
	{
		name:       "a PreserveManualMemo failure",
		source:     "import { useCallback } from 'react';\nexport function Meter(props) {\n  const open = useCallback(() => props.onOpen(props.base), []);\n  return <button onClick={open}>{props.label}</button>;\n}\n",
		state:      hir.CompilationBailed,
		categories: []string{"PreserveManualMemo"},
	},
	{
		name:       "an IncompatibleLibrary failure",
		source:     "import { useForm } from 'react-hook-form';\nexport function Meter(props) {\n  const form = useForm();\n  const name = form.watch('name');\n  return <p>{name}{props.label}</p>;\n}\n",
		state:      hir.CompilationBailed,
		categories: []string{"IncompatibleLibrary"},
	},
	{
		// A hook at module scope is the rule's finding, outside every function the compiler compiles.
		name:   "a validator finding outside the root",
		source: "import { useState } from 'react';\nconst shared = useState(0);\nexport function Meter(props) {\n  return <p>{props.label}{shared.length}</p>;\n}\n",
		state:  hir.CompilationCompiled,
	},
	{
		// react-hooks/gating reports this directive, but Next passes no `dynamicGating`, so upstream reads
		// none and compiles.
		name:   "a gating directive bails nothing",
		source: "export function Meter(props) {\n  'use memo if(is-enabled)';\n  return <p>{props.label}</p>;\n}\n",
		state:  hir.CompilationCompiled,
	},

	// Which reason wins.
	{
		// Upstream reaches the Hooks validator before BuildReactiveFunction, so it never meets the value block.
		name: "Hooks before a later Todo",
		source: `export function Receipt(props) {
  let total = 0;
  try {
    total = props.fallback ? props.compute() : 1;
  } catch (error) {
    total = -1;
  }
  const value = props.form.useValue();
  return <p>{total + value}</p>;
}
`,
		state:      hir.CompilationBailed,
		categories: []string{"Hooks"},
	},
	{
		name:       "a BuildHIR Todo before Hooks",
		source:     "export function Meter(props) {\n  var scale = 2;\n  const value = props.form.useValue();\n  return <p>{value * scale}</p>;\n}\n",
		state:      hir.CompilationBailed,
		categories: []string{"Todo"},
		reason:     "Handle var kinds in VariableDeclaration",
	},
	{
		name: "Hooks before a loop's Invariant",
		source: `export function Receipt(props) {
  let left = 0;
  try {
    while (left < props.count) { left += 1; }
  } catch (error) {}
  const value = props.form.useValue();
  return <p>{left + value}</p>;
}
`,
		state:      hir.CompilationBailed,
		categories: []string{"Hooks"},
	},
	{
		// Upstream names the Invariant, which dropManualMemoization raises before the Refs validator runs. A
		// definite reason outranks an undecided one, so this names Refs; it bails either way.
		name: "a validator over an earlier Invariant",
		source: `import { useRef } from 'react';
export function Meter(props) {
  const count = useRef(0);
  try {
    props.onOpen?.();
  } catch (error) {}
  return <p>{count.current}</p>;
}
`,
		state:      hir.CompilationBailed,
		categories: []string{"Refs"},
	},

	// Undecided where the port can't tell.
	{
		name: "an optional chain in the try body",
		source: `export function Receipt(props) {
  try {
    props.onOpen?.();
  } catch (error) {
    props.onError(error);
  }
  return <p>{props.label}</p>;
}
`,
		state:      hir.CompilationUndecided,
		categories: []string{"Invariant"},
		reason:     "Unexpected terminal in optional",
	},
	{
		name: "a loop in the try body",
		source: `export function Receipt(props) {
  let left = 0;
  try {
    do {
      left += 1;
    } while (left < props.count);
  } catch (error) {}
  return <p>{left}</p>;
}
`,
		state:      hir.CompilationUndecided,
		categories: []string{"Invariant"},
		reason:     "Expected non-existing phi operand",
	},
	{
		name:       "a default in a for-of head",
		source:     "export function Ledger(props) {\n  let sum = 0;\n  for (const {amount = 0} of props.rows) {\n    sum += amount;\n  }\n  return <p>{sum}</p>;\n}\n",
		state:      hir.CompilationUndecided,
		categories: []string{"Invariant"},
		reason:     "Expected branch block to end in an instruction that sets the test value",
	},
	{
		name: "a default in a nested function's for-of head",
		source: `export function Ledger(props) {
  const total = () => {
    let sum = 0;
    for (const [amount = 0] of props.rows) { sum += amount; }
    return sum;
  };
  return <p onClick={total}>{props.label}</p>;
}
`,
		state:      hir.CompilationUndecided,
		categories: []string{"Invariant"},
		reason:     "Expected branch block to end in an instruction that sets the test value",
	},
	{
		// Upstream compiles it; the port's lowering doesn't model an enum, so nothing of the port's judged it.
		name:       "a construct the lowering doesn't model",
		source:     "export function Receipt(props) {\n  enum Kind { Sale, Refund }\n  return <p>{props.kind === Kind.Sale ? 'sale' : 'refund'}</p>;\n}\n",
		state:      hir.CompilationUndecided,
		categories: []string{"Unmodelled"},
		reason:     "the port's lowering doesn't model",
	},
	{
		// A default after a return is in a block upstream drops, so it raises nothing, and the function compiles.
		name:   "quiet default in an unreachable for-of head",
		source: "export function Ledger(props) {\n  return <p>{props.label}</p>;\n  for (const {amount = 0} of props.rows) { console.log(amount); }\n}\n",
		state:  hir.CompilationCompiled,
	},
}

// compilationReadsHarness is a rule asking for the verdict on each function, declaring what the verdict reads
// of its Program, as every rule calling hir.Compilation must.
func compilationReadsHarness(ask func(ruleContext rule.Context, sourceFile *ast.Node)) rule.Rule[rule.NoOptions] {
	return rule.Rule[rule.NoOptions]{
		Name:             "compilation-verdict-harness",
		NeedsTypeChecker: true,
		ProgramReads:     rule.ReadsCompilerOptions | rule.ReadsModuleResolution | rule.ReadsOtherFiles,
		Run: func(ruleContext rule.Context, options rule.Given[rule.NoOptions]) rule.Listeners {
			return rule.Listeners{
				ast.KindSourceFile: func(node *ast.Node) {
					ask(ruleContext, node)
				},
			}
		},
	}
}

// compilationOfRow is the verdict on the row's function, read through the row's next.config.
func compilationOfRow(test *testing.T, row compilationRow) (hir.CompilationVerdict, string) {
	test.Helper()
	files := map[string]string{
		"react.d.ts":           preserveManualMemoizationReactDeclarations,
		"react-hook-form.d.ts": "declare module 'react-hook-form' {\n  export function useForm(): any;\n}\n",
		compilationRowFile:     row.source,
	}
	switch row.configuration {
	case "":
		files["next.config.ts"] = compilerOn
	case noConfiguration:
	default:
		files["next.config.ts"] = row.configuration
	}
	var verdict hir.CompilationVerdict
	asked := false
	harness := compilationReadsHarness(func(ruleContext rule.Context, sourceFile *ast.Node) {
		function := functionNamed(sourceFile, row.function)
		if function == nil {
			test.Fatalf("the row holds no function %q", row.function)
		}
		verdict = hir.Compilation(ruleContext, ruleContext.Program, function)
		asked = true
	})
	rule_testing.RunTypedFiles(test, harness, files, compilationRowFile)
	if !asked {
		test.Fatal("the harness never asked for a verdict, so this row would prove nothing")
	}
	rootName := ""
	if verdict.Root != nil {
		rootName = compilationFunctionName(verdict.Root)
	}
	return verdict, rootName
}

func TestCompilationVerdicts(test *testing.T) {
	test.Parallel()
	for _, row := range compilationRows {
		test.Run(row.name, func(test *testing.T) {
			test.Parallel()
			verdict, rootName := compilationOfRow(test, row)
			categories := []string{}
			for _, reason := range verdict.Reasons {
				categories = append(categories, reason.Category.String())
			}
			if verdict.State != row.state || !slices.Equal(categories, nonNilStrings(row.categories)) {
				test.Fatalf("verdict %s %v, want %s %v; reasons %+v", verdict.State, categories, row.state,
					row.categories, verdict.Reasons)
			}
			if row.reason != "" && !strings.Contains(verdict.Reasons[0].Reason, row.reason) {
				test.Errorf("first reason %q, want it to hold %q", verdict.Reasons[0].Reason, row.reason)
			}
			if row.root != "" && rootName != row.root {
				test.Errorf("root %q, want %q", rootName, row.root)
			}
		})
	}
}

// TestEveryDefaultOnValidatorIsShared: each validator hir.Compilation composes has its rule's findings, so none
// is left unanswered in a program holding this package.
func TestEveryDefaultOnValidatorIsShared(test *testing.T) {
	test.Parallel()
	for _, validator := range hir.CompilationValidators() {
		if validator.Failures == nil {
			test.Errorf("%s ports upstream's %s validator and shares no findings with hir.Compilation",
				validator.Rule, validator.Category)
		}
	}
}

// TestAVerdictAndItsValidatorShareOneRun: the verdict asked first fills the validator's findings, and the rule's
// own run reports from them without running again, so composing the verdict costs no second analysis.
func TestAVerdictAndItsValidatorShareOneRun(test *testing.T) {
	test.Parallel()
	source := "import { useRef } from 'react';\nexport function Meter(props) {\n  const count = useRef(0);\n" +
		"  return <p>{count.current + props.base}</p>;\n}\n"
	var verdict hir.CompilationVerdict
	var reported []rule.Diagnostic
	var fills int
	harness := compilationReadsHarness(func(ruleContext rule.Context, sourceFile *ast.Node) {
		verdict = hir.Compilation(ruleContext, ruleContext.Program, functionNamed(sourceFile, "Meter"))
		refsContext := ruleContext
		refsContext.Report = func(diagnostic rule.Diagnostic) {
			reported = append(reported, diagnostic)
		}
		Refs.Run(refsContext, rule.Given[CompilerRuleOptions]{})
		fills = ruleContext.FileCache.Fills()[validatorFindingsCacheKeyPrefix+Refs.Name]
	})
	rule_testing.RunTypedFiles(test, harness, map[string]string{
		"react.d.ts":       preserveManualMemoizationReactDeclarations,
		"next.config.ts":   compilerOn,
		compilationRowFile: source,
	}, compilationRowFile)
	if verdict.State != hir.CompilationBailed || len(verdict.Reasons) != 1 {
		test.Fatalf("verdict %s %+v, want Bailed for Refs", verdict.State, verdict.Reasons)
	}
	if len(reported) != 1 || reported[0].Range != verdict.Reasons[0].Range {
		test.Fatalf("the rule reported %+v, want the one finding the verdict holds at %v", reported,
			verdict.Reasons[0].Range)
	}
	if fills != 1 {
		test.Errorf("refs ran %d times on the file, want once", fills)
	}
}

// TestAModuleScopeConfigurationFindingLeavesEveryRootUndecided: react-hooks/config reports a type configuration at
// its import, outside every function, while upstream fails each function that reads the import. The port pins the
// finding to no function, so every root in the file is undecided, the one that never reads the import included.
//
// Not parallel: no source text alone makes the rule report, so the row seeds its module type table, which
// withSeededProvider swaps for the package while it runs.
func TestAModuleScopeConfigurationFindingLeavesEveryRootUndecided(test *testing.T) {
	withSeededProvider(test, upstreamTestProvider())
	source := `import { notAhookTypedAsHook } from 'ReactCompilerTest';

export function Header(props) {
  return <h1>{props.title}</h1>;
}

export function Footer(props) {
  return <p>{notAhookTypedAsHook()}{props.year}</p>;
}
`
	verdicts := map[string]hir.CompilationVerdict{}
	harness := compilationReadsHarness(func(ruleContext rule.Context, sourceFile *ast.Node) {
		for _, name := range []string{"Header", "Footer"} {
			verdicts[name] = hir.Compilation(ruleContext, ruleContext.Program, functionNamed(sourceFile, name))
		}
	})
	rule_testing.RunTypedFiles(test, harness, map[string]string{
		"react-compiler-test.d.ts": "declare module 'ReactCompilerTest' {\n  export function notAhookTypedAsHook(): number;\n}\n",
		"next.config.ts":           compilerOn,
		compilationRowFile:         source,
	}, compilationRowFile)
	for _, name := range []string{"Header", "Footer"} {
		verdict := verdicts[name]
		if verdict.State != hir.CompilationUndecided || len(verdict.Reasons) != 1 ||
			verdict.Reasons[0].Category != hir.CompilerBailoutCategoryUnmodelled ||
			!strings.Contains(verdict.Reasons[0].Reason, "react-hooks/config reports a type configuration on line 1") {
			test.Errorf("%s: verdict %s %+v, want Undecided for the configuration on line 1", name, verdict.State,
				verdict.Reasons)
		}
	}
}

// TestAnUndecidedSiteIsNoted: a rule that leaves a site unjudged for an undecided verdict names it with the
// verdict's reason, at the site's line and column, as the run's account and --json read it.
func TestAnUndecidedSiteIsNoted(test *testing.T) {
	test.Parallel()
	source := "export function Receipt(props) {\n  try {\n    props.onOpen?.();\n  } catch (error) {}\n" +
		"  return <p>{props.label}</p>;\n}\n"
	harness := compilationReadsHarness(func(ruleContext rule.Context, sourceFile *ast.Node) {
		function := functionNamed(sourceFile, "Receipt")
		verdict := hir.Compilation(ruleContext, ruleContext.Program, function)
		if verdict.State == hir.CompilationUndecided {
			ruleContext.CompilationUndecided(function, verdict.Reasons[0].Reason)
		}
	})
	result := rule_testing.RunTypedFiles(test, harness, map[string]string{
		"next.config.ts":   compilerOn,
		compilationRowFile: source,
	}, compilationRowFile)
	want := rule.CompilationUndecidedNotePrefix + "1:1 Unexpected terminal in optional"
	if result.Notes[want] != 1 {
		test.Errorf("notes %v, want %q once", result.Notes, want)
	}
}

// nonNilStrings is values, or an empty slice for nil, so a row with no reasons compares equal to none.
func nonNilStrings(values []string) []string {
	if values == nil {
		return []string{}
	}
	return values
}

// functionNamed is the function in the file named name, or the first function for an empty name.
func functionNamed(sourceFile *ast.Node, name string) *ast.Node {
	var found *ast.Node
	var visit func(node *ast.Node)
	visit = func(node *ast.Node) {
		if found != nil {
			return
		}
		if ast.IsFunctionLike(node) && (name == "" || compilationFunctionName(node) == name) {
			found = node
			return
		}
		node.ForEachChild(func(child *ast.Node) bool {
			visit(child)
			return found != nil
		})
	}
	visit(sourceFile)
	return found
}

// compilationFunctionName is a function's own name, or the name of the variable it initializes.
func compilationFunctionName(function *ast.Node) string {
	if function == nil {
		return ""
	}
	if name := function.Name(); name != nil && name.Kind == ast.KindIdentifier {
		return name.Text()
	}
	if parent := function.Parent; parent != nil && parent.Kind == ast.KindVariableDeclaration {
		if name := parent.Name(); name != nil && name.Kind == ast.KindIdentifier {
			return name.Text()
		}
	}
	return ""
}
