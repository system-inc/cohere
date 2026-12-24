package nexus

import (
	"slices"
	"strings"
	"testing"

	"github.com/system-inc/cohere/internal/typescript_language/rule"
	"github.com/system-inc/cohere/internal/typescript_language/rule_testing"
)

// identifierCasingFiles is a typed program around one subject file: a JSX namespace whose element carries a
// React element's members, a dependency with a wire interface and a base class, Node's environment and
// file-system constants as a dependency declares them, and a stand-in for React's aria attributes.
func identifierCasingFiles(subjectFileName string, source string) map[string]string {
	return map[string]string{
		subjectFileName: source,
		"tsconfig.json": `{ "compilerOptions": { "strict": true, "target": "ES2022", "lib": ["ES2022"], ` +
			`"types": [], "jsx": "preserve", "experimentalDecorators": true }, "include": ["**/*.ts", "**/*.tsx"] }`,
		"jsx.d.ts": "declare namespace JSX { interface Element { type: unknown; props: unknown; key: unknown } " +
			"interface IntrinsicElements { [name: string]: unknown } }\n",
		"node_modules/wire/index.d.ts": "export interface Wire { do_work(): void; unit_amount: number }\n" +
			"export declare class WireBase { handle_event(): void }\n" +
			"export declare const constants: { O_RDONLY: number; open_mode: number };\n",
		"node_modules/@types/node/index.d.ts": "declare var process: { env: Record<string, string | undefined> };\n",
		"node_modules/react/index.d.ts":       "export interface AriaAttributes { 'aria-invalid'?: boolean | 'true' | 'false' }\n",
	}
}

// identifierCasingFindings runs the rule over one subject file and returns the text each finding covers.
func identifierCasingFindings(test *testing.T, subjectFileName string, source string) []string {
	test.Helper()
	result := rule_testing.RunTypedFiles(
		test,
		ConsistencyRequireIdentifierCasing,
		identifierCasingFiles(subjectFileName, source),
		subjectFileName,
	)
	covered := []string{}
	for _, diagnostic := range result.Diagnostics {
		covered = append(covered, result.SourceFile.Text()[diagnostic.Range.Pos():diagnostic.Range.End()])
	}
	return covered
}

