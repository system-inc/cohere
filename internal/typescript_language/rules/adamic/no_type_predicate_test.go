package adamic

import (
	"context"
	"fmt"
	"slices"
	"strings"
	"testing"

	"github.com/microsoft/TypeScript/tsc/shim/ast"
	"github.com/system-inc/cohere/internal/typescript_language/rule"
	"github.com/system-inc/cohere/internal/typescript_language/rule_testing"
)

// TestNoTypePredicateRefusesAParameterWrittenThroughACast: a write of the parameter ends its proof through a cast as it
// does by its name, and a cast that only reads it doesn't.
func TestNoTypePredicateRefusesAParameterWrittenThroughACast(test *testing.T) {
	test.Parallel()
	for name, row := range map[string]struct {
		statement string
		isRefused bool
	}{
		"written by its name":        {"value = 'text';", true},
		"written through a cast":     {"(value as unknown) = 'text';", true},
		"written through a loop":     {"for ((value as unknown) of ['text']) {}", true},
		"another name, through one":  {"let other: unknown;\n    (other as unknown) = value;", false},
		"nothing written":            {"", false},
		"read through a cast itself": {"const other = (value as unknown);", false},
	} {
		test.Run(name, func(test *testing.T) {
			test.Parallel()
			result := runAdamic(test, NoTypePredicate, "export function isText(value: unknown): value is string {\n"+
				"    "+row.statement+"\n    return typeof value === 'string';\n}\n")
			if !row.isRefused {
				rule_testing.ExpectClean(test, result)
				return
			}
			rule_testing.ExpectFindings(test, result, "unprovenPredicate")
		})
	}
}

// TestNoTypePredicateFiresOnEveryUnprovenPredicate: adamic's refusal 4, and each place a predicate can be
// written with nothing proving it. A body that doesn't prove its claim is reported as unproven, and a claim
// with no body to prove it outside a type position, or on `this`, as a written predicate. A body that does is in
// TestNoTypePredicateJudgesEachBodyByStageZerosProof, and a claim in a type position in
// TestNoTypePredicateIsSilentAtAClaimInATypePosition.
func TestNoTypePredicateFiresOnEveryUnprovenPredicate(test *testing.T) {
	test.Parallel()
	const pets = "type Pet = { readonly kind: 'Cat'; readonly meow: () => string } | { readonly kind: 'Dog'; readonly bark: () => string };\n"
	for name, fixture := range map[string]struct {
		source string
		span   string
		id     string
	}{
		// adamic's refusal 4, tsc 6.0.3 accepts it and Node fails
		"a lying guard": {
			pets + `function isCat(pet: Pet): pet is Extract<Pet, { kind: 'Cat' }> { return pet.kind === 'Dog'; }`,
			"pet is Extract<Pet, { kind: 'Cat' }>",
			"unprovenPredicate",
		},
		"a bare assertion": {
			`function assertPresent(value: unknown): asserts value { if (value === undefined) { throw new Error('missing'); } }`,
			"asserts value",
			"unprovenPredicate",
		},
		"a this predicate": {
			`class Tree { readonly leaf = true; isLeaf(): this is { readonly leaf: true } { return this.leaf; } }`,
			"this is { readonly leaf: true }",
			"typePredicate",
		},
		"a declared function": {
			pets + `declare function isDog(pet: Pet): pet is Extract<Pet, { kind: 'Dog' }>;`,
			"pet is Extract<Pet, { kind: 'Dog' }>",
			"typePredicate",
		},
		// Adamic's inferred-predicate forms are an inferred claim's alone; a written claim keeps units 1 and 2's proof.
		"a written predicate against a const": {
			"const poolTableKey = 'pools/table.json';\n" +
				"export function isPool(key: string): key is 'pools/table.json' { return key === poolTableKey; }",
			"key is 'pools/table.json'",
			"unprovenPredicate",
		},
		"a this predicate in an interface": {
			`type Leaf = { readonly leaf: true }; interface Tree { isLeaf(): this is Leaf; }`,
			"this is Leaf",
			"typePredicate",
		},
		"a declared class's method": {
			`declare class Reader { isText(value: unknown): value is string; }`,
			"value is string",
			"typePredicate",
		},
		"a class's overload signature": {
			"class Reader {\n" +
				"    isText(value: unknown): value is string;\n" +
				"    isText(value: unknown): boolean { return typeof value === 'string'; }\n" +
				"}",
			"value is string",
			"typePredicate",
		},
		"an inferred predicate through a helper": {
			`function isText(value: unknown): value is string { return typeof value === 'string' && value !== ''; }
const isWord = (value: unknown) => isText(value);`,
			"(value: unknown) => isText(value)",
			"unprovenInferredPredicate",
		},
	} {
		test.Run(name, func(test *testing.T) {
			test.Parallel()
			result := runAdamic(test, NoTypePredicate, fixture.source)
			if fixture.id == "unprovenInferredPredicate" {
				// The helper's own claim is reported beside the one tsc reads from it.
				rule_testing.ExpectFindings(test, result, "unprovenPredicate", fixture.id)
				expectSpans(test, fixture.source, result, "value is string", fixture.span)
				return
			}
			rule_testing.ExpectFindings(test, result, fixture.id)
			expectSpans(test, fixture.source, result, fixture.span)
		})
	}
}

