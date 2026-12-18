package nexus

import (
	"strings"
	"testing"

	"github.com/system-inc/cohere/internal/typescript_language/rule_testing"
)

const suffixFile = "/repository/source/Thing.ts"

func TestConsistencyRequireTypeSuffixFires(test *testing.T) {
	test.Parallel()

	cases := []struct {
		name       string
		sourceText string
		wantId     string
	}{
		{"bare type alias", "export type Order = { id: string };\n", "noTypeAliasSuffix"},
		{"bare interface", "export interface Order {\n    id: string;\n}\n", "noInterfaceSuffix"},
		{"bare const enum", "export const Operator = { Add: 'Add', Sub: 'Sub' } as const;\n", "noConstEnumSuffix"},
		// A suffix that is merely contained is not a suffix. "TypeName" does not end in "Type".
		{"suffix in the middle", "export type TypeName = { id: string };\n", "noTypeAliasSuffix"},
		// An interface may not use "Type", which the alias list allows. The two lists differ on
		// purpose, so a rule that shared one list would let this through.
		{"interface ending in Type", "export interface OrderType {\n    id: string;\n}\n", "noInterfaceSuffix"},
		{"single-property const enum", "export const Operator = { Add: 'Add' } as const;\n", "noConstEnumSuffix"},
		// A kind ends in Kind whether or not External comes right before it.
		{
			"External ending without Kind",
			"export const HttpMethodExternal = { GET: 'GET' } as const;\n",
			"noConstEnumSuffix",
		},
		{
			"look-alike of the ExternalKind ending",
			"export const HttpMethodExternalKindish = { GET: 'GET' } as const;\n",
			"noConstEnumSuffix",
		},
		// External goes right before the role word it describes, so a name with the two the other way round is told
		// the swap, in place of the suffix finding the same name would draw.
		{
			"const enum with External after its Kind",
			"export const HttpMethodKindExternal = { GET: 'GET' } as const;\n",
			"externalAfterRoleWord",
		},
		{
			"a kind's paired alias with External after its Kind",
			"declare const Methods: { Get: 'Get' };\n" +
				"export type HttpMethodKindExternalType = (typeof Methods)[keyof typeof Methods];\n",
			"externalAfterRoleWord",
		},
		{
			"type alias with External after its Type",
			"export type ShopifyAddressTypeExternal = { city: string };\n",
			"externalAfterRoleWord",
		},
		{
			"interface with External after its Interface",
			"export interface ShopifyAddressInterfaceExternal {\n    city: string;\n}\n",
			"externalAfterRoleWord",
		},
		{
			"schema with External after its Schema",
			"declare const Schema: { object(shape: object): object };\n" +
				"export const SearchResponseSchemaExternal = Schema.object({});\n",
			"externalAfterRoleWord",
		},
		{
			"class with External after its Type",
			"export class ShippingTypeExternal {}\n",
			"externalAfterRoleWord",
		},
		{"a role word alone before External", "export const KindExternal = { GET: 'GET' } as const;\n",
			"externalAfterRoleWord"},
		// A class takes the plain name, since its interface carries the Interface suffix (#ftpcgxt).
		{
			"class ending in Implementation",
			"interface StoreInterface {}\nexport class StoreImplementation implements StoreInterface {}\n",
			"noImplementationSuffix",
		},
		{
			"named class expression ending in Implementation",
			"export const store = class StoreImplementation {};\n",
			"noImplementationSuffix",
		},
	}
	for _, testCase := range cases {
		test.Run(testCase.name, func(test *testing.T) {
			test.Parallel()
			result := rule_testing.Run(test, ConsistencyRequireTypeSuffix, suffixFile, testCase.sourceText)
			rule_testing.ExpectFindings(test, result, testCase.wantId)
		})
	}
}

