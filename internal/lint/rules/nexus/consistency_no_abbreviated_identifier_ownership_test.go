package nexus

import (
	"strings"
	"testing"

	"github.com/system-inc/cohere/internal/lint/testing"
)

// TestConsistencyNoAbbreviatedIdentifierJudgesTypeMemberKeys pins the shape that was silently exempt.
//
// `IsForeignName` answers true for a property signature, and it is right to for
// `consistency-no-ambiguous-identifier`, which shares it and wants the whole family skipped. This
// rule subtracts type member keys back out, because the original only withholds the autofix there
// rather than the finding, and this port has no autofix to withhold.
//
// The `maxAgentsBytes` case is the real one, reduced from `modules/pensieve/PensieveBootstrap.ts`
// where a full eslint run reports five findings this port reported zero of. A method signature is
// included because the original walks `Identifier` without distinguishing the two member kinds, and
// a nested type literal because the skip was keyed on the parent node rather than on depth.
func TestConsistencyNoAbbreviatedIdentifierJudgesTypeMemberKeys(test *testing.T) {
	test.Parallel()

	cases := []struct {
		name       string
		sourceText string
		wantIds    []string
	}{
		{
			"an interface member carrying a prefix abbreviation",
			"interface BootstrapOptionsInterface {\n    maxAgentsBytes?: number;\n}\n",
			[]string{"abbreviatedIdentifier"},
		},
		{
			"two interface members, the shape measured on the real tree",
			"interface BootstrapOptionsInterface {\n    maxAgentsBytes?: number;\n    maxBootBytes?: number;\n}\n",
			[]string{"abbreviatedIdentifier", "abbreviatedIdentifier"},
		},
		{
			"a type literal member",
			"type BootstrapOptionsType = {\n    maxBootBytes?: number;\n};\n",
			[]string{"abbreviatedIdentifier"},
		},
		{
			"a method signature key",
			"interface ReaderInterface {\n    maxDepth(): number;\n}\n",
			[]string{"abbreviatedIdentifier"},
		},
	}
	for _, testCase := range cases {
		test.Run(testCase.name, func(test *testing.T) {
			test.Parallel()
			result := rule_testing.Run(test, ConsistencyNoAbbreviatedIdentifier, abbreviatedFile, testCase.sourceText)
			rule_testing.ExpectFindings(test, result, testCase.wantIds...)
		})
	}
}

// TestConsistencyNoAbbreviatedIdentifierStillSkipsTheRestOfTheForeignFamily is the control.
//
// The narrowing above subtracts exactly one member from `IsForeignName`'s set. Without this test a
// mutation widening it to "never skip a foreign name" would pass every assertion in this rule's
// tests, since nothing else asserts the remaining exemptions survive.
func TestConsistencyNoAbbreviatedIdentifierStillSkipsTheRestOfTheForeignFamily(test *testing.T) {
	test.Parallel()

	cases := []struct{ name, sourceText string }{
		{"a property read", "const value = thing.maxAgentsBytes;\n"},
		{"an import specifier", "import { maxAgentsBytes } from 'external';\n"},
		{"a namespace import", "import * as maxAgentsBytes from 'external';\n"},
	}
	for _, testCase := range cases {
		test.Run(testCase.name, func(test *testing.T) {
			test.Parallel()
			result := rule_testing.Run(test, ConsistencyNoAbbreviatedIdentifier, abbreviatedFile, testCase.sourceText)
			rule_testing.ExpectClean(test, result)
		})
	}
}