func TestConsistencyRequireIdentifierCasingFires(test *testing.T) {
	test.Parallel()

	cases := []struct {
		name   string
		source string
		want   []string
	}{
		{"a parameter", "export function sum(first_value: number) { return first_value; }\n", []string{"first_value"}},
		{
			"a let, once though it is written and read",
			"export function total() { let running_total = 0; running_total += 1; return running_total; }\n",
			[]string{"running_total"},
		},
		{
			"a var opening on a capital",
			"export function biggest() { var MaxSize = 10; return MaxSize; }\n",
			[]string{"MaxSize"},
		},
		// A constant inside a function reaches no other file, so it is a local value, judged here.
		{
			"a const inside a function",
			"export function biggest() { const MaxSize = 10; return MaxSize; }\n",
			[]string{"MaxSize"},
		},
		{
			"a const inside a block",
			"export function biggest() { if (true) { const unit_price = 1; return unit_price; } return 0; }\n",
			[]string{"unit_price"},
		},
		{"an interface", "export interface Order_Line { unitPrice: number }\n", []string{"Order_Line"}},
		{"a type alias", "export type order_line = { unitPrice: number };\n", []string{"order_line"}},
		{"a class", "export class Order_Book {}\n", []string{"Order_Book"}},
		{"an enum", "export enum order_state { Open }\n", []string{"order_state"}},
		{"a class method", "export class Book { do_work(): void {} }\n", []string{"do_work"}},
		{
			"a private method",
			"export class Book { #do_work(): void {} run(): void { this.#do_work(); } }\n",
			[]string{"#do_work"},
		},
		{"an interface method", "export interface Worker { do_work(): void }\n", []string{"do_work"}},
		{"a type literal method", "export type Worker = { do_work(): void };\n", []string{"do_work"}},
		{
			"a function",
			"export function Format_Number(value: number): string { return String(value); }\n",
			[]string{"Format_Number"},
		},
		{
			"a function opening on a capital",
			"export function FormatNumber(value: number): string { return String(value); }\n",
			[]string{"FormatNumber"},
		},
		// The base is where the name is chosen, so it is reported there and only there.
		{
			"the base of an override",
			"export class Base { do_work(): void {} }\nexport class Child extends Base { override do_work(): void {} }\n",
			[]string{"do_work"},
		},
		{
			"an interface, not the class implementing it",
			"interface Worker { do_work(): void }\nexport class Job implements Worker { do_work(): void {} }\n",
			[]string{"do_work"},
		},
		{
			"overloads, once",
			"export function parse_value(input: string): string;\nexport function parse_value(input: number): number;\nexport function parse_value(input: string | number) { return input; }\n",
			[]string{"parse_value"},
		},
		{
			"array destructuring",
			"export function first() { let [first_value] = [1]; return first_value; }\n",
			[]string{"first_value"},
		},
		{
			"a renamed element",
			"export function first() { let { a: second_value } = { a: 1 }; return second_value; }\n",
			[]string{"second_value"},
		},
		{
			"a renamed parameter element",
			"export function first({ a: first_value }: { a: number }) { return first_value; }\n",
			[]string{"first_value"},
		},
		// A mirror keeps the external system's own case, so a recased read mirrors nothing (us10).
		{
			"a recased environment read",
			"export function address() { const database_url = process.env.DATABASE_URL ?? ''; return database_url; }\n",
			[]string{"database_url"},
		},
		{
			"a dependency's property read into another spelling",
			"import { constants } from 'wire';\nexport function mode() { let read_mode = constants.open_mode; return read_mode; }\n",
			[]string{"read_mode"},
		},
		// A shouting name that is not a `const` has no other owner, so it is judged here (us11).
		{"a screaming let", "export function limit() { let MAX_SIZE = 10; return MAX_SIZE; }\n", []string{"MAX_SIZE"}},
		{"a screaming var", "export function limit() { var MAX_SIZE = 10; return MAX_SIZE; }\n", []string{"MAX_SIZE"}},
		{
			"a screaming parameter",
			"export function limit(MAX_SIZE: number) { return MAX_SIZE; }\n",
			[]string{"MAX_SIZE"},
		},
		{"a screaming function", "export function DO_WORK(): void {}\n", []string{"DO_WORK"}},
		{"a screaming method", "export class Book { DO_WORK(): void {} }\n", []string{"DO_WORK"}},
		{
			"screaming types",
			"export class ORDER_BOOK {}\nexport interface ORDER_LINE {}\nexport type ORDER_KIND = 'Open';\n" +
				"export enum ORDER_STATE { Open }\n",
			[]string{"ORDER_BOOK", "ORDER_LINE", "ORDER_KIND", "ORDER_STATE"},
		},
		{
			"an underscore inside a component's name",
			"export function Order_List() { return <ul />; }\n",
			[]string{"Order_List"},
		},
		// A listed brand opens an UpperCamelCase name only before an UpperCamelCase rest, and only spelled
		// exactly as its owner spells it (us13 is the lowercase opening no brand explains).
		{
			"a lowercase-led type that is no brand",
			"export interface fooThing {}\n",
			[]string{"fooThing"},
		},
		{
			"a brand before a rest that is not UpperCamelCase",
			"export class iMessagecommandLineInterface {}\nexport class iMessage_Thing {}\n",
			[]string{"iMessagecommandLineInterface", "iMessage_Thing"},
		},
		{"a brand spelled otherwise", "export class imessageThing {}\n", []string{"imessageThing"}},
		// A leading underscore is flagged on every name we declare (us05), and a trailing one with it, as
		// cohere-go and cohere-swift flag both.
		{
			"underscores at either end",
			"export function run(_cache: number, __meta__: number, event_: number, _Unit_Count: number) { let _running_total = 0; return _running_total; }\n",
			[]string{"_cache", "__meta__", "event_", "_Unit_Count", "_running_total"},
		},
		{
			"a local const with a leading underscore",
			"export function hidden() { const _cache = 1; return _cache; }\n",
			[]string{"_cache"},
		},
		{"a function with a leading underscore", "export function _helper(): void {}\n", []string{"_helper"}},
		{"a method with a leading underscore", "export class Book { _load(): void {} }\n", []string{"_load"}},
		{"a type with a leading underscore", "export interface _Row {}\n", []string{"_Row"}},
	}
	for _, testCase := range cases {
		test.Run(testCase.name, func(test *testing.T) {
			test.Parallel()
			if got := identifierCasingFindings(
				test,
				"subject.tsx",
				testCase.source,
			); !slices.Equal(got, testCase.want) {
				test.Errorf("reported %q, want %q", got, testCase.want)
			}
		})
	}
}

