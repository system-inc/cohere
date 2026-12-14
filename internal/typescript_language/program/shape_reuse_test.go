package program_test

import (
	"context"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"sync"
	"testing"

	"github.com/system-inc/cohere/internal/typescript_language/program"
	"github.com/system-inc/cohere/internal/typescript_language/rule"
	"github.com/system-inc/cohere/internal/typescript_language/rule_testing"
	"github.com/system-inc/cohere/internal/typescript_language/rules/adamic"
	"github.com/system-inc/cohere/internal/typescript_language/rules/core"
	"github.com/system-inc/cohere/internal/typescript_language/rules/next"
	"github.com/system-inc/cohere/internal/typescript_language/rules/nexus"
	"github.com/system-inc/cohere/internal/typescript_language/rules/react"
	"github.com/system-inc/cohere/internal/typescript_language/rules/typescript"
)

// countingRule wraps a rule so a test can see which files it actually ran on, which is the only way to
// tell a replayed finding from a recomputed one that happens to be equal. It wraps the rule's Unconfigured,
// which is what a walk with no configuration runs.
type countingRule struct {
	mutex sync.Mutex
	ran   map[string]int
}

func (counter *countingRule) wrap(subject rule.Entry) rule.Entry {
	run := subject.Unconfigured.Run
	subject.Unconfigured.Run = func(ruleContext rule.Context) rule.Listeners {
		counter.mutex.Lock()
		counter.ran[filepath.Base(ruleContext.SourceFile.FileName().AsString())]++
		counter.mutex.Unlock()
		return run(ruleContext)
	}
	return subject
}

// snapshot is which files the rule ran on so far. Taken right after the walk under test, before an
// uncached walk for the truth runs every rule again and counts too.
func (counter *countingRule) snapshot() map[string]int {
	counter.mutex.Lock()
	defer counter.mutex.Unlock()
	copied := make(map[string]int, len(counter.ran))
	for name, count := range counter.ran {
		copied[name] = count
	}
	return copied
}

// shapeWalk walks a freshly built graph with shapes computed against the previous run's, as the command
// does, and returns the result, what it recorded, and the shapes it used.
func shapeWalk(
	test *testing.T,
	root string,
	rules []rule.Entry,
	previous *program.LintCache,
	previousShapes map[string]program.SignatureEntry,
) (program.Result, *program.LintCache, map[string]program.SignatureEntry) {
	test.Helper()
	graph, buildError := program.Build(program.Options{
		ConfigurationFileName: filepath.Join(root, "tsconfig.json"),
		CurrentDirectory:      root,
	})
	if buildError != nil {
		test.Fatalf("build: %v", buildError)
	}
	// A first walk has its signatures computed, as a project with build info does, so the tests below are
	// about shapes rather than about a first run's content-keyed fallback.
	baselineShapes := previousShapes
	if baselineShapes == nil {
		baselineShapes = program.RecordedRealSignatures(graph)
	}
	shapes, _ := graph.Signatures(context.Background(), baselineShapes)
	graph.Shapes = shapes
	reuse := program.NewFindingsReuse(program.HashRuleSet([]string{"fixture"}), previous, program.PathAnchor{})
	graph.FindingsReuse = reuse
	result, walkError := graph.Walk(context.Background(), graph.ProjectFiles(), rules)
	if walkError != nil {
		test.Fatalf("walk: %v", walkError)
	}
	return result, reuse.Recorded(), shapes
}

// shapeFixture has consumer.ts negate a value whose type comes from a function in lib.ts, so the
// type-aware rule's finding on consumer depends on lib's declaration and not on lib's body.
func shapeFixture(test *testing.T) string {
	return writeProject(test, map[string]string{
		"tsconfig.json": minimalConfiguration,
		"lib.ts":        "export function value(): string {\n  return \"1\";\n}\n",
		"consumer.ts":   "import { value } from \"./lib\";\nexport const negated = -value();\n",
	})
}

