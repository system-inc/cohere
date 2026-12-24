package nexus

import (
	"maps"
	"slices"
	"strings"
	"testing"

	"github.com/system-inc/cohere/internal/typescript_language/rule_testing"
)

// Where the fixture keeps raw JSON's home, and the files around it: one `Json` loads, one that one loads in turn, and
// one of nexus's that nothing loads.
const (
	nativeJsonFile        = "libraries/nexus/source/serialization/NativeJson.ts"
	nativeJsonLoadedFile  = "libraries/nexus/source/serialization/json/CanonicalJson.ts"
	nativeJsonDeeperFile  = "libraries/nexus/source/serialization/json/order/KeyOrder.ts"
	nativeJsonEarlyFile   = "libraries/nexus/source/system/runtime/NativeRuntime.ts"
	nativeJsonProductFile = "source/orders/Orders.ts"
)

// nativeJsonTsconfig is a project that reaches nexus by its alias, one of its files by an exact key, and every other
// name by a key as wide as `*`, which a package's name matches too.
const nativeJsonTsconfig = `{
	"compilerOptions": {
		"strict": true,
		"target": "ES2022",
		"lib": ["ES2022"],
		"module": "ESNext",
		"moduleResolution": "bundler",
		"moduleDetection": "force",
		"allowImportingTsExtensions": true,
		"resolveJsonModule": true,
		"noEmit": true,
		"types": [],
		"paths": {
			"@nexus/*": ["./libraries/nexus/*"],
			"clock": ["./libraries/nexus/source/time/Clock.ts"],
			"*": ["./ambient/*"]
		}
	},
	"include": ["**/*.ts"],
	"exclude": ["node_modules/**"]
}`

// nativeJsonFiles is a program whose nexus has raw JSON's home, with more files over its own.
func nativeJsonFiles(more map[string]string) map[string]string {
	files := map[string]string{
		"tsconfig.json": nativeJsonTsconfig,
		nativeJsonFile: "export const NativeJson = {\n" +
			"    parse: (text: string): unknown => JSON.parse(text),\n    stringify: JSON.stringify,\n};\n",
		rawJsonModuleFile: "import { canonical } from './json/CanonicalJson';\n" +
			"import { NativeJson } from './NativeJson';\n" +
			"export const Json = {\n" +
			"    serialize: (value: unknown): string => NativeJson.stringify(canonical(value)),\n" +
			"    deserialize: (text: string): unknown => NativeJson.parse(text),\n" +
			"    deserializeOrThrow: (text: string): unknown => NativeJson.parse(text),\n};\n",
		nativeJsonLoadedFile: "import { ordered } from './order/KeyOrder';\n" +
			"export const canonical = (value: unknown): unknown => ordered(value);\n",
		nativeJsonDeeperFile:                      "export const ordered = (value: unknown): unknown => value;\n",
		"libraries/nexus/source/time/Clock.ts":    "export const Clock = 1;\nexport type ClockType = number;\n",
		"libraries/nexus/source/time/index.ts":    "export const time = 1;\n",
		"libraries/nexus/source/time/zones.json":  "{ \"utc\": 0 }\n",
		"node_modules/packaged/package.json":      `{ "name": "packaged", "version": "1.0.0", "types": "index.d.ts" }`,
		"node_modules/packaged/index.d.ts":        "export declare const packaged: number;\n",
		"source/serialization/NativeJson.ts":      "export const NativeJson = 1;\n",
		"libraries/nexus/source/system/Loader.ts": "export const Loader = 1;\n",
	}
	maps.Copy(files, more)
	return files
}

// nativeJsonCase is one file judged in such a program, more files beside it, and each finding expected, in order.
type nativeJsonCase struct {
	name     string
	subject  string
	source   string
	more     map[string]string
	findings []rawJsonFinding
}

// The ways a file imports the home, by its alias and by a path from nativeJsonEarlyFile.
const (
	nativeJsonByAlias = "import { NativeJson } from '@nexus/source/serialization/NativeJson';\n" +
		"export const read = NativeJson.parse;\n"
	nativeJsonByPath = "import { NativeJson } from '../../serialization/NativeJson';\n" +
		"export const read = NativeJson.parse;\n"
)

// nativeJsonFindingOn is the one finding on an import of the home, over its specifier.
func nativeJsonFindingOn(specifier string) []rawJsonFinding {
	return []rawJsonFinding{{span: "'" + specifier + "'", id: "nativeJsonImport"}}
}