func TestConsistencyRequireIdentifierCasingStaysSilent(test *testing.T) {
	test.Parallel()

	cases := []struct {
		name   string
		source string
	}{
		{
			"camel values and upper camel types",
			"export interface OrderLine { unitPrice: number }\nexport function sum(firstValue: number) { let runningTotal = firstValue; return runningTotal; }\n",
		},
		// policy/Brands.json's brands open a type as their owners spell them (us12), alone or before an
		// UpperCamelCase rest, and a brand inside a name is ordinary UpperCamelCase.
		{
			"types opening on a listed brand",
			"export class iMessageCommandLineInterface {}\nexport interface iMessage {}\n" +
				"export type SendIMessage = { text: string };\nexport class iPhoneModel {}\n" +
				"export interface iPadLayoutInterface {}\nexport class iCloudAccount {}\n" +
				"export type iTunesReceiptType = { id: string };\n",
		},
		// A module's own constant is consistency-require-constant-casing's, whose casing there signals reach.
		{
			"a module constant",
			"const MaxSize = 1;\nconst unit_price = 2;\nexport const Total = MaxSize + unit_price;\n",
		},
		{"a namespace constant", "export namespace Limits { export const max_size = 1; }\n"},
		// A shouting `const` is consistency-no-screaming-snake-case's, at any scope, in a loop head too.
		{
			"a screaming constant",
			"const MODULE_LIMIT = 1;\nexport function limit() { const LOCAL_LIMIT = 2; " +
				"for (const ITEM_VALUE of [1]) { return ITEM_VALUE; } return MODULE_LIMIT + LOCAL_LIMIT; }\n",
		},
		// An exact environment mirror keeps the key's own case.
		{
			"a screaming environment mirror",
			"export function address() { let DATABASE_URL = process.env.DATABASE_URL ?? ''; return DATABASE_URL; }\n",
		},
		// A class's properties and an object literal's keys are not judged; an object type's keys are.
		{
			"a class's properties and an object literal's keys",
			"export class Store { unit_count = 0; get total_value() { return 1; } }\nexport const payload = { unit_amount: 1, do_work() {} };\n",
		},
		{
			"a parameter property",
			"export class Store { constructor(private unit_price: number) {} total() { return this.unit_price; } }\n",
		},
		{
			"a shorthand element",
			"interface RowExternalInterface { unit_price: number }\n" +
				"export function read(row: RowExternalInterface) { let { unit_price } = row; return unit_price; }\n",
		},
		// The bare discard is no name, and neither is a name of underscores only, which has no word to advise.
		{"the bare discard", "export function run(_: number, __: number, value: number) { return value; }\n"},
		{
			"a reserved word's escape",
			"export function read(class_: string, _default: string) { return class_ + _default; }\n",
		},
		{
			"a name the converter cannot advise",
			"export function read($element: number) { let $Element = $element; return $Element; }\n",
		},
		{
			"a catch binding",
			"export function run() { try { return 1; } catch (error_value) { return error_value; } }\n",
		},
		{
			"a type parameter and an enum member",
			"export function run<T_Value>(value: T_Value) { return value; }\nexport enum State { open_state }\n",
		},
		// Someone else's names.
		{
			"a dependency's method",
			"import { Wire } from 'wire';\nexport class Local implements Wire { unit_amount = 1; do_work(): void {} }\n",
		},
		{
			"a decorated method",
			"declare function HttpRoute(path: string): MethodDecorator;\nexport class Routes { @HttpRoute('/device') http_deviceId(): void {} }\n",
		},
		{
			"a dependency base's method",
			"import { WireBase } from 'wire';\nexport class Local extends WireBase { handle_event(): void {} }\n",
		},
		{
			"ambient declarations",
			"declare global { var __APP_STATE__: number; function do_thing(first_value: number): void }\ndeclare function load_thing(first_value: number): void;\nexport {};\n",
		},
		{
			"an exact environment mirror",
			"export function address() { let DatabaseUrl = process.env.DatabaseUrl ?? ''; return DatabaseUrl; }\n",
		},
		{
			"an exact dependency mirror",
			"import { constants } from 'wire';\nexport function mode() { let open_mode = constants.open_mode; return open_mode; }\n",
		},
		// Kept capitals, by structure and types.
		{"a component", "export function OrderList() { return <ul />; }\n"},
		{
			"a rendered parameter",
			"export function Shell({ icon: Icon }: { icon: () => JSX.Element }) { return <Icon />; }\n",
		},
		{"a constructor parameter", "export function build(Model: new () => object) { return new Model(); }\n"},
		{
			"a component a local holds",
			"declare function pick(): () => JSX.Element;\nexport function row() { const Icon = pick(); return Icon; }\n",
		},
		{
			"a local dynamic import",
			"export async function run() { const NodeFileSystem = await import('wire'); return NodeFileSystem; }\n",
		},
		{
			"a local shadowing its camel source",
			"declare const processingIcon: number | undefined;\nexport function row() { const ProcessingIcon = processingIcon ?? 1; return ProcessingIcon; }\n",
		},
	}
	for _, testCase := range cases {
		test.Run(testCase.name, func(test *testing.T) {
			test.Parallel()
			result := rule_testing.RunTypedFiles(
				test,
				ConsistencyRequireIdentifierCasing,
				identifierCasingFiles("subject.tsx", testCase.source),
				"subject.tsx",
			)
			rule_testing.ExpectClean(test, result)
		})
	}
}

// Next.js reads these exports by name, so a route's `GET` is the framework's spelling, and the same name
// outside a route is judged.
func TestConsistencyRequireIdentifierCasingLeavesNextRouteContractsAlone(test *testing.T) {
	test.Parallel()

	source := "export async function GET() { return 1; }\n"
	if got := identifierCasingFindings(test, "app/api/report/route.ts", source); len(got) > 0 {
		test.Errorf("a route's GET was reported: %q", got)
	}
	if got := identifierCasingFindings(test, "source/Report.ts", source); !slices.Equal(got, []string{"GET"}) {
		test.Errorf("GET outside a route reported %q, want it reported once", got)
	}
}