func TestConsistencyRequireTypeSuffixStaysSilent(test *testing.T) {
	test.Parallel()

	cases := []struct {
		name       string
		sourceText string
	}{
		{"type alias with Type", "export type OrderType = { id: string };\n"},
		{"type alias with Properties", "export type OrderProperties = { id: string };\n"},
		{"type alias with Interface", "export type OrderInterface = { id: string };\n"},
		{"type alias with Options", "export type OrderOptions = { id: string };\n"},
		{"interface with Interface", "export interface OrderInterface {\n    id: string;\n}\n"},
		{"interface with Properties", "export interface OrderProperties {\n    id: string;\n}\n"},
		{"interface with Options", "export interface OrderOptions {\n    id: string;\n}\n"},
		{"const enum with Kind", "export const OperatorKind = { Add: 'Add' } as const;\n"},
		// Another system's spellings, named as nexus/consistency-no-uppercase-initialism asks, with External right
		// before each role word, and the names External merely ends.
		{
			"const enum with ExternalKind and its paired alias",
			"export const HttpMethodExternalKind = { GET: 'GET', POST: 'POST' } as const;\n" +
				"export type HttpMethodExternalKindType = (typeof HttpMethodExternalKind)[keyof typeof " +
				"HttpMethodExternalKind];\n",
		},
		{"const enum named ExternalKind alone", "export const ExternalKind = { Add: 'Add' } as const;\n"},
		{"type alias with ExternalType", "export type ShopifyAddressExternalType = { city: string };\n"},
		{
			"interface with ExternalInterface",
			"export interface ShopifyAddressExternalInterface {\n    city: string;\n}\n",
		},
		{"const with ExternalSchema", "export const SearchResponseExternalSchema = { city: 'string' };\n"},
		{"External after no role word", "export const HttpMethodExternal = 1;\n"},
		{"External after a word ending in a role word's letters", "export const PrototypeExternal = 1;\n"},
		{"External alone", "export const External = 1;\n"},
		{"look-alike of External after a role word", "export const HttpMethodKindExternalish = 1;\n"},
		// Only a kind's alias, a type reading a constant as a value union, is read past External: these are the
		// External types of a network interface and of the wire's kind of call, and the last reads two constants.
		{
			"External type of a thing ending in a role word",
			"export type NetworkInterfaceExternalType = { name: string };\n",
		},
		{"External type of a thing ending in Kind", "export type BaseRpcCallKindExternalType = 'request';\n"},
		{
			"External type of a thing ending in Kind, read through two constants",
			"declare const Calls: { Get: 'Get' };\ndeclare const Keys: { Get: 1 };\n" +
				"export type BaseRpcCallKindExternalType = (typeof Calls)[keyof typeof Keys];\n",
		},

		// These are the discriminating cases for the const-enum detector. Each is structurally
		// `{ ... } as const` and none is an enum, so a detector that keyed on the wrapper alone
		// would ask for a rename that would be wrong.
		{
			"lookup table with unrelated values",
			"export const ClassNames = { small: 'text-sm', large: 'text-lg' } as const;\n",
		},
		{"one entry that does not match", "export const Operator = { Add: 'Add', Sub: 'Subtract' } as const;\n"},
		{
			"computed keys are a map over an existing kind",
			"export const Labels = { [OperatorKind.Add]: 'Add' } as const;\n",
		},
		{"empty object", "export const Empty = {} as const;\n"},
		{"non-string values", "export const Sizes = { Small: 1, Large: 2 } as const;\n"},

		// A plain object without `as const` is not an enum shape at all.
		{"object without as const", "export const Operator = { Add: 'Add' };\n"},
		{"ordinary constant", "export const maximumRetries = 3;\n"},
		{"no declarations", "export function run() {\n    return 1;\n}\n"},

		// Implementation is judged as a class's last word only, and only after another word (#ftpcgxt).
		{"class with the plain name", "interface StoreInterface {}\nexport class Store implements StoreInterface {}\n"},
		{"class opening with Implementation", "export class ImplementationNotes {}\n"},
		{"class with Implementation inside", "export class StoreImplementationFactory {}\n"},
		{"class named Implementation alone", "export class Implementation {}\n"},
		{"anonymous class expression", "export const store = class {};\n"},
		{"variable ending in Implementation", "export const nextImplementation = () => 1;\n"},
		{"function ending in Implementation", "export function readImplementation() {\n    return 1;\n}\n"},
		{"type alias with Implementation inside", "export type TestFakeImplementationType = () => void;\n"},
	}
	for _, testCase := range cases {
		test.Run(testCase.name, func(test *testing.T) {
			test.Parallel()
			result := rule_testing.Run(test, ConsistencyRequireTypeSuffix, suffixFile, testCase.sourceText)
			rule_testing.ExpectClean(test, result)
		})
	}
}

