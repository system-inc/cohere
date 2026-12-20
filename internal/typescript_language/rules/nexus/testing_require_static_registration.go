package nexus

import (
	"maps"

	"github.com/microsoft/TypeScript/tsc/shim/ast"
	"github.com/system-inc/cohere/internal/typescript_language/ecmascript/imports"
	"github.com/system-inc/cohere/internal/typescript_language/rule"
	"github.com/system-inc/cohere/policy"
)

const (
	testingRequireStaticRegistrationNestedId    = "registrationNested"
	testingRequireStaticRegistrationNameId      = "computedName"
	testingRequireStaticRegistrationRowsId      = "computedRows"
	testingRequireStaticRegistrationGroupBodyId = "workInGroupBody"
)

// The rule's messages, whose wording lives in `policy/messages/typescript/testing-require-static-registration.json`.
var (
	testingRequireStaticRegistrationNestedText = policy.MessageOf(
		"nexus/testing-require-static-registration",
		testingRequireStaticRegistrationNestedId,
	)
	testingRequireStaticRegistrationNameText = policy.MessageOf(
		"nexus/testing-require-static-registration",
		testingRequireStaticRegistrationNameId,
	)
	testingRequireStaticRegistrationRowsText = policy.MessageOf(
		"nexus/testing-require-static-registration",
		testingRequireStaticRegistrationRowsId,
	)
	testingRequireStaticRegistrationGroupBodyText = policy.MessageOf(
		"nexus/testing-require-static-registration",
		testingRequireStaticRegistrationGroupBodyId,
	)
)

// testingRequireStaticRegistrationModules are the modules Nexus's Test is exported from, as every test file imports
// it: `source/test/Test`, and `source/testing/Test`, the folder's name before Nexus renamed it (#m0t). A project
// judged through only the old one would import Test from a module the rule never reads, and pass with nothing judged.
// The old one stays while a Nexus copy still has the `testing` folder, and goes once every copy has moved.
var testingRequireStaticRegistrationModules = []string{"@nexus/source/test/Test", "@nexus/source/testing/Test"}

// testingRequireStaticRegistrationRowMembers are Test's members that take rows, the argument before their body:
// `cases` makes a case of each row, `groups` a group of each, and `table` is `cases` by its old name.
var testingRequireStaticRegistrationRowMembers = map[string]bool{"cases": true, "groups": true, "table": true}

// testingRequireStaticRegistrationGroupMembers are Test's members whose body is a group's: `group`'s, and
// `groups`', which runs once for each of its rows.
var testingRequireStaticRegistrationGroupMembers = map[string]bool{"group": true, "groups": true}

// testingRequireStaticRegistrationMembers are Test's members that register something, each whether its first
// argument is a name. Test.benchmark registers a case of its own, named as a case is, so it is one of them.
//
// `table` is `cases`'s name before Nexus renamed it (#fx409cc). It stays while ahra's and www's Structure carry a
// Nexus that still has `Test.table`, so their tables are judged as before the day they take this release, and goes
// once they bump.
var testingRequireStaticRegistrationMembers = map[string]bool{
	"group":                 true,
	"groups":                true,
	"case":                  true,
	"cases":                 true,
	"table":                 true,
	"benchmark":             true,
	"beforeAll":             false,
	"afterAll":              false,
	"beforeEach":            false,
	"beforeEachWithContext": false,
	"afterEach":             false,
}

