package scope_test

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/microsoft/TypeScript/tsc/shim/ast"
	"github.com/system-inc/cohere/internal/typescript_language/ecmascript/scope"
	"github.com/system-inc/cohere/internal/typescript_language/rule"
	"github.com/system-inc/cohere/internal/typescript_language/rule_testing"
)

const globalNameFile = "/repository/source/Thing.ts"

// globalNameScriptTsConfiguration is the typed harness's project with TypeScript's own module detection
// rather than `force`, so a file with no import or export is a script, whose top level is the global scope.
const globalNameScriptTsConfiguration = `{
	"compilerOptions": {
		"strict": true,
		"target": "ES2022",
		"lib": ["ES2022"],
		"moduleDetection": "auto",
		"types": []
	},
	"include": ["**/*.ts"]
}`

// isGlobalNameAtLast asks IsGlobalName about the last identifier spelled name in the source, through a
// real checker, since the answer is the checker's resolution and an untyped Context has none.
//
// Asked while the walk runs, because the harness releases the checker once the walk returns.
func isGlobalNameAtLast(test *testing.T, sourceText string, name string, script bool) bool {
	test.Helper()
	var answers []bool
	probe := rule.Rule[rule.NoOptions]{
		Name:             "global-name-probe",
		NeedsTypeChecker: true,
		TypeReach:        rule.TypeReachShapes,
		Run: func(ruleContext rule.Context, options rule.Given[rule.NoOptions]) rule.Listeners {
			if ruleContext.TypeChecker == nil {
				test.Fatal("the probe ran without a checker, so IsGlobalName could not be asked")
			}
			return rule.Listeners{
				ast.KindIdentifier: func(node *ast.Node) {
					if node.Text() == name {
						answers = append(answers, scope.IsGlobalName(ruleContext, node))
					}
				},
			}
		},
	}
	if script {
		files := map[string]string{globalNameFile: sourceText}
		rule_testing.RunTypedFilesWithSetup(test, probe, files, globalNameFile, func(directory string) {
			path := filepath.Join(directory, "tsconfig.json")
			if writeError := os.WriteFile(path, []byte(globalNameScriptTsConfiguration), 0o644); writeError != nil {
				test.Fatalf("writing the script tsconfig: %v", writeError)
			}
		})
	} else {
		rule_testing.RunTyped(test, probe, globalNameFile, sourceText)
	}
	if len(answers) == 0 {
		test.Fatalf("%q: no identifier %q reached the probe", sourceText, name)
	}
	return answers[len(answers)-1]
}

// TestIsGlobalNameReadsScopeAndMeaning pins each part of the answer on the shape it exists for: the
// checker's scope, the import, the meaning of the position, a script's own locals, and a `declare
// global` block that shadows only inside itself. The asked name is the source's last one so spelled.
//
// Each row but the first goes red under a mutant of IsGlobalName: the checker's declarations ignored
// fails the parameter, import, block and inside-the-augmentation rows; the script locals ignored, the
// two script shadows; the meaning made blind, the two rows where a declaration of the other meaning
// sits beside the name; and the augmentation exclusion dropped, the use outside the block. The first is
// the control an answer of never global fails.
func TestIsGlobalNameReadsScopeAndMeaning(test *testing.T) {
	test.Parallel()

	for _, testCase := range []struct {
		name       string
		sourceText string
		asked      string
		script     bool
		wantGlobal bool
	}{
		{"no declaration is the global", "export const Made = String(1);\n", "String", false, true},
		{
			"a parameter shadows",
			"export function read(String: number) {\n    return String;\n}\n",
			"String",
			false,
			false,
		},
		{
			"an import shadows",
			"import { Number } from \"./elsewhere\";\nexport let value: Number;\n",
			"Number",
			false,
			false,
		},
		{
			"a block's type shadows inside it",
			"{\n    type Number = 0 | 1;\n    let value: Number;\n}\n",
			"Number",
			false,
			false,
		},
		// A type declares no value, so the call is the runtime global and its `[object Object]` real.
		// A script's interface merges with lib's `String` rather than duplicating it, so it sits in the
		// file's locals and among the merged symbol's declarations alike, and only the meaning tells
		// them apart. Upstream's `findVariable` counts any definition, and cohere parts from it here on
		// purpose.
		{
			"a type declaration seen from a value position",
			"interface String {\n    tag: string;\n}\nconst Made = String(1);\n",
			"String",
			true,
			true,
		},
		// A value declares no type: the script's `var` merges into lib's `Number` and the annotation is
		// lib's wrapper. Upstream counts the `var` and is silent, also on purpose.
		{
			"a value declaration seen from a type position",
			"var Number = 1;\nlet value: Number;\n",
			"Number",
			true,
			true,
		},
		// A script's top level is the global scope, where the file's declaration duplicates lib's and the
		// checker resolves the name to lib's; the file's own locals still hold it.
		{"a script's type shadows", "type Number = 0 | 1;\nlet value: Number;\n", "Number", true, false},
		{
			"a script's function shadows",
			"function String(value: number) {\n    return `${value}`;\n}\nconst Made = String(1);\n",
			"String",
			true,
			false,
		},
		// A `declare global` declaration adds to the global rather than replacing it, so it shadows only
		// inside its own block, where upstream's scope holds it.
		{
			"a global augmentation outside its block",
			"declare global {\n    interface Symbol {\n        x: 1;\n    }\n}\nexport let value: Symbol;\n",
			"Symbol",
			false,
			true,
		},
		{
			"a global augmentation inside its block",
			"declare global {\n    interface Symbol {\n        x: 1;\n    }\n    let held: Symbol;\n}\nexport {};\n",
			"Symbol",
			false,
			false,
		},
	} {
		test.Run(testCase.name, func(test *testing.T) {
			test.Parallel()
			got := isGlobalNameAtLast(test, testCase.sourceText, testCase.asked, testCase.script)
			if got != testCase.wantGlobal {
				test.Errorf("IsGlobalName = %v, want %v", got, testCase.wantGlobal)
			}
		})
	}
}
