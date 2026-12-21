package nexus

import (
	"slices"
	"strings"
	"testing"

	"github.com/system-inc/cohere/internal/typescript_language/rule_testing"
)

// booleanNameFixture is the program every row runs in: lib's DOM, a library whose options, handler and attribute
// types declare booleans of their own spelling, and an External interface's file.
func booleanNameFixture(subjectFileName string, source string) map[string]string {
	return map[string]string{
		subjectFileName: source,
		"tsconfig.json": `{ "compilerOptions": { "strict": true, "target": "ES2022", "lib": ["ES2022", "DOM"], ` +
			`"jsx": "preserve", "types": [] }, "include": ["**/*.ts", "**/*.tsx"] }`,
		"node_modules/client-kit/index.d.ts": `export interface ClientOptionsInterface {
    url: string;
    keepalive?: boolean;
}
export declare function createClient(options: ClientOptionsInterface): void;
export interface HandlerInterface {
    enabled: boolean;
}
export interface ButtonAttributesInterface {
    disabled?: boolean;
    autoFocus?: boolean;
}
`,
		// Stand-ins for Next's config type, better-sqlite3's constructor options and Node's overloaded https.get, the
		// shapes the loom census met (#986p9jm, J-xzwftvx).
		"node_modules/config-kit/index.d.ts": `export interface BuildConfigInterface {
    output?: string;
    typescript?: { ignoreBuildErrors?: boolean };
    experimental?: { minify?: { server?: boolean } };
    images?: { remotePatterns?: { secure?: boolean }[] };
}
export interface DatabaseOptionsInterface {
    readonly?: boolean;
    fileMustExist?: boolean;
}
declare class Database {
    constructor(path: string, options?: DatabaseOptionsInterface);
}
export default Database;
export interface RequestOptionsInterface {
    rejectUnauthorized?: boolean;
    timeout?: number;
}
export declare function get(options: RequestOptionsInterface, callback?: () => void): void;
export declare function get(url: string, options: RequestOptionsInterface, callback?: () => void): void;
`,
	}
}

// booleanNameDependencyShapes is the loom census's three shapes, a nested config under `satisfies`, a constructor's
// options and an overloaded call's, written against the package named, which the fixture declares or doesn't.
func booleanNameDependencyShapes(packageName string) string {
	return `// @ts-ignore the package may be missing, which is the row's point
import Database, { get, type BuildConfigInterface } from '` + packageName + `';
const spread = { output: 'standalone' };
export default {
    ...spread,
    typescript: { ignoreBuildErrors: true },
    experimental: { minify: { server: false } },
    images: { remotePatterns: [{ secure: true }] },
} satisfies BuildConfigInterface;
export const database = new Database('usage.db', { readonly: true, fileMustExist: true });
get('https://example.com', { rejectUnauthorized: true, timeout: 1 }, function() {});
`
}

// expectBooleanNameReports runs the rule on one file of the fixture and asserts its findings, each as its message id
// and the text of its range, through ExpectFindings or ExpectClean so every row is a case the documentation can show.
func expectBooleanNameReports(test *testing.T, subjectFileName string, source string, want []string) {
	test.Helper()
	result := rule_testing.RunTypedFiles(
		test,
		ConsistencyRequireBooleanName,
		booleanNameFixture(subjectFileName, source),
		subjectFileName,
	)
	reported := []string{}
	for _, diagnostic := range result.Diagnostics {
		reported = append(reported, diagnostic.Message.Id+" "+
			strings.TrimSpace(result.SourceFile.Text()[diagnostic.Range.Pos():diagnostic.Range.End()]))
	}
	if !slices.Equal(reported, want) {
		test.Fatalf("got %q, want %q", reported, want)
	}
	if len(want) == 0 {
		rule_testing.ExpectClean(test, result)
		return
	}
	wantIds := []string{}
	for _, finding := range want {
		wantIds = append(wantIds, strings.Fields(finding)[0])
	}
	rule_testing.ExpectFindings(test, result, wantIds...)
}

// booleanNameCase is one row: a file's name, its source, and the findings it gives.
type booleanNameCase struct {
	name     string
	fileName string
	source   string
	want     []string
}