// The point of the whole table: a body edit to a dependency re-runs a shape-keyed rule on the edited file
// alone, while the same rule keyed on contents re-runs on every importer too. Both must still report
// exactly what an uncached walk reports.
func TestABodyEditReplaysShapeKeyedFindingsOnImporters(test *testing.T) {
	test.Parallel()
	for name, reach := range map[string]rule.TypeReach{
		"shape-keyed":   rule.TypeReachShapes,
		"content-keyed": rule.TypeReachContents,
	} {
		test.Run(name, func(test *testing.T) {
			test.Parallel()
			root := shapeFixture(test)
			counter := &countingRule{ran: map[string]int{}}
			typeAware := typeAwareRule(test)
			typeAware.TypeReach = reach
			rules := append(findingsReuseRules(test), counter.wrap(typeAware))

			before, recorded, shapes := shapeWalk(test, root, rules, nil, nil)
			if len(before.Diagnostics) == 0 {
				test.Fatal("consumer.ts produced no finding, so a replay of it would prove nothing")
			}

			if writeError := os.WriteFile(
				filepath.Join(root, "lib.ts"),
				[]byte("export function value(): string {\n  return \"1\" + \"\";\n}\n"),
				0o644,
			); writeError != nil {
				test.Fatal(writeError)
			}
			counter.ran = map[string]int{}
			after, _, _ := shapeWalk(test, root, rules, recorded, shapes)
			ran := counter.snapshot()
			truth := plainWalk(test, root, rules)

			if !reflect.DeepEqual(diagnosticKeys(after.Diagnostics), diagnosticKeys(truth.Diagnostics)) {
				test.Fatalf("findings after a body edit differ from an uncached walk:\n cached %v\n truth  %v",
					diagnosticKeys(after.Diagnostics), diagnosticKeys(truth.Diagnostics))
			}
			if !reflect.DeepEqual(foldedCoverage(after.Coverage), foldedCoverage(truth.Coverage)) {
				test.Errorf("coverage after a body edit differs from an uncached walk")
			}
			ranOnConsumer := ran["consumer.ts"] > 0
			if reach == rule.TypeReachShapes && ranOnConsumer {
				test.Error(
					"a shape-keyed rule re-ran on an importer after an edit inside a body, so nothing was gained",
				)
			}
			if reach == rule.TypeReachContents && !ranOnConsumer {
				test.Error("a contents-keyed rule replayed on an importer after its dependency's bytes changed")
			}
			if ran["lib.ts"] == 0 {
				test.Error("the edited file itself was not re-walked")
			}
			// The run says so too: consumer.ts replayed, and the count of files whose shape-keyed rules
			// ran again is what the lint line prints.
			if reach == rule.TypeReachShapes && after.ShapeKeyedRerun != 0 {
				test.Errorf("ShapeKeyedRerun = %d after a body edit, want 0", after.ShapeKeyedRerun)
			}
			if reach == rule.TypeReachContents && after.TypeAwareRerun == 0 {
				test.Error("TypeAwareRerun = 0, though the content-keyed rule ran again on the importer")
			}
		})
	}
}

// An edit to what a dependency exports reaches a shape-keyed rule's findings on every importer: here
// value() starts returning a number, and the finding on consumer goes away.
func TestAnExportEditReachesShapeKeyedFindingsOnImporters(test *testing.T) {
	test.Parallel()
	root := shapeFixture(test)
	counter := &countingRule{ran: map[string]int{}}
	typeAware := typeAwareRule(test)
	typeAware.TypeReach = rule.TypeReachShapes
	rules := append(findingsReuseRules(test), counter.wrap(typeAware))

	before, recorded, shapes := shapeWalk(test, root, rules, nil, nil)
	if len(before.Diagnostics) == 0 {
		test.Fatal("consumer.ts produced no finding before the edit")
	}
	if writeError := os.WriteFile(
		filepath.Join(root, "lib.ts"),
		[]byte("export function value(): number {\n  return 1;\n}\n"),
		0o644,
	); writeError != nil {
		test.Fatal(writeError)
	}
	counter.ran = map[string]int{}
	after, refreshed, refreshedShapes := shapeWalk(test, root, rules, recorded, shapes)
	ran := counter.snapshot()
	truth := plainWalk(test, root, rules)

	if len(truth.Diagnostics) != 0 {
		test.Fatalf(
			"the edit did not remove the finding even uncached, so the fixture proves nothing: %v",
			diagnosticKeys(truth.Diagnostics),
		)
	}
	if !reflect.DeepEqual(diagnosticKeys(after.Diagnostics), diagnosticKeys(truth.Diagnostics)) {
		test.Errorf("a shape-keyed finding was replayed over an export edit to its dependency:\n cached %v\n truth  %v",
			diagnosticKeys(after.Diagnostics), diagnosticKeys(truth.Diagnostics))
	}
	if ran["consumer.ts"] == 0 {
		test.Error("the shape-keyed rule did not re-run on the importer of a changed export")
	}
	if after.ShapeKeyedRerun != 1 {
		test.Errorf("ShapeKeyedRerun = %d after an export edit, want 1 (consumer.ts)", after.ShapeKeyedRerun)
	}

	// The run after, with nothing changed, reads the refreshed entry: a refresh that kept the old finding
	// would bring it back here.
	again, _, _ := shapeWalk(test, root, rules, refreshed, refreshedShapes)
	if !reflect.DeepEqual(diagnosticKeys(again.Diagnostics), diagnosticKeys(truth.Diagnostics)) {
		test.Errorf(
			"the run after the refresh replayed a finding the edit removed: %v",
			diagnosticKeys(again.Diagnostics),
		)
	}
}

