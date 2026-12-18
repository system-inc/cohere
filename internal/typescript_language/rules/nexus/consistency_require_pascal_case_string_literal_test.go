package nexus

import (
	"testing"

	"github.com/system-inc/cohere/internal/typescript_language/rule_testing"
)

// pascalLiteralFile is where a single-file row's source is written.
const pascalLiteralFile = "/repository/source/Modes.ts"

// pascalLiteralReported is the id a row expects once for each literal it reports.
const pascalLiteralReported = "notPascalCase"

// pascalLiteralFindings is count findings of the rule's one message, the order a row with several reports them.
func pascalLiteralFindings(count int) []string {
	findings := make([]string, count)
	for index := range findings {
		findings[index] = pascalLiteralReported
	}
	return findings
}

// TestConsistencyRequirePascalCaseStringLiteralReportsEachValuePosition pins every place a string literal type
// declares the values a thing can hold, and every spelling that is not PascalCase. Each row writes a
// PascalCase literal beside the one it reports where it can, so a rule that reported every literal in a
// value position, or none, fails the count.
func TestConsistencyRequirePascalCaseStringLiteralReportsEachValuePosition(test *testing.T) {
	test.Parallel()

	cases := []struct {
		name       string
		fileName   string
		sourceText string
		findings   int
	}{
		{"a union alias", pascalLiteralFile, "export type ModeType = 'Read' | 'write';\n", 1},
		{"a kind's alias of the house's", pascalLiteralFile, "export type BaseRpcCallKindType = 'request';\n", 1},
		{"ExternalKind's alias alone", pascalLiteralFile, "export type ExternalKindType = 'request';\n", 1},
		{"a discriminant tag", pascalLiteralFile, "export type ResultType = { outcome: 'success'; code: 'Ok' };\n", 1},
		{
			"an inline union on a property",
			pascalLiteralFile,
			"export interface OriginInterface {\n    readonly originType: 'Public' | 'internal' | 'websocket';\n}\n",
			2,
		},
		{
			"a union on a parameter",
			pascalLiteralFile,
			"export function render(format: 'table' | 'Json'): string {\n    return format;\n}\n",
			1,
		},
		{
			"a return type",
			pascalLiteralFile,
			"export function mode(): 'read' | 'Write' {\n    return 'Write';\n}\n",
			1,
		},
		{
			"a method's return type and parameter",
			pascalLiteralFile,
			"export class Reader {\n    read(mode: 'fast'): 'done' {\n        return mode === 'fast' ? 'done' : 'done';\n    }\n}\n",
			2,
		},
		{"a variable annotation", pascalLiteralFile, "export let mode: 'read' | 'Write' = 'Write';\n", 1},
		{"a tuple member", pascalLiteralFile, "export type PairType = ['Read', 'write'];\n", 1},
		{
			"a named and an optional tuple member",
			pascalLiteralFile,
			"export type PairType = [first: 'read', second?: 'Write'];\nexport type RestType = ['Read', ...'more'[]];\n",
			2,
		},
		{"an array element", pascalLiteralFile, "export type ModesType = ('Read' | 'write')[];\n", 1},
		{"a readonly array element", pascalLiteralFile, "export type ModesType = readonly ('Read' | 'write')[];\n", 1},
		{"an intersection member", pascalLiteralFile, "export type BrandType = string & 'brand-tag';\n", 1},
		{
			"a property of an intersection with our own type",
			pascalLiteralFile,
			"export type TaggedType = { id: string } & { kind: 'tagged' };\n",
			1,
		},
		{
			"an interface's members",
			pascalLiteralFile,
			"export interface ReaderInterface {\n    read(mode: 'fast'): 'done';\n    readonly [key: string]: 'on' | 'Off';\n}\n",
			3,
		},
		{
			"a class property",
			pascalLiteralFile,
			"export class Door {\n    state: 'open' | 'Closed' = 'Closed';\n}\n",
			1,
		},
		{
			"a function type's parameter on an interface's property",
			pascalLiteralFile,
			"export interface SocketInterface {\n    readonly on: (event: 'message' | 'Close', listener: () => void) => void;\n}\n",
			1,
		},
		{
			"a type literal's call signature in a variable's type",
			pascalLiteralFile,
			"export let send: { (event: 'stage'): void; (event: 'Result'): 'sent' } = () => 'sent';\n",
			2,
		},
		{
			"a function type as a type alias's body",
			pascalLiteralFile,
			"export type HandlerType = (mode: 'idle') => void;\nexport type ProducerType = () => 'idle';\n",
			2,
		},
		{
			"a method signature in a type literal on a variable",
			pascalLiteralFile,
			"export let runner: { run(mode: 'idle'): void } = { run: () => undefined };\n",
			1,
		},
		{
			"an overload's parameter",
			pascalLiteralFile,
			"export function send(event: 'stage'): void;\nexport function send(event: string): void {\n    void event;\n}\n",
			1,
		},
		{
			"our own declaration file",
			"/repository/source/Globals.d.ts",
			"declare type ModeType = 'read' | 'Write';\n",
			1,
		},
		// The empty string holds no letter, and still reports: it stands for an absent value, with a named fix.
		{"the empty string", pascalLiteralFile, "export type EmptyType = '' | 'Full';\n", 1},
		// A letter makes a literal judged, digits or not: neither of these opens with a capital.
		{"a version opening lowercase", pascalLiteralFile, "export type VersionType = 'v1' | '1.0';\n", 1},
		{"a letter after a digit", pascalLiteralFile, "export type GradeType = '1a' | '2';\n", 1},
		// A caseless script beside a cased letter is judged: the cased letter gives the literal a casing.
		{"a cased letter after a caseless script", pascalLiteralFile, "export type PlaceType = '日本a' | '日本';\n", 1},
		{"kebab-case", pascalLiteralFile, "export type StatusType = 'in-progress';\n", 1},
		{"snake_case", pascalLiteralFile, "export type StatusType = 'in_progress';\n", 1},
		{"camelCase", pascalLiteralFile, "export type StatusType = 'inProgress';\n", 1},
		{"a lowercase single word", pascalLiteralFile, "export type StatusType = 'pending';\n", 1},
		{"an underscore after a capital", pascalLiteralFile, "export type StatusType = 'In_Progress';\n", 1},
		{"screaming snake case", pascalLiteralFile, "export type StatusType = 'READ_ONLY';\n", 1},
		{"a template literal without substitutions", pascalLiteralFile, "export type StatusType = `pending`;\n", 1},
		{
			"a bare union naming another type's properties",
			pascalLiteralFile,
			"export function read(value: Error, property: 'name' | 'message'): string {\n    return value[property];\n}\n",
			2,
		},
	}
	for _, testCase := range cases {
		test.Run(testCase.name, func(test *testing.T) {
			test.Parallel()
			result := rule_testing.RunTyped(test, ConsistencyRequirePascalCaseStringLiteral, testCase.fileName,
				testCase.sourceText)
			rule_testing.ExpectFindings(test, result, pascalLiteralFindings(testCase.findings)...)
		})
	}
}