// TestNoTypePredicateReportsAnAssertionInATypePosition: tsc lets any function returning void stand where an assertion
// signature is wanted, since it relates an assertion's return as void and never asks the source for a claim. A
// function with no claim at all is then a producer this rule can't judge, so an `asserts` claim in a type position
// keeps reporting, where a predicate's is silent. The program the first row's twin shows compiles, and narrows a
// value through an arrow that tests nothing.
func TestNoTypePredicateReportsAnAssertionInATypePosition(test *testing.T) {
	test.Parallel()
	const unjudged = "type Check = (condition: unknown) => asserts condition;\n" +
		"export const check: Check = (condition) => {};\n" +
		"export function use(value: string | number): string { check(typeof value === 'string'); return value; }"
	if sourceErrors := runAdamic(test, predicateCompileProbe, unjudged).MessageIds(); len(sourceErrors) != 0 {
		test.Fatalf("the program carries %v, want one that compiles, which is the hole", sourceErrors)
	}
	for name, fixture := range map[string]struct {
		source string
		span   string
	}{
		"a function type asserting its condition": {unjudged, "asserts condition"},
		"an interface's member asserting a type": {
			`export interface Assert { text(value: unknown): asserts value is string; }`,
			"asserts value is string",
		},
		"an abstract method asserting a type": {
			`export abstract class Check { abstract text(value: unknown): asserts value is string; }`,
			"asserts value is string",
		},
	} {
		test.Run(name, func(test *testing.T) {
			test.Parallel()
			result := runAdamic(test, NoTypePredicate, fixture.source)
			rule_testing.ExpectFindings(test, result, "typePredicate")
			expectSpans(test, fixture.source, result, fixture.span)
		})
	}
}

// TestNoTypePredicateIsSilentAtAClaimInATypePosition: a claim on a parameter with no body of its own, in a function
// type, an interface's or a type literal's method or call signature, or an abstract method, claims nothing until a
// function of the type is called, and that function is judged where it is written. Each place is silent, a `.d.ts`
// file's included.
func TestNoTypePredicateIsSilentAtAClaimInATypePosition(test *testing.T) {
	test.Parallel()
	for name, source := range map[string]string{
		"a function type":                   `export type GuardType<Value> = (value: unknown) => value is Value;`,
		"a function type in a parameter":    `export function keep(values: readonly unknown[], guard: (value: unknown) => value is string): readonly string[] { return values.filter(guard); }`,
		"an interface's method signature":   `export interface SchemaInterface<Value> { check(value: unknown): value is Value; }`,
		"a type literal's method signature": `export type Reader = { isText(value: unknown): value is string };`,
		"a call signature":                  `export interface Guard { (value: unknown): value is string; }`,
		"an abstract method":                `export abstract class Column { abstract isDialect(value: unknown): value is string; }`,
	} {
		test.Run(name, func(test *testing.T) {
			test.Parallel()
			rule_testing.ExpectClean(test, runAdamic(test, NoTypePredicate, source))
		})
	}
	test.Run("a declaration file's interface", func(test *testing.T) {
		test.Parallel()
		rule_testing.ExpectClean(test, rule_testing.RunTypedFilesWithSetup(test, NoTypePredicate, map[string]string{
			"Schema.d.ts": "export interface SchemaInterface<Value> { check(value: unknown): value is Value; }\n",
			"Case.ts":     "import type { SchemaInterface } from './Schema.d.ts';\nexport type Schema = SchemaInterface<string>;\n",
		}, "Schema.d.ts", writeAdamicSupport(test)))
	})
}

