package adamic

import (
	"context"
	"fmt"
	"testing"

	"github.com/microsoft/TypeScript/tsc/shim/ast"
	"github.com/system-inc/cohere/internal/typescript_language/rule"
	"github.com/system-inc/cohere/internal/typescript_language/rule_testing"
)

// TestNoTypePredicateFiresOnEveryWrittenPredicate: adamic's refusal 4, and each place a predicate can be
// written.
func TestNoTypePredicateFiresOnEveryWrittenPredicate(test *testing.T) {
	test.Parallel()
	const pets = "type Pet = { readonly kind: 'Cat'; readonly meow: () => string } | { readonly kind: 'Dog'; readonly bark: () => string };\n"
	for name, fixture := range map[string]struct {
		source string
		span   string
	}{
		// adamic's refusal 4, tsc 6.0.3 accepts it and Node fails
		"a lying guard": {
			pets + `function isCat(pet: Pet): pet is Extract<Pet, { kind: 'Cat' }> { return pet.kind === 'Dog'; }`,
			"pet is Extract<Pet, { kind: 'Cat' }>",
		},
		"an assertion": {
			pets +
				`function assertCat(pet: Pet): asserts pet is Extract<Pet, { kind: 'Cat' }> { if (pet.kind !== 'Cat') { throw new Error('dog'); } }`,
			"asserts pet is Extract<Pet, { kind: 'Cat' }>",
		},
		"a bare assertion": {
			`function assertPresent(value: unknown): asserts value { if (value === undefined) { throw new Error('missing'); } }`,
			"asserts value",
		},
		"a this predicate": {
			`class Tree { readonly leaf = true; isLeaf(): this is { readonly leaf: true } { return this.leaf; } }`,
			"this is { readonly leaf: true }",
		},
		"a declared function": {
			pets + `declare function isDog(pet: Pet): pet is Extract<Pet, { kind: 'Dog' }>;`,
			"pet is Extract<Pet, { kind: 'Dog' }>",
		},
		"a function type": {
			pets + `type Guard = (pet: Pet) => pet is Extract<Pet, { kind: 'Dog' }>;`,
			"pet is Extract<Pet, { kind: 'Dog' }>",
		},
		"an arrow": {
			pets + `const isDog = (pet: Pet): pet is Extract<Pet, { kind: 'Dog' }> => pet.kind === 'Dog';`,
			"pet is Extract<Pet, { kind: 'Dog' }>",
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

// TestNoTypePredicateStaysCleanOnInferredPredicates: a predicate the body proves is never written.
func TestNoTypePredicateStaysCleanOnInferredPredicates(test *testing.T) {
	test.Parallel()
	for name, source := range map[string]string{
		"an inferred predicate": `declare const values: readonly (number | undefined)[]; const present = values.filter((value) => value !== undefined);`,
		"a boolean function":    `function isEven(value: number): boolean { return value % 2 === 0; }`,
		"narrowing in place":    `type Pet = { readonly kind: 'Cat' } | { readonly kind: 'Dog' }; declare const pet: Pet; if (pet.kind === 'Cat') { pet.kind; }`,
	} {
		test.Run(name, func(test *testing.T) {
			test.Parallel()
			rule_testing.ExpectClean(test, runAdamic(test, NoTypePredicate, source))
		})
	}
}

// TestNoTypePredicateStaysCleanOnAdamicsPrograms: Adamic 0.1 compiles all ten.
func TestNoTypePredicateStaysCleanOnAdamicsPrograms(test *testing.T) {
	test.Parallel()
	expectProgramsClean(test, NoTypePredicate)
}

// TestNoTypePredicateLeavesAMemberMergingWithALibraryAlone pins the rule's one exemption, per member and
// in both directions.
//
// A predicate in a member lib or an installed package also declares under that name is silent, whether
// it restates lib's own overload or adds one, since removing the predicate defeats either: lib's
// `isArray` copied exactly, Adamic's prelude's overload of it in a script and inside `declare global`,
// and an overload of a stand-in @types/node's `NodeJS.Process` method. A member added to the same
// merging `ArrayConstructor` under a name no library declares is ours and reports, as does a module's own
// `ArrayConstructor`, which merges with nothing. Each source is type-checked, so a silent row is a member
// that really merges in a program that compiles.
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
			reason: "a member added to lib's ArrayConstructor under a name lib does not declare is ours",
			sourceText: "export {};\n\ndeclare global {\n    interface ArrayConstructor {\n" +
				"        isArray(arg: unknown): arg is readonly unknown[];\n" +
				"        isPair(arg: unknown): arg is readonly [unknown, unknown];\n    }\n}\n",
			wantIds: []string{"typePredicate"},
		},
		{
			reason:     "a module's own interface of a lib name merges with nothing",
			sourceText: "export interface ArrayConstructor {\n    isArray(arg: unknown): arg is readonly unknown[];\n}\n",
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