// TestConsistencyRequirePascalCaseStringLiteralStaysSilent pins PascalCase in each value position, and each
// place a string literal type names something declared elsewhere, which no spelling there is the house's to
// choose. The rows of the second kind write spellings the rule would report in a value position, so a rule
// that climbed through one of them would fail its row.
func TestConsistencyRequirePascalCaseStringLiteralStaysSilent(test *testing.T) {
	test.Parallel()

	cases := []struct {
		name       string
		sourceText string
	}{
		{
			"PascalCase in every value position",
			"export type ModeType = 'Read' | 'Write';\n" +
				"export type ResultType = { outcome: 'Success' };\n" +
				"export interface OriginInterface {\n    readonly originType: 'Public' | 'Internal';\n" +
				"    read(mode: 'Fast'): 'Done';\n    readonly [key: string]: 'On' | 'Off';\n}\n" +
				"export function render(format: 'Table' | 'Json'): 'Rendered' {\n    return 'Rendered';\n}\n" +
				"export let mode: 'Read' = 'Read';\n" +
				"export type PairType = readonly [first: 'Read', ...'More'[]];\n" +
				"export type BrandType = string & 'BrandTag';\n" +
				"export interface SocketInterface {\n    readonly on: (event: 'Message') => void;\n}\n" +
				"export class Door {\n    state: 'Open' | 'Closed' = 'Closed';\n}\n",
		},
		{"PascalCase with digits", "export type VersionType = 'Http2' | 'Version10' | 'A1';\n"},
		// A literal with no letter has no casing to judge.
		{"a version with no letters", "export type VersionType = '1.0';\n"},
		{"a dotted version with no letters", "export type ReleaseType = '2.5.1' | 'Latest';\n"},
		{"a status code", "export interface ResponseInterface {\n    readonly status: '404';\n}\n"},
		{"a wildcard", "export function match(pattern: '*'): string {\n    return pattern;\n}\n"},
		// A caseless script has no PascalCase spelling, so there is nothing to judge.
		{"a caseless script", "export type PlaceType = '日本' | 'مرحبا' | 'नमस्ते';\n"},
		{
			"an indexed access's index",
			"interface ButtonInterface {\n    'on-click': () => void;\n}\nexport type HandlerType = ButtonInterface['on-click'];\n",
		},
		{"a mapped type's key constraint", "export type FlagsType = { [Key in 'read' | 'write']: boolean };\n"},
		{
			"a mapped type's key remapping",
			"export type RenamedType<Value> = { [Key in keyof Value as Key extends 'id' ? 'identifier' : Key]: Value[Key] };\n",
		},
		{
			"Pick's type argument",
			"interface UserInterface {\n    name: string;\n    email: string;\n}\nexport type NameType = Pick<UserInterface, 'name'>;\n",
		},
		{
			"Omit's type argument",
			"interface UserInterface {\n    name: string;\n    email: string;\n}\nexport type NameType = Omit<UserInterface, 'email'>;\n",
		},
		{"Record's type argument", "export type CountsType = Record<'read' | 'write', number>;\n"},
		{"Extract's type argument", "export type ReadType = Extract<'Read' | 'Write', 'read'>;\n"},
		{"Array's type argument", "export type ModesType = Array<'read'>;\n"},
		{
			"a union given as a type argument, the documented gap",
			"export function track<Value>(initial: Value): Value {\n    return initial;\n}\n" +
				"export const status = track<'idle' | 'loading'>('idle');\n",
		},
		{
			"a heritage clause's type argument",
			"interface BoxInterface<Value> {\n    value: Value;\n}\n" +
				"export interface ReadBoxInterface extends BoxInterface<'read'> {}\n",
		},
		{
			"a conditional type's check and extends",
			"export type IsReadType<Value> = Value extends 'read' ? true : false;\n" +
				"export type AcceptsType<Value> = 'write' extends Value ? true : false;\n",
		},
		{
			"a conditional type's extends, holding a type literal",
			"export type FieldType<Selection> = Selection extends { name: '__typename' } ? string : never;\n",
		},
		{"a conditional type's branches", "export type AnswerType<Value> = Value extends string ? 'yes' : 'no';\n"},
		{"a mapped type's values", "export type FlagsType = { [Key in 'A' | 'B']: 'on' };\n"},
		{
			"a type literal given as a type argument, the documented gap",
			"export const statuses = new Map<string, { status: 'idle' }>();\n" +
				"export type IconType = Array<{ weight?: 'bold' }>;\n",
		},
		{
			"a function type's parameter in a type argument",
			"export type HandlersType = Array<(mode: 'idle') => void>;\n",
		},
		{
			"a method signature's parameter in a type literal in a type argument",
			"export const runners = new Map<string, { run(mode: 'idle'): void }>();\n",
		},
		{"a function type's return in a type argument", "export type ProducersType = Array<() => 'idle'>;\n"},
		{"a template literal's spans", "export type EventType = `on-${'click' | 'hover'}`;\n"},
		{"a keyof operand", "export type CharacterKeysType = keyof 'text';\n"},
		{
			"a typeof operand's type argument",
			"export function track<Value>(initial: Value): Value {\n    return initial;\n}\n" +
				"export type TrackReadType = typeof track<'read'>;\n",
		},
		{"an import type's module name", "export type HelperType = typeof import('./helper-module');\n"},
		{
			"a type parameter's constraint and default",
			"export type BoxType<Value extends 'read' = 'read'> = { value: Value };\n",
		},
		{
			"a property name written from the type's keys",
			"export function read(value: Error, property: Extract<keyof Error, 'name' | 'message'>): string {\n" +
				"    return value[property];\n}\n",
		},
		{
			"text a person reads",
			"export interface CheckOptionsInterface {\n    readonly refused: 'refused: ' | 'proof refused: ';\n" +
				"    readonly message: 'A fragment is passed to gql in its fragments list';\n}\n",
		},
		{"an assertion's type", "export const mode = 'read' as 'read';\n"},
		{
			"an External alias at depth",
			"export type ResponseExternalType = {\n    data: { items: Array<{ state: 'in-progress' | 'done' }> };\n" +
				"    readonly kinds: readonly ('chat.completion' | 'text_completion')[];\n};\n",
		},
		{
			"an External interface's members",
			"export interface TokenRequestExternalInterface {\n" +
				"    readonly grant_type: 'authorization_code' | 'refresh_token';\n" +
				"    send(role: 'system' | 'user'): 'ok';\n}\n",
		},
		{"an External alias's union", "export type ImageModelExternalType = 'gpt-image-2' | 'dall-e-3';\n"},
		// External goes right before the role word, so an External kind's alias is an External contract too.
		{"an External kind's alias", "export type BaseRpcCallExternalKindType = 'request';\n"},
	}
	for _, testCase := range cases {
		test.Run(testCase.name, func(test *testing.T) {
			test.Parallel()
			result := rule_testing.RunTyped(test, ConsistencyRequirePascalCaseStringLiteral, pascalLiteralFile,
				testCase.sourceText)
			rule_testing.ExpectClean(test, result)
		})
	}
}