// The message names the plain name the class takes and the interface that carries the suffix, so the rename it asks
// for is spelled out rather than left to the reader.
func TestConsistencyRequireTypeSuffixNamesThePlainName(test *testing.T) {
	test.Parallel()

	result := rule_testing.Run(test, ConsistencyRequireTypeSuffix, suffixFile,
		"export class StoreImplementation {}\n")
	rule_testing.ExpectFindings(test, result, "noImplementationSuffix")
	want := `Class "StoreImplementation" should not end in "Implementation". Rename it to "Store": its interface ` +
		`carries the "Interface" suffix, "StoreInterface", so that the class implementing it can take the plain name.`
	if got := result.Diagnostics[0].Message.Description; got != want {
		test.Errorf("message = %q, want %q", got, want)
	}
	text := result.SourceFile.Text()[result.Diagnostics[0].Range.Pos():result.Diagnostics[0].Range.End()]
	if text != "StoreImplementation" {
		test.Errorf("finding at %q, want the class's name", text)
	}
}

// The message names the kind's new name and its paired alias. An External ending takes Kind after it, so the name it
// asks for is one nexus/consistency-no-uppercase-initialism reads as External.
func TestConsistencyRequireTypeSuffixNamesTheKindName(test *testing.T) {
	test.Parallel()

	cases := []struct {
		name          string
		sourceText    string
		suggestedName string
	}{
		{"plain name", "export const Operator = { Add: 'Add' } as const;\n", "OperatorKind"},
		{
			"External ending",
			"export const HttpMethodExternal = { GET: 'GET' } as const;\n",
			"HttpMethodExternalKind",
		},
	}
	for _, testCase := range cases {
		test.Run(testCase.name, func(test *testing.T) {
			test.Parallel()
			result := rule_testing.Run(test, ConsistencyRequireTypeSuffix, suffixFile, testCase.sourceText)
			rule_testing.ExpectFindings(test, result, "noConstEnumSuffix")
			want := `Rename to "` + testCase.suggestedName + `" with a paired "` +
				testCase.suggestedName + `Type" alias`
			if got := result.Diagnostics[0].Message.Description; !strings.Contains(got, want) {
				test.Errorf("message = %q, want it to contain %q", got, want)
			}
		})
	}
}

// A name with External after its role word is told that role word and the name with the two swapped, a kind's paired
// alias keeping its Type last, so each name it asks for has External right before the role word.
func TestConsistencyRequireTypeSuffixNamesTheExternalOrder(test *testing.T) {
	test.Parallel()

	cases := []struct {
		name          string
		sourceText    string
		roleWord      string
		suggestedName string
	}{
		{
			"a kind",
			"export const HttpMethodKindExternal = { GET: 'GET' } as const;\n",
			"Kind",
			"HttpMethodExternalKind",
		},
		{
			"a kind's alias",
			"declare const Methods: { Get: 'Get' };\n" +
				"export type HttpMethodKindExternalType = (((typeof Methods))[keyof (typeof Methods)]);\n",
			"Kind",
			"HttpMethodExternalKindType",
		},
		{
			"a type",
			"export type ShopifyAddressTypeExternal = { city: string };\n",
			"Type",
			"ShopifyAddressExternalType",
		},
		{
			"an interface",
			"export interface ShopifyAddressInterfaceExternal {\n    city: string;\n}\n",
			"Interface",
			"ShopifyAddressExternalInterface",
		},
		{
			"a schema",
			"export const SearchResponseSchemaExternal = { city: 'string' };\n",
			"Schema",
			"SearchResponseExternalSchema",
		},
		{"a role word alone", "export const KindExternal = { GET: 'GET' } as const;\n", "Kind", "ExternalKind"},
	}
	for _, testCase := range cases {
		test.Run(testCase.name, func(test *testing.T) {
			test.Parallel()
			result := rule_testing.Run(test, ConsistencyRequireTypeSuffix, suffixFile, testCase.sourceText)
			rule_testing.ExpectFindings(test, result, "externalAfterRoleWord")
			want := `puts External after its role word "` + testCase.roleWord + `".`
			wantName := `so spell it "` + testCase.suggestedName + `".`
			if got := result.Diagnostics[0].Message.Description; !strings.Contains(got, want) ||
				!strings.HasSuffix(got, wantName) {
				test.Errorf("message = %q, want it to contain %q and end %q", got, want, wantName)
			}
		})
	}
}