// runBooleanNameCases runs each row as its own parallel subtest.
func runBooleanNameCases(test *testing.T, cases []booleanNameCase) {
	test.Helper()
	for _, row := range cases {
		test.Run(row.name, func(test *testing.T) {
			test.Parallel()
			fileName := row.fileName
			if fileName == "" {
				fileName = "subject.ts"
			}
			expectBooleanNameReports(test, fileName, row.source, row.want)
		})
	}
}

// A boolean that describes state, wherever it is declared, opens with is, has or can as a whole word.
func TestConsistencyRequireBooleanNameReportsStateThatIsNoQuestion(test *testing.T) {
	test.Parallel()
	runBooleanNameCases(test, []booleanNameCase{
		{
			name:   "a property typed by its initializer, static or not",
			source: `export class Gate { open = true; static closed = false; }`,
			want:   []string{"stateQuestion open", "stateQuestion closed"},
		},
		{
			name:   "an interface member, optional or nullable",
			source: `export interface PanelStateInterface { open: boolean; visible?: boolean; empty: boolean | null }`,
			want:   []string{"stateQuestion open", "stateQuestion visible", "stateQuestion empty"},
		},
		{
			name:   "a class's property, private field and getter",
			source: `export class Batch { ready = false; #committed = false; get empty(): boolean { return this.#committed; } }`,
			want:   []string{"stateQuestion ready", "stateQuestion #committed", "stateQuestion empty"},
		},
		{
			name:   "a class's property assigned in its constructor",
			source: `export class Batch { readonly sealed: boolean; constructor(count: number) { this.sealed = count > 0; } }`,
			want:   []string{"stateQuestion sealed"},
		},
		{
			name:   "a constructor's parameter property",
			source: `export class Batch { constructor(private readonly sealed: boolean) {} }`,
			want:   []string{"stateQuestion sealed"},
		},
		{
			name:   "a key of an untyped literal, quoted or not",
			source: `export const page = { truncated: true, 'complete': false, count: 1 };`,
			want:   []string{"stateQuestion truncated", "stateQuestion 'complete'"},
		},
		{
			name:   "is, has and can only as whole words",
			source: `export interface FlagsInterface { isolated: boolean; hashed: boolean; cancel: boolean }`,
			want:   []string{"stateQuestion isolated", "stateQuestion hashed", "stateQuestion cancel"},
		},
		{
			name:     "a component's properties interface",
			fileName: "Button.tsx",
			source: `export interface ButtonPropertiesInterface { loading: boolean }
export function Button(properties: ButtonPropertiesInterface): null { return properties.loading ? null : null; }`,
			want: []string{"stateQuestion loading"},
		},
		{
			name:     "a component's inline properties, its own disabled among them",
			fileName: "Button.tsx",
			source:   `export const Button = (properties: { loading: boolean; disabled: boolean }): null => null;`,
			want:     []string{"stateQuestion loading", "stateQuestion disabled"},
		},
		{
			name:     "a test's untyped payload",
			fileName: "Verifier.test.ts",
			source:   `export const cases = [{ input: 'a', valid: true }];`,
			want:     []string{"stateQuestion valid"},
		},
		{
			name:   "a flag with no companion field is no envelope",
			source: `export interface LookupInterface { success: boolean; count: number }`,
			want:   []string{"stateQuestion success"},
		},
		{
			name:   "an alias naming a bag's type makes no member an option",
			source: `export interface PanelStateInterface { open: boolean; isShown: boolean } export type PanelOptionsType = PanelStateInterface;`,
			want:   []string{"stateQuestion open"},
		},
		{
			name: "Options or Settings mid-name makes no bag",
			source: `export interface SettingsPanelStateInterface { open: boolean }
export interface OptionsMenuInterface { visible: boolean }`,
			want: []string{"stateQuestion open", "stateQuestion visible"},
		},
	})
}