// TestConsistencyNoAbbreviatedIdentifierSkipsNamesTheCodeOnlyReads holds the principle from
// api-phi-health's parity sweep (#dx1vrfm): the rule judges names the code declares, never names it
// reads from elsewhere or renames away from. Each silent row is one of the six reported sites in
// shape; each reporting row is the nearest shape the rule must still catch.
func TestConsistencyNoAbbreviatedIdentifierSkipsNamesTheCodeOnlyReads(test *testing.T) {
	test.Parallel()

	silent := []struct{ name, sourceText string }{
		// ModuleTestDiscovery.ts: tsconfig-paths' loadConfig, read in a type query and a call.
		{
			"a reference to an imported name",
			"import { loadConfig } from 'tsconfig-paths';\nlet configuration: ReturnType<typeof loadConfig> | undefined;\nconfiguration = loadConfig('.');\nexport { configuration };\n",
		},
		// OrmSchemaBuilderDrizzleMySql.ts: drizzle's char, called.
		{
			"a call of an imported function",
			"import { char } from 'drizzle-orm/mysql-core';\nexport const column = char('name', { length: 36 });\n",
		},
		{
			"a reference to a default import",
			"import loadConfig from 'config-loader';\nexport const configuration = loadConfig();\n",
		},
		// MappedJoins.test.ts: drizzle's params key, renamed on destructure.
		{
			"a destructuring key renamed away",
			"declare const query: { toSQL(): Record<string, unknown> };\nconst { sql: statement, params: parameters } = query.toSQL();\nexport { statement, parameters };\n",
		},
		// FileStorageVideoDerivativeService.ts: an external maxBitrate key, renamed on destructure.
		{
			"an external key renamed away",
			"declare const entry: Record<string, unknown>;\nconst { maxBitrate: maximumBitrate } = entry;\nexport { maximumBitrate };\n",
		},
	}
	for _, testCase := range silent {
		test.Run(testCase.name, func(test *testing.T) {
			test.Parallel()
			rule_testing.ExpectClean(
				test,
				rule_testing.Run(test, ConsistencyNoAbbreviatedIdentifier, abbreviatedFile, testCase.sourceText),
			)
		})
	}

	fires := []struct{ name, sourceText, id string }{
		// A shorthand destructure declares the abbreviated name in this file.
		{
			"a shorthand destructure",
			"declare const query: { params: unknown[] };\nconst { params } = query;\nexport { params };\n",
			"abbreviatedIdentifier",
		},
		// The local half of a rename is this file's name.
		{
			"a rename onto an abbreviation",
			"declare const entry: { maximumBitrate: number };\nconst { maximumBitrate: maxBitrate } = entry;\nexport { maxBitrate };\n",
			"abbreviatedIdentifier",
		},
		// A file that shadows an import declares that name too, so it is judged rather than guessed.
		{
			"a local that shadows an import",
			"import { char } from 'drizzle-orm/mysql-core';\nexport function build() {\n    const char = 1;\n    return char;\n}\nexport { char as column };\n",
			"abbreviatedIdentifier",
		},
	}
	for _, testCase := range fires {
		test.Run(testCase.name, func(test *testing.T) {
			test.Parallel()
			result := rule_testing.Run(test, ConsistencyNoAbbreviatedIdentifier, abbreviatedFile, testCase.sourceText)
			if len(result.Diagnostics) == 0 {
				test.Fatalf("expected a finding, got none")
			}
			if result.Diagnostics[0].Message.Id != testCase.id {
				test.Fatalf("expected %s first, got %v", testCase.id, result.MessageIds())
			}
		})
	}
}

// TestConsistencyNoAbbreviatedIdentifierLeavesNextRouteContractsAlone covers the floor
// `nextjs.IsRouteContractExport` sets with no options at all.
//
// `maxDuration` is the case no consumer list carried: it passes the `max[A-Z]` gate, and the rule
// told route authors to write `maximumDuration`, which Next then silently ignores. Each silent case is
// paired with the same text in a file Next does not read, which must still report, so the exemption
// is shown to come from the route file rather than from the name.
func TestConsistencyNoAbbreviatedIdentifierLeavesNextRouteContractsAlone(test *testing.T) {
	test.Parallel()

	const routeFile = "/repository/app/api/report/route.ts"
	const pageFile = "/repository/app/blog/[slug]/page.tsx"
	cases := []struct {
		name       string
		fileName   string
		sourceText string
		wantIds    []string
	}{
		{"maxDuration in a route", routeFile, "export const maxDuration = 60;", nil},
		{
			"maxDuration outside a route",
			abbreviatedFile,
			"export const maxDuration = 60;",
			[]string{"abbreviatedIdentifier"},
		},
		{
			"generateStaticParams in a page",
			pageFile,
			"export async function generateStaticParams() { return []; }",
			nil,
		},
		{
			"generateStaticParams outside a route",
			abbreviatedFile,
			"export async function generateStaticParams() { return []; }",
			[]string{"abbreviatedSuffix"},
		},
		{"dynamicParams in a page", pageFile, "export const dynamicParams = false;", nil},
		{"config in a page", pageFile, "export const config = {};", nil},
		{
			"a reference to the export is the export",
			pageFile,
			"export const maxDuration = 60;\nconsole.log(maxDuration);",
			nil,
		},
		// A nested binding sharing the spelling is a different variable, judged on its merits, at its
		// declaration, as every name is.
		{
			"a nested config shadows the contract",
			pageFile,
			"export function load() {\n    const config = 1;\n    return config;\n}",
			[]string{"abbreviatedIdentifier"},
		},
		{
			"a parameter named for the contract",
			pageFile,
			"export function load(maxDuration: number) {\n    return 1;\n}",
			[]string{"abbreviatedIdentifier"},
		},
		// Contracts differ by file: a page has no http methods and a route has no metadata, and
		// `params` is no contract export anywhere, so it keeps its own options-driven handling.
		{"a page is not a route handler", routeFile, "export const generateViewport = () => ({});", nil},
	}

	for _, testCase := range cases {
		test.Run(testCase.name, func(test *testing.T) {
			test.Parallel()
			result := rule_testing.Run(test, ConsistencyNoAbbreviatedIdentifier, testCase.fileName, testCase.sourceText)
			if len(testCase.wantIds) == 0 {
				rule_testing.ExpectClean(test, result)
				return
			}
			rule_testing.ExpectFindings(test, result, testCase.wantIds...)
		})
	}
}