// nativeJsonAllowedCases are the files that may import the home, and the ones that import nothing of it: none has a
// finding.
func nativeJsonAllowedCases() []nativeJsonCase {
	early := func(name string, before string) nativeJsonCase {
		return nativeJsonCase{name: "an early file with " + name, subject: nativeJsonEarlyFile,
			source: before + nativeJsonByPath}
	}
	at := func(name string, subject string, specifier string) nativeJsonCase {
		return nativeJsonCase{name: name, subject: subject,
			source: strings.Replace(nativeJsonByPath, "../../serialization/NativeJson", specifier, 1)}
	}
	// A key as wide as `*` that maps the project's root, where every relative path also sits.
	atRoot := map[string]string{
		"tsconfig.json":                  strings.Replace(nativeJsonTsconfig, "./ambient/*", "./*", 1),
		"node_modules/node/package.json": `{ "name": "node", "version": "1.0.0", "types": "index.d.ts" }`,
		"node_modules/node/index.d.ts":   "export declare const node: number;\n",
	}
	return []nativeJsonCase{
		{name: "the home, which calls JSON", subject: nativeJsonFile,
			source: "export const NativeJson = { parse: JSON.parse, stringify: JSON.stringify };\n"},
		{name: "Json, by its path", subject: rawJsonModuleFile,
			source: "import { NativeJson } from './NativeJson';\nexport const Json = NativeJson;\n"},
		{name: "Json, by the alias", subject: rawJsonModuleFile, source: nativeJsonByAlias},
		{name: "a file Json loads, by its path", subject: nativeJsonLoadedFile,
			source: "import { NativeJson } from '../NativeJson';\nexport const canonical = NativeJson.parse;\n"},
		{name: "a file Json loads, by the alias", subject: nativeJsonLoadedFile, source: nativeJsonByAlias},
		{name: "a file Json loads, beside another alias", subject: nativeJsonLoadedFile,
			source: "import { Clock } from '@nexus/source/time/Clock';\nexport const at = Clock;\n" +
				"export { NativeJson } from '../NativeJson';\n"},
		{name: "a file Json loads through another", subject: nativeJsonDeeperFile, source: nativeJsonByAlias},
		at("a path in the home's own folder", "libraries/nexus/source/serialization/Early.ts", "./NativeJson"),
		at("a path of one level", "libraries/nexus/source/system/Early.ts", "../serialization/NativeJson"),
		at("a path of two levels", nativeJsonEarlyFile, "../../serialization/NativeJson"),
		at("a path of four levels", "libraries/nexus/source/a/b/c/d/Early.ts", "../../../../serialization/NativeJson"),
		at("a path with its extension", nativeJsonEarlyFile, "../../serialization/NativeJson.ts"),
		early("a type import through an alias", "import type { ClockType } from '@nexus/source/time/Clock';\n"+
			"export type At = ClockType;\n"),
		early("a type re-export through an alias", "export type { ClockType } from '@nexus/source/time/Clock';\n"),
		early("an import() through an alias", "export const later = () => import('@nexus/source/time/Clock');\n"),
		early("a value import by a path", "import { Loader } from '../Loader';\nexport const loader = Loader;\n"),
		early("a package a wide key matches", "import { packaged } from 'packaged';\nexport const used = packaged;\n"),
		{name: "a file at the root, where a wide key maps the root", subject: "Early.ts", more: atRoot,
			source: "import { Clock } from './libraries/nexus/source/time/Clock';\nexport const at = Clock;\n" +
				"export { NativeJson } from './libraries/nexus/source/serialization/NativeJson';\n"},
		{name: "a package whose name begins its folder's, where a wide key maps the root", subject: nativeJsonEarlyFile,
			more: atRoot, source: "import { node } from 'node';\nexport const used = node;\n" + nativeJsonByPath},
		{name: "a file in a circle with Json", subject: nativeJsonDeeperFile,
			source: "import { Json } from '../../Json';\nexport const ordered = Json.deserialize;\n" +
				"export { NativeJson } from '@nexus/source/serialization/NativeJson';\n"},
		{name: "an early file's import() of the home by a path", subject: nativeJsonEarlyFile,
			source: "export const later = () => import('../../serialization/NativeJson');\n"},
		{name: "a type import of the home", subject: nativeJsonProductFile,
			source: "import type { NativeJson } from '@nexus/source/serialization/NativeJson';\n" +
				"import { Clock } from '@nexus/source/time/Clock';\n" +
				"export type Native = typeof NativeJson;\nexport const at = Clock;\n"},
		{name: "a project's own file of the home's name", subject: nativeJsonProductFile,
			source: "import { NativeJson } from '../serialization/NativeJson';\n" +
				"import { Clock } from '@nexus/source/time/Clock';\nexport const both = [NativeJson, Clock];\n"},
		{name: "a file with no import of the home", subject: nativeJsonProductFile,
			source: "import { Json } from '@nexus/source/serialization/Json';\n" +
				"export const read = Json.deserialize;\n"},
	}
}