// Each allowance keeps a capital only for what it proves, so each is shown both ways: the function it
// covers stays silent, and the same name without the evidence is reported.
func TestConsistencyRequireIdentifierCasingKeepsACapitalOnlyWithItsEvidence(test *testing.T) {
	test.Parallel()

	cases := []struct {
		name     string
		silent   string
		reported string
	}{
		{
			// A Next page's default export, or a stub written before its markup, returns `null` and is a
			// component all the same.
			"a component returning null",
			"export default function KingdomPageRoute() { return null; }\n",
			"export default function KingdomPageRoute() { return 0; }\n",
		},
		{
			"a page that never returns",
			"declare function redirect(path: string): never;\nexport default function RootPageRoute() { redirect('/today'); }\n",
			"declare function redirect(path: string): void;\nexport default function RootPageRoute() { redirect('/today'); }\n",
		},
		{
			"an async component",
			"export async function ReportPage(): Promise<JSX.Element> { return <main />; }\n",
			"export async function ReportPage(): Promise<string> { return ''; }\n",
		},
		{
			"a class decorator factory",
			"type Constructor = new (...values: unknown[]) => object;\n" +
				"export function Injectable() { return function (constructor: Constructor): void { void constructor; }; }\n",
			"export function Injectable() { return function (value: number): void { void value; }; }\n",
		},
		{
			"a member decorator factory",
			"export function GraphQlField(): PropertyDecorator { return () => undefined; }\n",
			"export function GraphQlField(): (target: object, key: string) => void { return () => undefined; }\n",
		},
		{
			"a parameter decorator factory",
			"export function Inject(): ParameterDecorator { return () => undefined; }\n",
			"export function Inject(): (target: object) => void { return () => undefined; }\n",
		},
		{
			"a standard decorator factory",
			"export function Logged() { return function (value: unknown, context: ClassMethodDecoratorContext) { void value; void context; }; }\n",
			"export function Logged() { return function (value: unknown, context: { name: string }) { void value; void context; }; }\n",
		},
		{
			"a function called with new",
			"export function Point(this: { x: number }) {}\nexport const origin = new (Point as unknown as new () => object)();\n",
			"export function Point(this: { x: number }) {}\nexport const origin = (Point as unknown as () => object)();\n",
		},
		{
			"an old-style constructor",
			"export function Point(this: { x: number }, x: number) { (this as { x: number }).x = x; }\n",
			"export function Point(this: { x: number }, x: number) { const other = { x: 0 }; other.x = x; }\n",
		},
	}
	for _, testCase := range cases {
		test.Run(testCase.name, func(test *testing.T) {
			test.Parallel()
			if got := identifierCasingFindings(test, "subject.tsx", testCase.silent); len(got) > 0 {
				test.Errorf("the function with its evidence reported %q, want nothing", got)
			}
			if got := identifierCasingFindings(test, "subject.tsx", testCase.reported); len(got) != 1 {
				test.Errorf("the function without its evidence reported %q, want one finding", got)
			}
		})
	}
}