// pascalLiteralContractFile is where a contract row's source is written, under the fixture's root.
const pascalLiteralContractFile = "source/Button.ts"

// pascalLiteralContractFiles is the program a contract row runs in: its source, and an installed package
// standing in for a component library, whose declarations fix the spellings of the properties it declares.
// The tsconfig resolves packages as a bundler does, so `ui-kit` is found under node_modules, and its
// `include` reaches only the source directory.
func pascalLiteralContractFiles(sourceText string) map[string]string {
	return map[string]string{
		pascalLiteralContractFile: sourceText,
		"tsconfig.json": `{ "compilerOptions": { "strict": true, "target": "ES2022", "lib": ["ES2022"], ` +
			`"module": "ESNext", "moduleResolution": "bundler", "moduleDetection": "force", "types": [] }, ` +
			`"include": ["source/**/*.ts"] }`,
		"node_modules/ui-kit/package.json": `{ "name": "ui-kit", "version": "1.0.0", "types": "index.d.ts" }`,
		"node_modules/ui-kit/index.d.ts": "export interface ButtonProperties {\n" +
			"    variant?: 'primary' | 'secondary';\n    size?: 'sm' | 'lg';\n}\n" +
			"export declare class Widget {\n    tone: 'warm' | 'cool';\n}\n",
	}
}