// A state's name that is a question, and a name that is no boolean, a function or a read, give nothing.
func TestConsistencyRequireBooleanNameLeavesQuestionsAndOtherNames(test *testing.T) {
	test.Parallel()
	runBooleanNameCases(test, []booleanNameCase{
		{
			name:   "is, has and can",
			source: `export class Panel { isOpen = true; } export interface ListInterface { hasItems: boolean; canEdit?: boolean; is_shown: boolean }`,
			want:   []string{},
		},
		{
			name: "a boolean variable may be plain, local or at the top, bound or assigned later",
			source: `export const loading = true;
export let done = false;
export function scan(values: number[], row: { a: boolean }, pair: [boolean]): boolean {
    let found;
    found = values.length > 0;
    const { a: ready } = row;
    const [open] = pair;
    return found && ready && open;
}`,
			want: []string{},
		},
		{
			name: "a refused word on a variable that is no boolean",
			source: `export function scan(values: number[]): string {
    const shouldLabel = 'yes';
    let wasCount;
    wasCount = values.length;
    let didMix;
    didMix = values.length > 0;
    didMix = 'none';
    return shouldLabel + String(wasCount) + String(didMix);
}`,
			want: []string{},
		},
		{
			name:   "names of other types",
			source: `export const mode = { loading: 'yes' }; export interface ModeInterface { open: boolean | string; done: () => boolean }`,
			want:   []string{},
		},
		{
			name:   "functions and methods are predicates",
			source: `export function empty(): boolean { return true; } export class Box { full(): boolean { return false; } } export interface ProbeInterface { ready(): boolean }`,
			want:   []string{},
		},
		{
			name:   "a read and a write of a member",
			source: `export function toggle(element: HTMLButtonElement): boolean { element.disabled = true; return element.hidden; }`,
			want:   []string{},
		},
		{
			name:   "a destructured member takes the member's name",
			source: `export function read(row: { done: boolean }): boolean { const { done } = row; return done; }`,
			want:   []string{},
		},
	})
}

// A member of a bag named ...Options or ...Settings, or of a parameter's inline type, names its behavior plainly.
func TestConsistencyRequireBooleanNameReportsOptionsAskedAsQuestions(test *testing.T) {
	test.Parallel()
	runBooleanNameCases(test, []booleanNameCase{
		{
			name:   "a member of an Options interface",
			source: `export interface CopyOptionsInterface { isRecursive: boolean; overwrite: boolean }`,
			want:   []string{"optionPlain isRecursive"},
		},
		{
			name:   "a member of a Settings type and a Settings class",
			source: `export type PoolSettingsType = { canRetry?: boolean }; export class CacheSettings { hasCache = true; }`,
			want:   []string{"optionPlain canRetry", "optionPlain hasCache"},
		},
		{
			name:   "a member of a parameter's inline type",
			source: `export function copy(source: string, options: { isForce: boolean; deep: boolean }): string { return source; }`,
			want:   []string{"optionPlain isForce"},
		},
		{
			name:   "a member of a type literal in a bag's member",
			source: `export interface RequestOptionsInterface { retry: { hasJitter: boolean } }`,
			want:   []string{"optionPlain hasJitter"},
		},
		{
			name:   "a parameter's inline type in a method signature",
			source: `export interface RunnerInterface { run(options: { isDetached: boolean }): void }`,
			want:   []string{"optionPlain isDetached"},
		},
		{
			name:   "a function in a .ts file is no component",
			source: `export function Button(properties: { isLoading: boolean }): null { return null; }`,
			want:   []string{"optionPlain isLoading"},
		},
		{
			name:     "a function with two parameters is no component",
			fileName: "Button.tsx",
			source:   `export function Button(properties: { isLoading: boolean }, other: number): null { return null; }`,
			want:     []string{"optionPlain isLoading"},
		},
	})
}

// An option named plainly, and a component's inline properties, which are state, give nothing.
func TestConsistencyRequireBooleanNameLeavesPlainOptions(test *testing.T) {
	test.Parallel()
	runBooleanNameCases(test, []booleanNameCase{
		{
			name:   "plain members of bags",
			source: `export interface CopyOptionsInterface { recursive: boolean } export type PoolSettingsType = { jitter?: boolean };`,
			want:   []string{},
		},
		{
			name:   "a plain member of a parameter's inline type",
			source: `export function copy(options: { overwrite: boolean }): boolean { return options.overwrite; }`,
			want:   []string{},
		},
		{
			name:     "a component's inline properties are state",
			fileName: "Button.tsx",
			source:   `export function Button(properties: { isLoading: boolean }): null { return null; }`,
			want:     []string{},
		},
	})
}

