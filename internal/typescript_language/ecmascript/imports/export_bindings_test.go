package imports

import (
	"maps"
	"slices"
	"testing"

	"github.com/microsoft/TypeScript/tsc/shim/ast"
	"github.com/microsoft/TypeScript/tsc/shim/core"
	"github.com/microsoft/TypeScript/tsc/shim/parser"
)

// parsedFile parses a TypeScript file for the bindings reader.
func parsedFile(sourceText string) *ast.SourceFile {
	return parser.ParseSourceFile(ast.SourceFileParseOptions{
		FileName: "/repository/source/Thing.ts",
		PathKey:  "/repository/source/Thing.ts",
	}, sourceText, core.ScriptKindTS)
}

// sortedNames is a set's names in order, so a comparison reads the same on every run.
func sortedNames(names map[string]bool) []string {
	return slices.Sorted(maps.Keys(names))
}

// Each import form binds the export, holds it or binds nothing, and the top-level consts that alias a taken name
// follow it: a bare alias stays bare, an alias of a holder holds, and a reach into a holder may be either.
func TestExportBindingsOfReadsEachImportFormAndItsAliases(test *testing.T) {
	test.Parallel()
	cases := []struct {
		name        string
		sourceText  string
		wantBare    []string
		wantHolding []string
	}{
		{"a named import", "import { Assert } from 'errors';", []string{"Assert"}, []string{}},
		{"an alias", "import { Assert as Check } from 'errors';", []string{"Check"}, []string{}},
		{"a namespace import", "import * as Errors from 'errors';", []string{}, []string{"Errors"}},
		{"a default import", "import Assert from 'errors';", []string{}, []string{}},
		{"a type-only import", "import type { Assert } from 'errors';", []string{}, []string{}},
		{"a type-only specifier", "import { type Assert } from 'errors';", []string{}, []string{}},
		{"another export", "import { Other } from 'errors';", []string{}, []string{}},
		{"another module", "import { Assert } from 'checks';", []string{}, []string{}},
		{
			"a const alias",
			"import { Assert } from 'errors';\nconst Claim = Assert;",
			[]string{"Assert", "Claim"},
			[]string{},
		},
		{
			"a const alias of a holder",
			"import * as Errors from 'errors';\nconst Kept = Errors;",
			[]string{},
			[]string{"Errors", "Kept"},
		},
		{
			"a const reaching into a holder",
			"import * as Errors from 'errors';\nconst Claim = Errors.Assert;",
			[]string{"Claim"},
			[]string{"Claim", "Errors"},
		},
		{
			"a let alias",
			"import { Assert } from 'errors';\nlet Claim = Assert;",
			[]string{"Assert"},
			[]string{},
		},
		{
			"a const of something else",
			"import { Assert } from 'errors';\nconst Claim = Other;",
			[]string{"Assert"},
			[]string{},
		},
	}
	for _, each := range cases {
		test.Run(each.name, func(test *testing.T) {
			test.Parallel()
			bindings := ExportBindingsOf(parsedFile(each.sourceText), "errors", "Assert")
			if got := sortedNames(bindings.Bare); !slices.Equal(got, each.wantBare) {
				test.Errorf("bare = %v, want %v", got, each.wantBare)
			}
			if got := sortedNames(bindings.Holding); !slices.Equal(got, each.wantHolding) {
				test.Errorf("holding = %v, want %v", got, each.wantHolding)
			}
			if got, want := bindings.Empty(), len(each.wantBare) == 0 && len(each.wantHolding) == 0; got != want {
				test.Errorf("empty = %v, want %v", got, want)
			}
		})
	}
}

// An expression may reach the export when it is a bare name alone, through parentheses or a cast, or a reach into a
// holder; a reach into a bare name, a holder alone, or any other name may not.
func TestExportBindingsMayReachByTheNameAnExpressionStartsWith(test *testing.T) {
	test.Parallel()
	file := parsedFile(`import { Assert as Check } from 'errors';
import * as Errors from 'errors';
Check;
(Check as unknown);
Errors.Assert;
Errors['Assert'];
Check.exists;
Errors;
Other;
Other.Assert;
call();`)
	bindings := ExportBindingsOf(file, "errors", "Assert")
	want := []bool{true, true, true, true, false, false, false, false, false}
	statements := file.Statements.Nodes[2:]
	if len(statements) != len(want) {
		test.Fatalf("%d expressions, want %d", len(statements), len(want))
	}
	for index, statement := range statements {
		expression := statement.Expression()
		if got := bindings.MayReach(expression); got != want[index] {
			test.Errorf("statement %d: may reach = %v, want %v", index, got, want[index])
		}
	}
}

// A const inside a function is taken when a rule hands it in, and a let or var never is.
func TestExportBindingsAddAliasTakesOnlyAConst(test *testing.T) {
	test.Parallel()
	file := parsedFile(`import { Assert } from 'errors';
function check(): void { const Claim = Assert; let Changing = Assert; var Old = Assert; }`)
	bindings := ExportBindingsOf(file, "errors", "Assert")
	body := file.Statements.Nodes[1].Body().Statements()
	for _, statement := range body {
		for _, declaration := range statement.AsVariableStatement().DeclarationList.AsVariableDeclarationList().
			Declarations.Nodes {
			bindings.AddAlias(declaration)
		}
	}
	if got, want := sortedNames(bindings.Bare), []string{"Assert", "Claim"}; !slices.Equal(got, want) {
		test.Errorf("bare = %v, want %v", got, want)
	}
}