// TestConsistencyRequirePascalCaseStringLiteralLeavesADependencysPropertyAlone pins the dependency exemption in
// both directions. A property a dependency declares too has the dependency's spelling, whether our interface
// or class restates it, merges with it, or intersects with it, so it is silent. A property the dependency
// does not declare is ours, and so is a type literal that only sits in a union with the dependency's type,
// and a base the checker cannot resolve gives no contract, so each still reports.
func TestConsistencyRequirePascalCaseStringLiteralLeavesADependencysPropertyAlone(test *testing.T) {
	test.Parallel()

	cases := []struct {
		name       string
		sourceText string
		findings   int
	}{
		{
			"an interface restating a dependency interface's property",
			"import type { ButtonProperties } from 'ui-kit';\n\n" +
				"export interface IconButtonProperties extends ButtonProperties {\n    variant: 'primary';\n}\n",
			0,
		},
		{
			"an interface restating it through one of ours that restates it too",
			"import type { ButtonProperties } from 'ui-kit';\n\n" +
				"interface BaseButtonProperties extends ButtonProperties {\n" +
				"    variant: 'primary' | 'secondary';\n}\n" +
				"export interface IconButtonProperties extends BaseButtonProperties {\n    variant: 'primary';\n}\n",
			0,
		},
		{
			"an intersection with a dependency's type",
			"import type { ButtonProperties } from 'ui-kit';\n\n" +
				"export type IconButtonProperties = ButtonProperties & ({ variant: 'secondary'; size: 'lg' });\n",
			0,
		},
		{
			"a class extending a dependency's class",
			"import { Widget } from 'ui-kit';\n\nexport class WarmWidget extends Widget {\n    tone: 'warm' = 'warm';\n}\n",
			0,
		},
		{
			"a class implementing a dependency's interface",
			"import type { ButtonProperties } from 'ui-kit';\n\n" +
				"export class Button implements ButtonProperties {\n    variant: 'primary' = 'primary';\n}\n",
			0,
		},
		{
			"an augmentation restating a dependency's property",
			"import 'ui-kit';\n\ndeclare module 'ui-kit' {\n    interface ButtonProperties {\n" +
				"        size?: 'sm' | 'lg';\n    }\n}\n",
			0,
		},
		{
			"an import type's module name in a program that resolves it",
			"export type KitType = typeof import('ui-kit');\n",
			0,
		},
		{
			"a property the dependency's interface does not declare",
			"import type { ButtonProperties } from 'ui-kit';\n\n" +
				"export interface IconButtonProperties extends ButtonProperties {\n    variant: 'primary';\n    icon: 'left';\n}\n",
			1,
		},
		{
			"a property an intersection's dependency type does not declare",
			"import type { ButtonProperties } from 'ui-kit';\n\n" +
				"export type IconButtonProperties = ButtonProperties & { icon: 'left' };\n",
			1,
		},
		{
			"a type literal in a union with a dependency's type",
			"import type { ButtonProperties } from 'ui-kit';\n\n" +
				"export type LinkProperties = ButtonProperties | { variant: 'link' };\n",
			1,
		},
		{
			"a property added to a dependency's interface by augmentation",
			"import 'ui-kit';\n\ndeclare module 'ui-kit' {\n    interface ButtonProperties {\n" +
				"        shape?: 'round';\n    }\n}\n",
			1,
		},
		{
			"a static class property of a name a dependency's class declares",
			"import { Widget } from 'ui-kit';\n\nexport class WarmWidget extends Widget {\n    static tone: 'warm' = 'warm';\n}\n",
			1,
		},
		{
			"a base the checker cannot resolve",
			"export interface IconButtonProperties extends MissingProperties {\n    variant: 'primary';\n}\n",
			1,
		},
	}
	for _, testCase := range cases {
		test.Run(testCase.name, func(test *testing.T) {
			test.Parallel()
			result := rule_testing.RunTypedFiles(test, ConsistencyRequirePascalCaseStringLiteral,
				pascalLiteralContractFiles(testCase.sourceText), pascalLiteralContractFile)
			if testCase.findings == 0 {
				rule_testing.ExpectClean(test, result)
				return
			}
			rule_testing.ExpectFindings(test, result, pascalLiteralFindings(testCase.findings)...)
		})
	}
}