// The advice names the form the rule would accept, as a value's lowerCamelCase, a type's UpperCamelCase, or a
// kept capital's UpperCamelCase.
func TestConsistencyRequireIdentifierCasingAdvice(test *testing.T) {
	test.Parallel()

	cases := []struct {
		name   string
		source string
		wantId string
		want   string
	}{
		{
			"a value",
			"export function sum(first_value: number) { return first_value; }\n",
			"requireLowerCamelCaseValue",
			`The parameter "first_value" is a value, so spell it in lowerCamelCase: "firstValue".`,
		},
		{
			"a type",
			"export interface Order_Line {}\n",
			"requireUpperCamelCaseType",
			`The interface "Order_Line" is a type, so spell it in UpperCamelCase: "OrderLine".`,
		},
		{
			"a kept capital",
			"export function Order_List() { return <ul />; }\n",
			"requireUpperCamelCaseCapital",
			`The component "Order_List" keeps its capital`,
		},
		// The advice keeps a listed brand as its owner spells it, rather than telling the reader to respell it.
		{
			"a type opening on a brand",
			"export class iMessagecommandLineInterface {}\n",
			"requireUpperCamelCaseType",
			`The class "iMessagecommandLineInterface" is a type, so spell it in UpperCamelCase: "iMessageCommandLineInterface".`,
		},
		{
			"a type opening on a brand and an underscore",
			"export interface iMessage_thing {}\n",
			"requireUpperCamelCaseType",
			`The interface "iMessage_thing" is a type, so spell it in UpperCamelCase: "iMessageThing".`,
		},
		// A leading underscore is told about itself, as cohere-go and cohere-swift tell it, whatever casing the
		// advice then takes.
		{
			"a leading underscore",
			"export function hidden() { const _cache = 1; return _cache; }\n",
			"noLeadingUnderscore",
			`The variable "_cache" opens with an underscore; spell it "cache".`,
		},
		{
			"a leading underscore on a type",
			"export interface _Row {}\n",
			"noLeadingUnderscore",
			`The interface "_Row" opens with an underscore; spell it "Row".`,
		},
		// A component's capital is read past the underscore, so the advice keeps the capital JSX needs.
		{
			"a leading underscore on a rendered local",
			"declare function pick(): () => JSX.Element;\nexport function Row() { const _Icon = pick(); return <_Icon />; }\n",
			"noLeadingUnderscore",
			`The variable "_Icon" opens with an underscore; spell it "Icon".`,
		},
		// A key is told the camel spelling and how a type says its keys are another system's.
		{
			"a snake key",
			"export interface AddressInterface { country_code: string }\n",
			"requireCamelCaseKey",
			`The key "country_code" of the type "AddressInterface" is not in our casing, so spell it in ` +
				`lowerCamelCase or UpperCamelCase: "countryCode". A type holding another system's keys says so by ` +
				"ending its name in `ExternalInterface`",
		},
		{
			"a quoted header keeps its capital",
			"export type Headers = { 'Content-Type': string };\n",
			"requireCamelCaseKey",
			`The key "Content-Type" of the type "Headers" is not in our casing, so spell it in lowerCamelCase or UpperCamelCase: "ContentType".`,
		},
		{
			"a screaming key, lowered whole",
			"export function read(limits: { MAX_COUNT: number }) { return limits; }\n",
			"requireCamelCaseKey",
			`The key "MAX_COUNT" of a type literal is not in our casing, so spell it in lowerCamelCase or UpperCamelCase: "maxCount".`,
		},
		{
			"a key no camel spelling reaches",
			"export interface Screens { '2xl': string }\n",
			"requireCamelCaseKeyUnspelled",
			`The key "2xl" of the type "Screens" is not in our casing, and no camel spelling reaches it`,
		},
		// A key the platform reads by name is still reported, and told the spelling that keeps it in the type,
		// since a camel one would pass and stop reaching the element (#w3a80vf).
		{
			"an aria key",
			"export interface InputProperties { 'aria-invalid'?: boolean }\n",
			"requireAriaKeyFromReact",
			`The key "aria-invalid" of the type "InputProperties" is an ARIA attribute, so take it from React's own ` +
				"type, `extends Pick<React.AriaAttributes, 'aria-invalid'>`",
		},
		{
			"a data key",
			"export interface SectionProperties { 'data-state'?: string }\n",
			"requireDataKeyIndexSignature",
			`The key "data-state" of the type "SectionProperties" is spelled as a data attribute. ` +
				"Where it reaches an element, declare the type's data attributes by a template-literal index " +
				"signature, `` [key: `data-${string}`]: string | undefined ``",
		},
		// `data-` opens ordinary words too, so the same advice gives an event's name its camel spelling.
		{
			"a data key naming an event",
			"export interface LoaderEvents { 'data-loaded': string }\n",
			"requireDataKeyIndexSignature",
			`The key "data-loaded" of the type "LoaderEvents" is spelled as a data attribute. Where it reaches an ` +
				"element, declare the type's data attributes by a template-literal index signature, " +
				"`` [key: `data-${string}`]: string | undefined ``, which has no name to judge. The platform reads " +
				"this key only under its own spelling, so a camel spelling would pass this rule and silently stop " +
				"reaching the element. Where it names something of ours, as an event does, spell it in " +
				`lowerCamelCase: "dataLoaded".`,
		},
		// A bare prefix names no attribute, and `Pick<React.AriaAttributes, 'aria-'>` would not compile, so it
		// keeps the advice any other key gets.
		{
			"a bare aria prefix",
			"export interface Bare { 'aria-': string }\n",
			"requireCamelCaseKey",
			`The key "aria-" of the type "Bare" is not in our casing, so spell it in lowerCamelCase or ` +
				`UpperCamelCase: "aria".`,
		},
		{
			"a bare data prefix",
			"export interface Bare { 'data-': string }\n",
			"requireCamelCaseKey",
			`The key "data-" of the type "Bare" is not in our casing, so spell it in lowerCamelCase or ` +
				`UpperCamelCase: "data".`,
		},
		{
			"a bare custom property prefix",
			"export type Bare = { '--': string };\n",
			"requireCamelCaseKeyUnspelled",
			`The key "--" of the type "Bare" is not in our casing, and no camel spelling reaches it`,
		},
		{
			"a custom property key in a style type",
			"export type DrawerStyle = { '--drawer-width'?: string };\n",
			"requireCustomPropertyKeyIndexSignature",
			`The key "--drawer-width" of the type "DrawerStyle" is a CSS custom property, so declare the style ` +
				"type's custom properties by a template-literal index signature, `` [key: `--${string}`]: string | undefined ``",
		},
	}
	for _, testCase := range cases {
		test.Run(testCase.name, func(test *testing.T) {
			test.Parallel()
			result := rule_testing.RunTypedFiles(
				test,
				ConsistencyRequireIdentifierCasing,
				identifierCasingFiles("subject.tsx", testCase.source),
				"subject.tsx",
			)
			rule_testing.ExpectFindings(test, result, testCase.wantId)
			if description := result.Diagnostics[0].Message.Description; !strings.HasPrefix(
				description,
				testCase.want,
			) {
				test.Errorf("the message is %q, want it to open %q", description, testCase.want)
			}
		})
	}
}