// A lone parameter may be plain or a question.
func TestConsistencyRequireBooleanNameLeavesLoneParameters(test *testing.T) {
	test.Parallel()
	runBooleanNameCases(test, []booleanNameCase{
		{
			name: "plain, a question, inferred, or destructured under a name of its own",
			source: `export function cloneNode(deep: boolean): void {}
export function start(canStartAgain: boolean): void {}
export const send = (force = false): boolean => force;
export function read({ a: keep }: { a: boolean }): boolean { return keep; }`,
			want: []string{},
		},
	})
}

// should, did and was are no word of a boolean's name, in any position.
func TestConsistencyRequireBooleanNameReportsRefusedWords(test *testing.T) {
	test.Parallel()
	runBooleanNameCases(test, []booleanNameCase{
		{
			name:   "a state's",
			source: `export interface RunStateInterface { shouldRun: boolean }`,
			want:   []string{"refusedWord shouldRun"},
		},
		{
			name:   "an option's",
			source: `export interface RetryOptionsInterface { shouldJitter: boolean }`,
			want:   []string{"refusedWord shouldJitter"},
		},
		{
			name:   "a lone parameter's",
			source: `export function retry(wasCancelled: boolean, didLoad: boolean): void {}`,
			want:   []string{"refusedWord wasCancelled", "refusedWord didLoad"},
		},
		{
			name: "a variable's, at the top, bound, or typed by a later assignment",
			source: `export const shouldRun = true;
export function scan(values: number[], pair: [boolean]): boolean {
    let wasFound;
    wasFound = values.length > 0;
    const [didLoad] = pair;
    return wasFound && didLoad;
}`,
			want: []string{"refusedWord shouldRun", "refusedWord wasFound", "refusedWord didLoad"},
		},
		{
			name:   "anywhere in the name",
			source: `export class View { isShouldRender = true; } export interface SentInterface { hasWasSent: boolean; canDidRetry?: boolean }`,
			want:   []string{"refusedWord isShouldRender", "refusedWord hasWasSent", "refusedWord canDidRetry"},
		},
		{
			name:   "only as a whole word",
			source: `export const flags = { wasmLoaded: true, isWasmReady: true }; export function load(wasmReady: boolean): void {}`,
			want:   []string{"stateQuestion wasmLoaded"},
		},
	})
}