// TestingRequireStaticRegistration reports a test file whose cases can't all be found without running it
// (#2wb09jk, Kirk's #cgzb8bs step 5). Nexus's Test is discovered statically: that is the hook Adamic's per-case
// cache needs, and until Adamic's compiler enforces it, this rule holds it. In a file that imports Test:
//
//  1. Every registration (`Test.group`, `groups`, `case`, `cases`, `benchmark`, and the hooks) is an expression
//     statement at the module's top level, or directly in a group body: the block of the function passed as the last
//     argument of `Test.group`, or of `Test.groups`, whose body runs once for each row. Never inside a loop, an `if`,
//     a helper function, a callback or a case body.
//
//  2. A group, groups, case, cases or benchmark name, its first argument, is a string literal or a template literal
//     with no substitutions.
//
//  3. The rows of `Test.cases` and `Test.groups`, the argument before the body, are an array literal.
//
//  4. A group body holds only registrations, function declarations, and `interface` or `type` declarations. Work done
//     there runs once as the file registers, so every case shares what it makes: state invisible to a per-case cache,
//     and a race under `{ concurrent: true }`.
//
//     invalid: for(const name of names) { Test.case(name, check); }
//     invalid: Test.case(`reads ${name}`, check);
//     invalid: Test.cases('reads each form', forms, check);
//     invalid: Test.group('parse', function() { const parser = new Parser(); Test.case('reads', check); });
//     valid:   Test.cases('reads each form', [{ name: 'empty' }, { name: 'full' }], check);
//     valid:   Test.groups('each form', [{ name: 'empty' }], function(row) { Test.case('reads', check); });
//     valid:   Test.group('parse', function() { function make() { return new Parser(); } Test.case('reads', check); });
//
// `Test.table` is `Test.cases` by the name it had before Nexus renamed it, judged as `cases` is while a Nexus that
// still has it is in use (testingRequireStaticRegistrationMembers).
//
// # Name
//
// `testing-` because what is held is how a test is written so its verdict can be trusted: a per-case cache can reuse a
// case's verdict only when it knows the case without running the file, and a group's shared work makes cases that
// read as independent depend on each other. `require-static-registration` because what is required is that every
// registration be found by reading the file, statically. The rule judges no product code, so `correctness-` would
// say less about where it applies.
//
// # Which Test
//
// The rule is scoped by the import, never by a file's name. Test is recognized by where it resolves: the receiver must
// be the `Test` that `@nexus/source/test/Test` exports, or `@nexus/source/testing/Test` in a Nexus from before the
// folder's rename (testingRequireStaticRegistrationModules), followed through an alias (`import { Test as T }`), a
// namespace import and a top-level const alias (rule.ExportNameIn). A local object named Test is someone else's.
//
// The syntax goes first, so a file pays for the checker only where Test can be. The rule reads the file's imports from
// Test's own modules and its top-level const aliases of them (imports.ExportBindingsOf); a file with none registers no
// listener, and a call whose receiver starts with none of those names is passed over by its text. Only the rest are
// asked of the checker: once per name for a use the file's own binding reaches, and every time for one a scope between
// binds again (testingRequireStaticRegistrationRebound).
//
// # Which rows are written out
//
// An array literal, through parentheses, `as` and `satisfies`, or a name the checker resolves to a const declared at
// the top of the same file whose initializer is one, and which nothing in the file assigns to. That const is what
// rule 4's fix makes of data a group body held, and rows reading it are found by reading the file as surely as rows
// written inline. A `let`, a const inside a function, one declared in another file, and a call that builds rows are
// not written out.
//
// # What it leaves
//
// What the literal holds is not read: a spread among its rows, a row named by a computed value, or a call that pushes
// onto a const's array is left to the runtime, which refuses a computed name.
//
// # No fix
//
// Where the work belongs, at the top level, in a function the cases call or in `Test.beforeAll`, is the author's
// choice, and so are the rows a loop becomes.
var TestingRequireStaticRegistration = rule.Rule[rule.NoOptions]{
	Name:             "nexus/testing-require-static-registration",
	NoListener:       rule.NoListenerDeclinesIrrelevantFiles,
	NeedsTypeChecker: true,
	// Reads other files only through rule.ExportNameIn, a shape reader.
	TypeReach: rule.TypeReachShapes,
	Run: func(ruleContext rule.Context, options rule.Given[rule.NoOptions]) rule.Listeners {
		if ruleContext.SourceFile == nil || ruleContext.TypeChecker == nil {
			return nil
		}
		names := imports.ExportBindings{Bare: map[string]bool{}, Holding: map[string]bool{}}
		for _, module := range testingRequireStaticRegistrationModules {
			moduleNames := imports.ExportBindingsOf(ruleContext.SourceFile, module, "Test")
			maps.Copy(names.Bare, moduleNames.Bare)
			maps.Copy(names.Holding, moduleNames.Holding)
		}
		if names.Empty() {
			// The file imports nothing from Test's modules, so no call in it can reach Test.
			return nil
		}
		// Whether receiver resolves to the Test one of Test's modules exports.
		resolvesToTest := func(receiver *ast.Node) bool {
			for _, module := range testingRequireStaticRegistrationModules {
				if rule.ExportNameIn(ruleContext.TypeChecker, receiver, module) == "Test" {
					return true
				}
			}
			return false
		}
		// Whether a name read where the file binds it is Nexus's Test, asked of the checker once per name. A use of
		// the name that a scope between it and the file binds again is asked on its own, every time, since only
		// the checker knows what that binding holds.
		fileNameIsTest := map[string]bool{}
		isTest := func(receiver *ast.Node) bool {
			if !names.MayReach(receiver) {
				return false
			}
			if receiver.Kind != ast.KindIdentifier || testingRequireStaticRegistrationRebound(receiver) {
				return resolvesToTest(receiver)
			}
			answer, asked := fileNameIsTest[receiver.Text()]
			if !asked {
				answer = resolvesToTest(receiver)
				fileNameIsTest[receiver.Text()] = answer
			}
			return answer
		}
		judge := testingRequireStaticRegistrationJudge{
			ruleContext:   ruleContext,
			isTest:        isTest,
			registrations: map[*ast.Node]string{},
		}
		return rule.Listeners{
			ast.KindCallExpression: judge.call,
		}
	},
}

// testingRequireStaticRegistrationRebound reports whether a scope between a name and its file binds the name again,
// read from the binder's own tables: a parameter, a variable, a function or a class declared in a block or function
// around it, or the name of a function or class expression around it, which the binder keeps on the expression
// rather than in a table. A test file reads Test thousands of times, nearly always where the file's import binds it,
// so the checker is asked once for those, rather than once for each.
func testingRequireStaticRegistrationRebound(name *ast.Node) bool {
	text := name.Text()
	for scope := name.Parent; scope != nil && scope.Kind != ast.KindSourceFile; scope = scope.Parent {
		if (scope.Kind == ast.KindFunctionExpression || scope.Kind == ast.KindClassExpression) &&
			scope.Name() != nil && scope.Name().Text() == text {
			return true
		}
		// Locals reads a table without making one, which another worker's checker may be resolving names through.
		if scope.Locals().Get(text) != nil {
			return true
		}
	}
	return false
}
