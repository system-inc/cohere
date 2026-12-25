package semicolon_insertion

import (
	"testing"

	"github.com/microsoft/TypeScript/tsc/shim/ast"
	"github.com/microsoft/TypeScript/tsc/shim/core"
	"github.com/microsoft/TypeScript/tsc/shim/parser"
)

func parse(text string) *ast.SourceFile {
	return parser.ParseSourceFile(ast.SourceFileParseOptions{FileName: "/Fixture.ts"}, text, core.ScriptKindTS)
}

// beginnings are statements by the first character a repair may give one.
var beginnings = map[byte]string{
	'(': "(one)", '[': "[one, two]", '`': "`one`", '/': "/one/g.two", '<': "<One>(one: One) => one",
}

// statementsBefore is code a statement may stand under, with no semicolon at its end unless the row is about one.
var statementsBefore = []string{
	"one", "one()", "one.two", "one[0]", "one!", "'one'", "`one`", "1", "/one/", "(one)", "[one]", "one = { two: 1 }",
	"one = function() {}", "one = class {}", "one = () => {}", "one = () => two", "one = () => ({})", "async () => {}",
	"one++", "one--", "++one", "-one", "!one", "typeof one", "void one", "delete one.two", "new One", "new One()",
	"one ? two : three", "one ? two : () => {}", "one, two", "one + two", "one as One", "one satisfies One",
	"one || two as One", "one = two++", "one;", "one = () => {};",
	"let one", "let one: One", "let one = two", "let one = two, three", "let one, two = three", "let one = {}",
	"let one = two as One", "let one = () => {}", "const one = function() {}", "let one = two;", "var one = two++",
	"if (one) two", "if (one) two; else three", "if (one) {} else three", "if (one) two; else {}", "if (one) {}",
	"while (one) two", "while (one) {}", "do two; while (one)", "for (;;) one", "for (const one of two) three",
	"for (const one in two) {}", "one: two", "one: while (two) three()",
	"{}", "{ one }", "function one() {}", "class One {}", "interface One {}", "enum One {}", "namespace One {}",
	"type One = Two", "type One = typeof two", "declare function one(): void", "declare const one: One", "debugger",
	"switch (one) {}", "try {} catch {}", "throw one", ";",
	"import 'one'", "import one from 'one'", "import one = two.three", "import one = require('one')", "export {}",
	"export * from 'one'", "export default one", "export default function() {}", "export default class {}",
	"export default () => {}", "export const one = two",
}

// isJoined is the parser's own answer: whether code, with beginning on the line after it, is anything but the two
// statements it was meant to be.
func isJoined(test *testing.T, before string, beginning string, open string, end string) bool {
	test.Helper()
	sourceFile := parse(open + before + "\n" + beginning + end)
	if len(sourceFile.Diagnostics()) > 0 {
		return true
	}
	statements := sourceFile.Statements.Nodes
	if open != "" {
		statements = statements[0].Body().Statements()
	}
	return len(statements) != 2
}

// TestTheGuardAgreesWithTheParser asks the parser what each beginning does under each statement, with the statement as
// a rule finds it, before the repair gives it that beginning.
func TestTheGuardAgreesWithTheParser(test *testing.T) {
	test.Parallel()
	joined, apart := 0, 0
	for _, before := range statementsBefore {
		statements := parse(before + "\nfound()").Statements.Nodes
		if len(statements) != 2 {
			test.Fatalf("%q has %d statements with a call under it, want 2", before, len(statements))
		}
		found := statements[1].AsExpressionStatement().Expression
		for first, beginning := range beginnings {
			want := isJoined(test, before, beginning, "", "")
			if want {
				joined++
			} else {
				apart++
			}
			if got := NeededBefore(found, first); got != want {
				test.Errorf("%q over %q: a semicolon is needed: %v, want %v", before, beginning, got, want)
			}
		}
	}
	if joined < 100 || apart < 100 {
		test.Errorf("%d pairs join and %d don't, so one side is hardly asked", joined, apart)
	}
}

// Statements only a function holds.
func TestTheGuardAgreesWithTheParserInsideAFunction(test *testing.T) {
	test.Parallel()
	const open = "async function* outer() {\n"
	const end = "\n}"
	for _, before := range []string{
		"return", "return one", "return () => {}", "yield", "yield one", "yield* one", "one = yield", "await one",
		"yield () => {}",
	} {
		statements := parse(open + before + "\nfound()" + end).Statements.Nodes[0].Body().Statements()
		found := statements[len(statements)-1].AsExpressionStatement().Expression
		for first, beginning := range beginnings {
			want := isJoined(test, before, beginning, open, end)
			if got := NeededBefore(found, first); got != want {
				test.Errorf("%q over %q: a semicolon is needed: %v, want %v", before, beginning, got, want)
			}
		}
	}
}

