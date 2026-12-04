package nexus

import (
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
	}
	for _, testCase := range cases {
		test.Run(testCase.name, func(test *testing.T) {
			test.Parallel()
			result := rule_testing.Run(test, ConsistencyRequireTypeSuffix, suffixFile, testCase.sourceText)
			rule_testing.ExpectClean(test, result)
		})
	}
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