// Typed ownership fixtures use the same spelling on both sides of each boundary.
// #nweav21 controls (go test ./internal/lint/rules/nexus -run
// ^TestConsistencyNoAbbreviatedIdentifierOwnedProperties$): old code fails 30/63; skipping all
// owned properties fails 34/63; ignoring ownership fails 29/63. Appending a maxAgentsBytes
// binding to each subject fails all 63/63, including every silent fixture.
// Exact spans ensure a contextual literal is silent while its declaration reports once.
// The setup path preserves our tsconfig: the cached harness forces every source file into a
// module, which would prevent the global interface-merging fixture from actually merging.
func TestConsistencyNoAbbreviatedIdentifierOwnedProperties(test *testing.T) {
	test.Parallel()
	cases := []struct {
		name, source string
		want         int
	}{
		{
			"own ref property",
			`interface Session { ref: unknown; params: unknown; config: unknown; args: unknown; maxDuration: number } function forward(...args: unknown[]) {}`,
			6,
		},
		{"own queryFn property", `const session = { queryFn: () => 500 };`, 1},
		{"interface property", `interface Session { durationMs: number }`, 1},
		{"type property", `type Session = { durationMs: number }`, 1},
		{"interface method", `interface Session { durationMs(): number }`, 1},
		{"class property", `class Session { durationMs = 500 }`, 1},
		{"class method", `class Session { durationMs() { return 500 } }`, 1},
		{"class accessor", `class Session { get durationMs() { return 500 } }`, 1},
		{"own literal", `const session = { durationMs: 500 };`, 1},
		{"literal method", `const session = { durationMs() { return 500 } };`, 1},
		{"literal accessor", `const session = { get durationMs() { return 500 } };`, 1},
		{"string interface key", `interface Session { "durationMs": number }`, 1},
		{"string literal key", `const session = { "durationMs": 500 };`, 1},
		{"index signature", `const session: { [key: string]: number } = { durationMs: 500 };`, 1},
		{"Record", `const session: Record<string, number> = { durationMs: 500 };`, 1},
		{
			"generic schema",
			`declare const Schema: { object<T>(shape: T): T }; const session = Schema.object({ durationMs: 500 });`,
			1,
		},
		{
			"schema index",
			`declare const Schema: { object(shape: Record<string, unknown>): unknown }; const session = Schema.object({ durationMs: 500 });`,
			1,
		},
		{
			"own interface contextual key",
			`interface Session { durationMs: number } const session: Session = { durationMs: 500 };`,
			1,
		},
		{
			"own type contextual key",
			`type Session = { durationMs: number }; const session: Session = { durationMs: 500 };`,
			1,
		},
		{
			"own satisfies key",
			`interface Session { durationMs: number } const session = { durationMs: 500 } satisfies Session;`,
			1,
		},
		{
			"dependency contextual key",
			`import { Options } from 'wire'; const session: Options = { durationMs: 500 };`,
			0,
		},
		{"dependency argument", `import { accept } from 'wire'; accept({ durationMs: 500 });`, 0},
		{"dependency string key", `import { Options } from 'wire'; const session: Options = { "durationMs": 500 };`, 0},
		{
			"dependency method",
			`import { Worker } from 'wire'; const session: Worker = { durationMs() { return 500 } };`,
			0,
		},
		{"dependency override", `import { Base } from 'wire'; class Session extends Base { durationMs = 500 }`, 0},
		{
			"dependency implementation",
			`import { Worker } from 'wire'; class Session implements Worker { durationMs() { return 500 } }`,
			0,
		},
		{
			"transitive dependency override",
			`import { Base } from 'wire'; class Middle extends Base {} class Session extends Middle { durationMs = 500 }`,
			0,
		},
		{
			"redeclared dependency override",
			`import { Base } from 'wire'; class Middle extends Base { durationMs = 100 } class Session extends Middle { durationMs = 500 }`,
			0,
		},
		{
			"static does not implement instance contract",
			`import { Options } from 'wire'; class Session implements Options { durationMs = 100; static durationMs = 500 }`,
			1,
		},
		{
			"generic constraint",
			`function define<T extends { durationMs: number }>(shape: T): T { return shape } const session = define({ durationMs: 500 });`,
			1,
		},
		{
			"own inferred contextual key",
			`const defaults = { durationMs: 100 }; const session: typeof defaults = { durationMs: 500 };`,
			1,
		},

		{"own override", `class Base { durationMs = 1 } class Session extends Base { durationMs = 500 }`, 2},
		{
			"own implementation",
			`interface Worker { durationMs(): number } class Session implements Worker { durationMs() { return 500 } }`,
			2,
		},
		{"module augmentation", `import 'wire'; declare module 'wire' { interface Options { durationMs: number } }`, 0},
		{"global augmentation", `export {}; declare global { interface Window { durationMs: number } }`, 0},
		{"merged foreign interface", `interface Host { durationMs: number }`, 0},
		{"own namespace", `namespace Local { export interface Session { durationMs: number } }`, 1},
		{"property read", `import { external } from 'wire'; const elapsed = external.durationMs;`, 0},
		{"this property read", `class Session { read() { return this.durationMs; } }`, 0},
		{"destructured key", `import { external } from 'wire'; const { durationMs: elapsed } = external;`, 0},
		{"import name", `import { durationMs } from 'wire';`, 0},
		{"JSX attribute", `declare const Widget: any; const element = <Widget durationMs={500} />;`, 0},
		{
			"dependency source",
			`import { Options } from 'source-wire'; const session: Options = { durationMs: 500 };`,
			0,
		},
		{
			"own imported declaration key",
			`import { Options } from './options'; const session: Options = { durationMs: 500 };`,
			0,
		},
		{"local library declaration", `const session: Host = { durationMs: 500 };`, 0},
		{
			"platform property",
			`class Session implements Pick<Math, 'max'> { max(...values: number[]) { return 500 } }`,
			0,
		},
		{
			"union contextual key",
			`import { Options } from 'wire'; const session: Options | { value: number } = { durationMs: 500 };`,
			0,
		},
		{
			"intersection contextual key",
			`import { Options } from 'wire'; const session: Options & { value: number } = { durationMs: 500, value: 1 };`,
			0,
		},
		{
			"nested contextual key",
			`import { Options } from 'wire'; const session: { timer: Options } = { timer: { durationMs: 500 } };`,
			0,
		},
		{
			"contextual return",
			`import { Options } from 'wire'; function create(): Options { return { durationMs: 500 }; }`,
			0,
		},
		{
			"contextual assignment",
			`import { Options } from 'wire'; let session: Options; session = { durationMs: 500 };`,
			0,
		},
		{"finite Record", `const session: Record<'durationMs', number> = { durationMs: 500 };`, 1},
		{"class expression", `const Session = class { durationMs = 500 };`, 1},
		{
			"dependency accessor",
			`import { Options } from 'wire'; class Session implements Options { get durationMs() { return 500 } }`,
			0,
		},
		{
			"dependency static override",
			`import { StaticBase } from 'wire'; class Session extends StaticBase { static durationMs = 500 }`,
			0,
		},
		{"own string class key", `class Session { "durationMs" = 500 }`, 1},
		{"own imported spelling", `import { durationMs } from 'wire'; interface Session { durationMs: number }`, 1},

		{
			"computed dependency declaration",
			`import { ComputedOptions } from 'wire'; const session: ComputedOptions = { durationMs: 500 };`,
			0,
		},
		{"computed interface key", `interface Session { ['durationMs']: number }`, 1},
		{"computed class key", `class Session { ['durationMs'] = 500 }`, 1},
		{"computed literal key", `const session = { ['durationMs']: 500 };`, 1},
		{"private class key", `class Session { #durationMs = 500; #idx = 0 }`, 2},

		{
			"full names",
			`interface Session { durationInMilliseconds: number } class Timer { durationInMilliseconds = 500 } const session = { durationInMilliseconds: 500 };`,
			0,
		},
	}
	for _, testCase := range cases {
		test.Run(testCase.name, func(test *testing.T) {
			test.Parallel()
			fileName := "subject.tsx"
			if testCase.name == "own ref property" {
				fileName = "app/page.tsx"
			}
			result := rule_testing.RunTypedFilesWithSetupAndOptions(
				test,
				ConsistencyNoAbbreviatedIdentifier,
				map[string]string{
					fileName:                            testCase.source,
					"tsconfig.json":                     `{ "compilerOptions": { "strict": true, "target": "ES2022", "lib": ["ES2022"], "types": [] }, "include": ["**/*.ts", "**/*.tsx"] }`,
					"node_modules/wire/index.d.ts":      `export interface ComputedOptions { ['durationMs']: number } export interface Options { durationMs: number } export interface Worker { durationMs(): number } export class StaticBase { static durationMs: number } export class Base { durationMs: number } export const external: Options; export const durationMs: number; export function accept(options: Options): void;`,
					"node_modules/source-wire/index.ts": `export interface Options { durationMs: number }`,
					"options.ts":                        `export interface Options { durationMs: number }`,
					"host.d.ts":                         `interface Host { durationMs: number }`,
				},
				fileName,
				ConsistencyNoAbbreviatedIdentifierOptions{
					FrameworkParameterFilePatterns: []string{"app/page.tsx"},
					FrameworkConstantFilePatterns:  []string{"app/page.tsx"},
				},
				func(string) {
					// The fixture's files are all in the map, so the directory needs nothing more.
				},
			)
			if len(result.Diagnostics) != testCase.want {
				test.Fatalf(
					"expected %d findings, got %d: %v",
					testCase.want,
					len(result.Diagnostics),
					result.MessageIds(),
				)
			}
			for _, diagnostic := range result.Diagnostics {
				text := result.SourceFile.Text()[diagnostic.Range.Pos():diagnostic.Range.End()]
				if text != "durationMs" &&
					text != `"durationMs"` &&
					text != "ref" &&
					text != "queryFn" &&
					text != "'durationMs'" &&
					text != "#durationMs" &&
					text != "#idx" &&
					text != "params" &&
					text != "config" &&
					text != "args" &&
					text != "maxDuration" {
					test.Errorf("finding at %q instead of the property declaration", text)
				}
			}
			if strings.HasPrefix(testCase.name, "own ") &&
				strings.Contains(testCase.name, "key") &&
				strings.Contains(testCase.source, "const session") &&
				len(result.Diagnostics) == 1 {
				if result.Diagnostics[0].Range.Pos() >= strings.Index(result.SourceFile.Text(), "const session") {
					test.Fatal("reported at literal instead of declaration")
				}
			}
		})
	}
}

