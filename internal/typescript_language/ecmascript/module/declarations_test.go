package module_test

import (
	"testing"

	"github.com/microsoft/TypeScript/tsc/shim/ast"
	"github.com/system-inc/cohere/internal/typescript_language/ecmascript/module"
	"github.com/system-inc/cohere/internal/typescript_language/rule"
	"github.com/system-inc/cohere/internal/typescript_language/rule_testing"
)

// withSourceFile parses a source and hands the file to `ask`.
func withSourceFile(test *testing.T, source string, ask func(sourceFile *ast.SourceFile)) {
	test.Helper()
	called := false
	rule_testing.Run(test, rule.Rule[rule.NoOptions]{
		Name: "declaration-probe",
		Run: func(ruleContext rule.Context, options rule.Given[rule.NoOptions]) rule.Listeners {
			return rule.Listeners{
				ast.KindSourceFile: func(node *ast.Node) {
					called = true
					ask(ruleContext.SourceFile)
				},
			}
		},
	}, "p.ts", source)
	if !called {
		test.Fatalf("%q: the source-file listener never fired", source)
	}
}

// TestEveryTypeDeclarationKindCounts covers the four kinds that introduce a type name.
func TestEveryTypeDeclarationKindCounts(test *testing.T) {
	test.Parallel()
	for _, source := range []string{
		"interface Thing { a: string }",
		"type Thing = string;",
		"class Thing { a = 1 }",
		// An enum declares a value and a type of the same name. Two of the three lifted
		// implementations omitted it, and the omission was a live false positive in two rules.
		"enum Thing { A }",
	} {
		withSourceFile(test, source, func(sourceFile *ast.SourceFile) {
			if !module.AllDeclaredTypeNames(sourceFile)["Thing"] {
				test.Errorf("%q: AllDeclaredTypeNames missed it", source)
			}
		})
	}
}

// TestValueDeclarationsDoNotCount pins the other direction. Neither declares a type, so neither takes
// a type name.
func TestValueDeclarationsDoNotCount(test *testing.T) {
	test.Parallel()
	for _, source := range []string{
		"const Thing = 1;",
		"function Thing() {}",
		"let Thing: string;",
	} {
		withSourceFile(test, source, func(sourceFile *ast.SourceFile) {
			if module.AllDeclaredTypeNames(sourceFile)["Thing"] {
				test.Errorf("%q: a value declaration counted as a type declaration", source)
			}
		})
	}
}

// TestNestedDeclarationsCount pins the whole-file walk: a name declared in a block, a function or a
// namespace is still a name the file has taken.
func TestNestedDeclarationsCount(test *testing.T) {
	test.Parallel()
	for _, source := range []string{
		"{ type Thing = string; }",
		"function outer() { interface Thing { a: string } }",
		"namespace N { type Thing = string; }",
		"if (true) { class Thing {} }",
	} {
		withSourceFile(test, source, func(sourceFile *ast.SourceFile) {
			if !module.AllDeclaredTypeNames(sourceFile)["Thing"] {
				test.Errorf("%q: a nested declaration was missed", source)
			}
		})
	}
}

// TestAllDeclaredTypeNamesCollects covers the collecting form, for a caller refusing to rename onto
// a name already taken.
func TestAllDeclaredTypeNamesCollects(test *testing.T) {
	test.Parallel()
	withSourceFile(test, "type Alpha = string; class Beta {}", func(sourceFile *ast.SourceFile) {
		got := module.AllDeclaredTypeNames(sourceFile)
		if !got["Alpha"] || !got["Beta"] {
			test.Errorf("AllDeclaredTypeNames = %v, want Alpha and Beta", got)
		}
	})
}

// TestNilSourceFile covers the guard a shared function needs and a rule-local one did not.
func TestNilSourceFile(test *testing.T) {
	test.Parallel()
	if len(module.AllDeclaredTypeNames(nil)) != 0 {
		test.Error("AllDeclaredTypeNames(nil) returned entries")
	}
}
