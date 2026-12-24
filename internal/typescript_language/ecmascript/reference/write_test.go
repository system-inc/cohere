package reference_test

import (
	"testing"

	"github.com/microsoft/TypeScript/tsc/shim/ast"
	"github.com/system-inc/cohere/internal/typescript_language/ecmascript/reference"
	"github.com/system-inc/cohere/internal/typescript_language/rule"
	"github.com/system-inc/cohere/internal/typescript_language/rule_testing"
)

// answerFor drives WritesToBinding over every occurrence of `target` in a source and returns the
// answers in source order, so a test asserts what the function said about real parsed nodes rather
// than about a synthesized tree.
func answerFor(test *testing.T, source string, target string) []bool {
	test.Helper()
	var answers []bool
	rule_testing.Run(test, rule.Rule[rule.NoOptions]{
		Name: "write-probe",
		Run: func(ruleContext rule.Context, options rule.Given[rule.NoOptions]) rule.Listeners {
			return rule.Listeners{
				ast.KindIdentifier: func(node *ast.Node) {
					if node.Text() != target {
						return
					}
					// The declaration's own name is not an occurrence anyone asks about.
					if node.Parent != nil && node.Parent.Kind == ast.KindVariableDeclaration {
						return
					}
					answers = append(answers, reference.WritesToBinding(node))
				},
			}
		},
	}, "probe.ts", source)
	return answers
}

func expectOne(test *testing.T, source string, want bool) {
	test.Helper()
	got := answerFor(test, "let a, b, c, d, o, xs, foo;\n"+source, "a")
	if len(got) != 1 {
		test.Fatalf("%q: expected exactly one occurrence of `a`, got %d", source, len(got))
	}
	if got[0] != want {
		test.Errorf("%q: WritesToBinding = %v, want %v", source, got[0], want)
	}
}

// TestPlainWrites covers each way of writing a name with nothing around it but parentheses or a pattern.
func TestPlainWrites(test *testing.T) {
	test.Parallel()
	for _, source := range []string{
		"a = 1;",
		"a += 1;",
		"a ??= 1;",
		"a ||= 1;",
		"a &&= 1;",
		"a++;",
		"++a;",
		"a--;",
		"--a;",
		"for (a of xs) {}",
		"for (a in xs) {}",
		"[a] = xs;",
		"({a} = o);",
		"({b: a} = o);",
		"(a) = 1;",
		"((a)) = 1;",
	} {
		expectOne(test, source, true)
	}
}

// TestReads covers occurrences that name the binding without assigning to it, in the places a write could
// stand.
func TestReads(test *testing.T) {
	test.Parallel()
	for _, source := range []string{
		"foo(a);",
		"b = a;",
		"a.x = 1;",
		"foo(...a);",
		"const xs2 = [...a];",
		"const o2 = {...a};",
		"foo([a]);",
		"foo({a});",
		"typeof a;",
		"delete a.b;",
		"for (const k in a) {}",
		"for (const k of a) {}",
		// The default-value position, which upstream carries as a clean case for no-const-assign.
		"({ files = a } = o);",
		// A computed key names the property to take rather than the binding to write.
		"({[a]: b} = o);",
		// A key merely names a property.
		"({a: b} = o);",
		// The name side of a property access. `o.a = 1` writes to a property of `o`; the identifier
		// `a` names a member and no binding called `a` is touched. Note `a.x = 1` above covers the
		// object side, which is a read; this is the other half.
		//
		// Read as a write, every rule in this family would report any property write whose member
		// name collides with a binding it watches: `no-global-assign` gave hundreds of findings on
		// our own tree that way against oxlint's 0, nearly all of them `document.cookie = ...`.
		"o.a = 1;",
		"o.a += 1;",
		"foo.bar.a = 1;",
		"this.a = 1;",
	} {
		expectOne(test, source, false)
	}
}

// TestRestElementsInAssignmentTargets: a rest element is written wherever it sits in a pattern, which
// `ast.IsWriteAccess` reads as no write.
func TestRestElementsInAssignmentTargets(test *testing.T) {
	test.Parallel()
	for _, source := range []string{
		"[...a] = xs;",
		"({...a} = o);",
		"[b, ...a] = xs;",
		"({b, ...a} = o);",
		"[[...a]] = xs;",
		"[{...a}] = xs;",
		"({x: [...a]} = o);",
		"({x: {...a}} = o);",
		"for ([...a] of xs) {}",
		"for ({...a} of xs) {}",
		// The deepest case either upstream corpus carries: `a` sits under spread, array, spread,
		// array before reaching the assignment. A climb that walked only spreads stopped at the
		// inner array literal and got that literal's answer, which is false precisely because it is
		// reached through a spread.
		"[b, c, ...[d, ...a]] = [1,2,3,4,5];",
		"[, {foo: b, ...a}] = foo();",
	} {
		expectOne(test, source, true)
	}
}

// TestParenthesizedRestTargets: a parenthesis directly around a rest element's name changes nothing. Node
// confirms both are real writes: `[...(a)] = [1,2]` leaves a as [1,2], and `({...(a)} = o)` leaves a
// holding the whole object.
func TestParenthesizedRestTargets(test *testing.T) {
	test.Parallel()
	expectOne(test, "[...(a)] = xs;", true)
	expectOne(test, "({...(a)} = o);", true)
	// A parenthesis further up the chain.
	expectOne(test, "([...a]) = xs;", true)
}