// An object type's keys follow our casing unless the type says it is another system's, by a name ending in
// `ExternalInterface` or `ExternalType` (#dfmvbkt). A key is judged at any depth of a type, bare or quoted,
// and each quiet row has a reporting twin in the project's own type or a look-alike name.
func TestConsistencyRequireIdentifierCasingJudgesObjectTypeKeys(test *testing.T) {
	test.Parallel()
	for _, testCase := range []struct {
		name, fileName, source string
		want                   []string
	}{
		{
			"a snake key in our interface",
			"subject.ts",
			"export interface AddressInterface { country_code: string }\n",
			[]string{"country_code"},
		},
		{
			"a quoted kebab key and a quoted header",
			"subject.ts",
			"export interface RequestHeaders { 'content-type': string; 'X-Api-Key': string }\n",
			[]string{"'content-type'", "'X-Api-Key'"},
		},
		{"a screaming key", "subject.ts", "export interface Limits { MAX_COUNT: number }\n", []string{"MAX_COUNT"}},
		{
			"a key in a type literal nested in our type",
			"subject.ts",
			"export interface Order { shipping: { postal_code: string }[] }\n",
			[]string{"postal_code"},
		},
		{
			"a key of a type alias",
			"subject.ts",
			"export type Address = { country_code: string };\n",
			[]string{"country_code"},
		},
		{
			"a key of a type literal annotating a parameter",
			"subject.ts",
			"export function read(row: { unit_price: number }) { return row.unit_price; }\n",
			[]string{"unit_price"},
		},
		{
			"a known computed key",
			"subject.ts",
			"export interface Headers { ['content-type']: string }\n",
			[]string{"['content-type']"},
		},
		{
			"a key no camel spelling reaches",
			"subject.ts",
			"export interface Screens { '2xl': string }\n",
			[]string{"'2xl'"},
		},
		{
			"a look-alike External with no Interface or Type ending",
			"subject.ts",
			"export interface AddressExternal { country_code: string }\n",
			[]string{"country_code"},
		},
		{
			"an External interface",
			"subject.ts",
			"export interface AddressExternalInterface { country_code: string; 'content-type': string; MAX_COUNT: number }\n",
			nil,
		},
		{
			"an External type alias",
			"subject.ts",
			"export type AddressExternalType = { country_code: string; 'content-type': string };\n",
			nil,
		},
		{
			"a type literal nested in an External type",
			"subject.ts",
			"export interface OrderExternalInterface { shipping_lines: { postal_code: string }[] }\n",
			nil,
		},
		{
			"lowerCamel and UpperCamel keys",
			"subject.ts",
			"export interface ButtonVariants { primaryColor: string; Large: string; 'Small': string; ID: string }\n",
			nil,
		},
		{
			"an index signature and numeric keys",
			"subject.ts",
			"export interface Table { [rowKey: string]: number; 0: number; '404': number }\n",
			nil,
		},
		{
			"a computed key whose name is not known",
			"subject.ts",
			"declare const key: string;\nexport interface Bag { [key]: number }\n",
			nil,
		},
		{
			"a declare global interface",
			"subject.ts",
			"declare global { interface Window { app_state: number } }\nexport {};\n",
			nil,
		},
		{
			"a declaration file",
			"vendor.d.ts",
			"export interface Address { country_code: string }\n",
			nil,
		},
		{
			"a key a base interface declares, reported at the base only",
			"subject.ts",
			"export interface BaseAddress { country_code: string }\nexport interface Address extends BaseAddress { country_code: string; postal_code: string }\n",
			[]string{"country_code", "postal_code"},
		},
		// A type made from an External schema writes no keys of its own, so it has nothing to judge, whatever its
		// name. A key written by hand beside the schema is ours, even when its value reads the schema.
		{
			"a type inferred from an External schema",
			"subject.ts",
			"const AddressExternalSchema = { country_code: 'GB' } as const;\n" +
				"export type AddressType = typeof AddressExternalSchema;\n" +
				"export type AddressKeysType = { [Key in keyof typeof AddressExternalSchema]: string };\n",
			nil,
		},
		{
			"a key written by hand beside an External schema",
			"subject.ts",
			"const AddressExternalSchema = { country_code: 'GB' } as const;\n" +
				"export type AddressType = { country_code: (typeof AddressExternalSchema)['country_code'] };\n",
			[]string{"country_code"},
		},
		{
			"a key an External base declares",
			"subject.ts",
			"interface AddressExternalInterface { country_code: string }\nexport interface Address extends AddressExternalInterface { country_code: string }\n",
			nil,
		},
		// Structure's remedies for HTML's spellings are structural: an aria key taken from React's own type,
		// which the base and dependency checks leave, and data attributes declared by a template-literal
		// index signature, which has no name to judge.
		{
			"an aria key taken from React's type",
			"subject.ts",
			"import type * as React from 'react';\n" +
				"export interface InputFileProperties extends Pick<React.AriaAttributes, 'aria-invalid'> {\n" +
				"    label: string;\n    'aria-invalid'?: true;\n}\n",
			nil,
		},
		{
			"data attributes declared by a template-literal index signature",
			"subject.ts",
			"export interface SectionProperties { className?: string; [key: `data-${string}`]: string | undefined }\n",
			nil,
		},
		{
			"custom properties declared by a template-literal index signature",
			"subject.ts",
			"export type DrawerStyle = { width?: string; [key: `--${string}`]: string | undefined };\n",
			nil,
		},
		// The platform's grammar chooses the advice, never an exemption, so each spelling written as our own
		// key is reported where the remedies above are quiet.
		{
			"aria, data and custom property keys written as our own",
			"subject.ts",
			"export interface InputFileProperties { label: string; 'aria-invalid'?: true; 'data-state'?: string }\n" +
				"export type DrawerStyle = { '--drawer-width'?: string };\n",
			[]string{"'aria-invalid'", "'data-state'", "'--drawer-width'"},
		},
		{
			"a script's interface merged into the library's",
			"subject.ts",
			"interface Array<T> { extra_key: T }\n",
			nil,
		},
		{
			"an interface merged into a dependency's",
			"subject.ts",
			"import 'wire';\ndeclare module 'wire' { interface Wire { added_key: number } }\n",
			nil,
		},
	} {
		test.Run(testCase.name, func(test *testing.T) {
			test.Parallel()
			covered := identifierCasingFindings(test, testCase.fileName, testCase.source)
			if !slices.Equal(covered, testCase.want) {
				test.Fatalf("expected findings at %v, got %v", testCase.want, covered)
			}
		})
	}
}