// Without shapes the walk keys shape-keyed rules on the type fingerprint, which can only re-run more.
func TestShapeKeyedRulesWithoutShapesFallBackToContents(test *testing.T) {
	test.Parallel()
	root := shapeFixture(test)
	counter := &countingRule{ran: map[string]int{}}
	typeAware := typeAwareRule(test)
	typeAware.TypeReach = rule.TypeReachShapes
	rules := append(findingsReuseRules(test), counter.wrap(typeAware))

	_, recorded := walkAndRecord(test, root, rules, nil)
	if writeError := os.WriteFile(
		filepath.Join(root, "lib.ts"),
		[]byte("export function value(): string {\n  return \"1\" + \"\";\n}\n"),
		0o644,
	); writeError != nil {
		test.Fatal(writeError)
	}
	counter.ran = map[string]int{}
	walkAndRecord(test, root, rules, recorded)
	if counter.ran["consumer.ts"] == 0 {
		test.Error("without shapes, a shape-keyed rule replayed on an importer after its dependency's bytes changed")
	}
}

// A comment or a blank line added to a dependency, anywhere outside a body, leaves its importers' shape-keyed
// findings replayed: no rule can read a plain comment off an imported declaration without reading the file's
// text, which keeps a rule on Contents (#zqsdzbq).
func TestACommentEditReplaysShapeKeyedFindingsOnImporters(test *testing.T) {
	test.Parallel()
	for name, text := range map[string]string{
		"appended":          "export function value(): string {\n  return \"1\";\n}\n// bench edit 1\n",
		"before the export": "// a note\n\nexport function value(): string {\n  return \"1\";\n}\n",
	} {
		test.Run(name, func(test *testing.T) {
			test.Parallel()
			root := shapeFixture(test)
			counter := &countingRule{ran: map[string]int{}}
			typeAware := typeAwareRule(test)
			typeAware.TypeReach = rule.TypeReachShapes
			rules := append(findingsReuseRules(test), counter.wrap(typeAware))

			before, recorded, shapes := shapeWalk(test, root, rules, nil, nil)
			if len(before.Diagnostics) == 0 {
				test.Fatal("consumer.ts produced no finding, so a replay of it would prove nothing")
			}
			if writeError := os.WriteFile(filepath.Join(root, "lib.ts"), []byte(text), 0o644); writeError != nil {
				test.Fatal(writeError)
			}
			counter.ran = map[string]int{}
			after, _, _ := shapeWalk(test, root, rules, recorded, shapes)
			ran := counter.snapshot()
			truth := plainWalk(test, root, rules)
			if !reflect.DeepEqual(diagnosticKeys(after.Diagnostics), diagnosticKeys(truth.Diagnostics)) {
				test.Fatalf("findings after a comment edit differ from an uncached walk:\n cached %v\n truth  %v",
					diagnosticKeys(after.Diagnostics), diagnosticKeys(truth.Diagnostics))
			}
			if ran["consumer.ts"] > 0 || after.ShapeKeyedRerun != 0 {
				test.Errorf(
					"a comment edit to lib.ts re-ran the shape-keyed rule on its importer (ShapeKeyedRerun %d)",
					after.ShapeKeyedRerun,
				)
			}
			if ran["lib.ts"] == 0 {
				test.Error("the edited file itself was not re-walked")
			}
		})
	}
}

