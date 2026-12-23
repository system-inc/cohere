package high_level_intermediate_representation

import (
	"testing"

	"github.com/microsoft/TypeScript/tsc/shim/ast"
	"github.com/system-inc/cohere/internal/typescript_language/rule"
	"github.com/system-inc/cohere/internal/typescript_language/rule_testing"
)

// The model answers for a function of the file its rule judges, and panics on one of another file, whose text it would
// read where nothing keys on it. Every way in is asked both, of a function that holds a memo call, since one without is
// handed on to ForFunction, which would panic for it.
func TestTheModelIsAskedOnlyAboutTheJudgedFile(test *testing.T) {
	test.Parallel()
	panics := func(ask func()) (panicked bool) {
		defer func() { panicked = recover() != nil }()
		ask()
		return false
	}
	asked := 0
	probe := rule.Rule[rule.NoOptions]{
		Name:             "own-file-probe",
		NeedsTypeChecker: true,
		Run: func(ruleContext rule.Context, options rule.Given[rule.NoOptions]) rule.Listeners {
			return rule.Listeners{ast.KindCallExpression: func(node *ast.Node) {
				if node.Expression().Text() == "useMemo" {
					return
				}
				signature := ruleContext.TypeChecker.GetResolvedSignature(node)
				function := signature.Declaration()
				isOwn := ast.GetSourceFileOfNode(function) == ruleContext.SourceFile
				for name, ask := range map[string]func(){
					"ForFunction": func() { ForFunction(ruleContext, function) },
					"ForFunctionWithoutManualMemoization": func() {
						ForFunctionWithoutManualMemoization(ruleContext, function)
					},
					"CompilerBailoutsFor": func() { CompilerBailoutsFor(ruleContext, function) },
					"CompilationOfRoot":   func() { CompilationOfRoot(ruleContext, nil, function) },
				} {
					asked++
					if panicked := panics(ask); panicked == isOwn {
						test.Errorf("%s of a function in the judged file, %t, panicked: %t", name, isOwn, panicked)
					}
				}
			}}
		},
	}
	rule_testing.RunTypedFiles(test, probe, map[string]string{
		"Subject.tsx": "import { Away } from './Away.tsx';\nimport { useMemo } from './react.ts';\n" +
			"function Home() {\n    return useMemo(() => 1, []);\n}\nHome();\nAway();\n",
		"Away.tsx": "import { useMemo } from './react.ts';\n" +
			"export function Away() {\n    return useMemo(() => 2, []);\n}\n",
		"react.ts": "export declare function useMemo<Value>(compute: () => Value, dependencies: unknown[]): Value;\n",
	}, "Subject.tsx")
	if asked != 8 {
		test.Errorf("asked %d times, want each of the 4 ways in of both functions", asked)
	}
}