// These dependency declarations retain React's SVGProps -> ClassAttributes -> RefAttributes
// inheritance and CSSProperties -> csstype.Properties inheritance, including the relevant fields.
func abbreviatedReactDependencyFiles(source string) map[string]string {
	return map[string]string{
		"subject.tsx": "import * as React from 'react';\ninterface SVGSVGElement {}\n" +
			"declare const condition: boolean;\ndeclare const previous: { height?: number } | undefined;\n" +
			source,
		"node_modules/react/index.d.ts": `
			import * as CSS from 'csstype';
			export interface RefObject<T> { current: T }
			export type RefCallback<T> = { bivarianceHack(instance: T | null): void }['bivarianceHack'];
			export type Ref<T> = RefCallback<T> | RefObject<T | null> | null;
			export interface Attributes { key?: string | number | bigint | null | undefined }
			export interface RefAttributes<T> extends Attributes { ref?: Ref<T> | undefined }
			export interface ClassAttributes<T> extends RefAttributes<T> {}
			export interface CSSProperties extends CSS.Properties<string | number> {}
			export interface SVGAttributes<T> {
				className?: string | undefined;
				height?: number | string | undefined;
				style?: CSSProperties | undefined;
				viewBox?: string | undefined;
				width?: number | string | undefined;
			}
			export interface SVGProps<T> extends SVGAttributes<T>, ClassAttributes<T> {}
		`,
		"node_modules/csstype/index.d.ts": `
			export interface Properties<TLength = (string & {}) | 0> {
				maxWidth?: TLength | 'max-content' | 'min-content' | 'none' | (string & {}) | undefined;
				minHeight?: TLength | 'max-content' | 'min-content' | (string & {}) | undefined;
			}
		`,
	}
}

