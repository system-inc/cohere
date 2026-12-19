package registry

import (
	"go/ast"
	"go/parser"
	"go/token"
	"strconv"
	"testing"
)

// Every name internal/driver addresses a rule by is a registered rule's name. The driver reads them from rule_names so
// it links no rule package, and each rule keeps its own name as a literal, which tools read from the rule's source, so
// the two spellings are held together here, by every constant the package declares, read from its source so a
// constant added there is checked without a line added here.
func TestEveryRuleNamesConstantIsARegisteredRule(test *testing.T) {
	test.Parallel()
	parsed, parseError := parser.ParseFile(token.NewFileSet(), "../rule_names/rule_names.go", nil, 0)
	if parseError != nil {
		test.Fatalf("parsing rule_names: %v", parseError)
	}
	registered := map[string]bool{}
	for _, name := range Names() {
		registered[name] = true
	}
	checked := 0
	for _, declaration := range parsed.Decls {
		general, isGeneral := declaration.(*ast.GenDecl)
		if !isGeneral || general.Tok != token.CONST {
			continue
		}
		for _, spec := range general.Specs {
			value, isValue := spec.(*ast.ValueSpec)
			if !isValue {
				continue
			}
			for index, identifier := range value.Names {
				literal, isLiteral := value.Values[index].(*ast.BasicLit)
				if !isLiteral || literal.Kind != token.STRING {
					test.Errorf("rule_names.%s is not a string literal, so it can't be read here", identifier.Name)
					continue
				}
				name, unquoteError := strconv.Unquote(literal.Value)
				if unquoteError != nil {
					test.Fatalf("rule_names.%s: %v", identifier.Name, unquoteError)
				}
				checked++
				if !registered[name] {
					test.Errorf("rule_names.%s is %q, which no registered rule is named", identifier.Name, name)
				}
			}
		}
	}
	if checked == 0 {
		test.Fatal("found no constant in rule_names, so this test compared nothing")
	}
}
