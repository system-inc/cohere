package type_checking

import (
	"testing"

	"github.com/microsoft/TypeScript/tsc/shim/ast"
	"github.com/system-inc/cohere/internal/typescript_language/rule"
	"github.com/system-inc/cohere/internal/typescript_language/rule_testing"
)

// TestSymbolWrittenUnderSeesAWriteThroughEveryWrapper: TypeScript erases parentheses, `as`, `<T>`, `satisfies` and `!`
// around the target of a write, so each is a write of the name inside it, however the write is written. Reading the
// name through one, writing a member of it, or writing another name through one of its values writes nothing of it.
func TestSymbolWrittenUnderSeesAWriteThroughEveryWrapper(test *testing.T) {
	test.Parallel()
	for name, row := range map[string]struct {
		statement string
		isWritten bool
	}{
		"plain":                                {"value = 1;", true},
		"parentheses":                          {"(value) = 1;", true},
		"as":                                   {"(value as unknown) = 1;", true},
		"angle brackets":                       {"(<unknown>value) = 1;", true},
		"satisfies":                            {"(value satisfies unknown) = 1;", true},
		"non-null":                             {"value! = 1;", true},
		"nested":                               {"((<unknown>(value as unknown))! satisfies unknown) = 1;", true},
		"an increment":                         {"(value as number)++;", true},
		"a decrement before":                   {"--(value as number);", true},
		"a compound assignment":                {"(value as number) += 1;", true},
		"an element of a pattern":              {"[(value as unknown)] = list;", true},
		"an element with a default":            {"[(value as unknown) = 1] = list;", true},
		"the rest of a pattern":                {"[...(value as unknown[])] = list;", true},
		"a property of a pattern":              {"({ at: (value as unknown) } = row);", true},
		"a loop":                               {"for ((value as unknown) of list) {}", true},
		"a closure":                            {"list.forEach((item) => { (value as unknown) = item; });", true},
		"a shorthand":                          {"({ value } = { value: 1 });", true},
		"read through a cast":                  {"other = (value as number) + 1;", false},
		"handed on through a cast":             {"other = (value as unknown);", false},
		"a member written through a cast":      {"(value as { at: unknown }).at = 1;", false},
		"an element written through a cast":    {"(value as unknown[])[0] = 1;", false},
		"a pattern's key":                      {"({ [value as string]: other } = row);", false},
		"a pattern's default":                  {"[other = (value as unknown)] = list;", false},
		"another name written through a cast":  {"(other as unknown) = value;", false},
		"another value's name, spelled so too": {"{ let value: unknown; (value as unknown) = 1; }", false},
	} {
		test.Run(name, func(test *testing.T) {
			test.Parallel()
			asked, written := 0, false
			probe := rule.Rule[rule.NoOptions]{
				Name:             "probe/symbol-written",
				NeedsTypeChecker: true,
				Run: func(ruleContext rule.Context, _ rule.Given[rule.NoOptions]) rule.Listeners {
					return rule.Listeners{ast.KindParameter: func(node *ast.Node) {
						if node.Name().Text() != "value" {
							return
						}
						asked++
						written = SymbolWrittenUnder(ruleContext.TypeChecker, node.Parent,
							ruleContext.TypeChecker.GetSymbolAtLocation(node.Name()))
					}}
				},
			}
			rule_testing.RunTyped(test, probe, "subject.ts", "export function write(value: unknown, other: unknown, "+
				"list: unknown[], row: Record<string, unknown>): unknown {\n    "+row.statement+
				"\n    return [value, other, list, row];\n}\n")
			if asked != 1 || written != row.isWritten {
				test.Errorf("%s: asked %d times and answered %t, want once and %t", row.statement, asked, written,
					row.isWritten)
			}
		})
	}
}

// TestAssignedValueIsAPlainAssignmentsAlone: a plain `=` gives its target its right side, through any wrapper and as a
// value of its own. No other write says what the name holds after it: a compound one, an update, a loop, a pattern,
// or a default in one, which the list may override.
func TestAssignedValueIsAPlainAssignmentsAlone(test *testing.T) {
	test.Parallel()
	for name, row := range map[string]struct {
		statement string
		assigned  string
	}{
		"plain":                     {"value = given;", "given"},
		"parentheses":               {"(value) = given;", "given"},
		"through a cast":            {"(value as unknown) = given;", "given"},
		"through nested wrappers":   {"((value as unknown)! satisfies unknown) = given;", "given"},
		"inside an argument's list": {"use([value = given]);", "given"},
		"a compound assignment":     {"value += given;", ""},
		"a logical assignment":      {"value ??= given;", ""},
		"an update":                 {"value++;", ""},
		"a loop":                    {"for(value of given) {}", ""},
		"an array pattern":          {"[value] = given;", ""},
		"an object pattern":         {"({ value } = given);", ""},
		"an element's default":      {"[value = given] = [];", ""},
		"a property's default":      {"({ at: value = given } = {});", ""},
		"a read":                    {"other = value;", ""},
	} {
		test.Run(name, func(test *testing.T) {
			test.Parallel()
			var answers []string
			probe := rule.Rule[rule.NoOptions]{
				Name: "probe/assigned-value",
				Run: func(rule.Context, rule.Given[rule.NoOptions]) rule.Listeners {
					return rule.Listeners{ast.KindIdentifier: func(node *ast.Node) {
						if node.Text() != "value" {
							return
						}
						answer := ""
						if assigned := AssignedValue(node); assigned != nil {
							answer = assigned.Text()
						}
						answers = append(answers, answer)
					}}
				},
			}
			rule_testing.Run(test, probe, "subject.ts", row.statement)
			if len(answers) != 1 || answers[0] != row.assigned {
				test.Errorf("%s: answered %q, want %q once", row.statement, answers, row.assigned)
			}
		})
	}
}

// TestSymbolWrittenUnderFailsClosedOnANilSymbol: a binding the checker couldn't name reads as written, so a caller
// asking whether it may trust the binding is told no. The answer comes before the checker or the node is read.
func TestSymbolWrittenUnderFailsClosedOnANilSymbol(test *testing.T) {
	test.Parallel()
	if !SymbolWrittenUnder(nil, nil, nil) {
		test.Fatal("a nil symbol read as never written, want written")
	}
}