// #nweav21 review controls: go test ./internal/lint/rules/nexus -run
// ^TestConsistencyNoAbbreviatedIdentifier(Combined|Spread)DependencyProperties$
// fails 10/56 cases on 356201b8 and when the composition guard is removed. Dropping the
// existing contextual type for spread/branch literals fails 20/56. A maxAgentsBytes plant
// appended to every subject fails all 56/56, including every reporting control.
func TestConsistencyNoAbbreviatedIdentifierCombinedDependencyProperties(test *testing.T) {
	test.Parallel()
	cases := []struct {
		name, source string
		want         int
	}{
		{"intersection", `type Properties = React.SVGProps<SVGSVGElement> & { ref?: React.Ref<SVGSVGElement> };`, 0},
		{"union", `type Properties = React.SVGProps<SVGSVGElement> | { ref?: React.Ref<SVGSVGElement> };`, 0},
		{
			"reversed intersection",
			`type Properties = { ref?: React.Ref<SVGSVGElement> } & React.SVGProps<SVGSVGElement>;`,
			0,
		},
		{
			"parenthesized",
			`type Properties = ((React.SVGProps<SVGSVGElement>) & (({ ref?: React.Ref<SVGSVGElement> })));`,
			0,
		},
		{
			"nested union constituent",
			`type Alternatives = React.SVGProps<SVGSVGElement> | { title: string }; type Properties = Alternatives & { ref?: React.Ref<SVGSVGElement> };`,
			0,
		},
		{
			"nested intersection constituent",
			`type Alternatives = React.SVGProps<SVGSVGElement> & { title: string }; type Properties = Alternatives | { ref?: React.Ref<SVGSVGElement> };`,
			0,
		},
		{"quoted member", `type Properties = React.SVGProps<SVGSVGElement> & { 'ref'?: React.Ref<SVGSVGElement> };`, 0},
		{
			"computed member",
			`type Properties = React.SVGProps<SVGSVGElement> & { ['ref']?: React.Ref<SVGSVGElement> };`,
			0,
		},
		{"method member", `type Properties = React.SVGProps<SVGSVGElement> & { ref?(): void };`, 0},
		{
			"only our intersection constituent declares it",
			`type Properties = React.SVGProps<SVGSVGElement> & { durationMs?: number };`,
			1,
		},
		{
			"only our union constituent declares it",
			`type Properties = React.SVGProps<SVGSVGElement> | { durationMs?: number };`,
			1,
		},
		{
			"both constituents ours",
			`type Attributes = { ref?: React.Ref<SVGSVGElement> }; type Properties = Attributes & { ref?: React.Ref<SVGSVGElement> };`,
			2,
		},
		{
			"own union",
			`type Attributes = { ref?: React.Ref<SVGSVGElement> }; type Properties = Attributes | { ref?: React.Ref<SVGSVGElement> };`,
			2,
		},
		{
			"nested property is a separate shape",
			`type Properties = React.SVGProps<SVGSVGElement> & { nested: { ref?: React.Ref<SVGSVGElement> } };`,
			1,
		},
		{
			"referenced declaration stays ours",
			`type Attributes = { ref?: React.Ref<SVGSVGElement> }; type Properties = React.SVGProps<SVGSVGElement> & Attributes;`,
			1,
		},
		{
			"mapped existing dependency property",
			`type Properties = Pick<React.SVGProps<SVGSVGElement>, 'ref'> & { ref?: React.Ref<SVGSVGElement> };`,
			0,
		},
		{
			"mapped generic declares no named property",
			`type Properties = Record<'ref', unknown> & { ref?: React.Ref<SVGSVGElement> };`,
			1,
		},
		{
			"index signature declares no named property",
			`type Properties = Record<string, unknown> & { ref?: React.Ref<SVGSVGElement> };`,
			1,
		},
		{
			"page properties unchanged",
			`type PageProperties = { params: Promise<{ slug: string }>; searchParams: Promise<Record<string, string>> };`,
			2,
		},
	}
	for _, testCase := range cases {
		test.Run(testCase.name, func(test *testing.T) {
			test.Parallel()
			result := rule_testing.RunTypedFiles(
				test,
				ConsistencyNoAbbreviatedIdentifier,
				abbreviatedReactDependencyFiles(testCase.source),
				"subject.tsx",
			)
			if len(result.Diagnostics) != testCase.want {
				test.Fatalf(
					"expected %d findings, got %d: %v",
					testCase.want,
					len(result.Diagnostics),
					result.MessageIds(),
				)
			}
		})
	}
}