// A name declared by a library, the DOM or an External type, or one repeating a declaration judged elsewhere, gives
// nothing; a name of ours beside it still does.
func TestConsistencyRequireBooleanNameLeavesNamesDeclaredElsewhere(test *testing.T) {
	test.Parallel()
	runBooleanNameCases(test, []booleanNameCase{
		{
			name: "a library's members, implemented, passed and redeclared",
			source: `import { createClient, type ButtonAttributesInterface, type HandlerInterface } from 'client-kit';
export class Handler implements HandlerInterface { enabled = true; }
createClient({ url: 'x', keepalive: true });
export interface ButtonPropertiesInterface extends ButtonAttributesInterface { disabled?: boolean }`,
			want: []string{},
		},
		{
			name: "a member added to a library's or the global scope's interface",
			source: `declare module 'client-kit' { interface HandlerInterface { visible: boolean } }
declare global { interface Window { debug: boolean } }
export {};`,
			want: []string{},
		},
		{
			name:   "the DOM's members",
			source: `export const element: Partial<HTMLButtonElement> = { disabled: true, hidden: false };`,
			want:   []string{},
		},
		{
			name:   "an External type's members",
			source: `export interface ChargeExternalInterface { paid: boolean; refunded: boolean } export type EventExternalType = { livemode: boolean };`,
			want:   []string{},
		},
		{
			name: "a key a declared member types follows the member",
			source: `export interface PanelStateInterface { isOpen: boolean }
export interface CopyOptionsInterface { recursive: boolean }
export const state: PanelStateInterface = { isOpen: true };
export const options: CopyOptionsInterface = { recursive: true };`,
			want: []string{},
		},
		{
			name: "a key a mapped type gives follows the type",
			source: `type RelationLoadsType = { [Relation in 'role' | 'team']?: boolean };
export const loads: RelationLoadsType = { role: true };`,
			want: []string{},
		},
		{
			name: "a key whose contextual type is unresolved stays quiet",
			source: `// @ts-expect-error the type is missing on purpose
export const loads: MissingLoadsType = { role: true };`,
			want: []string{},
		},
		{
			name:   "an untyped bag is state",
			source: `export const options = { recursive: true };`,
			want:   []string{"stateQuestion recursive"},
		},
		{
			name: "a member our own base declares is judged at the base",
			source: `export interface PanelStateInterface { open: boolean }
export class Panel implements PanelStateInterface { open = true; }
export interface WidePanelStateInterface extends PanelStateInterface { open: boolean }`,
			want: []string{"stateQuestion open"},
		},
		{
			name:   "a setter beside its getter",
			source: `export class Toggle { #value = true; get on(): boolean { return this.#value; } set on(value: boolean) { this.#value = value; } }`,
			want:   []string{"stateQuestion #value", "stateQuestion on"},
		},
		{
			name:   "a shorthand key reading a variable is the literal's",
			source: `const loading = true; export const view = { loading };`,
			want:   []string{"stateQuestion loading"},
		},
		{
			name:   "a shorthand key reading a parameter is the literal's",
			source: `export function wrap(force: boolean) { return { force }; }`,
			want:   []string{"stateQuestion force"},
		},
		{
			name:   "a destructured parameter's member is judged at the member",
			source: `export function run({ shouldRun }: { shouldRun: boolean }): boolean { return shouldRun; }`,
			want:   []string{"refusedWord shouldRun"},
		},
		{
			name:   "a dependency's nested config, constructor options and overloaded options",
			source: booleanNameDependencyShapes("config-kit"),
			want:   []string{},
		},
		{
			name:   "the same shapes with the dependency missing",
			source: booleanNameDependencyShapes("missing-kit"),
			want:   []string{},
		},
		{
			name: "a key handed to a parameter our own code declares any is ours",
			source: `// eslint-disable-next-line
export function send(body: any): void { void body; }
send({ ok: true, inner: { done: false } });`,
			want: []string{"stateQuestion ok", "stateQuestion done"},
		},
		{
			name:   "a result envelope's flag is the outcome rule's",
			source: `export interface LookupResultInterface { success: boolean; error: string }`,
			want:   []string{},
		},
	})
}

// A key its literal's contextual type gives only through an index signature names an entry, a topic, a test case or a
// GraphQL variable, not the boolean's meaning, so it is left alone (#pvndexe). A key nothing types, a key under any or
// unknown, and a member a type declares beside its index signature are still judged, the member at its declaration.
func TestConsistencyRequireBooleanNameLeavesRecordEntries(test *testing.T) {
	test.Parallel()
	runBooleanNameCases(test, []booleanNameCase{
		{
			name: "a Record of booleans, its keys plain, quoted and shorthand",
			source: `const verbose = true;
export const flags: Record<string, boolean> = { verbose, 'dryRun': false, Marketing: false };`,
			want: []string{},
		},
		{
			name: "GraphQL variables typed as a Record of unknown, a nested input still judged",
			source: `export function mutate(document: string, variables: Readonly<Record<string, unknown>>): void { void document; void variables; }
mutate('mutation', { orderIdentifier: 'o', notifyUser: false, input: { rebillNow: true } });`,
			want: []string{"stateQuestion rebillNow"},
		},
		{
			name: "a test-case table typed by an index signature",
			source: `interface VerdictTableInterface { [caseName: string]: boolean }
export const verdicts: VerdictTableInterface = { empty: false, padded: true };
export const outcomes: Record<string, Record<string, boolean>> = { 'the worker, shut down': { stopped: true } };`,
			want: []string{},
		},
		{
			name:   "a template index signature",
			source: "export const toggles: { [key: `feature${string}`]: boolean } = { featureSearch: true };",
			want:   []string{},
		},
		{
			name:   "a Record that is one alternative of the contextual type",
			source: `export const flags: Record<string, boolean> | undefined = { verbose: true };`,
			want:   []string{},
		},
		{
			name: "a member declared beside an index signature is judged at its declaration",
			source: `interface PanelFlagsInterface { [name: string]: boolean; open: boolean }
export const flags: PanelFlagsInterface = { open: true, verbose: true };`,
			want: []string{"stateQuestion open"},
		},
		{
			// An assertion skips the excess-property check, so the cast compiles while no index signature applies to
			// the key, and the key is the literal's own.
			name:   "a key a cast's index signature doesn't apply to",
			source: "export const options = { verbose: true } as { [key: `data-${string}`]: boolean };",
			want:   []string{"stateQuestion verbose"},
		},
		{
			name:   "a key of a literal with no contextual type",
			source: `export const flags = { verbose: true };`,
			want:   []string{"stateQuestion verbose"},
		},
		{
			name: "a key under unknown",
			source: `export const payload: unknown = { verbose: true };
export const metadata: Record<string, unknown> = { nested: { kept: true } };`,
			want: []string{"stateQuestion verbose", "stateQuestion kept"},
		},
	})
}