// TestNoTypePredicateStaysCleanOnInferredPredicates: a predicate tsc infers from a body the proof takes is silent,
// and so is a function tsc infers none for.
func TestNoTypePredicateStaysCleanOnInferredPredicates(test *testing.T) {
	test.Parallel()
	for name, source := range map[string]string{
		"an inferred predicate":               `declare const values: readonly (number | undefined)[]; const present = values.filter((value) => value !== undefined);`,
		"a boolean function":                  `function isEven(value: number): boolean { return value % 2 === 0; }`,
		"narrowing in place":                  `type Pet = { readonly kind: 'Cat' } | { readonly kind: 'Dog' }; declare const pet: Pet; if (pet.kind === 'Cat') { pet.kind; }`,
		"an arrow returning no boolean":       `declare const values: readonly { readonly id: string }[]; const ids = values.map((value) => value.id);`,
		"a method proving its inferred claim": `export const reader = { isText(value: unknown) { return typeof value === 'string'; } };`,
	} {
		test.Run(name, func(test *testing.T) {
			test.Parallel()
			rule_testing.ExpectClean(test, runAdamic(test, NoTypePredicate, source))
		})
	}
}

// TestNoTypePredicateAsksTheCheckerOnlyWhereTscCanInfer holds predicateInferenceCandidate to tsc's own syntactic
// preconditions, one row each. A row it takes is one tsc infers a claim for, or one whose remaining conditions only
// the checker can answer, an implicit return among them, so the filter is never narrower than tsc. A row it refuses
// is one tsc infers nothing for, so it is never wider than tsc's preconditions either, and the checker isn't asked
// where it can't answer.
func TestNoTypePredicateAsksTheCheckerOnlyWhereTscCanInfer(test *testing.T) {
	test.Parallel()
	for _, row := range []struct {
		name      string
		source    string
		candidate bool
		inferred  bool
	}{
		{
			name:      "an expression-bodied arrow",
			source:    `const f = (value: unknown) => typeof value === 'string';`,
			candidate: true, inferred: true,
		},
		{
			name:      "a block whose one return has a value",
			source:    `function f(value: unknown) { return typeof value === 'string'; }`,
			candidate: true, inferred: true,
		},
		{
			name:      "a function expression",
			source:    `const f = function (value: unknown) { return typeof value === 'string'; };`,
			candidate: true, inferred: true,
		},
		{
			name:      "an object literal's method",
			source:    `const o = { f(value: unknown) { return typeof value === 'string'; } };`,
			candidate: true, inferred: true,
		},
		{
			name:      "a class's method",
			source:    `class C { f(value: unknown) { return typeof value === 'string'; } }`,
			candidate: true, inferred: true,
		},
		{
			name:      "a return inside a nested function",
			source:    `function f(value: unknown) { const g = () => { return 1; }; return typeof value === 'string'; }`,
			candidate: true, inferred: true,
		},
		{
			name:      "a return inside a loop, an implicit return",
			source:    `function f(value: unknown) { while (Math.random() > 0.5) { return typeof value === 'string'; } }`,
			candidate: true,
		},
		{name: "a written return type", source: `const f = (value: unknown): boolean => typeof value === 'string';`},
		{name: "no parameter", source: `let shared: unknown; const f = () => typeof shared === 'string';`},
		{name: "an async arrow", source: `const f = async (value: unknown) => typeof value === 'string';`},
		{
			name:   "an async method",
			source: `const o = { async f(value: unknown) { return typeof value === 'string'; } };`,
		},
		{name: "a generator", source: `function* f(value: unknown) { return typeof value === 'string'; }`},
		{
			name:   "two returns",
			source: `function f(value: unknown) { if (value === 1) { return false; } return typeof value === 'string'; }`,
		},
		{
			name:   "a bare return beside one with a value",
			source: `function f(value: unknown) { if (value === 1) { return; } return typeof value === 'string'; }`,
		},
		{name: "no return", source: `function f(value: unknown) { typeof value === 'string'; }`},
		{name: "a setter", source: `class C { set f(value: unknown) { typeof value === 'string'; } }`},
		{name: "a constructor", source: `class C { constructor(value: unknown) { typeof value === 'string'; } }`},
		{
			name:   "an overload signature",
			source: `function f(value: unknown): boolean; function f(value: unknown) { return typeof value === 'string'; }`,
		},
	} {
		test.Run(row.name, func(test *testing.T) {
			test.Parallel()
			probe := rule.Rule[rule.NoOptions]{
				Name:             "test/inference-candidate",
				NeedsTypeChecker: true,
				Run: func(ruleContext rule.Context, options rule.Given[rule.NoOptions]) rule.Listeners {
					judge := func(node *ast.Node) {
						signature := ruleContext.TypeChecker.GetSignatureFromDeclaration(node)
						ruleContext.ReportNode(node, rule.Message{Id: fmt.Sprintf("candidate %t, inferred %t",
							predicateInferenceCandidate(node),
							signature != nil && ruleContext.TypeChecker.GetTypePredicateOfSignature(signature) != nil,
						)})
					}
					return rule.Listeners{
						ast.KindFunctionDeclaration: judge,
						ast.KindFunctionExpression:  judge,
						ast.KindArrowFunction:       judge,
						ast.KindMethodDeclaration:   judge,
						ast.KindSetAccessor:         judge,
						ast.KindConstructor:         judge,
					}
				},
			}
			want := fmt.Sprintf("candidate %t, inferred %t", row.candidate, row.inferred)
			ids := runAdamic(test, probe, "export {};\n"+row.source).MessageIds()
			if !slices.Contains(ids, want) {
				test.Fatalf("the probe says %v, want one function with %q", ids, want)
			}
			for _, id := range ids {
				if strings.HasPrefix(id, "candidate false, inferred true") {
					test.Errorf("tsc infers a claim the filter refuses: %v", ids)
				}
			}
		})
	}
}