// The checked-in checker already propagates context through these value-preserving expressions.
// All twenty typed cases are quiet on 356201b8; the seventeen owned/boundary cases report there.
// These pin that behavior without adding an unproven fallback walk.
func TestConsistencyNoAbbreviatedIdentifierSpreadDependencyProperties(test *testing.T) {
	test.Parallel()
	expressions := []struct{ name, source string }{
		{"direct spread", `{ maxWidth: 'x' }`},
		{"and", `condition && { maxWidth: 'x' }`},
		{"or right", `previous || { maxWidth: 'x' }`},
		{"or left", `{ maxWidth: 'x' } || previous`},
		{"nullish right", `previous ?? { maxWidth: 'x' }`},
		{"nullish left", `{ maxWidth: 'x' } ?? previous`},
		{"conditional true", `condition ? { maxWidth: 'x' } : {}`},
		{"conditional false", `condition ? {} : { maxWidth: 'x' }`},
		{"parenthesized", `((condition && ({ maxWidth: 'x' })))`},
		{"nested spreads", `{ ...(condition && { maxWidth: 'x' }) }`},
	}
	for _, expression := range expressions {
		test.Run(expression.name, func(test *testing.T) {
			test.Parallel()
			cases := []struct {
				name, source string
				want         int
			}{
				{"dependency context", "const style: React.CSSProperties = { ...(" + expression.source + ") };", 0},
				{
					"JSX style context",
					"declare function Icon(properties: React.SVGProps<SVGSVGElement>): any; " +
						"const icon = <Icon style={{ ...(" +
						expression.source +
						") }} />;",
					0,
				},
				{"own shape", "const style = { ...(" + expression.source + ") };", 1},
			}
			for _, testCase := range cases {
				test.Run(testCase.name, func(test *testing.T) {
					test.Parallel()
					result := rule_testing.RunTypedFiles(
						test,
						ConsistencyNoAbbreviatedIdentifier,
						abbreviatedReactDependencyFiles(testCase.source),
						"subject.tsx",
					)
					if len(result.Diagnostics) != testCase.want {
						test.Fatalf(
							"expected %d findings, got %d: %v",
							testCase.want,
							len(result.Diagnostics),
							result.MessageIds(),
						)
					}
				})
			}
		})
	}
	boundaries := []struct{ name, source string }{
		{"condition is not a value", `const style: React.CSSProperties = { ...({ maxWidth: 'x' } ? {} : {}) };`},
		{"and left is not a value", `const style: React.CSSProperties = { ...({ maxWidth: 'x' } && {}) };`},
		{
			"nested property is a separate shape",
			`const style: React.CSSProperties = { ...({ nested: { maxWidth: 'x' } }) };`,
		},
		{
			"no matching contextual property",
			`const properties: React.SVGProps<SVGSVGElement> = { ...(condition && { maxWidth: 'x' }) };`,
		},
		{"index signature", `const configuration: Record<string, unknown> = { ...(condition && { maxWidth: 'x' }) };`},
		{"untyped Jest configuration unchanged", `export default { maxWorkers: 4 };`},
		{"untyped ESLint configuration unchanged", `export default { maxWarnings: 1 };`},
	}
	for _, testCase := range boundaries {
		test.Run(testCase.name, func(test *testing.T) {
			test.Parallel()
			result := rule_testing.RunTypedFiles(
				test,
				ConsistencyNoAbbreviatedIdentifier,
				abbreviatedReactDependencyFiles(testCase.source),
				"subject.tsx",
			)
			rule_testing.ExpectFindings(test, result, "abbreviatedIdentifier")
		})
	}
}