// suffixClassMergeFiles is the program a class-merge row runs in: a global class written at source/Globals.ts, and an
// installed package's global interface of the same name when withLibrary, which the class merges with.
func suffixClassMergeFiles(withLibrary bool) map[string]string {
	files := map[string]string{
		"source/Globals.ts": "export {};\n\ndeclare global {\n    class WidgetImplementation {\n" +
			"        size: number;\n    }\n}\n",
		"tsconfig.json": `{ "compilerOptions": { "strict": true, "target": "ES2022", "lib": ["ES2022"], ` +
			`"moduleDetection": "force", "types": ["widget"] }, "include": ["source/**/*.ts"] }`,
		"node_modules/@types/widget/index.d.ts": "declare function widget(): void;\n",
	}
	if withLibrary {
		files["node_modules/@types/widget/index.d.ts"] = "interface WidgetImplementation {\n    size: number;\n}\n"
	}
	return files
}

// A class merging with a library's declaration of its name carries the library's name, which a rename would end the
// merge with, so it is silent, and the same class with no library declaration to merge with reports.
func TestConsistencyRequireTypeSuffixLeavesAClassMergingWithALibraryAlone(test *testing.T) {
	test.Parallel()

	merged := rule_testing.RunTypedFiles(test, ConsistencyRequireTypeSuffix, suffixClassMergeFiles(true),
		"source/Globals.ts")
	rule_testing.ExpectClean(test, merged)
	alone := rule_testing.RunTypedFiles(test, ConsistencyRequireTypeSuffix, suffixClassMergeFiles(false),
		"source/Globals.ts")
	rule_testing.ExpectFindings(test, alone, "noImplementationSuffix")
}

// suffixMergeFile is where a library-merge row's source is written, under the fixture's root.
const suffixMergeFile = "source/Globals.ts"

// suffixMergeFiles is the program a library-merge row runs in: its source, a declaration file the
// program names itself, and an installed package standing in for @types/node, whose global `NodeJS`
// namespace a program's `declare global` merges into. The tsconfig names the package in `types`, as a
// project using Node's types does, so the compiler finds it searching node_modules, and its `include`
// reaches only the source directory.
func suffixMergeFiles(sourceText string) map[string]string {
	return map[string]string{
		suffixMergeFile: sourceText,
		"tsconfig.json": `{ "compilerOptions": { "strict": true, "target": "ES2022", "lib": ["ES2022"], ` +
			`"moduleDetection": "force", "types": ["node"] }, "include": ["source/**/*.ts"] }`,
		"source/Prelude.d.ts": "declare namespace Shared {\n    interface Settings {\n        name: string;\n    }\n}\n",
		"node_modules/@types/node/index.d.ts": "declare namespace NodeJS {\n" +
			"    interface Process {\n        cwd(): string;\n    }\n}\n\ndeclare var process: NodeJS.Process;\n",
	}
}

// TestConsistencyRequireTypeSuffixLeavesAnInterfaceMergingWithALibraryAlone pins the rule's one
// exemption, in both directions.
//
// An interface merging with an installed package's, or with lib's, has the library's name, which no
// suffix of ours can change without ending the merge, so it is silent. A module's own interface of
// the package's name merges with nothing, and an interface merging with one the program's own
// declaration file declares is ours on both sides, so both still report.
func TestConsistencyRequireTypeSuffixLeavesAnInterfaceMergingWithALibraryAlone(test *testing.T) {
	test.Parallel()

	cases := []struct {
		name       string
		sourceText string
		wantIds    []string
	}{
		{
			"declare global merging with an installed package's NodeJS.Process",
			"export {};\n\ndeclare global {\n    namespace NodeJS {\n        interface Process {\n" +
				"            extra: string;\n        }\n    }\n}\n",
			nil,
		},
		{
			"declare global merging with lib's JSON",
			"export {};\n\ndeclare global {\n    interface JSON {\n        extra: string;\n    }\n}\n",
			nil,
		},
		{
			"a module's own interface of the package's name",
			"export interface Process {\n    extra: string;\n}\n",
			[]string{"noInterfaceSuffix"},
		},
		{
			"declare global merging with the program's own declaration file",
			"export {};\n\ndeclare global {\n    namespace Shared {\n        interface Settings {\n" +
				"            extra: string;\n        }\n    }\n}\n",
			[]string{"noInterfaceSuffix"},
		},
	}
	for _, testCase := range cases {
		test.Run(testCase.name, func(test *testing.T) {
			test.Parallel()
			result := rule_testing.RunTypedFiles(test, ConsistencyRequireTypeSuffix,
				suffixMergeFiles(testCase.sourceText), suffixMergeFile)
			if len(testCase.wantIds) == 0 {
				rule_testing.ExpectClean(test, result)
				return
			}
			rule_testing.ExpectFindings(test, result, testCase.wantIds...)
		})
	}
}

