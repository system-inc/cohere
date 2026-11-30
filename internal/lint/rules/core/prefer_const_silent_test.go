package core

import (
	"testing"

	"github.com/system-inc/cohere/internal/lint/testing"
)

// TestPreferConstStaysSilent is where this rule earns its keep.
//
// The inversion note on PreferConst applies to every case here: this rule reports the absence of a
// write, so each of these is a write category that, if the rule fails to see it, becomes a false
// positive on correct code carrying a fix that breaks the file. They are not "cases upstream also
// declines"; they are the rule's entire safety margin.
func TestPreferConstStaysSilent(test *testing.T) {
	test.Parallel()

	cases := []struct {
		name       string
		sourceText string
	}{
		// Not a `let` at all.
		{"a var", "var x = 0;"},
		{"a const", "const x = 0;"},
		{"a using binding", "using resource = fn();"},
		{"an await using binding", "await using resource = fn();"},

		// Declared and never written: there is nothing to convert to, since `const` needs a value.
		{"a bare let with no write", "let x;"},

		// The write categories, one per shape.
		{"a plain reassignment", "let x = 0; x = 1;"},
		{"a compound assignment after the write", "let x; x = 0; x += 1;"},
		{"a self-referential reassignment", "let x; x = 0; x = x + 1;"},
		{"a prefix update in a for head", "let a; for (;; ++a);"},
		{"a prefix update inside a call", "let a; for (const x of [1,2,3]) { foo(++a); }"},
		{"a prefix update inside a function", "let a; function foo() { bar(++a); }"},
		{"a write in a for-in head", "for (let i in [1,2,3]) { i = 0; }"},
		{"a write in a for-of head", "for (let x of [1,2,3]) { x = 0; }"},
		{"a bare for-of target", "let x; for (x of array) { x; }"},

		// Writes the enclosing construct makes conditional or repeated.
		{"a write in a nested block", "let x; { x = 0; } foo(x);"},
		{"a write in a nested block then read there", "let x; { x = 0; foo(x); }"},
		{"a write in a while condition", "let a; while (a = foo());"},
		{"a write in a do-while condition", "let a; do {} while (a = foo());"},
		{"a write in a for condition", "let a; for (; a = foo(); );"},
		{"a write inside an if", "let a; if (true) a = 0; foo(a);"},
		{"a write inside a for-of body", "let x; for (const a of [1,2,3]) { x = foo(); bar(x); }"},
		{"a guarded write inside a loop", "let a; for (const x of [1,2,3]) { if (a) {} a = foo(); }"},
		{"a logical write inside a loop", "let a; for (const x of [1,2,3]) { a = a || foo(); bar(a); }"},

		// Writes from a nested function, which may run any number of times.
		{"a write from a function declaration", "let a; function foo() { if (a) {} a = bar(); }"},
		{"a logical write from a function", "let a; function foo() { a = a || bar(); baz(a); }"},
		{
			"a deferred write from a function",
			"let id;\nfunction foo() {\n  if (typeof id !== 'undefined') {\n    return;\n  }\n  id = setInterval(() => {}, 250);\n}\nfoo();\n",
		},
		{"a write into a static block from outside", "let a; class C { static { a = 1; } }"},

		// Two writes, where neither can be the initializer.
		{"two writes in a static block", "class C { static { let a = 1; a = 2; } }"},
		{"an initializer and two writes", "class C { static { let a; a = 1; a = 2; } }"},
		{"a conditional write in a static block", "class C { static { let a; if (foo) { a = 1; } } }"},
		{"an unbraced conditional write in a static block", "class C { static { let a; if (foo) a = 1; } }"},
		{
			"a conditional destructuring write in a static block",
			"class C { static { let a, b; if (foo) { ({ a, b } = foo); } } }",
		},
		{"an unbraced conditional destructuring write", "class C { static { let a, b; if (foo) ({ a, b } = foo); } }"},

		// Function shapes that are not conversions.
		{"a var inside a function", "(function() { var x = 0; })();"},
		{"a bare let inside a function", "(function() { let x; })();"},
		{"a write in a nested block inside a function", "(function() { let x; { x = 0; } foo(x); })();"},
		{"a reassignment inside a function", "(function() { let x = 0; x = 1; })();"},
		{"a const inside a function", "(function() { const x = 0; })();"},
		{"a parameter default", "(function(x = 0) { })();"},
		{"a write in a nested block then read, inside a function", "(function() { let x; { x = 0; foo(x); } })();"},
		{
			"a write inside a loop inside a function",
			"(function() { let x; for (const a of [1,2,3]) { x = foo(); bar(x); } })();",
		},

		// A classic for head with a written counter.
		{"a for head whose counter is updated", "for (let i = 0, end = 10; i < end; ++i) {}"},
		{"the same inside a function", "(function() { for (let i = 0, end = 10; i < end; ++i) {} })();"},

		// Destructuring assignment writes. These are the shapes where a write detector goes short.
		{"a shorthand destructuring write", "let a; { let b; ({ a, b } = obj); }"},
		{"an array destructuring write", "let a; { let b; ([ a, b ] = obj); }"},
		{"a shorthand destructuring write with a var", "var a; { var b; ({ a, b } = obj); }"},
		{"an array destructuring write with a var", "var a; { var b; ([ a, b ] = obj); }"},
		{"a shorthand write reaching a parameter", "\n(function (a) {\n  let b;\n  ({ a, b } = obj);\n})();\n"},
		{"an array write reaching a parameter", "\n(function (a) {\n  let b;\n  ([ a, b ] = obj);\n})();\n"},

		// A destructuring target mixing a member expression with a binding. `const` cannot be
		// initialized from a pattern that also writes a property, so upstream leaves all of these.
		{"a member expression beside a binding", "let predicate; [typeNode.returnType, predicate] = foo();"},
		{"a member expression beside a rest binding", "let predicate; [typeNode.returnType, ...predicate] = foo();"},
		{"a member expression with a hole", "let predicate; [typeNode.returnType,, predicate] = foo();"},
		{"a member expression with a default", "let predicate; [typeNode.returnType=5, predicate] = foo();"},
		{"a nested member expression with a default", "let predicate; [[typeNode.returnType=5], predicate] = foo();"},
		{"a nested pattern holding both", "let predicate; [[typeNode.returnType, predicate]] = foo();"},
		{"a binding nested beside a member expression", "let predicate; [typeNode.returnType, [predicate]] = foo();"},
		{"both nested after a hole", "let predicate; [, [typeNode.returnType, predicate]] = foo();"},
		{"an object pattern nested after a hole", "let predicate; [, {foo:typeNode.returnType, predicate}] = foo();"},
		{"an object rest nested after a hole", "let predicate; [, {foo:typeNode.returnType, ...predicate}] = foo();"},
		{"a property write beside a binding", "let a; const b = {}; ({ a, c: b.c } = func());"},

		// Written after being destructured out.
		{"an array hole binding written later", "const x = [1,2]; let y; [,y] = x; y = 0;"},
		{"two hole bindings written later", "const x = [1,2,3]; let y, z; [y,,z] = x; y = 0; z = 0;"},

		// Block 5: shapes upstream added as regressions.
		{
			"a write in a logical expression the return depends on",
			"function example() {\n  let value;\n  return someCheck() && (value = getValue());\n}\n",
		},
		{
			"a write inside an array literal argument",
			"let t;\nconst r = await Promise.race([ a(), (t = b()) ]);\nt.cancel();\n",
		},
		{
			"a write in a for condition with no initializer",
			"for (let match; (match = REGEX.exec(line)); ) {\n  handle(match);\n}",
		},
		{
			"the same with a type annotation",
			"for (let match: string[]; (match = REGEX.exec(line)); ) {\n  handle(match);\n}",
		},

		// Ours, not upstream's. Each covers a write category the task named and the imported corpus
		// does not separate, because upstream's semantic layer classifies them all as is_write()
		// and so never has to enumerate them.
		//
		// A rest element in a destructuring assignment target. `ast.IsWriteAccess` returns `false`
		// for these, measured; without the spread arms in writesToBinding the rule reports `w` as
		// never reassigned and offers a fix that produces a const it then writes to.
		// These carry an initializer, and that is the whole point of them. With one the test is
		// `len(writes) == 0` and nothing else runs, so the rest arm is the only thing standing
		// between correct code and a finding that rewrites it into a const it then writes to. A
		// mutation stubbing isRestTargetOfAssignment to false survived the whole suite until these
		// existed. Without an initializer the same write is the one that initializes, and ESLint
		// reports it: those shapes are in TestPreferConstReportsADestructuringWrite.
		{"an initialized array rest target", "let w = 1; [...w] = [];"},
		{"an initialized object rest target", "let w = 1; ({...w} = {});"},
		{"an initialized rest after another element", "let w = 1; [a, ...w] = [];"},
		{"an initialized rest nested in a property value", "let w = 1; ({ x: [...w] } = {});"},

		// A parenthesis directly around the identifier, which is the shape the rule's own write
		// detector missed until the detector was lifted onto the shelf. Both are real writes: node
		// reports `w` holding [1,2] after `[...(w)] = [1,2]`, and the const form throws
		// `TypeError: Assignment to constant variable`. So the rule reporting these as convertible
		// proposed a fix that produces code which cannot run.
		//
		// The unparenthesized siblings three lines above were always correct, which is what made
		// this invisible: every fixture anyone thought to write used the bare form.
		{"an initialized parenthesized array rest target", "let w = 1; [...(w)] = [];"},
		{"an initialized parenthesized object rest target", "let w = 1; ({...(w)} = {});"},

		// An assignment that is not the whole of its statement runs only as its expression allows,
		// and cannot become a declaration where it stands. The `||` and chained shapes reported
		// before initializingAssignment, because the climb it replaced passed through any binary
		// expression on the way up to the statement.
		{"a write a logical or guards", "let x; foo() || (x = 0);"},
		{"a write a logical and guards", "let x; foo() && (x = 0); bar(x);"},
		{"a write inside a chained assignment", "let x; y = x = 0;"},
		{"a write after a comma", "let x; foo(), x = 0;"},
		{"a write under a label", "let x; label: x = 0;"},
		{"a write as an argument", "let x; foo(x = 0);"},

		// Destructuring assignments whose pattern cannot become a declaration here.
		{"a destructuring write in a nested block", "let a; { [a] = xs; }"},
		{"a destructuring write under an if", "let a; if (c) [a] = xs;"},
		{"a destructuring write as a value", "let a; const b = [a] = xs;"},
		{"a destructuring for-of target", "let a; for ({a} of xs) {}"},
		{"an array destructuring for-of target", "let a; for ([a] of xs) {}"},
		{"a default inside an array argument", "let a; foo([a = 0]);"},
		{"a default inside a bare array", "let a; [a = 0];"},
		// The first three and the import are departures from ESLint, which reads only the pattern's
		// top level and lets a same-scope `var`, function or import through. Each fails toward
		// silence, since the declaration ESLint's finding invites would redeclare the name.
		{"a pattern writing a var too", "var v; let a; [a, v] = foo();"},
		{"a pattern writing a function too", "function g() {} let a; [a, g] = foo();"},
		{"a pattern writing an import too", "import { i } from 'm'; let a; [a, i] = foo();"},
		{"a nested pattern writing an outer let", "let o; { let a; [[o, a]] = foo(); }"},
		{"a pattern writing an outer let", "let o; { let a; [o, a] = foo(); }"},
		{"a pattern writing a lib global", "let a; [a, escape] = xs;"},
		{"a pattern writing a property in a default", "let a; [a = 0, o.p] = foo();"},
		{"a pattern whose object rest is a property", "let a; ({a, ...o.p} = obj);"},
		// A departure: ESLint's member test does not descend into an array's rest element, so it
		// reports `a` here and invites `const [a, ...o.p] = xs`, which does not parse.
		{"a pattern whose array rest is a property", "let a; [a, ...o.p] = xs;"},

		// A postfix update, the shape no_ex_assign was missing entirely until today.
		{"a postfix increment", "let w = 1; w++;"},
		{"a postfix decrement", "let w = 1; w--;"},
		{"a prefix decrement", "let w = 1; --w;"},

		// Logical assignment operators, which are writes and are newer than most corpora.
		{"a nullish assignment", "let w = 1; w ??= 2;"},
		{"a logical or assignment", "let w = 1; w ||= 2;"},
		{"a logical and assignment", "let w = 1; w &&= 2;"},

		// Writes from every nesting shape a callback can take.
		{"a write from an arrow function", "let w = 1; foo(() => { w = 2; });"},
		{"a write from a nested arrow", "let w = 1; foo(() => bar(() => { w = 2; }));"},
		{"a write from a method", "let w = 1; const o = { m() { w = 2; } };"},
		{"a write from a getter", "let w = 1; const o = { get g() { w = 2; return w; } };"},
		{"a write from a class method", "let w = 1; class C { m() { w = 2; } }"},
		{"a write from a catch block", "let w = 1; try {} catch (e) { w = 2; }"},
		{"a write from a finally block", "let w = 1; try {} finally { w = 2; }"},
		{"a write from a labeled block", "let w = 1; outer: { w = 2; }"},
		{"a write from a nested destructuring pattern", "let w = 1; ({a: {b: w}} = obj);"},
		{"a write from a doubly nested array pattern", "let w = 1; [[w]] = [[2]];"},
		{"a write with a default in a shorthand target", "let w = 1; ({w = 3} = obj);"},

		// An ambient declaration introduces no storage.
		{"an ambient let", "declare let w: number;"},
	}

	for _, testCase := range cases {
		test.Run(testCase.name, func(test *testing.T) {
			test.Parallel()
			rule_testing.ExpectClean(test,
				rule_testing.RunTyped(test, PreferConst, preferConstFile, testCase.sourceText))
		})
	}
}
