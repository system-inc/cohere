package registry

import (
	"go/ast"
	"go/parser"
	"go/token"
	"path/filepath"
	"strings"
	"testing"
)

// Every rule declared in the rules packages must be in the live catalog.
//
// A rule that exists on disk and never registers compiles, tests green in its own package, and
// never runs. That is the worst defect this tool can carry: the file says the rule is enforced, the
// gate says the tree is clean, and neither is lying about what it knows.
//
// This was not hypothetical. Two boundary rules were written, tested, and left out of the registry;
// nothing failed until this test existed.
//
// The comparison is against `rule.Registered()` rather than against the text of `registry.go`. It
// used to read that file for the identifiers a hand-maintained list mentioned, which was the only
// thing available when the list was written by hand. Reading the live catalog is strictly stronger:
// a mention proved a name appeared in a file, while a registration proves the rule is loaded into
// the process that will run it. It also catches the failure mode self-registration introduces,
// where a rule package nothing imports contributes nothing and does not fail to compile.
func TestEveryRuleIsRegistered(test *testing.T) {
	test.Parallel()
	declared := declaredRules(test)
	registered := registeredRuleNames()

	if len(declared) == 0 {
		// A test that finds nothing to check passes for the wrong reason, which is the same shape
		// as the defect it guards against.
		test.Fatal("found no rule declarations to check, so this test proved nothing")
	}

	live := make(map[string]bool, len(registered))
	for _, name := range registered {
		live[name] = true
	}

	for _, declaration := range declared {
		if !live[declaration.ruleName] {
			test.Errorf("rule %s declares the name %q and nothing registered it, so it would never run",
				declaration.identifier, declaration.ruleName)
		}
	}
}

// ruleDeclaration is one `var Name = rule.Rule[Options]{...}` found on disk.
//
// Both halves are needed. The identifier is what a reader greps for when the test fails, and the
// declared Name is the only thing the catalog can be checked against, since registration keys on
// the rule's name rather than on the Go identifier that happens to hold it.
type ruleDeclaration struct {
	identifier string
	ruleName   string
}

// declaredRules parses the rules packages for `var Name = rule.Rule[Options]{...}` declarations.
//
// Parsing rather than reflecting: a rule that never registers is also absent from anything the
// catalog could reflect over, so reflection would see exactly the rules that are already fine.
func declaredRules(test *testing.T) []ruleDeclaration {
	test.Helper()

	var declarations []ruleDeclaration
	matches, globError := filepath.Glob("../rules/*/*.go")
	if globError != nil {
		test.Fatalf("globbing rule files: %v", globError)
	}

	for _, path := range matches {
		if strings.HasSuffix(path, "_test.go") {
			continue
		}

		fileSet := token.NewFileSet()
		parsed, parseError := parser.ParseFile(fileSet, path, nil, 0)
		if parseError != nil {
			test.Fatalf("parsing %s: %v", path, parseError)
		}

		for _, declaration := range parsed.Decls {
			general, isGeneral := declaration.(*ast.GenDecl)
			if !isGeneral || general.Tok != token.VAR {
				continue
			}
			for _, spec := range general.Specs {
				value, isValue := spec.(*ast.ValueSpec)
				if !isValue || len(value.Names) != 1 || len(value.Values) != 1 {
					continue
				}
				if !isRuleLiteral(value.Values[0]) {
					continue
				}
				name := value.Names[0].Name
				if !ast.IsExported(name) {
					continue
				}
				declaredName, named := ruleNameIn(value.Values[0], ruleNameConstants(test))
				if !named {
					// A rule literal with no Name field cannot be addressed by the config at all,
					// which is a different defect and one the compiler will not catch either.
					test.Errorf("rule %s.%s declares no Name, so no configuration could address it",
						parsed.Name.Name, name)
					continue
				}
				declarations = append(declarations, ruleDeclaration{
					identifier: parsed.Name.Name + "." + name,
					ruleName:   declaredName,
				})
			}
		}
	}
	return declarations
}