// The word rules still judge a record key's spelling, since a spelling is ours wherever we write it: the key the
// boolean rule leaves as a Record's entry is the abbreviation rule's finding. The boolean half is compared here rather
// than through ExpectClean, so the documentation never shows `cfg` as a clean case.
func TestConsistencyRequireBooleanNameLeavesARecordKeysSpellingToTheWordRules(test *testing.T) {
	test.Parallel()
	files := booleanNameFixture("subject.ts", `export const flags: Record<string, boolean> = { cfg: true };`)
	quiet := rule_testing.RunTypedFiles(test, ConsistencyRequireBooleanName, files, "subject.ts")
	if len(quiet.Diagnostics) != 0 {
		test.Fatalf("expected the boolean rule to leave the Record's key alone, got %d", len(quiet.Diagnostics))
	}
	result := rule_testing.RunTypedFiles(test, ConsistencyNoAbbreviatedIdentifier, files, "subject.ts")
	covered := []string{}
	for _, diagnostic := range result.Diagnostics {
		covered = append(covered, result.SourceFile.Text()[diagnostic.Range.Pos():diagnostic.Range.End()])
	}
	if !slices.Equal(covered, []string{"cfg"}) {
		test.Fatalf("expected the abbreviation rule's finding at cfg, got %q", covered)
	}
}

// A key whose contextual type is a type parameter follows the parameter's constraint where the constraint declares
// the key, as a key follows any declared member, at a generic call and under `as T` in a generic body alike; the
// member is judged where the constraint declares it. A key under an unconstrained type parameter, one constrained by
// unknown, or a constraint without the key is the literal's own and judged.
func TestConsistencyRequireBooleanNameFollowsATypeParametersConstraint(test *testing.T) {
	test.Parallel()
	runBooleanNameCases(test, []booleanNameCase{
		{
			name: "a key the constraint declares, at a call and under as",
			source: `interface ToggleInterface { enabled: boolean }
export function configure<T extends ToggleInterface>(options: T): T { return options; }
configure({ enabled: true });
export function defaults<T extends ToggleInterface>(): T { return { enabled: true } as T; }`,
			want: []string{"stateQuestion enabled"},
		},
		{
			name: "an inline constraint, and one reached through another type parameter",
			source: `export function configure<T extends { isEnabled: boolean }>(options: T): T { return options; }
configure({ isEnabled: true });
export function chained<A extends { isMuted: boolean }, B extends A>(): B { return { isMuted: true } as B; }`,
			want: []string{},
		},
		{
			name: "an unconstrained type parameter",
			source: `export function wrap<T>(value: T): T { return value; }
wrap({ open: true });
export function empty<T>(): T { return { done: true } as T; }`,
			want: []string{"stateQuestion open", "stateQuestion done"},
		},
		{
			name: "a type parameter constrained by unknown",
			source: `export function wrap<T extends unknown>(value: T): T { return value; }
wrap({ ready: true });
export function empty<T extends unknown>(): T { return { live: true } as T; }`,
			want: []string{"stateQuestion ready", "stateQuestion live"},
		},
		{
			name: "a constraint that doesn't declare the key",
			source: `export function count<T extends { total: number }>(value: T): T { return value; }
count({ total: 1, flagged: true });
export function tally<T extends { total: number }>(): T { return { total: 1, marked: true } as T; }`,
			want: []string{"stateQuestion flagged", "stateQuestion marked"},
		},
	})
}