// An unavailable type contract cannot establish that a member spelling is ours.
func TestConsistencyNoAbbreviatedIdentifierUnresolvedTypeOwnership(test *testing.T) {
	test.Parallel()
	cases := []struct {
		name, source, dependency string
		want                     int
	}{
		{name: "unresolved reference", source: "declare const page: PageProps;"},
		{name: "unresolved contextual contract", source: "const page: PageProps = { durationMs: 500 };"},
		{name: "unresolved inherited contract", source: "class Session implements PageProps { durationMs = 500 }"},
		{name: "unresolved combined contract", source: "type Session = PageProps & { durationMs: number };"},
		{
			name:   "own declaration",
			source: "interface PageProps { durationMs: number } declare const page: PageProps;",
			want:   2,
		},
		{
			name:       "dependency declaration",
			source:     "declare const page: PageProps;",
			dependency: "interface PageProps { durationMs: number }",
		},
		{
			name:   "own contextual declaration",
			source: "interface PageProps { durationMs: number } const page: PageProps = { durationMs: 500 };",
			want:   2,
		},
		{
			name:       "dependency contextual declaration",
			source:     "const page: PageProps = { durationMs: 500 };",
			dependency: "interface PageProps { durationMs: number }",
		},
	}
	for _, tc := range cases {
		test.Run(tc.name, func(test *testing.T) {
			test.Parallel()
			files := map[string]string{"subject.ts": tc.source}
			if tc.dependency != "" {
				files["contract.d.ts"] = "export {}; declare global { " + tc.dependency + " }"
			}
			result := rule_testing.RunTypedFiles(test, ConsistencyNoAbbreviatedIdentifier, files, "subject.ts")
			if len(result.Diagnostics) != tc.want {
				test.Fatalf("got %d findings, want %d: %v", len(result.Diagnostics), tc.want, result.MessageIds())
			}
			for _, diagnostic := range result.Diagnostics {
				if len(diagnostic.Fixes) != 0 {
					test.Fatal("abbreviation rule must not fix names")
				}
			}
		})
	}
}

// abbreviatedIntrinsicDependencyFiles lays out the slice of React's declarations an intrinsic element
// reads its attributes through, `JSX.IntrinsicElements` to `DetailedHTMLProps` to
// `ImgHTMLAttributes`, beside a DOM declaration file, since the fixture's lib is ES2022 alone, and a
// dependency interface a class can implement.
func abbreviatedIntrinsicDependencyFiles(source string) map[string]string {
	return map[string]string{
		"subject.tsx": "import * as React from 'react';\nimport { ImageLike } from 'image-like';\n" +
			"declare const url: string;\ndeclare const condition: boolean;\n" +
			source,
		"node_modules/react/index.d.ts": `
			export interface DOMAttributes<T> { children?: unknown }
			export interface HTMLAttributes<T> extends DOMAttributes<T> { className?: string; id?: string }
			export interface ImgHTMLAttributes<T> extends HTMLAttributes<T> { alt?: string; src?: string }
			export interface SourceHTMLAttributes<T> extends HTMLAttributes<T> { src?: string; type?: string }
			export interface ClassAttributes<T> { key?: string }
			export type DetailedHTMLProps<E extends HTMLAttributes<T>, T> = ClassAttributes<T> & E;
			declare global {
				namespace JSX {
					interface Element {}
					interface IntrinsicElements {
						img: DetailedHTMLProps<ImgHTMLAttributes<HTMLImageElement>, HTMLImageElement>;
						source: DetailedHTMLProps<SourceHTMLAttributes<HTMLSourceElement>, HTMLSourceElement>;
					}
				}
			}
		`,
		"node_modules/image-like/index.d.ts": `export interface ImageLike { src: string; loadSrc(): string }`,
		"dom.d.ts": `
			interface HTMLImageElement { alt: string; src: string }
			interface HTMLSourceElement { src: string }
		`,
	}
}