// ruleNameIn reads the Name field out of a `rule.Rule[Options]{...}` literal.
//
// A Name written as rule_names.X, one of the constants internal/driver reads the rule's name through, is read from
// those constants.
func ruleNameIn(expression ast.Expr, constants map[string]string) (string, bool) {
	composite, isComposite := expression.(*ast.CompositeLit)
	if !isComposite {
		return "", false
	}
	for _, element := range composite.Elts {
		keyed, isKeyed := element.(*ast.KeyValueExpr)
		if !isKeyed {
			continue
		}
		key, isIdentifier := keyed.Key.(*ast.Ident)
		if !isIdentifier || key.Name != "Name" {
			continue
		}
		if selector, isSelector := keyed.Value.(*ast.SelectorExpr); isSelector {
			packageIdentifier, isIdentifier := selector.X.(*ast.Ident)
			constant, isKnown := constants[selector.Sel.Name]
			return constant, isIdentifier && packageIdentifier.Name == "rule_names" && isKnown
		}
		literal, isLiteral := keyed.Value.(*ast.BasicLit)
		if !isLiteral || literal.Kind != token.STRING {
			return "", false
		}
		return strings.Trim(literal.Value, `"`), true
	}
	return "", false
}

// isRuleLiteral reports whether an expression is a `rule.Rule[Options]{...}` composite literal.
func isRuleLiteral(expression ast.Expr) bool {
	composite, isComposite := expression.(*ast.CompositeLit)
	if !isComposite {
		return false
	}
	// A Rule is generic over its options, so its literal's type is `rule.Rule` indexed by them.
	indexed, isIndexed := composite.Type.(*ast.IndexExpr)
	if !isIndexed {
		return false
	}
	selector, isSelector := indexed.X.(*ast.SelectorExpr)
	if !isSelector {
		return false
	}
	packageIdentifier, isIdentifier := selector.X.(*ast.Ident)
	return isIdentifier && packageIdentifier.Name == "rule" && selector.Sel.Name == "Rule"
}

// The registry must not contain duplicates: a rule listed twice reports every finding twice.
func TestNoDuplicateRules(test *testing.T) {
	test.Parallel()
	seen := make(map[string]bool)
	for _, subject := range All() {
		if seen[subject.Name] {
			test.Errorf("rule %q appears in the registry more than once", subject.Name)
		}
		seen[subject.Name] = true
	}
}

// Count must reflect what All actually returns, since the coverage line reports it and a coverage
// line that overstates what ran is the failure this tool exists to prevent.
func TestCountMatchesAll(test *testing.T) {
	test.Parallel()
	if Count() != len(All()) {
		test.Errorf("Count() = %d but All() returned %d rules", Count(), len(All()))
	}
}

// ruleNameConstants are the string constants of package rule_names, by identifier, read from its source.
func ruleNameConstants(test *testing.T) map[string]string {
	test.Helper()
	parsed, parseError := parser.ParseFile(token.NewFileSet(), "../rule_names/rule_names.go", nil, 0)
	if parseError != nil {
		test.Fatalf("parsing rule_names: %v", parseError)
	}
	constants := map[string]string{}
	for _, declaration := range parsed.Decls {
		general, isGeneral := declaration.(*ast.GenDecl)
		if !isGeneral || general.Tok != token.CONST {
			continue
		}
		for _, spec := range general.Specs {
			value, isValue := spec.(*ast.ValueSpec)
			if !isValue || len(value.Names) != len(value.Values) {
				continue
			}
			for index, name := range value.Names {
				literal, isLiteral := value.Values[index].(*ast.BasicLit)
				if isLiteral && literal.Kind == token.STRING {
					constants[name.Name] = strings.Trim(literal.Value, `"`)
				}
			}
		}
	}
	if len(constants) == 0 {
		test.Fatal("found no rule_names constants, so a rule named by one would read as unnamed")
	}
	return constants
}
