package nexus

import (
	"strings"
	"testing"

	"github.com/system-inc/cohere/internal/typescript_language/rule_testing"
)

// A key a mapped type makes from its key type is that key type's literal, so a literal typed by a Record or another
// mapped type over an External alias holds the contract's keys (#9qsswva), as GraphQL's scalar names do in a table of
// each scalar's representation. The checker finds the mapped type and its key type: a written-out mapped type, a
// Record under `Readonly`, a union of External aliases and an External kind's alias each spare their keys, while a
// value under such a key is the project's and its own keys are judged. A key type of the project's own, `string`, a
// look-alike name, a union that mixes in a literal of the project's, `keyof` an interface of the project's, a key the
// key type doesn't hold, and keys an `as` clause respells are judged as before, while `keyof` an External interface or
// alias spares its member names. Each row names the text every finding covers, in order.
func TestConsistencyNoAbbreviatedIdentifierLeavesAnExternalMappedTypesKeysAlone(test *testing.T) {
	test.Parallel()
	cases := []struct {
		name, source string
		want         []string
	}{
		{
			"a readonly Record over an External alias, GraphQL's scalar names",
			"type GraphQlTypeNameExternalType = 'Int' | 'Float' | 'ID';\n" +
				"export const scalars: Readonly<Record<GraphQlTypeNameExternalType, string>> = " +
				"{ Int: 'number', Float: 'number', ID: 'string' };\n",
			nil,
		},
		{
			"control, a readonly Record over the project's own alias of GraphQL's scalar names",
			"type GraphQlTypeName = 'Int' | 'Float' | 'ID';\n" +
				"export const scalars: Readonly<Record<GraphQlTypeName, string>> = " +
				"{ Int: 'number', Float: 'number', ID: 'string' };\n",
			[]string{"Int"},
		},
		{
			"a Record over an External alias",
			"type ConfigKeyExternalType = 'cfg' | 'msg';\n" +
				"export const table: Record<ConfigKeyExternalType, number> = { cfg: 1, 'msg': 2 };\n",
			nil,
		},
		{
			"a mapped type written out over an External alias",
			"type ConfigKeyExternalType = 'cfg' | 'msg';\n" +
				"export const table: { readonly [Key in ConfigKeyExternalType]?: number } = { cfg: 1, msg: 2 };\n",
			nil,
		},
		{
			"a Record over a union of two External aliases",
			"type ConfigKeyExternalType = 'cfg' | 'msg';\ntype RequestKeyExternalType = 'ctx' | 'req';\n" +
				"export const table: Record<ConfigKeyExternalType | RequestKeyExternalType, number> = " +
				"{ cfg: 1, msg: 2, ctx: 3, req: 4 };\n",
			nil,
		},
		{
			"a Record over an External kind's alias",
			"type ConfigKeyExternalKindType = 'cfg' | 'msg';\n" +
				"export const table: Record<ConfigKeyExternalKindType, number> = { cfg: 1, msg: 2 };\n",
			nil,
		},
		{
			"a value under an External key keeps its own keys judged",
			"type ConfigKeyExternalType = 'cfg' | 'msg';\n" +
				"export const table: Record<ConfigKeyExternalType, Readonly<Record<string, number>>> = " +
				"{ cfg: { ctx: 1 }, msg: { req: 2 } };\n",
			[]string{"ctx", "req"},
		},
		{
			"control, a Record over a plain key union",
			"type ConfigKey = 'cfg' | 'msg';\n" +
				"export const table: Record<ConfigKey, number> = { cfg: 1, 'msg': 2 };\n",
			[]string{"cfg", "'msg'"},
		},
		{
			"control, a Record over string",
			"export const table: Readonly<Record<string, number>> = { cfg: 1 };\n",
			[]string{"cfg"},
		},
		{
			"control, a key the External alias doesn't hold, which the checker refuses as excess",
			"type ConfigKeyExternalType = 'cfg' | 'msg';\n" +
				"export const table: Record<ConfigKeyExternalType, number> = { cfg: 1, msg: 2, ctx: 3 };\n",
			[]string{"ctx"},
		},
		{
			"control, a mapped type over an alias whose name holds External elsewhere",
			"type ExternalConfigKeyType = 'cfg' | 'msg';\n" +
				"export const table: { [Key in ExternalConfigKeyType]: number } = { cfg: 1, msg: 2 };\n",
			[]string{"cfg", "msg"},
		},
		{
			"control, a union that mixes a literal of the project's into an External alias",
			"type ConfigKeyExternalType = 'cfg' | 'msg';\n" +
				"export const table: Record<ConfigKeyExternalType | 'ctx', number> = { cfg: 1, msg: 2, ctx: 3 };\n",
			[]string{"cfg", "msg", "ctx"},
		},
		{
			"a Record over the keys of an External interface",
			"interface ConfigExternalInterface { readonly cfg: number; readonly msg: number }\n" +
				"export const table: Record<keyof ConfigExternalInterface, number> = { cfg: 1, msg: 2 };\n",
			nil,
		},
		{
			"a Record over the keys of an External alias of a type literal",
			"type ConfigExternalType = { readonly cfg: number; readonly msg: number };\n" +
				"export const table: Record<keyof ConfigExternalType, number> = { cfg: 1, msg: 2 };\n",
			nil,
		},
		{
			"control, a Record over the keys of the project's own interface, judged at its members",
			"interface ConfigInterface { readonly cfg: number; readonly msg: number }\n" +
				"export const table: Record<keyof ConfigInterface, number> = { cfg: 1, msg: 2 };\n",
			[]string{"cfg", "msg", "cfg", "msg"},
		},
		{
			"control, a Record over the keys of the project's own alias of a type literal, judged at its members",
			"type ConfigType = { readonly cfg: number; readonly msg: number };\n" +
				"export const table: Record<keyof ConfigType, number> = { cfg: 1, msg: 2 };\n",
			[]string{"cfg", "msg", "cfg", "msg"},
		},
		{
			"control, a Record over the keys of a class, which no name makes External",
			"class ConfigExternalInterface { readonly cfg = 1; readonly msg = 2 }\n" +
				"export const table: Record<keyof ConfigExternalInterface, number> = { cfg: 1, msg: 2 };\n",
			[]string{"cfg", "msg", "cfg", "msg"},
		},
		{
			"control, a Record over the keys of an interface whose name holds External elsewhere",
			"interface ExternalConfigShape { readonly cfg: number; readonly msg: number }\n" +
				"export const table: Record<keyof ExternalConfigShape, number> = { cfg: 1, msg: 2 };\n",
			[]string{"cfg", "msg", "cfg", "msg"},
		},
		{
			"control, keys an `as` clause respells from an External alias",
			"type ConfigKeyExternalType = 'cfg' | 'msg';\n" +
				"export const table: { [Key in ConfigKeyExternalType as `${Key}Value`]: number } = " +
				"{ cfgValue: 1, msgValue: 2 };\n",
			[]string{"cfgValue", "msgValue"},
		},
		{
			"control, keys a generic mapped type's `as` clause respells, given an External alias",
			"type ConfigKeyExternalType = 'cfg' | 'msg';\n" +
				"type ValueTable<Key extends string> = { [Name in Key as `${Name}Value`]: number };\n" +
				"export const table: ValueTable<ConfigKeyExternalType> = { cfgValue: 1, msgValue: 2 };\n",
			[]string{"cfgValue", "msgValue"},
		},
	}
	for _, testCase := range cases {
		test.Run(testCase.name, func(test *testing.T) {
			test.Parallel()
			result := rule_testing.RunTypedFiles(
				test,
				ConsistencyNoAbbreviatedIdentifier,
				abbreviatedExternalContractFiles(testCase.source),
				"subject.ts",
			)
			covered := []string{}
			for _, diagnostic := range result.Diagnostics {
				covered = append(covered, result.SourceFile.Text()[diagnostic.Range.Pos():diagnostic.Range.End()])
			}
			if strings.Join(covered, ",") != strings.Join(testCase.want, ",") {
				test.Fatalf("expected findings at %v, got %v", testCase.want, covered)
			}
		})
	}
}