// pascalLiteralScriptFiles is the program a JavaScript row runs in: a vendored loader whose JSDoc types its
// parameter, and the declaration file of ours beside it. The tsconfig takes JavaScript in, so the loader is
// part of the program and its JSDoc is read as the parameter's type.
func pascalLiteralScriptFiles() map[string]string {
	return map[string]string{
		"source/Loader.js": "/**\n * @param {'node' | 'cloudflare'} platform\n */\n" +
			"export function load(platform) {\n    return platform;\n}\n",
		"source/Loader.d.ts": "export function load(platform: 'node' | 'cloudflare'): string;\n",
		"tsconfig.json": `{ "compilerOptions": { "strict": true, "target": "ES2022", "lib": ["ES2022"], ` +
			`"allowJs": true, "checkJs": true, "moduleDetection": "force", "types": [] }, ` +
			`"include": ["source/**/*.ts", "source/**/*.js"] }`,
	}
}

// TestConsistencyRequirePascalCaseStringLiteralLeavesJavaScriptAlone pins that a JSDoc type in a `.js` file is
// never judged, since the house declares its types in TypeScript, while the `.d.ts` of ours beside it is.
func TestConsistencyRequirePascalCaseStringLiteralLeavesJavaScriptAlone(test *testing.T) {
	test.Parallel()

	cases := []struct {
		name     string
		fileName string
		findings int
	}{
		{"a JSDoc type in a JavaScript file", "source/Loader.js", 0},
		{"our declaration file beside it", "source/Loader.d.ts", 2},
	}
	for _, testCase := range cases {
		test.Run(testCase.name, func(test *testing.T) {
			test.Parallel()
			result := rule_testing.RunTypedFiles(test, ConsistencyRequirePascalCaseStringLiteral,
				pascalLiteralScriptFiles(), testCase.fileName)
			if testCase.findings == 0 {
				rule_testing.ExpectClean(test, result)
				return
			}
			rule_testing.ExpectFindings(test, result, pascalLiteralFindings(testCase.findings)...)
		})
	}
}