// A package may ship plain TypeScript, which declares nothing ambient, and its keys are still the package's: a local
// mirroring one keeps its spelling. The same source over our own module is reported, so the quiet half is the
// dependency check's alone. A package's file is one the compiler found by searching node_modules from an import, by
// the program's answer, so each verdict reads the same under a root planted in a folder named node_modules
// (#cqzwpnc).
func TestConsistencyRequireIdentifierCasingLeavesADependencysKeysAlone(test *testing.T) {
	test.Parallel()
	declaration := "export type Address = { country_code: string };\n"
	for _, testCase := range []struct {
		name      string
		specifier string
		listed    string
		want      bool
	}{
		{"a package the import reaches", "vendor", "", false},
		{"our own module", "./vendor/index", `, "vendor/index.ts"`, true},
	} {
		test.Run(testCase.name, func(test *testing.T) {
			test.Parallel()
			files := identifierCasingFiles("subject.ts", "import type { Address } from '"+testCase.specifier+
				"';\nexport function read(address: Address): string {\n"+
				"    const country_code = address.country_code;\n    return country_code;\n}\n")
			files["node_modules/vendor/package.json"] = `{ "name": "vendor", "types": "index.ts" }`
			files["node_modules/vendor/index.ts"] = declaration
			files["vendor/index.ts"] = declaration
			files["tsconfig.json"] = `{ "compilerOptions": { "strict": true, "target": "ES2022", "lib": ["ES2022"], ` +
				`"types": [] }, "files": ["subject.ts"` + testCase.listed + `] }`
			rule_testing.ExpectTheSameWhereverTheTypedProjectSits(test, ConsistencyRequireIdentifierCasing,
				[]string{"work/node_modules/project"}, files, "subject.ts", rule.Given[rule.NoOptions]{}, testCase.want)
		})
	}
}

