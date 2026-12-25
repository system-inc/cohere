package core

import (
	"strings"
	"testing"

	"github.com/system-inc/cohere/internal/typescript_language/rule"
	"github.com/system-inc/cohere/internal/typescript_language/rule_testing"
)

// The rules here write a statement whose first character can go on with the line above, and ask one guard whether to
// put a semicolon in front (semicolon_insertion). It has its own tests over every kind of statement; these show that
// each rule asks it, for a statement under open code, for one that is another's whole body, and for one that isn't
// the start of a statement.

// joiningDeclarations is what the sources below read.
const joiningDeclarations = "declare let word: string, size: number, isOpen: boolean;\n" +
	"declare const words: string[];\ndeclare function read(...values: unknown[]): { size: number };\n"

// joiningRule is one of the rules, by how a fixture runs it.
type joiningRule struct {
	run func(test *testing.T, source string) rule_testing.Result
	// call is what the rule reports, and written what its repair makes of it, with no semicolon.
	call, written string
}

func joiningRun[Options any](subject rule.Rule[Options]) func(*testing.T, string) rule_testing.Result {
	return func(test *testing.T, source string) rule_testing.Result {
		test.Helper()
		return rule_testing.RunTyped(test, subject, "/repository/source/Joining.ts", source)
	}
}

var joiningRules = map[string]joiningRule{
	"prefer-object-spread": {joiningRun(PreferObjectSpread), "Object.assign({}, read())", "({ ...read()})"},
	"prefer-template":      {joiningRun(PreferTemplate), "'a' + read(1)", "`a${  read(1)}`"},
	"prefer-exponentiation-operator": {
		joiningRun(PreferExponentiationOperator), "Math.pow(-size, 2)", "(-size)**2",
	},
	"no-array-constructor":  {joiningRun(NoArrayConstructor), "Array(1, 2)", "[1, 2]"},
	"no-object-constructor": {joiningRun(NoObjectConstructor), "Object()", "({})"},
	"require-await":         {joiningRun(RequireAwait), "async () => { read(); }", "() => { read(); }"},
	"require-await, with a type parameter": {
		joiningRun(RequireAwait), "async <Item>(item: Item) => read(item)", "<Item>(item: Item) => read(item)",
	},
}

// repairedOnce is source after the one repair the rule offers for it, a fix or a suggestion.
func repairedOnce(test *testing.T, subject joiningRule, source string) string {
	test.Helper()
	result := subject.run(test, source)
	if len(result.Diagnostics) != 1 {
		test.Fatalf("%d findings, want 1 over\n%s", len(result.Diagnostics), source)
	}
	repair := result.Diagnostics[0].Fixes
	if len(repair) == 0 && len(result.Diagnostics[0].Suggestions) == 1 {
		repair = result.Diagnostics[0].Suggestions[0].Fixes
	}
	if len(repair) == 0 {
		test.Fatalf("no repair for\n%s", source)
	}
	written := result.SourceFile.Text()
	for index := len(repair) - 1; index >= 0; index-- {
		written = written[:repair[index].Range.Pos()] + repair[index].Text + written[repair[index].Range.End():]
	}
	return strings.TrimPrefix(strings.TrimSuffix(written, "\n"), joiningDeclarations)
}

func TestARepairNeitherJoinsTwoStatementsNorEmptiesABody(test *testing.T) {
	test.Parallel()
	for name, subject := range joiningRules {
		for _, row := range []struct {
			place string
			// before stands in front of the call, after behind it.
			before, after string
			isApart       bool
		}{
			{"under a call", "read()\n", "", true},
			{"under a declaration", "let page = word\n", "", true},
			{"under an object", "let page = { size }\n", "", true},
			{"under a function's end", "function turn() {}\n", "", false},
			{"under an arrow's end", "const turn = () => {}\n", "", false},
			{"under a semicolon", "read();\n", "", false},
			{"under a postfix operator", "size++\n", "", strings.HasSuffix(name, "type parameter")},
			{"the body of a while loop", "read()\nwhile (isOpen) ", ";", false},
			{"the body of a while loop, on its own line", "read()\nwhile (isOpen)\n    ", ";", false},
			{"the body of a for loop", "read()\nfor (const page of words) ", ";", false},
			{"the body of a do loop", "read()\ndo ", "; while (isOpen)", false},
			{"the body of an if", "read()\nif (isOpen) ", "; else read()", false},
			{"the body of an else", "read()\nif (isOpen) read(); else ", ";", false},
			{"in a block", "read()\nwhile (isOpen) { ", "; }", false},
			{"behind a label", "read()\npage: ", ";", false},
		} {
			test.Run(name+", "+row.place, func(test *testing.T) {
				test.Parallel()
				semicolon := ""
				if row.isApart {
					semicolon = ";"
				}
				got := repairedOnce(test, subject, joiningDeclarations+row.before+subject.call+row.after)
				if want := row.before + semicolon + subject.written + row.after; got != want {
					test.Errorf("the repair writes\n%s\nwant\n%s", got, want)
				}
			})
		}
	}
}

// `async` goes with no semicolon in its place unless it is the first word of a statement or a class member: under a
// line with no semicolon, the one in `const turn = ;() => { … }` wouldn't parse.
func TestRequireAwaitWritesNoSemicolonInsideAStatement(test *testing.T) {
	test.Parallel()
	subject := joiningRules["require-await"]
	for source, want := range map[string]string{
		"read()\nconst turn = async () => { read(); }":        "read()\nconst turn = () => { read(); }",
		"read()\nread(async () => { read(); })":               "read()\nread(() => { read(); })",
		"read()\nconst turn = { async [word]() { read(); } }": "read()\nconst turn = { [word]() { read(); } }",
		"class Shelf {\n    size = 1\n    static async [word]() { read(); }\n}": "class Shelf {\n    size = 1\n" +
			"    static [word]() { read(); }\n}",
		"class Shelf {\n    size = 1\n    turn = async () => { read(); }\n}": "class Shelf {\n    size = 1\n" +
			"    turn = () => { read(); }\n}",
		"class Shelf {\n    size = 1\n    async [word]() { read(); }\n}": "class Shelf {\n    size = 1\n" +
			"    ;[word]() { read(); }\n}",
	} {
		if got := repairedOnce(test, subject, joiningDeclarations+source); got != want {
			test.Errorf("the repair writes\n%s\nwant\n%s", got, want)
		}
	}
}