// TestNoTypePredicateStaysCleanOnAdamicsPrograms: Adamic 0.1 compiles all ten.
func TestNoTypePredicateStaysCleanOnAdamicsPrograms(test *testing.T) {
	test.Parallel()
	expectProgramsClean(test, NoTypePredicate)
}

// TestNoTypePredicateLeavesAMemberMergingWithALibraryAlone pins the rule's library exemption, per member and
// in both directions.
//
// A predicate in a member lib or an installed package also declares under that name is silent, whether
// it restates lib's own overload or adds one, since removing the predicate defeats either: lib's
// `isArray` copied exactly, Adamic's prelude's overload of it in a script and inside `declare global`,
// an overload of a stand-in @types/node's `NodeJS.Process` method, and an overload of lib's global
// `isFinite`. A member's claim is in a type position and silent whichever way it merges, so the rows that
// report are declared functions: one added inside `declare global` under a name no library declares is ours,
// and so is a module's own `isFinite`, which merges with nothing. Each source is type-checked, so a silent
// row is a member that really merges in a program that compiles.
func TestNoTypePredicateLeavesAMemberMergingWithALibraryAlone(test *testing.T) {
	test.Parallel()

	for _, row := range []predicateMergeRow{
		{
			reason:     "a script restates lib's own ArrayConstructor isArray overload",
			script:     true,
			sourceText: "interface ArrayConstructor {\n    isArray(arg: any): arg is any[];\n}\n",
		},
		{
			reason:     "a script's global interface adds an overload of its own to lib's ArrayConstructor isArray",
			script:     true,
			sourceText: "interface ArrayConstructor {\n    isArray(arg: unknown): arg is readonly unknown[];\n}\n",
		},
		{
			reason: "declare global adds an overload to lib's ArrayConstructor isArray",
			sourceText: "export {};\n\ndeclare global {\n    interface ArrayConstructor {\n" +
				"        isArray(arg: unknown): arg is readonly unknown[];\n    }\n}\n",
		},
		{
			reason:    "declare global adds an overload to an installed package's NodeJS.Process isTerminal",
			installed: true,
			sourceText: "export {};\n\ndeclare global {\n    namespace NodeJS {\n        interface Process {\n" +
				"            isTerminal(stream: unknown): stream is number;\n        }\n    }\n}\n",
		},
		{
			reason: "declare global adds an overload to lib's global isFinite",
			sourceText: "export {};\n\ndeclare global {\n" +
				"    function isFinite(number: unknown): number is number;\n}\n",
		},
		{
			reason: "a function declared in declare global under a name lib does not declare is ours",
			sourceText: "export {};\n\ndeclare global {\n" +
				"    function isFinite(number: unknown): number is number;\n" +
				"    function isCount(value: unknown): value is number;\n}\n",
			wantIds: []string{"typePredicate"},
		},
		{
			reason:     "a module's own function of a lib name merges with nothing",
			sourceText: "export declare function isFinite(number: unknown): number is number;\n",
			wantIds:    []string{"typePredicate"},
		},
	} {
		test.Run(row.reason, func(test *testing.T) {
			test.Parallel()
			rule_testing.ExpectFindings(test,
				runPredicateMergeRow(test, rule.Bind(NoTypePredicate, rule.Given[rule.NoOptions]{}), row),
				row.wantIds...)
			probe := rule.Rule[rule.NoOptions]{
				Name:             "test/type-check",
				NeedsTypeChecker: true,
				Run: func(ruleContext rule.Context, options rule.Given[rule.NoOptions]) rule.Listeners {
					return rule.Listeners{
						ast.KindSourceFile: func(node *ast.Node) {
							for _, diagnostic := range ruleContext.TypeChecker.GetDiagnostics(
								context.Background(),
								ruleContext.SourceFile,
							) {
								ruleContext.ReportNode(node, rule.Message{Id: fmt.Sprintf("TS%d", diagnostic.Code())})
							}
						},
					}
				},
			}
			if sourceErrors := runPredicateMergeRow(test, rule.Bind(probe, rule.Given[rule.NoOptions]{}),
				row).MessageIds(); len(sourceErrors) != 0 {
				test.Errorf("the source carries %v, want a program that compiles (%s)", sourceErrors, row.reason)
			}
		})
	}
}