// suffixRestatedFiles is the program a restated-lib row runs in: its subject, written at fileName, under
// a lib that stops at ES2024, so `ReadonlySetLike`, which only the newer collection lib declares, merges
// with nothing. Module detection is TypeScript's own, so a file with no import or export is a script.
func suffixRestatedFiles(fileName string, sourceText string) map[string]string {
	return map[string]string{
		fileName: sourceText,
		"tsconfig.json": `{ "compilerOptions": { "strict": true, "target": "ES2022", "lib": ["ES2024"], ` +
			`"types": [] }, "include": ["source/**/*.ts"] }`,
	}
}

// restatedSetLikeMembers is the body of lib's `ReadonlySetLike<T>`, restated member for member.
const restatedSetLikeMembers = "    readonly size: number;\n    readonly has: (value: T) => boolean;\n" +
	"    readonly keys: () => Iterator<T>;\n"

// TestConsistencyRequireTypeSuffixLeavesARestatedLibInterfaceAlone pins the rule's exemption for a global
// interface restating one of TypeScript's own lib interfaces ahead of the lib that will declare it, in
// both directions.
//
// The name is TypeScript's, so a global restating lib's `ReadonlySetLike` is silent at a script's top
// level and inside `declare global`. A module's own interface of that name is no global, a global that
// adds a member lib's does not name says something of the program's, and a global no lib file names is
// the program's own, so each still reports.
func TestConsistencyRequireTypeSuffixLeavesARestatedLibInterfaceAlone(test *testing.T) {
	test.Parallel()

	cases := []struct {
		name       string
		fileName   string
		sourceText string
		wantIds    []string
	}{
		{
			"a script restating lib's ReadonlySetLike",
			"source/Prelude.d.ts",
			"interface ReadonlySetLike<T> {\n" + restatedSetLikeMembers + "}\n",
			nil,
		},
		{
			"declare global restating lib's ReadonlySetLike",
			"source/Globals.ts",
			"export {};\n\ndeclare global {\n    interface ReadonlySetLike<T> {\n" + restatedSetLikeMembers +
				"    }\n}\n",
			nil,
		},
		{
			"a module's own interface of lib's name",
			"source/Globals.ts",
			"export interface ReadonlySetLike<T> {\n" + restatedSetLikeMembers + "}\n",
			[]string{"noInterfaceSuffix"},
		},
		{
			"a global of lib's name with a member lib does not name",
			"source/Prelude.d.ts",
			"interface ReadonlySetLike<T> {\n" + restatedSetLikeMembers + "    readonly extra: number;\n}\n",
			[]string{"noInterfaceSuffix"},
		},
		{
			"a global no lib file names",
			"source/Prelude.d.ts",
			"interface Order {\n    readonly size: number;\n}\n",
			[]string{"noInterfaceSuffix"},
		},
	}
	for _, testCase := range cases {
		test.Run(testCase.name, func(test *testing.T) {
			test.Parallel()
			result := rule_testing.RunTypedFiles(test, ConsistencyRequireTypeSuffix,
				suffixRestatedFiles(testCase.fileName, testCase.sourceText), testCase.fileName)
			if len(testCase.wantIds) == 0 {
				rule_testing.ExpectClean(test, result)
				return
			}
			rule_testing.ExpectFindings(test, result, testCase.wantIds...)
		})
	}
}

// suffixAmbientFiles is the program an ambient-module row runs in: its subject, written at fileName, a
// module of the program's own, and an installed package. The package is reached only by the name a row
// augments, so the compiler finds it searching node_modules, and the tsconfig's `include` reaches only
// the source directory.
func suffixAmbientFiles(fileName string, sourceText string) map[string]string {
	return map[string]string{
		fileName: sourceText,
		"tsconfig.json": `{ "compilerOptions": { "strict": true, "target": "ES2022", "lib": ["ES2022"], ` +
			`"moduleDetection": "force", "types": [] }, "include": ["source/**/*.ts"] }`,
		"source/Store.ts":                      "export const storeName = 'store';\n",
		"node_modules/shop-runtime/index.d.ts": "export declare function serve(): void;\n",
	}
}