// Global binding queries only classify declaration files. Keep a real reporting input for every
// caller: the Object suggestion is deliberately suppressed, because findings with repairs are never
// cached. Its withheld finding is replayed too, and an unsuppressed cold control below proves it fires.
func TestGlobalBindingRulesReplayBodiesAndRefuseSignatureEdits(test *testing.T) {
	test.Parallel()
	// Enable the option that actually consults Boolean's default-library provenance. The walk here has no
	// configuration, so it runs each rule as its Unconfigured, and these two are bound to their options there.
	nullish := rule_testing.EntryOf(test, typescript.PreferNullishCoalescing)
	nullish.Unconfigured = rule.Bind(typescript.PreferNullishCoalescing, rule.Configured(
		typescript.PreferNullishCoalescingOptions{IgnoreBooleanCoercion: true, IgnoreConditionalTests: true},
	))
	logical := rule_testing.EntryOf(test, core.LogicalAssignmentOperators)
	logicalOptions := core.DefaultLogicalAssignmentOperatorsSettings()
	logicalOptions.EnforceForIfStatements = true
	logical.Unconfigured = rule.Bind(core.LogicalAssignmentOperators, rule.Configured(logicalOptions))
	// A rule gated on the directive prologue needs its directive ahead of the import every case starts with.
	prologues := map[string]string{next.NoAsyncClientComponent.Name: "\"use client\";\n"}
	for _, tc := range []struct {
		subject    rule.Entry
		source     string
		suppressed int
	}{
		{
			rule_testing.EntryOf(test, core.AccessorPairs),
			`Object.defineProperty({}, "value", { set(value: number) {} });`,
			0,
		},
		{rule_testing.EntryOf(test, core.NoObjectConstructor), "Object();", 1},
		{
			rule_testing.EntryOf(test, core.NoPromiseExecutorReturn),
			`new Promise((resolve, reject) => { return 1; });`,
			0,
		},
		{rule_testing.EntryOf(test, core.PreferRegexLiterals), "RegExp(String.raw`a`, \"gg\");", 0},
		{rule_testing.EntryOf(test, core.PreferNumericLiterals), `parseInt("10", 2);`, 1},
		{rule_testing.EntryOf(test, core.PreferExponentiationOperator), `globalThis.Math.pow(2, 3);`, 1},
		{rule_testing.EntryOf(test, core.PreferObjectHasOwn), `Object.prototype.hasOwnProperty.call({}, "x");`, 1},
		{rule_testing.EntryOf(test, core.PreferPromiseRejectErrors), `Promise.reject(undefined);`, 0},
		{rule_testing.EntryOf(test, core.NoUndefInit), `let x = undefined;`, 1},
		{
			nullish,
			`const Boolean = (v: unknown) => v; declare const x: string | undefined; Boolean(x || "fallback");`,
			1,
		},
		{
			rule_testing.EntryOf(test, typescript.ConsistentGenericConstructors),
			`class Uint8Array<T> {} const x: Uint8Array<string> = new Uint8Array();`,
			1,
		},
		{rule_testing.EntryOf(test, react.UnsupportedSyntax), `function useThing() { useState(); eval("1"); }`, 0},
		{
			rule_testing.EntryOf(test, next.NoScriptComponentInHead),
			`import Head from "next/head"; const tree = <Head><Script /></Head>;`,
			1,
		},
		{
			rule_testing.EntryOf(test, next.NoDuplicateHead),
			`import Head from "next/head"; const tree = <><Head/><Head/></>;`,
			1,
		},
		{
			rule_testing.EntryOf(test, next.NoTitleInDocumentHead),
			`import {Head} from "next/document"; const tree = <Head><title>x</title></Head>;`,
			1,
		},
		{
			rule_testing.EntryOf(test, typescript.PreferForOf),
			`const xs=[1,2]; for(let i=0;i<xs.length;i++){ void xs[i]; }`,
			1,
		},
		{
			rule_testing.EntryOf(test, typescript.NoUnusedPrivateClassMembers),
			`class C { private unused=0; private used=1; method(){return this.used;} }`,
			1,
		},
		{
			rule_testing.EntryOf(test, typescript.NoUnnecessaryQualifier),
			`namespace A { export const x=1; const y=A.x; }`,
			1,
		},
		{logical, `let x; if (x === null || x === undefined) x = "a";`, 1},
		{
			rule_testing.EntryOf(test, core.PreferArrowCallback),
			`foo(function(){ const arguments = 1; return arguments; });`,
			1,
		},
		{
			rule_testing.EntryOf(test, react.NoAdjacentInlineElements),
			`import {createElement} from "react"; createElement("div", undefined, [createElement("a"),createElement("span")]);`,
			1,
		},
		{
			rule_testing.EntryOf(test, react.NoMultiComp),
			`import {createElement} from "react"; function A(){return createElement("div");} function B(){return createElement("div");}`,
			1,
		},
		{
			rule_testing.EntryOf(test, react.NoObjectTypeAsDefaultProperty),
			`import {createElement} from "react"; function A({items=[]}) {return createElement("div");}`,
			1,
		},
		{
			rule_testing.EntryOf(test, react.NoUnstableNestedComponents),
			`import {createElement} from "react"; function Parent(){function Child(){return createElement("div");} return createElement(Child);}`,
			1,
		},
		{
			rule_testing.EntryOf(test, core.NoElseReturn),
			// The lifted name is the import, so the collision reader runs and the repair is withheld.
			`function pick(a: boolean) { if (a) { return 1; } else { const value = 2; return value; } }`,
			0,
		},
		{
			rule_testing.EntryOf(test, next.NoAsyncClientComponent),
			`async function Widget() { return null; } export default Widget;`,
			0,
		},
		{
			rule_testing.EntryOf(test, react.NoArrayIndexKey),
			`import {cloneElement} from "react"; [1].map((x, i) => cloneElement(x as never, { key: i }));`,
			0,
		},
		{
			rule_testing.EntryOf(test, adamic.NoUncheckedCast),
			`declare function load(): unknown; interface User { readonly name: string } const user = load() as User; void user;`,
			0,
		},
		{rule_testing.EntryOf(test, core.GetterReturn), `const box = { get size() { void 0; } }; void box;`, 0},
		{
			rule_testing.EntryOf(test, nexus.CorrectnessNoImplicitReturn),
			`export function label(kind: string) { if (kind === "a") { return "A"; } }`,
			0,
		},
		{rule_testing.EntryOf(test, core.NoConstantBinaryExpression), `declare const x: number; void (+x == null);`, 0},
		{rule_testing.EntryOf(test, core.NoInvalidRegexp), `RegExp("[");`, 0},
		{
			rule_testing.EntryOf(test, core.NoSetterReturn),
			`const box = { set size(value: number) { return value; } }; void box;`,
			0,
		},
		{rule_testing.EntryOf(test, core.PreferObjectSpread), `Object.assign({}, { a: 1 });`, 1},
		{
			rule_testing.EntryOf(test, core.PreserveCaughtError),
			`try { void 0; } catch (error) { throw new Error("failed"); }`,
			1,
		},
		{rule_testing.EntryOf(test, typescript.ConsistentTypeDefinitions), `type Shape = { size: number };`, 1},
		{rule_testing.EntryOf(test, typescript.PreferFunctionType), `interface Callback { (): void }`, 1},
		{rule_testing.EntryOf(test, nexus.ConsistencyRequireTypeSuffix), `type Shape = { size: number };`, 1},
		{
			rule_testing.EntryOf(test, typescript.ConsistentReturn),
			`function pick(a: boolean) { if (a) { return 1; } return; } void pick;`,
			0,
		},
		{
			rule_testing.EntryOf(test, typescript.NoUnsafeReturn),
			`declare const raw: any; function read() { return raw; } void read;`,
			0,
		},
		{
			rule_testing.EntryOf(test, typescript.ReturnAwait),
			`declare function load(): Promise<number>; async function read() { try { return load(); } catch { return 0; } } void read;`,
			1,
		},
		{rule_testing.EntryOf(test, core.RequireAwait), `async function read() { return 1; } void read;`, 1},
	} {
		test.Run(tc.subject.Name, func(test *testing.T) {
			test.Parallel()
			source := tc.source
			if tc.suppressed != 0 {
				source = "// cohere-disable-next-line " + tc.subject.Name + "\n" + source
			}
			root := writeProject(test, map[string]string{
				"tsconfig.json": strings.ReplaceAll(minimalConfiguration, "./*.ts", "./*.ts*"),
				"lib.ts":        "export function value(): string { return \"before\"; }\n",
				"consumer.tsx": prologues[tc.subject.Name] + "import { value } from \"./lib\";\nvoid value;\n" +
					source + "\n",
			})
			counter := &countingRule{ran: map[string]int{}}
			rules := []rule.Entry{counter.wrap(tc.subject)}
			before, recorded, shapes := shapeWalk(test, root, rules, nil, nil)
			if len(before.Diagnostics)+before.Coverage.Suppressed != 1 || before.Coverage.Suppressed != tc.suppressed {
				test.Fatalf(
					"want exactly one real finding (suppressed %d), got %v, suppressed %d",
					tc.suppressed,
					diagnosticKeys(before.Diagnostics),
					before.Coverage.Suppressed,
				)
			}
			var entry *program.LintCacheEntry
			for index := range recorded.Entries {
				if filepath.Base(recorded.Entries[index].Path) == "consumer.tsx" {
					entry = &recorded.Entries[index]
				}
			}
			if entry == nil || len(entry.Findings)+len(entry.Withheld) != 1 {
				test.Fatal("the reporting consumer was not cached with its finding or suppression")
			}
			path := filepath.Join(root, "lib.ts")
			if writeError := os.WriteFile(
				path,
				[]byte("export function value(): string { return \"edited body\"; }\n"),
				0o644,
			); writeError != nil {
				test.Fatal(writeError)
			}
			counter.ran = map[string]int{}
			body, bodyCache, bodyShapes := shapeWalk(test, root, rules, recorded, shapes)
			ran := counter.snapshot()
			cold := plainWalk(test, root, rules)
			if !reflect.DeepEqual(diagnosticKeys(body.Diagnostics), diagnosticKeys(cold.Diagnostics)) ||
				body.Coverage.Suppressed != cold.Coverage.Suppressed {
				test.Fatal("body replay differs from cold findings or suppressions")
			}
			if ran["consumer.tsx"] != 0 || body.ShapeKeyedRerun != 0 {
				test.Errorf(
					"body edit ran consumer %d times (ShapeKeyedRerun %d), want a replay",
					ran["consumer.tsx"],
					body.ShapeKeyedRerun,
				)
			}
			if ran["lib.ts"] != 1 {
				test.Errorf("edited lib ran %d times, want 1", ran["lib.ts"])
			}
			if shapes[path].Signature != bodyShapes[path].Signature || shapes[path].Syntax != bodyShapes[path].Syntax {
				test.Fatal("body edit moved a shape")
			}
			if writeError := os.WriteFile(
				path,
				[]byte("export function value(): number { return 1; }\n"),
				0o644,
			); writeError != nil {
				test.Fatal(writeError)
			}
			counter.ran = map[string]int{}
			signature, _, signatureShapes := shapeWalk(test, root, rules, bodyCache, bodyShapes)
			ran = counter.snapshot()
			cold = plainWalk(test, root, rules)
			if bodyShapes[path].Signature == signatureShapes[path].Signature &&
				bodyShapes[path].Syntax == signatureShapes[path].Syntax {
				test.Fatal("signature edit did not move the shape key")
			}
			if ran["consumer.tsx"] != 1 || signature.ShapeKeyedRerun != 1 {
				test.Errorf(
					"signature edit ran consumer %d times (ShapeKeyedRerun %d), want 1",
					ran["consumer.tsx"],
					signature.ShapeKeyedRerun,
				)
			}
			if !reflect.DeepEqual(diagnosticKeys(signature.Diagnostics), diagnosticKeys(cold.Diagnostics)) ||
				signature.Coverage.Suppressed != cold.Coverage.Suppressed {
				test.Fatal("signature refresh differs from cold findings or suppressions")
			}
			if len(cold.Diagnostics)+cold.Coverage.Suppressed != 1 {
				test.Fatal("signature edit lost the real finding")
			}
			if tc.suppressed != 0 {
				if writeError := os.WriteFile(
					filepath.Join(root, "consumer.tsx"),
					[]byte(prologues[tc.subject.Name]+"import { value } from \"./lib\";\nvoid value;\n"+tc.source+"\n"),
					0o644,
				); writeError != nil {
					test.Fatal(writeError)
				}
				active := plainWalk(test, root, rules)
				if len(active.Diagnostics) != 1 {
					test.Fatal("unsuppressed control produced no finding")
				}
			}
		})
	}
}