// TestWritesThroughAWrapper: TypeScript erases `as`, `<T>`, `satisfies` and `!` around the target of a write, so each
// writes the name inside it when it runs, however the write is written.
func TestWritesThroughAWrapper(test *testing.T) {
	test.Parallel()
	for _, source := range []string{
		"(a as unknown) = 1;",
		"(<unknown>a) = 1;",
		"(a satisfies unknown) = 1;",
		"a! = 1;",
		"((<unknown>(a as unknown))! satisfies unknown) = 1;",
		"(a as number) += 1;",
		"(a as number)++;",
		"--(a as number);",
		"[(a as unknown)] = xs;",
		"[(a as unknown) = 1] = xs;",
		"[...(a as unknown[])] = xs;",
		"({b: (a as unknown)} = o);",
		"({...(a as object)} = o);",
		"for ((a as unknown) of xs) {}",
		"for ((a as string) in xs) {}",
	} {
		expectOne(test, source, true)
	}
}

// TestReadsThroughAWrapper: a wrapper around a name that nothing writes stays a read, and so does one around a name
// whose member is written.
func TestReadsThroughAWrapper(test *testing.T) {
	test.Parallel()
	for _, source := range []string{
		"foo(a as unknown);",
		"b = (a as unknown);",
		"(a as {x: unknown}).x = 1;",
		"(a as unknown[])[0] = 1;",
		"[b = (a as unknown)] = xs;",
		"({[a as string]: b} = o);",
		"const xs2 = [...(a as unknown[])];",
		"for (b of (a as unknown[])) {}",
		"-(a as number);",
	} {
		expectOne(test, source, false)
	}
}

// TestSpreadOutsideAnAssignmentStaysARead: a spread in a value position sits in the same literals a pattern
// does, and a call or a declaration around them writes nothing.
func TestSpreadOutsideAnAssignmentStaysARead(test *testing.T) {
	test.Parallel()
	for _, source := range []string{
		"foo(...[...a]);",
		"const xs2 = [b, ...a];",
		"const o2 = {b, ...a};",
		"foo({x: [...a]});",
		"const o3 = {x: {...a}};",
	} {
		expectOne(test, source, false)
	}
}

// TestNilIsNotAWrite covers the guard a shared function needs and a rule-local one did not: inside
// a rule the identifier always came from a walk, and on a shelf any caller can pass anything.
func TestNilIsNotAWrite(test *testing.T) {
	test.Parallel()
	if reference.WritesToBinding(nil) {
		test.Error("WritesToBinding(nil) = true, want false")
	}
}

// TestShorthandPropertyPositions pins the two slots of a shorthand property. A shorthand carries the
// identifier in Name(), which is written, or in ObjectAssignmentInitializer, a default value, which is
// read.
//
// Verified with node: `let a = "ORIGINAL"; ({ files = a } = {})` leaves a untouched. It is also
// upstream's own clean case for no-const-assign.
func TestShorthandPropertyPositions(test *testing.T) {
	test.Parallel()
	// Name() position: the binding is what gets written.
	expectOne(test, "({a} = o);", true)
	// ObjectAssignmentInitializer position: the binding supplies a default and is only read.
	expectOne(test, "({ files = a } = o);", false)
	// Both positions in one statement, so the two answers are produced by one parse.
	got := answerFor(test, "let a, b, o;\n({ a, files = b } = o);", "a")
	if len(got) != 1 || !got[0] {
		test.Errorf("({ a, files = b } = o): write position answered %v, want [true]", got)
	}
	got = answerFor(test, "let a, b, o;\n({ a, files = b } = o);", "b")
	if len(got) != 1 || got[0] {
		test.Errorf("({ a, files = b } = o): default position answered %v, want [false]", got)
	}
}

// TestDefaultValuesInOtherPatterns covers the same read-not-write question in the array and nested
// forms, so the discrimination is not pinned only to the object shorthand.
func TestDefaultValuesInOtherPatterns(test *testing.T) {
	test.Parallel()
	// An array element default. `a` supplies the fallback and is read.
	expectOne(test, "[b = a] = xs;", false)
	// A property-value default.
	expectOne(test, "({x: b = a} = o);", false)
	// The written binding in the same statement is still a write.
	got := answerFor(test, "let a, b, o, xs;\n[a = b] = xs;", "a")
	if len(got) != 1 || !got[0] {
		test.Errorf("[a = b] = xs: target answered %v, want [true]", got)
	}
}

// TestIsUpdateOperator covers the two operators that write back and a sample of those that do not.
func TestIsUpdateOperator(test *testing.T) {
	test.Parallel()
	for _, testCase := range []struct {
		operator ast.Kind
		want     bool
	}{
		{ast.KindPlusPlusToken, true},
		{ast.KindMinusMinusToken, true},
		{ast.KindMinusToken, false},
		{ast.KindPlusToken, false},
		{ast.KindExclamationToken, false},
		{ast.KindTildeToken, false},
		{ast.KindTypeOfKeyword, false},
	} {
		if got := reference.IsUpdateOperator(testCase.operator); got != testCase.want {
			test.Errorf("IsUpdateOperator(kind %d) = %v, want %v", int(testCase.operator), got, testCase.want)
		}
	}
}