// TestConsistencyRequireTypeSuffixLeavesAModuleImplementedElsewhereAlone pins the rule's exemption for
// the exports of an ambient module the program declares and does not implement, in both directions.
//
// Programs import such a name from the module, so it is the module's API and keeps its spelling. A
// helper the module does not export is the declaration file's own, an ordinary module's export is the
// program's, and an ambient module that augments one of the program's own files is a second spelling of
// the program's module, so each still reports. A declaration without `export` in a module body with no
// export list is exported all the same, which is TypeScript's rule for ambient modules, so it is silent.
func TestConsistencyRequireTypeSuffixLeavesAModuleImplementedElsewhereAlone(test *testing.T) {
	test.Parallel()

	cases := []struct {
		name       string
		fileName   string
		sourceText string
		wantIds    []string
	}{
		{
			"an interface a runtime-provided module exports",
			"source/Shop.d.ts",
			"declare module 'shop/http' {\n    export interface HttpRequest {\n        readonly url: string;\n    }\n}\n",
			nil,
		},
		{
			"a type alias a runtime-provided module exports",
			"source/Shop.d.ts",
			"declare module 'shop/http' {\n    export type HttpMethod = 'Get' | 'Post';\n}\n",
			nil,
		},
		{
			"a declaration without export in a module body with no export list",
			"source/Shop.d.ts",
			"declare module 'shop/http' {\n    interface HttpField {\n        readonly name: string;\n    }\n" +
				"    export interface HttpRequest {\n        readonly fields: readonly HttpField[];\n    }\n}\n",
			nil,
		},
		{
			"an interface added to an installed package's module",
			"source/Augment.ts",
			"import 'shop-runtime';\n\ndeclare module 'shop-runtime' {\n    export interface Session {\n" +
				"        readonly id: string;\n    }\n}\n",
			nil,
		},
		{
			"a helper the module does not export",
			"source/Shop.d.ts",
			"declare module 'shop/http' {\n    interface HttpField {\n        readonly name: string;\n    }\n" +
				"    export interface HttpRequest {\n        readonly fields: readonly HttpField[];\n    }\n" +
				"    export {};\n}\n",
			[]string{"noInterfaceSuffix"},
		},
		{
			"an ordinary module's exported interface",
			"source/Shop.ts",
			"export interface HttpRequest {\n    readonly url: string;\n}\n",
			[]string{"noInterfaceSuffix"},
		},
		{
			"an interface added to the program's own module",
			"source/Augment.ts",
			"export {};\n\ndeclare module './Store' {\n    export interface Shelf {\n        readonly id: string;\n    }\n}\n",
			[]string{"noInterfaceSuffix"},
		},
		{
			"an interface with External after its role word a runtime-provided module exports",
			"source/Shop.d.ts",
			"declare module 'shop/http' {\n    export interface HttpRequestInterfaceExternal {\n" +
				"        readonly url: string;\n    }\n}\n",
			nil,
		},
		{
			"an ordinary module's interface with External after its role word",
			"source/Shop.ts",
			"export interface HttpRequestInterfaceExternal {\n    readonly url: string;\n}\n",
			[]string{"externalAfterRoleWord"},
		},
		{
			"a class a runtime-provided module exports",
			"source/Shop.d.ts",
			"declare module 'shop/http' {\n    export class HttpImplementation {\n        readonly url: string;\n    }\n}\n",
			nil,
		},
		{
			"an ordinary module's exported class",
			"source/Shop.ts",
			"export class HttpImplementation {\n    readonly url = '';\n}\n",
			[]string{"noImplementationSuffix"},
		},
	}
	for _, testCase := range cases {
		test.Run(testCase.name, func(test *testing.T) {
			test.Parallel()
			result := rule_testing.RunTypedFiles(test, ConsistencyRequireTypeSuffix,
				suffixAmbientFiles(testCase.fileName, testCase.sourceText), testCase.fileName)
			if len(testCase.wantIds) == 0 {
				rule_testing.ExpectClean(test, result)
				return
			}
			rule_testing.ExpectFindings(test, result, testCase.wantIds...)
		})
	}
}