// The rows above edit value(), which none of their rules reads, so a row there passes even for a rule that ignores
// its import. These four read what an imported then takes: three ask whether a value is a thenable, through
// type_checking.IsCallback, and consistent-return asks what an async function returning it awaits to, which the
// checker reads off then's first callback. So here lib.ts's make() returns an object whose then takes a rest of
// callbacks, and the edit flips that rest parameter to a plain one. The object stops being a thenable, the finding on
// consumer.ts appears or goes, and the shape moves, so the rule must run there again. An edit inside then's body
// leaves the shape where it was, and the finding replays.
func TestThenableRulesFollowAnImportedThenSignature(test *testing.T) {
	test.Parallel()
	for _, tc := range []struct {
		subject rule.Entry
		// value is the type each of then's callbacks takes, which sets what make() awaits to.
		value  string
		source string
		// rest and plain are the findings on consumer.ts while then's parameter is a rest one, and after the flip.
		rest, plain int
		// suppressed has the source run under a disable comment, since a finding with a repair is never cached.
		suppressed bool
	}{
		{
			subject: rule_testing.EntryOf(test, typescript.ConsistentReturn),
			value:   "void",
			source:  `async function pick(a: boolean) { if (a) { return make(); } return; } void pick;`,
			rest:    0,
			plain:   1,
		},
		{
			subject: rule_testing.EntryOf(test, typescript.NoUnsafeReturn),
			value:   "any",
			source:  `async function read() { return make(); } void read;`,
			rest:    1,
			plain:   0,
		},
		{
			subject:    rule_testing.EntryOf(test, typescript.ReturnAwait),
			value:      "number",
			source:     `async function read() { try { return make(); } catch { return 0; } } void read;`,
			rest:       1,
			plain:      0,
			suppressed: true,
		},
		// A function typed to return what make() returns needs its async only while that is a thenable.
		{
			subject:    rule_testing.EntryOf(test, core.RequireAwait),
			value:      "number",
			source:     `const read: () => ReturnType<typeof make> = async () => 1; void read;`,
			rest:       0,
			plain:      1,
			suppressed: true,
		},
	} {
		test.Run(tc.subject.Name, func(test *testing.T) {
			test.Parallel()
			lib := func(parameter string, body string) string {
				return "export function make() {\n  return { then(" + parameter + ": Array<(value: " + tc.value +
					") => void>) {" + body + "} };\n}\n"
			}
			source := tc.source
			if tc.suppressed {
				source = "// cohere-disable-next-line " + tc.subject.Name + "\n" + source
			}
			root := writeProject(test, map[string]string{
				"tsconfig.json": minimalConfiguration,
				"lib.ts":        lib("...callbacks", ""),
				"consumer.ts":   "import { make } from \"./lib\";\n" + source + "\n",
			})
			// What the rule reported on consumer.ts, withheld or not. A disable comment with nothing to withhold is
			// reported as unused, which the comparisons with cold hold but this count leaves out.
			found := func(result program.Result) int {
				count := result.Coverage.Suppressed
				for _, diagnostic := range result.Diagnostics {
					if diagnostic.RuleName == tc.subject.Name {
						count++
					}
				}
				return count
			}
			counter := &countingRule{ran: map[string]int{}}
			rules := []rule.Entry{counter.wrap(tc.subject)}
			before, recorded, shapes := shapeWalk(test, root, rules, nil, nil)
			if found(before) != tc.rest {
				test.Fatalf("with a rest then, want %d findings, got %v, suppressed %d",
					tc.rest, diagnosticKeys(before.Diagnostics), before.Coverage.Suppressed)
			}

			path := filepath.Join(root, "lib.ts")
			if writeError := os.WriteFile(
				path, []byte(lib("...callbacks", " void callbacks; ")), 0o644,
			); writeError != nil {
				test.Fatal(writeError)
			}
			counter.ran = map[string]int{}
			body, bodyCache, bodyShapes := shapeWalk(test, root, rules, recorded, shapes)
			ran := counter.snapshot()
			cold := plainWalk(test, root, rules)
			if shapes[path].Signature != bodyShapes[path].Signature || shapes[path].Syntax != bodyShapes[path].Syntax {
				test.Fatal("an edit inside then's body moved the shape")
			}
			if ran["consumer.ts"] != 0 || body.ShapeKeyedRerun != 0 {
				test.Errorf("body edit ran consumer %d times (ShapeKeyedRerun %d), want a replay",
					ran["consumer.ts"], body.ShapeKeyedRerun)
			}
			if !reflect.DeepEqual(diagnosticKeys(body.Diagnostics), diagnosticKeys(cold.Diagnostics)) ||
				found(body) != found(cold) || found(cold) != tc.rest {
				test.Fatalf("body replay %v (suppressed %d) differs from cold %v (suppressed %d), want %d",
					diagnosticKeys(body.Diagnostics), body.Coverage.Suppressed,
					diagnosticKeys(cold.Diagnostics), cold.Coverage.Suppressed, tc.rest)
			}

			if writeError := os.WriteFile(
				path, []byte(lib("callbacks", " void callbacks; ")), 0o644,
			); writeError != nil {
				test.Fatal(writeError)
			}
			counter.ran = map[string]int{}
			flipped, _, flippedShapes := shapeWalk(test, root, rules, bodyCache, bodyShapes)
			ran = counter.snapshot()
			cold = plainWalk(test, root, rules)
			if bodyShapes[path].Signature == flippedShapes[path].Signature &&
				bodyShapes[path].Syntax == flippedShapes[path].Syntax {
				test.Fatal("flipping then's rest parameter left the shape where it was")
			}
			if ran["consumer.ts"] != 1 || flipped.ShapeKeyedRerun != 1 {
				test.Errorf("the flip ran consumer %d times (ShapeKeyedRerun %d), want 1",
					ran["consumer.ts"], flipped.ShapeKeyedRerun)
			}
			if !reflect.DeepEqual(diagnosticKeys(flipped.Diagnostics), diagnosticKeys(cold.Diagnostics)) ||
				found(flipped) != found(cold) || found(cold) != tc.plain {
				test.Fatalf("after the flip, cached %v (suppressed %d) and cold %v (suppressed %d), want %d",
					diagnosticKeys(flipped.Diagnostics), flipped.Coverage.Suppressed,
					diagnosticKeys(cold.Diagnostics), cold.Coverage.Suppressed, tc.plain)
			}
		})
	}
}