// A statement that is another's body, or the first where it stands, has nothing open before it, whatever stands over
// that other statement.
func TestNoSemicolonStandsWhereNothingIsOpen(test *testing.T) {
	test.Parallel()
	for _, source := range []string{
		"found()", "one\nwhile (two) found()", "one\nif (two) found()", "one\nif (two) three(); else found()",
		"one\nfor (;;) found()", "one\nfor (const two of three) found()", "one\nfor (const two in three) found()",
		"one\ndo found(); while (two)", "one\ntwo: found()", "one\nwith (two) found()", "one\n{ found() }",
		"one\nfunction two() { found() }", "switch (one) { case two: found() }", "switch (one) { default: found() }",
		"namespace One { found() }", "one\ntwo = found()", "one\ntwo(found())", "one\n(found())",
	} {
		var found *ast.Node
		var visit func(node *ast.Node) bool
		visit = func(node *ast.Node) bool {
			if node.Kind == ast.KindCallExpression && node.AsCallExpression().Expression.Kind == ast.KindIdentifier &&
				node.AsCallExpression().Expression.Text() == "found" {
				found = node
			}
			return node.ForEachChild(visit)
		}
		parse(source).AsNode().ForEachChild(visit)
		if found == nil {
			test.Fatalf("%q has no call of found", source)
		}
		for first := range beginnings {
			if NeededBefore(found, first) {
				test.Errorf("%q: a semicolon is asked for before %q", source, first)
			}
		}
	}
}

// TestTheEndADeclarationNeedsAgreesWithTheParser asks the parser what stands behind a type and behind an exported
// value, each written where a brace ended the statement before.
func TestTheEndADeclarationNeedsAgreesWithTheParser(test *testing.T) {
	test.Parallel()
	for ending, isExpression := range map[string]bool{
		"type One = { two: 3 }": false, "type One = object": false, "type One = Two": false, "type One = Two<3>": false,
		"type One = {} & Two": false, "export default One": true,
	} {
		for _, behind := range []string{
			"\nfound()", " found()", "\n(found)()", "\n[found]", "\n`found`",
			"\n/found/g.one", "\n<One>(one: One) => one",
			"\n+found", "\n-found", "\n++found", "\n--found",
			"\n!found", "\n'found'", "\n{ found }", " // why\nfound()",
			" /* why\n*/ found()", " /* why */ found()", " const one = 1", "\nconst one = 1", " type Three = 4",
			"\u2028found()", "\n@found class Two {}", "\nimport 'found'",
		} {
			joined, apart := parse(ending+behind), parse(ending+";"+behind)
			if len(apart.Diagnostics()) > 0 {
				test.Fatalf("%q doesn't parse with a semicolon behind %q", behind, ending)
			}
			want := len(joined.Diagnostics()) > 0 || len(joined.Statements.Nodes) != len(apart.Statements.Nodes)
			if got := NeededBehind(ending+behind, len(ending), isExpression); got != want {
				test.Errorf("%q behind %q: a semicolon is needed: %v, want %v", behind, ending, got, want)
			}
		}
		for _, behind := range []string{"", "\n", ";", " ; found()", " }", "\n}", " // why"} {
			if NeededBehind(ending+behind, len(ending), isExpression) {
				test.Errorf("%q behind %q: a semicolon is asked for, and it has ended", behind, ending)
			}
		}
	}
}

// Only what can go on with the code above asks for a semicolon.
func TestOtherBeginningsNeedNoSemicolon(test *testing.T) {
	test.Parallel()
	found := parse("one\nfound()").Statements.Nodes[1].AsExpressionStatement().Expression
	for _, first := range []byte("a1'\"{;") {
		if NeededBefore(found, first) {
			test.Errorf("a semicolon is asked for before %q", first)
		}
	}
	for text, want := range map[string]bool{
		"\n[one]": true, "\n(one)": true, "\n`one`": true, " // why\n[one]": true, "": false, "\n": false,
		"\none": false, ";\n[one]": false, ", one = 1": false, "\n}": false, "\n/one/": false,
	} {
		const typed = "const one = [] as One"
		if got := NeededWithoutType(typed+text, len(typed)); got != want {
			test.Errorf("%q behind a type: a semicolon is needed: %v, want %v", text, got, want)
		}
	}
}