// A type we do not own fixes `src` on an intrinsic attribute, on a literal React or the DOM types,
// and on a member we implement from a dependency; each quiet case has a reporting twin where the
// same spelling is ours, so the silence is shown to come from the types rather than from the word.
// Controls: no contextual declaration owning the spelling fails 9/24; no inherited dependency
// member, 4/24; no combined dependency constituent, 2/24; judging a JSX attribute name, 4/24.
func TestConsistencyNoAbbreviatedIdentifierLeavesIntrinsicAndDependencyNamesAlone(test *testing.T) {
	test.Parallel()
	cases := []struct {
		name, source string
		want         int
	}{
		{"img attribute", `const element = <img src={url} alt="" />;`, 0},
		{"source attribute", `const element = <source src={url} type="video/mp4" />;`, 0},
		{"React attributes literal", `const attributes: React.ImgHTMLAttributes<HTMLImageElement> = { src: url };`, 0},
		{
			"React attributes argument",
			`declare function render(attributes: React.SourceHTMLAttributes<HTMLSourceElement>): void; ` +
				`render({ src: url });`,
			0,
		},
		{"intrinsic element attributes literal", `const attributes: JSX.IntrinsicElements['img'] = { src: url };`, 0},
		{"DOM partial literal", `const image: Partial<HTMLImageElement> = { src: url };`, 0},
		{"literal spread into an intrinsic", `const element = <img {...{ src: url }} />;`, 0},
		{"conditional spread into an intrinsic", `const element = <img {...(condition ? { src: url } : {})} />;`, 0},
		{
			"implemented dependency members",
			`class Loader implements ImageLike { src = ''; loadSrc() { return '' } }`,
			0,
		},
		{
			"extends the intrinsic attributes",
			`interface ImageProperties extends React.ImgHTMLAttributes<HTMLImageElement> { src: string }`,
			0,
		},
		{
			"intersects the intrinsic attributes",
			`type ImageProperties = React.ImgHTMLAttributes<HTMLImageElement> & { src: string };`,
			0,
		},
		{
			"picks from the intrinsic attributes",
			`type ImageProperties = Pick<React.ImgHTMLAttributes<HTMLImageElement>, 'src'> & { src: string };`,
			0,
		},
		{
			"extends a pick of the intrinsic attributes",
			`interface ImageProperties extends Pick<React.ImgHTMLAttributes<HTMLImageElement>, 'src'> { src: string }`,
			0,
		},

		{
			"own property passed to an attribute",
			`interface ImageProperties { src?: string } ` +
				`function Image(properties: ImageProperties) { return <img src={properties.src} />; }`,
			1,
		},
		{
			"own property spread into an intrinsic",
			`interface ImageProperties { src?: string } ` +
				`function Image(properties: ImageProperties) { return <img {...properties} />; }`,
			1,
		},
		{
			"own literal typed by own properties",
			`interface ImageProperties { src?: string } const image: ImageProperties = { src: url };`,
			1,
		},
		{
			"own member beside the intrinsic attributes",
			`type ImageProperties = React.ImgHTMLAttributes<HTMLImageElement> & { thumbnailSrc: string };`,
			1,
		},
		// These two would be as quiet as their twins if the DOM file or the intrinsic table failed to
		// resolve, since an unresolved contract cannot prove a spelling ours, so they show it resolves.
		{
			"own member beside the DOM members",
			`const image: Partial<HTMLImageElement> = { src: url, thumbnailSrc: url };`,
			1,
		},
		{"own member spread into an intrinsic", `const element = <img {...{ src: url, thumbnailSrc: url }} />;`, 1},
		{
			"own member beside an implemented dependency",
			`class Loader implements ImageLike { src = ''; loadSrc() { return '' } thumbnailSrc = '' }`,
			1,
		},
		{
			"untyped literal read into an attribute",
			`const image = { src: url }; const element = <img src={image.src} />;`,
			1,
		},
		{
			"request body mirroring a wire format",
			`declare function send(url: string, init: { body: unknown }): void; ` +
				`send(url, { body: { cmd: 'forget-sta' } });`,
			1,
		},
		{"serialized request body", `const body = JSON.stringify({ cmd: 'forget-sta' });`, 1},
		{"request body type", `interface ForgetRequest { body: { cmd: string } }`, 1},
	}
	for _, testCase := range cases {
		test.Run(testCase.name, func(test *testing.T) {
			test.Parallel()
			result := rule_testing.RunTypedFiles(
				test,
				ConsistencyNoAbbreviatedIdentifier,
				abbreviatedIntrinsicDependencyFiles(testCase.source),
				"subject.tsx",
			)
			if len(result.Diagnostics) != testCase.want {
				test.Fatalf(
					"expected %d findings, got %d: %v",
					testCase.want,
					len(result.Diagnostics),
					result.MessageIds(),
				)
			}
			for _, diagnostic := range result.Diagnostics {
				text := result.SourceFile.Text()[diagnostic.Range.Pos():diagnostic.Range.End()]
				if text != "src" && text != "thumbnailSrc" && text != "cmd" {
					test.Errorf("finding at %q instead of the declared member", text)
				}
			}
		})
	}
}