// nativeJsonReportedCases are the imports of the home in a file that could import `Json`, and the raw calls in each
// kind of file once there is a home.
func nativeJsonReportedCases() []nativeJsonCase {
	deep := nativeJsonFindingOn("../../serialization/NativeJson")
	byAlias := nativeJsonFindingOn("@nexus/source/serialization/NativeJson")
	beside := func(name string, before string) nativeJsonCase {
		return nativeJsonCase{name: "a path beside " + name, subject: nativeJsonEarlyFile,
			source: before + nativeJsonByPath, findings: deep}
	}
	both := "export const both = (value: unknown): unknown => JSON.parse(JSON.stringify(value));\n"
	underJson := []rawJsonFinding{{"JSON.parse", "jsonParseUnderJson"}, {"JSON.stringify", "jsonStringifyUnderJson"}}
	raw := []rawJsonFinding{{"JSON.parse", "jsonParse"}, {"JSON.stringify", "jsonStringify"}}
	loadingCanonical := func(statement string) map[string]string {
		return map[string]string{rawJsonModuleFile: statement + "export const Json = 1;\n"}
	}
	return []nativeJsonCase{
		{name: "the alias in a file of the product", subject: nativeJsonProductFile, source: nativeJsonByAlias,
			findings: byAlias},
		{name: "the alias in a file of nexus's", subject: nativeJsonEarlyFile, source: nativeJsonByAlias,
			findings: byAlias},
		beside("an import through an alias",
			"import { Clock } from '@nexus/source/time/Clock';\nexport const at = Clock;\n"),
		beside("an alias written with its extension",
			"import { Clock } from '@nexus/source/time/Clock.ts';\nexport const at = Clock;\n"),
		beside("an alias written as the file it compiles to",
			"import { Clock } from '@nexus/source/time/Clock.js';\nexport const at = Clock;\n"),
		beside("an alias of a folder", "import { time } from '@nexus/source/time';\nexport const at = time;\n"),
		beside("an alias of a JSON file",
			"import zones from '@nexus/source/time/zones.json';\nexport const at = zones;\n"),
		beside("an alias of one file", "import { Clock } from 'clock';\nexport const at = Clock;\n"),
		beside("an import of names all written type",
			"import { type ClockType } from '@nexus/source/time/Clock';\nexport type At = ClockType;\n"),
		beside("an import of a type without the word type",
			"import { ClockType } from '@nexus/source/time/Clock';\nexport type At = ClockType;\n"),
		beside("a bare import", "import '@nexus/source/time/Clock';\n"),
		beside("a named re-export", "export { Clock } from '@nexus/source/time/Clock';\n"),
		beside("a whole re-export", "export * from '@nexus/source/time/Clock';\n"),
		{name: "an alias imported after the home", subject: nativeJsonEarlyFile,
			source: nativeJsonByPath +
				"import { Clock } from '@nexus/source/time/Clock';\nexport const at = Clock;\n",
			findings: deep},
		{name: "a re-export of the home beside an alias", subject: nativeJsonEarlyFile,
			source: "import '@nexus/source/time/Clock';\n" +
				"export { NativeJson } from '../../serialization/NativeJson';\n",
			findings: deep},
		{name: "an import() of the home beside an alias", subject: nativeJsonEarlyFile,
			source: "import '@nexus/source/time/Clock';\n" +
				"export const later = () => import('../../serialization/NativeJson');\n",
			findings: deep},
		{name: "an import() of the home by its alias, in a file with no other", subject: nativeJsonEarlyFile,
			source:   "export const later = () => import('@nexus/source/serialization/NativeJson');\n",
			findings: byAlias},
		{name: "a file Json names for its types alone", subject: nativeJsonLoadedFile, source: nativeJsonByAlias,
			more: loadingCanonical("import type { read } from './json/CanonicalJson';\n" +
				"export type Read = typeof read;\n"),
			findings: byAlias},
		{name: "a file Json loads later", subject: nativeJsonLoadedFile, source: nativeJsonByAlias,
			more:     loadingCanonical("export const later = () => import('./json/CanonicalJson');\n"),
			findings: byAlias},
		{name: "a raw call in Json", subject: rawJsonModuleFile, source: both, findings: underJson},
		{name: "a raw call in a file Json loads", subject: nativeJsonLoadedFile, source: both, findings: underJson},
		{name: "a raw call in a file with no alias", subject: nativeJsonEarlyFile, source: both, findings: raw},
		{name: "a raw call beside an alias", subject: nativeJsonProductFile,
			source: "import '@nexus/source/time/Clock';\n" + both, findings: raw},
		{name: "an import of the home and a raw call", subject: nativeJsonProductFile,
			source: nativeJsonByAlias + both, findings: append(slices.Clone(byAlias), raw...)},
	}
}

