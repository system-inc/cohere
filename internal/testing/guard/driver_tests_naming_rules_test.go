package guard

import (
	"go/ast"
	"go/build/constraint"
	"go/parser"
	"go/token"
	"path/filepath"
	"strconv"
	"strings"
	"testing"

	"github.com/system-inc/cohere/internal/testing/repository"
	"github.com/system-inc/cohere/internal/typescript_language/stub_rules"
)

// A driver test that needs a real rule is built with the cohere_rules tag. The driver's plain test binary registers
// stubs for the rules (stub_rules), which answer to every rule's name and judge nothing, so a test there that imports a
// rule package registers a rule twice, and one that names a rule in a string expects findings, fixes or settings only
// the real rule gives. Both run in the tagged binary, which links every rule. This refuses a driver test file with
// neither the tag nor a way to need a rule: an import of a rule package or of every_rule, or a string literal that is
// exactly a registered rule's name, the names read from the generated stub table.
//
// It sits here rather than beside the driver because it runs once, where a test in the driver would run in both
// binaries.
func TestADriverTestThatNamesARealRuleIsBuiltWithTheRulesTag(test *testing.T) {
	test.Parallel()
	module := filepath.Join("..", "..", "..")
	ruleNames := map[string]bool{}
	for _, row := range stub_rules.Rows {
		ruleNames[row.Name] = true
	}
	if len(ruleNames) == 0 {
		test.Fatal("the stub table holds no rule, so this test compared nothing")
	}
	checked, tagged := 0, 0
	for _, path := range repository.OurTestFiles(test, module) {
		relative, relativeError := filepath.Rel(module, path)
		if relativeError != nil {
			test.Fatal(relativeError)
		}
		if filepath.ToSlash(filepath.Dir(relative)) != "internal/driver" {
			continue
		}
		checked++
		parsed, parseError := parser.ParseFile(token.NewFileSet(), path, nil, parser.ParseComments)
		if parseError != nil {
			test.Fatalf("parsing %s: %v", relative, parseError)
		}
		if requiresRulesTag(test, parsed) {
			tagged++
			continue
		}
		for _, imported := range parsed.Imports {
			importPath, unquoteError := strconv.Unquote(imported.Path.Value)
			if unquoteError != nil {
				test.Fatalf("reading an import of %s: %v", relative, unquoteError)
			}
			if strings.Contains(importPath, "internal/typescript_language/rules/") ||
				strings.HasSuffix(importPath, "internal/typescript_language/every_rule") {
				test.Errorf("%s imports %s and has no `//go:build cohere_rules` line: a test that links a rule runs "+
					"only in the tagged binary, since the plain one registers stubs", relative, importPath)
			}
		}
		ast.Inspect(parsed, func(node ast.Node) bool {
			literal, isLiteral := node.(*ast.BasicLit)
			if !isLiteral || literal.Kind != token.STRING {
				return true
			}
			value, unquoteError := strconv.Unquote(literal.Value)
			if unquoteError == nil && ruleNames[value] {
				test.Errorf("%s names the rule %q and has no `//go:build cohere_rules` line: its test needs the real "+
					"rule, which only the tagged binary links", relative, value)
			}
			return true
		})
	}
	// The controls: the driver's tests were found, and some are tagged, so a walk that found none or a tag read that
	// matched none fails here rather than passing with nothing compared.
	if checked < 100 || tagged == 0 {
		test.Fatalf("found %d driver test files, %d of them tagged, so this test compared nothing it knows", checked,
			tagged)
	}
}

// requiresRulesTag reports whether the file is built only with the cohere_rules tag: its build constraint holds with
// the tag and fails without it, whatever else it says.
func requiresRulesTag(test *testing.T, parsed *ast.File) bool {
	test.Helper()
	for _, group := range parsed.Comments {
		if group.Pos() > parsed.Package {
			break
		}
		for _, comment := range group.List {
			if !constraint.IsGoBuild(comment.Text) {
				continue
			}
			expression, parseError := constraint.Parse(comment.Text)
			if parseError != nil {
				test.Fatalf("reading %q: %v", comment.Text, parseError)
			}
			holds := func(tags map[string]bool) bool {
				return expression.Eval(func(tag string) bool {
					if value, isSet := tags[tag]; isSet {
						return value
					}
					// Every other tag is taken as set, so a constraint like `cohere_rules && unix` is judged by the
					// rules tag alone.
					return true
				})
			}
			return holds(map[string]bool{"cohere_rules": true}) && !holds(map[string]bool{"cohere_rules": false})
		}
	}
	return false
}