// A parameter, a local and a file-local function are renamed at every reference; an export, a method and a
// name opening on an acronym are reported without a fix.
func TestConsistencyRequireIdentifierCasingRenamesWhatTheFileOwns(test *testing.T) {
	test.Parallel()

	renamed := []struct {
		name   string
		source string
		want   string
	}{
		{
			"a parameter",
			"export function sum(first_value: number) { return first_value + 1; }\n",
			"export function sum(firstValue: number) { return firstValue + 1; }\n",
		},
		{
			"a local, its shorthand key kept",
			"export function row() { let unit_price = 1; return { unit_price }; }\n",
			"export function row() { let unitPrice = 1; return { unit_price: unitPrice }; }\n",
		},
		{
			"a screaming local, its words lowered whole",
			"export function limit() { let MAX_SIZE = 10; return MAX_SIZE * 2; }\n",
			"export function limit() { let maxSize = 10; return maxSize * 2; }\n",
		},
		{
			"a file-local function",
			"function format_value(value: number) { return String(value); }\nexport const shown = format_value(1);\n",
			"function formatValue(value: number) { return String(value); }\nexport const shown = formatValue(1);\n",
		},
		{
			"a leading underscore, dropped at every read",
			"export function hiddenTotal() { const _cache = 1; return _cache + _cache; }\n",
			"export function hiddenTotal() { const cache = 1; return cache + cache; }\n",
		},
	}
	for _, testCase := range renamed {
		test.Run(testCase.name, func(test *testing.T) {
			test.Parallel()
			result := rule_testing.RunTypedFiles(
				test,
				ConsistencyRequireIdentifierCasing,
				identifierCasingFiles("subject.ts", testCase.source),
				"subject.ts",
			)
			rule_testing.ExpectFixedSource(test, result, testCase.want)
		})
	}

	unfixed := []struct {
		name   string
		source string
	}{
		{"an exported function", "export function format_value(value: number) { return String(value); }\n"},
		{"a method", "export class Book { do_work(): void {} }\n"},
		{"a name opening on an acronym", "export function read(URLPath: string) { return URLPath; }\n"},
		{"an acronym behind an underscore", "export function read(_URLPath: string) { return _URLPath; }\n"},
	}
	for _, testCase := range unfixed {
		test.Run(testCase.name, func(test *testing.T) {
			test.Parallel()
			result := rule_testing.RunTypedFiles(
				test,
				ConsistencyRequireIdentifierCasing,
				identifierCasingFiles("subject.ts", testCase.source),
				"subject.ts",
			)
			if len(result.Diagnostics) != 1 {
				test.Fatalf("reported %d findings, want 1: %v", len(result.Diagnostics), result.MessageIds())
			}
			if len(result.Diagnostics[0].Fixes) > 0 {
				test.Errorf("proposed a fix, and its references can reach past this file")
			}
		})
	}
}

// A method signature of an External type, one whose name ends in `ExternalType` or `ExternalInterface`,
// at any depth of its shape, is the outside contract's spelling, so its casing is not judged (#84dm6sr).
// Each quiet row has a reporting twin with the project's own type or a look-alike name, and the External
// type's own name and a parameter of its method are still the project's to spell.
func TestConsistencyRequireIdentifierCasingLeavesExternalContractMethodsAlone(test *testing.T) {
	test.Parallel()
	for _, testCase := range []struct {
		name, source string
		want         []string
	}{
		{
			"an External interface's method signatures at every depth",
			"interface StatusExternalInterface { get_status(): string; nested: { read_value(): void }[] }\n",
			nil,
		},
		{
			"control, the same shape as the project's own",
			"interface StatusShape { get_status(): string; nested: { read_value(): void }[] }\n",
			[]string{"get_status", "read_value"},
		},
		{"an External type alias", "type StatusExternalType = { get_status(): string };\n", nil},
		{
			"a look-alike with a plural suffix",
			"interface StatusExternalTypes { get_status(): string }\n",
			[]string{"get_status"},
		},
		{"a look-alike ending in External", "interface MyExternal { get_status(): string }\n", []string{"get_status"}},
		{
			"an External type's own name and a method's parameter are the project's",
			"interface Status_ExternalInterface { get_status(status_code: number): string }\n",
			[]string{"Status_ExternalInterface", "status_code"},
		},
		{
			"a class implementing an External interface takes its spelling",
			"interface StatusExternalInterface { get_status(): string }\n" +
				"export class Client implements StatusExternalInterface { get_status() { return '' } read_value() {} }\n",
			[]string{"read_value"},
		},
	} {
		test.Run(testCase.name, func(test *testing.T) {
			test.Parallel()
			covered := identifierCasingFindings(test, "subject.ts", testCase.source)
			if !slices.Equal(covered, testCase.want) {
				test.Fatalf("expected findings at %v, got %v", testCase.want, covered)
			}
		})
	}
}

// The rule hands next_js the file's path from the project root (#cqzwpnc): IsRouteContractExport looks for a folder
// named app, which a checkout under one supplies, and a planted root there must judge as the plain root does.
func TestConsistencyRequireIdentifierCasingJudgesTheSameWhereverTheProjectSits(test *testing.T) {
	test.Parallel()

	rule_testing.ExpectTheSameWhereverTheProjectSits(
		test,
		ConsistencyRequireIdentifierCasing,
		[]string{"/work/app/project"},
		"/source/route.ts",
		"export async function GET() { return 1; }\n",
		rule.Given[rule.NoOptions]{},
		true,
	)
	rule_testing.ExpectTheSameWhereverTheProjectSits(
		test,
		ConsistencyRequireIdentifierCasing,
		[]string{"/work/app/project"},
		"/app/api/report/route.ts",
		"export async function GET() { return 1; }\n",
		rule.Given[rule.NoOptions]{},
		false,
	)
}