// expectNativeJsonCase judges one case and requires exactly its findings, each over its span, with no fix.
func expectNativeJsonCase(test *testing.T, nativeCase nativeJsonCase) {
	test.Helper()
	files := nativeJsonFiles(nativeCase.more)
	files[nativeCase.subject] = nativeCase.source
	result := rule_testing.RunTypedFiles(test, CorrectnessNoRawJson, files, nativeCase.subject)
	ids := make([]string, len(nativeCase.findings))
	for index, finding := range nativeCase.findings {
		ids[index] = finding.id
	}
	rule_testing.ExpectFindings(test, result, ids...)
	for index, diagnostic := range result.Diagnostics {
		span := nativeCase.source[diagnostic.Range.Pos():diagnostic.Range.End()]
		if span != nativeCase.findings[index].span {
			test.Fatalf("finding %d spans %q, want %q", index, span, nativeCase.findings[index].span)
		}
		if len(diagnostic.Fixes) != 0 || len(diagnostic.Suggestions) != 0 {
			test.Fatalf("finding %d carries a fix or a suggestion", index)
		}
	}
}

// TestCorrectnessNoRawJsonLetsAFileThatCannotImportJsonUseTheHome: a file `Json` loads imports the home either way, a
// file that loads nothing through an alias imports it by a path, and an import that loads nothing of it is no import.
func TestCorrectnessNoRawJsonLetsAFileThatCannotImportJsonUseTheHome(test *testing.T) {
	test.Parallel()
	for _, nativeCase := range nativeJsonAllowedCases() {
		test.Run(nativeCase.name, func(test *testing.T) {
			test.Parallel()
			expectNativeJsonCase(test, nativeCase)
		})
	}
}

// TestCorrectnessNoRawJsonKeepsTheHomeToFilesThatNeedIt: every other import of the home is reported, and with a home
// `Json` and the files it loads are judged for their raw calls like any other.
func TestCorrectnessNoRawJsonKeepsTheHomeToFilesThatNeedIt(test *testing.T) {
	test.Parallel()
	for _, nativeCase := range nativeJsonReportedCases() {
		test.Run(nativeCase.name, func(test *testing.T) {
			test.Parallel()
			expectNativeJsonCase(test, nativeCase)
		})
	}
}

// TestCorrectnessNoRawJsonWithoutTheHome: where nexus has no home, `Json` stays the one place for a raw call, and an
// import of what isn't there is the compiler's to report. Where nexus has the home and no `Json`, no file is judged.
func TestCorrectnessNoRawJsonWithoutTheHome(test *testing.T) {
	test.Parallel()
	both := "export const both = (value: unknown): unknown => JSON.parse(JSON.stringify(value));\n"
	for _, programCase := range []struct {
		name    string
		missing string
		subject string
		source  string
		want    []string
	}{
		{"a raw call in Json", nativeJsonFile, rawJsonModuleFile, both, nil},
		{"a raw call in a file Json loads", nativeJsonFile, nativeJsonLoadedFile, both,
			[]string{"jsonParse", "jsonStringify"}},
		{"an import of the home", nativeJsonFile, nativeJsonProductFile, nativeJsonByAlias, nil},
		{"the home alone: an import of it", rawJsonModuleFile, nativeJsonProductFile, nativeJsonByAlias, nil},
		{"the home alone: a raw call", rawJsonModuleFile, nativeJsonProductFile, both, nil},
	} {
		test.Run(programCase.name, func(test *testing.T) {
			test.Parallel()
			files := nativeJsonFiles(map[string]string{programCase.subject: programCase.source})
			delete(files, programCase.missing)
			result := rule_testing.RunTypedFiles(test, CorrectnessNoRawJson, files, programCase.subject)
			rule_testing.ExpectFindings(test, result, programCase.want...)
		})
	}
}