// Foreign initializers must move the shape whenever the recognizer can observe their edit. The two
// nested negative cases are visibility controls, not evidence that hidden syntax is safe to inspect.
func TestPragmaInitializersRespectGlobalsAndInvalidateReadInputs(test *testing.T) {
	test.Parallel()
	for _, tc := range []struct{ name, lib, consumer string }{
		{
			"script",
			"declare const React: { createElement: (...args: any[]) => unknown }; declare const Other: typeof React; const createElement = React.createElement;",
			"import \"./lib\"; createElement(\"div\", undefined, [createElement(\"a\"), createElement(\"span\")]);",
		},
		{
			"top-level-var-block",
			"declare const React: { createElement: (...args: any[]) => unknown }; declare const Other: typeof React; if (true) { var createElement = React.createElement; }",
			"import \"./lib\"; createElement(\"div\", undefined, [createElement(\"a\"), createElement(\"span\")]);",
		},
		{
			"merged-namespace",
			"declare const React: { createElement: (...args: any[]) => unknown }; declare const Other: typeof React; namespace Shared { export const createElement = React.createElement; }",
			"/// <reference path=\"./lib.ts\" />\nnamespace Shared { createElement(\"div\", undefined, [createElement(\"a\"), createElement(\"span\")]); }",
		},
		{
			"module-alias-is-not-followed",
			"declare const React: { createElement: (...args: any[]) => unknown }; declare const Other: typeof React; export const createElement = React.createElement;",
			"import { createElement } from \"./lib\"; createElement(\"div\", undefined, [createElement(\"a\"), createElement(\"span\")]);",
		},
		{
			"foreign-function-local-is-not-visible",
			"declare const React: { createElement: (...args: any[]) => unknown }; declare const Other: typeof React; export function setup() { const createElement = React.createElement; }",
			"import { setup } from \"./lib\"; void setup; createElement(\"div\", undefined, [createElement(\"a\"), createElement(\"span\")]);",
		},
		{
			"global-augmentation-inside-function",
			"export {}; declare const React: { createElement: (...args: any[]) => unknown }; declare const Other: typeof React; function setup() { declare global { var createElement = React.createElement; } }",
			"import \"./lib\"; createElement(\"div\", undefined, [createElement(\"a\"), createElement(\"span\")]);",
		},
	} {
		test.Run(tc.name, func(test *testing.T) {
			test.Parallel()
			subject := react.NoAdjacentInlineElements
			lib := tc.lib + "\nfunction shapeProbe(): string { return \"before\"; }\n"
			root := writeProject(
				test,
				map[string]string{"tsconfig.json": minimalConfiguration, "lib.ts": lib, "consumer.ts": tc.consumer},
			)
			counter := &countingRule{ran: map[string]int{}}
			rules := []rule.Entry{counter.wrap(rule_testing.EntryOf(test, subject))}
			before, cache, shapes := shapeWalk(test, root, rules, nil, nil)
			positive := tc.name == "script" || tc.name == "top-level-var-block" || tc.name == "merged-namespace"
			want := 0
			if positive {
				want = 1
			}
			if len(before.Diagnostics) != want {
				test.Fatalf("initial findings %v, want %d", diagnosticKeys(before.Diagnostics), want)
			}
			path := filepath.Join(root, "lib.ts")
			bodyText := strings.Replace(lib, "return \"before\";", "return \"edited body\";", 1)
			if writeError := os.WriteFile(path, []byte(bodyText), 0o644); writeError != nil {
				test.Fatal(writeError)
			}
			counter.ran = map[string]int{}
			body, bodyCache, bodyShapes := shapeWalk(test, root, rules, cache, shapes)
			ran := counter.snapshot()
			cold := plainWalk(test, root, rules)
			// Global scripts and augmentations participate in the checker's content-keyed global
			// component. The module-only cases can replay; globals conservatively rerun.
			global := positive || tc.name == "global-augmentation-inside-function"
			bodyRuns := 0
			if global {
				bodyRuns = 1
			}
			if ran["consumer.ts"] != bodyRuns || body.ShapeKeyedRerun != bodyRuns {
				test.Errorf(
					"body edit ran consumer %d times (shape %d), want %d",
					ran["consumer.ts"],
					body.ShapeKeyedRerun,
					bodyRuns,
				)
			}
			if shapes[path].Signature != bodyShapes[path].Signature || shapes[path].Syntax != bodyShapes[path].Syntax {
				test.Fatal("body edit moved shape")
			}
			if !reflect.DeepEqual(diagnosticKeys(body.Diagnostics), diagnosticKeys(cold.Diagnostics)) ||
				len(cold.Diagnostics) != want {
				test.Fatal("body replay differs from cold")
			}
			signatureText := strings.Replace(
				bodyText,
				"function shapeProbe(): string { return \"edited body\"; }",
				"function shapeProbe(): number { return 1; }",
				1,
			)
			if writeError := os.WriteFile(path, []byte(signatureText), 0o644); writeError != nil {
				test.Fatal(writeError)
			}
			counter.ran = map[string]int{}
			signature, signatureCache, signatureShapes := shapeWalk(test, root, rules, bodyCache, bodyShapes)
			ran = counter.snapshot()
			cold = plainWalk(test, root, rules)
			if ran["consumer.ts"] != 1 || signature.ShapeKeyedRerun != 1 {
				test.Errorf("signature edit ran consumer %d times, want 1", ran["consumer.ts"])
			}
			if bodyShapes[path].Signature == signatureShapes[path].Signature &&
				bodyShapes[path].Syntax == signatureShapes[path].Syntax {
				test.Fatal("signature edit left shape unchanged")
			}
			if !reflect.DeepEqual(diagnosticKeys(signature.Diagnostics), diagnosticKeys(cold.Diagnostics)) ||
				len(cold.Diagnostics) != want {
				test.Fatal("signature refresh differs from cold")
			}
			initializerText := strings.Replace(signatureText, "= React.createElement", "= Other.createElement", 1)
			if writeError := os.WriteFile(path, []byte(initializerText), 0o644); writeError != nil {
				test.Fatal(writeError)
			}
			counter.ran = map[string]int{}
			edited, _, editedShapes := shapeWalk(test, root, rules, signatureCache, signatureShapes)
			ran = counter.snapshot()
			cold = plainWalk(test, root, rules)
			moved := signatureShapes[path].Signature != editedShapes[path].Signature ||
				signatureShapes[path].Syntax != editedShapes[path].Syntax
			wantMoved := positive || tc.name == "module-alias-is-not-followed"
			if moved != wantMoved {
				test.Errorf("initializer shape moved %v, want %v", moved, wantMoved)
			}
			wantRuns := 0
			if wantMoved || global {
				wantRuns = 1
			}
			if ran["consumer.ts"] != wantRuns {
				test.Errorf("initializer edit ran consumer %d times, want %d", ran["consumer.ts"], wantRuns)
			}
			if !reflect.DeepEqual(diagnosticKeys(edited.Diagnostics), diagnosticKeys(cold.Diagnostics)) ||
				len(cold.Diagnostics) != 0 {
				test.Fatal("initializer refresh/replay differs from cold zero findings")
			}
		})
	}
}