// TestConsistencyRequirePascalCaseStringLiteralLeavesAnExternalTypesPropertyAlone pins that a property an
// External type of ours declares carries its spelling into a type that intersects with it or extends it, the
// way a dependency's does: the decision rests on where the property is declared.
func TestConsistencyRequirePascalCaseStringLiteralLeavesAnExternalTypesPropertyAlone(test *testing.T) {
	test.Parallel()

	cases := []struct {
		name       string
		sourceText string
		findings   int
	}{
		{
			"an interface extending an External interface",
			"interface MessageExternalInterface {\n    role: 'system' | 'user' | 'assistant';\n}\n" +
				"export interface UserMessageInterface extends MessageExternalInterface {\n    role: 'user';\n}\n",
			0,
		},
		{
			"an intersection with an External type",
			"type MessageExternalType = { role: 'system' | 'user' };\n" +
				"export type SystemMessageType = MessageExternalType & { role: 'system' };\n",
			0,
		},
		{
			"an interface extending one of ours",
			"interface MessageInterface {\n    role: 'Author';\n}\n" +
				"export interface UserMessageInterface extends MessageInterface {\n    role: 'Author';\n    tone: 'warm';\n}\n",
			1,
		},
	}
	for _, testCase := range cases {
		test.Run(testCase.name, func(test *testing.T) {
			test.Parallel()
			result := rule_testing.RunTyped(test, ConsistencyRequirePascalCaseStringLiteral, pascalLiteralFile,
				testCase.sourceText)
			if testCase.findings == 0 {
				rule_testing.ExpectClean(test, result)
				return
			}
			rule_testing.ExpectFindings(test, result, pascalLiteralFindings(testCase.findings)...)
		})
	}
}