// The messages a program with a home adds, whole, as a reader sees them.
const (
	nativeJsonImportOpening = "`NativeJson` is for the few files that can't import `Json`: those `Json` itself " +
		"loads, and those Node loads before the loader that resolves aliases. This file imports through an alias, " +
		"so it can import `Json`. "
	nativeJsonImportMessage = nativeJsonImportOpening + "Read JSON text with `Json.deserializeOrThrow` or " +
		"`Json.deserialize` and write it with `Json.serialize`, from '@nexus/source/serialization/Json'."
	nativeJsonImportModuleMessage = nativeJsonImportOpening +
		"Read and write JSON text through '@nexus/source/serialization/Json'."
	nativeJsonParseUnderMessage = "`JSON.parse` is called in '@nexus/source/serialization/Json' or a file it " +
		"loads, which can't import `Json`. Call `NativeJson.parse(text)` from " +
		"'@nexus/source/serialization/NativeJson' instead, the one place this program calls the platform's `JSON`. " +
		"There is no fix, since it returns `unknown` where `JSON.parse` returns `any`."
	nativeJsonStringifyUnderMessage = "`JSON.stringify` is called in '@nexus/source/serialization/Json' or a file " +
		"it loads, which can't import `Json`. Call `NativeJson.stringify(value)` from " +
		"'@nexus/source/serialization/NativeJson' instead, the one place this program calls the platform's `JSON`."
	nativeJsonEarlyOpening = " If Node loads this file before the loader that resolves aliases, it can't import " +
		"`Json`: "
	nativeJsonParseEarly = nativeJsonEarlyOpening + "call `NativeJson.parse(text)`, importing " +
		"'@nexus/source/serialization/NativeJson' by its relative path."
	nativeJsonStringifyEarly = nativeJsonEarlyOpening + "call `NativeJson.stringify(value)`, importing " +
		"'@nexus/source/serialization/NativeJson' by its relative path."
)

// TestCorrectnessNoRawJsonSaysWhereEachFileGoes: each file is sent to the one it can use, by the calls it has.
func TestCorrectnessNoRawJsonSaysWhereEachFileGoes(test *testing.T) {
	test.Parallel()
	both := "export const both = (value: unknown): unknown => JSON.parse(JSON.stringify(value));\n"
	for _, messageCase := range []struct {
		name    string
		subject string
		source  string
		json    string
		want    []string
	}{
		{"an import of the home", nativeJsonProductFile, nativeJsonByAlias, "", []string{nativeJsonImportMessage}},
		{"an import of the home, where Json has no calls the rule knows", nativeJsonProductFile, nativeJsonByAlias,
			"export const Json = 1;\n", []string{nativeJsonImportModuleMessage}},
		{"a raw call in a file Json loads", nativeJsonLoadedFile, both, "",
			[]string{nativeJsonParseUnderMessage, nativeJsonStringifyUnderMessage}},
		{"a raw call in a file with no alias", nativeJsonEarlyFile, both, "",
			[]string{rawJsonParseSerializeMessage + nativeJsonParseEarly,
				rawJsonStringifySerializeMessage + nativeJsonStringifyEarly}},
		{"a raw call in a file with no alias, where Json has no calls the rule knows", nativeJsonEarlyFile, both,
			"export const Json = 1;\n", []string{rawJsonParseModuleMessage + nativeJsonParseEarly,
				rawJsonStringifyModuleMessage + nativeJsonStringifyEarly}},
		{"a raw call beside an alias", nativeJsonProductFile, "import '@nexus/source/time/Clock';\n" + both, "",
			[]string{rawJsonParseSerializeMessage, rawJsonStringifySerializeMessage}},
	} {
		test.Run(messageCase.name, func(test *testing.T) {
			test.Parallel()
			files := nativeJsonFiles(map[string]string{messageCase.subject: messageCase.source})
			if messageCase.json != "" {
				files[rawJsonModuleFile] = messageCase.json
			}
			result := rule_testing.RunTypedFiles(test, CorrectnessNoRawJson, files, messageCase.subject)
			if got := descriptions(result); !slices.Equal(got, messageCase.want) {
				test.Fatalf("the findings read:\n%s\nwant:\n%s", strings.Join(got, "\n"),
					strings.Join(messageCase.want, "\n"))
			}
		})
	}
}