// predicateMergeRow is one row of TestNoTypePredicateLeavesAMemberMergingWithALibraryAlone: its source, the
// program it runs in, and the findings it wants.
type predicateMergeRow struct {
	reason string

	// script is whether TypeScript reads the file as a script, whose top-level interfaces are global.
	script bool

	// installed is whether the source runs as a module beside a stand-in @types/node, found through
	// `types` as a project using Node's types finds it.
	installed  bool
	sourceText string
	wantIds    []string
}

// runPredicateMergeRow runs a bound rule over a row's source, verbatim, in the program the row names.
func runPredicateMergeRow(test *testing.T, bound rule.Bound, row predicateMergeRow) rule_testing.Result {
	test.Helper()
	switch {
	case row.installed:
		return rule_testing.RunTypedVerbatimFilesBound(test, bound, map[string]string{
			"source/Globals.ts": row.sourceText,
			"tsconfig.json": `{ "compilerOptions": { "strict": true, "target": "ES2022", "lib": ["ES2022"], ` +
				`"moduleDetection": "force", "types": ["node"] }, "include": ["source/**/*.ts"] }`,
			"node_modules/@types/node/index.d.ts": "declare namespace NodeJS {\n    interface Process {\n" +
				"        isTerminal(stream: unknown): stream is number;\n    }\n}\n\n" +
				"declare var process: NodeJS.Process;\n",
		}, "source/Globals.ts")
	case row.script:
		return rule_testing.RunTypedVerbatimScriptBound(test, bound, "/repository/source/Globals.ts", row.sourceText)
	}
	return rule_testing.RunTypedVerbatimBound(test, bound, "/repository/source/Globals.ts", row.sourceText)
}
