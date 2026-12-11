package nexus

import (
	"strings"
	"testing"

	"github.com/system-inc/cohere/internal/typescript_language/rule_testing"
)

// jsonDecodeSubject is the file each case judges, a module of the product.
const jsonDecodeSubject = "source/orders/Orders.ts"

// jsonDecodeModuleFile is where the fixture's `paths` map `@nexus/source/serialization/Json`, and
// jsonParseModuleFile where they map the older `@nexus/source/structured-text/json/Json`.
const (
	jsonDecodeModuleFile = "libraries/nexus/source/serialization/Json.ts"
	jsonParseModuleFile  = "libraries/nexus/source/structured-text/json/Json.ts"
)

// jsonDecodeTsconfig is a project that reaches nexus by its alias, as every Structure project does.
const jsonDecodeTsconfig = `{
	"compilerOptions": {
		"strict": true,
		"target": "ES2022",
		"lib": ["ES2022"],
		"moduleDetection": "force",
		"types": [],
		"paths": { "@nexus/*": ["./libraries/nexus/*"] }
	},
	"include": ["**/*.ts"]
}`

// jsonDecodeModuleFixture stands in for nexus's Json module: both calls the message names, each parsing through
// `JSON.parse` as the real module does.
const jsonDecodeModuleFixture = `
export type JsonDecodeOutcomeType =
    { outcome: 'Decoded'; value: unknown } | { outcome: 'Invalid'; message: string };
export function decodeJson(text: string, context = 'JSON text'): JsonDecodeOutcomeType {
    try {
        const value: unknown = JSON.parse(text);
        return { outcome: 'Decoded', value };
    }
    catch {
        return { outcome: 'Invalid', message: context };
    }
}
export function decodeJsonOrThrow(text: string, context = 'JSON text'): unknown {
    const result = decodeJson(text, context);
    if(result.outcome === 'Invalid') throw new Error(result.message);
    return result.value;
}
`

// jsonParseModuleFixture stands in for an older nexus's JSON module, whose calls are named for parsing.
const jsonParseModuleFixture = `
export type JsonParseOutcomeType =
    { outcome: 'Parsed'; value: unknown } | { outcome: 'Invalid'; message: string };
export function parseJson(text: string, context: string): JsonParseOutcomeType {
    try {
        const value: unknown = JSON.parse(text);
        return { outcome: 'Parsed', value };
    }
    catch {
        return { outcome: 'Invalid', message: context };
    }
}
export function parseJsonOrThrow(text: string, context: string): unknown {
    const result = parseJson(text, context);
    if(result.outcome === 'Invalid') throw new Error(result.message);
    return result.value;
}
`

// jsonDecodeWorld is a module of the product that exports a value named as the global is.
const jsonDecodeWorld = `
export const JSON = { parse: (text: string): string => text };
`

// jsonDecodeFiles is the fixture's program with source as the subject at subject.
func jsonDecodeFiles(subject string, source string) map[string]string {
	return map[string]string{
		"tsconfig.json":         jsonDecodeTsconfig,
		jsonDecodeModuleFile:    jsonDecodeModuleFixture,
		"source/world/World.ts": jsonDecodeWorld,
		subject:                 source,
	}
}

// jsonDecodeMessage is the rule's whole message, as a reader sees it, in a program whose nexus has the serialization
// module, and jsonParseMessage in one whose nexus has the older structured-text module.
const (
	jsonDecodeMessage = "`JSON.parse` returns `any`, and that `any` flows unchecked into every read downstream, " +
		"which is where most no-unsafe findings come from. Read the text through " +
		"'@nexus/source/serialization/Json' instead: `decodeJsonOrThrow(text, context, isValue)` with a guard from " +
		"'@nexus/source/validation/Guard' when the code reads fields, or `decodeJson(text, context)` and handle its " +
		"'Invalid' outcome where bad input already falls back. Name the source in `context`. For a deep clone, use " +
		"`structuredClone`. There is no fix, since each answers a checked or `unknown` value where `JSON.parse` " +
		"answers `any`."
	jsonParseMessage = "`JSON.parse` returns `any`, and that `any` flows unchecked into every read downstream, " +
		"which is where most no-unsafe findings come from. Read the text through " +
		"'@nexus/source/structured-text/json/Json' instead: `parseJsonOrThrow(text, context, isValue)` with a guard " +
		"from '@nexus/source/validation/Guard' when the code reads fields, or `parseJson(text, context)` and handle " +
		"its 'Invalid' outcome where bad input already falls back. Name the source in `context`. For a deep clone, " +
		"use `structuredClone`. There is no fix, since each answers a checked or `unknown` value where `JSON.parse` " +
		"answers `any`."
)

// jsonDecodeReportedCase is one use of `JSON.parse` the rule reports, in a file at subject, and the text of each span
// it reports, in order.
type jsonDecodeReportedCase struct {
	name     string
	subject  string
	source   string
	reported []string
}

// jsonDecodeReportedCases are each form of a use of `JSON.parse`, and each kind of file the rule judges: a module of
// the product, a test, and nexus's own source outside the module, its adapters and environments among them.
func jsonDecodeReportedCases() []jsonDecodeReportedCase {
	call := "export function read(text: string): unknown {\n    return JSON.parse(text);\n}\n"
	return []jsonDecodeReportedCase{
		{"a call", jsonDecodeSubject, call, []string{"JSON.parse"}},
		{"an optional read", jsonDecodeSubject,
			"export function read(text: string): unknown {\n    return JSON?.parse(text);\n}\n",
			[]string{"JSON?.parse"}},
		{"through globalThis", jsonDecodeSubject,
			"export function read(text: string): unknown {\n    return globalThis.JSON.parse(text);\n}\n",
			[]string{"globalThis.JSON.parse"}},
		{"through parentheses", jsonDecodeSubject,
			"export function read(text: string): unknown {\n    return (JSON).parse(text);\n}\n",
			[]string{"(JSON).parse"}},
		{"read and handed on, not called", jsonDecodeSubject,
			"export const reader: (text: string) => unknown = JSON.parse;\n", []string{"JSON.parse"}},
		{"a key written as a string", jsonDecodeSubject,
			"export function read(text: string): unknown {\n    return JSON['parse'](text);\n}\n",
			[]string{"JSON['parse']"}},
		{"a declared pattern", jsonDecodeSubject,
			"const { parse } = JSON;\nexport const reader: (text: string) => unknown = parse;\n",
			[]string{"parse"}},
		{"a declared pattern that renames", jsonDecodeSubject,
			"const { stringify, parse: decode } = JSON;\n" +
				"export const reader: (text: string) => unknown = decode;\nexport const writer = stringify;\n",
			[]string{"parse: decode"}},
		{"a declared pattern with a computed string key", jsonDecodeSubject,
			"const { ['parse']: decode } = JSON;\nexport const reader: (text: string) => unknown = decode;\n",
			[]string{"['parse']: decode"}},
		{"a parameter's default pattern", jsonDecodeSubject,
			"export function read(text: string, { parse } = JSON): unknown {\n    return parse(text);\n}\n",
			[]string{"parse"}},
		{"an assigned pattern", jsonDecodeSubject,
			"let parse: (text: string) => unknown = String;\n({ parse } = JSON);\nexport const reader = parse;\n",
			[]string{"parse"}},
		{"an assigned pattern that renames", jsonDecodeSubject,
			"let decode: (text: string) => unknown = String;\n({ parse: decode } = JSON);\n" +
				"export const reader = decode;\n",
			[]string{"parse: decode"}},
		{"a test", "source/orders/Orders.test.ts", call, []string{"JSON.parse"}},
		{"nexus's own source beside the module", "libraries/nexus/source/serialization/StrictJson.ts", call,
			[]string{"JSON.parse"}},
		{"an adapter in nexus", "libraries/nexus/source/file-system/FileSystemNativeAdapter.ts", call,
			[]string{"JSON.parse"}},
		{"a file in nexus's environment folder", "libraries/nexus/source/environment/BuildEnvironment.ts", call,
			[]string{"JSON.parse"}},
	}
}

// TestCorrectnessRequireJsonDecodeReportsEachUse is the positive baseline: every use of `parse` off the global `JSON`
// is reported over its span, with no fix, in every file but the module's own.
func TestCorrectnessRequireJsonDecodeReportsEachUse(test *testing.T) {
	test.Parallel()
	for _, reportedCase := range jsonDecodeReportedCases() {
		test.Run(reportedCase.name, func(test *testing.T) {
			test.Parallel()
			files := jsonDecodeFiles(reportedCase.subject, reportedCase.source)
			result := rule_testing.RunTypedFiles(test, CorrectnessRequireJsonDecode, files, reportedCase.subject)
			wantIds := make([]string, len(reportedCase.reported))
			for index := range wantIds {
				wantIds[index] = "jsonParse"
			}
			rule_testing.ExpectFindings(test, result, wantIds...)
			for index, diagnostic := range result.Diagnostics {
				reported := reportedCase.source[diagnostic.Range.Pos():diagnostic.Range.End()]
				if reported != reportedCase.reported[index] {
					test.Fatalf("finding %d spans %q, want %q", index, reported, reportedCase.reported[index])
				}
				if len(diagnostic.Fixes) != 0 || len(diagnostic.Suggestions) != 0 {
					test.Fatalf("finding %d carries a fix or a suggestion", index)
				}
			}
		})
	}
}

// TestCorrectnessRequireJsonDecodeNamesBothCalls: the message is whole, naming the module and both calls.
func TestCorrectnessRequireJsonDecodeNamesBothCalls(test *testing.T) {
	test.Parallel()
	source := "export function read(text: string): unknown {\n    return JSON.parse(text);\n}\n"
	result := rule_testing.RunTypedFiles(test, CorrectnessRequireJsonDecode,
		jsonDecodeFiles(jsonDecodeSubject, source), jsonDecodeSubject)
	rule_testing.ExpectFindings(test, result, "jsonParse")
	if description := result.Diagnostics[0].Message.Description; description != jsonDecodeMessage {
		test.Fatalf("the message reads:\n%s\nwant:\n%s", description, jsonDecodeMessage)
	}
}

// jsonDecodeSilentCase is one file the rule leaves alone.
type jsonDecodeSilentCase struct {
	name    string
	subject string
	source  string
}

// jsonDecodeSilentCases are the uses that read no `parse` off the global `JSON`, and the module's own file.
func jsonDecodeSilentCases() []jsonDecodeSilentCase {
	return []jsonDecodeSilentCase{
		{"a local JSON shadowing the global", jsonDecodeSubject,
			"const JSON = { parse: (text: string): string => text };\n" +
				"export function read(text: string): string {\n    return JSON.parse(text);\n}\n"},
		{"a parameter named JSON", jsonDecodeSubject,
			"export function read(JSON: { parse(text: string): string }, text: string): string {\n" +
				"    return JSON.parse(text);\n}\n"},
		{"an import named JSON", jsonDecodeSubject,
			"// Dependencies - Utilities\nimport { JSON } from '../world/World';\n\n" +
				"export function read(text: string): string {\n    return JSON.parse(text);\n}\n"},
		{"JSON.stringify", jsonDecodeSubject, "export const text = JSON.stringify({ count: 1 });\n"},
		{"a key written as another string", jsonDecodeSubject,
			"export const text = JSON['stringify']({ count: 1 });\n"},
		{"a computed key", jsonDecodeSubject,
			"export function method(key: 'parse' | 'stringify'): unknown {\n    return JSON[key];\n}\n"},
		{"a parse type, read in a type", jsonDecodeSubject, "export type Parse = typeof JSON.parse;\n"},
		{"a pattern taking another property", jsonDecodeSubject,
			"const { stringify } = JSON;\nexport const writer = stringify;\n"},
		{"a pattern taking the rest", jsonDecodeSubject,
			"const { ...rest } = JSON;\nexport const methods = rest;\n"},
		{"a pattern taking parse from another object", jsonDecodeSubject,
			"const reader = { parse: (text: string): string => text };\n" +
				"const { parse } = reader;\nexport const read = parse;\n"},
		{"an assigned pattern from another object", jsonDecodeSubject,
			"let parse: (text: string) => string = String;\n" +
				"({ parse } = { parse: (text: string): string => text });\nexport const read = parse;\n"},
		{"an object literal holding JSON under parse", jsonDecodeSubject,
			"export const settings = { parse: JSON };\n"},
		{"a parse method on another object", jsonDecodeSubject,
			"class Reader {\n    parse(text: string): string {\n        return text;\n    }\n}\n" +
				"export function read(reader: Reader, text: string): string {\n    return reader.parse(text);\n}\n"},
		{"the module's own file", jsonDecodeModuleFile,
			jsonDecodeModuleFixture + "export const reader = JSON.parse;\n"},
	}
}

// TestCorrectnessRequireJsonDecodeStaysSilent: none of these reads `parse` off the global `JSON`, or it is the module's
// own file, where every decode parses.
func TestCorrectnessRequireJsonDecodeStaysSilent(test *testing.T) {
	test.Parallel()
	for _, silentCase := range jsonDecodeSilentCases() {
		test.Run(silentCase.name, func(test *testing.T) {
			test.Parallel()
			files := jsonDecodeFiles(silentCase.subject, silentCase.source)
			result := rule_testing.RunTypedFiles(test, CorrectnessRequireJsonDecode, files, silentCase.subject)
			rule_testing.ExpectClean(test, result)
		})
	}
}

// TestCorrectnessRequireJsonDecodeJudgesOnlyAProgramWithTheModule: a program whose nexus has no Json module, one that
// exports neither call, one missing either, one whose calls are types alone, or one that keeps an older module's
// names has no calls to send a parse to, so none of its files is judged.
func TestCorrectnessRequireJsonDecodeJudgesOnlyAProgramWithTheModule(test *testing.T) {
	test.Parallel()
	source := "export function read(text: string): unknown {\n    return JSON.parse(text);\n}\n"
	withoutOrThrow, _, _ := strings.Cut(jsonDecodeModuleFixture, "export function decodeJsonOrThrow")
	cases := []struct {
		name   string
		module string
	}{
		{"no Json mapped", ""},
		{"a Json module that exports neither call", "export const jsonVersion = 1;\n"},
		{"a Json module without decodeJsonOrThrow", withoutOrThrow},
		{"a Json module without decodeJson",
			"export function decodeJsonOrThrow(text: string): unknown {\n    return text;\n}\n"},
		{"a Json module whose calls are types alone",
			"export type decodeJson = (text: string) => unknown;\n" +
				"export type decodeJsonOrThrow = (text: string) => unknown;\n"},
		{"a serialization Json module with the older module's names",
			"export function parseJson(text: string): unknown {\n    return text;\n}\n" +
				"export function parseJsonOrThrow(text: string): unknown {\n    return text;\n}\n"},
	}
	for _, programCase := range cases {
		test.Run(programCase.name, func(test *testing.T) {
			test.Parallel()
			files := jsonDecodeFiles(jsonDecodeSubject, source)
			if programCase.module == "" {
				delete(files, jsonDecodeModuleFile)
			} else {
				files[jsonDecodeModuleFile] = programCase.module
			}
			result := rule_testing.RunTypedFiles(test, CorrectnessRequireJsonDecode, files, jsonDecodeSubject)
			rule_testing.ExpectClean(test, result)
		})
	}
}

// jsonDecodeModuleCase is one program's JSON modules, by file, and one file the rule judges in it: the message it
// reports there, or none where the file is silent.
type jsonDecodeModuleCase struct {
	name        string
	modules     map[string]string
	subject     string
	source      string
	wantMessage string
}

// jsonDecodeModuleCases are a program on the older module alone and one with both: each fires on a module of the
// product with the calls of the module the program has, stays silent in that module's own file, and, where the
// program has both, judges the older module's file like any other.
func jsonDecodeModuleCases() []jsonDecodeModuleCase {
	call := "export function read(text: string): unknown {\n    return JSON.parse(text);\n}\n"
	older := map[string]string{jsonParseModuleFile: jsonParseModuleFixture}
	both := map[string]string{
		jsonDecodeModuleFile: jsonDecodeModuleFixture,
		jsonParseModuleFile:  jsonParseModuleFixture,
	}
	return []jsonDecodeModuleCase{
		{"the older module: a module of the product", older, jsonDecodeSubject, call, jsonParseMessage},
		{"the older module: nexus's source beside it", older,
			"libraries/nexus/source/structured-text/json/StrictJson.ts", call, jsonParseMessage},
		{"the older module: its own file", older, jsonParseModuleFile, jsonParseModuleFixture, ""},
		{"both modules: a module of the product", both, jsonDecodeSubject, call, jsonDecodeMessage},
		{"both modules: the newer module's own file", both, jsonDecodeModuleFile, jsonDecodeModuleFixture, ""},
		{"both modules: the older module's file", both, jsonParseModuleFile, jsonParseModuleFixture,
			jsonDecodeMessage},
	}
}

// TestCorrectnessRequireJsonDecodeNamesTheCallsOfTheProgramsModule: a program on the older module is judged with its
// parse calls named, and a program with both is sent to the newer module, whose own file alone is declined.
func TestCorrectnessRequireJsonDecodeNamesTheCallsOfTheProgramsModule(test *testing.T) {
	test.Parallel()
	for _, moduleCase := range jsonDecodeModuleCases() {
		test.Run(moduleCase.name, func(test *testing.T) {
			test.Parallel()
			files := map[string]string{"tsconfig.json": jsonDecodeTsconfig, "source/world/World.ts": jsonDecodeWorld}
			for name, contents := range moduleCase.modules {
				files[name] = contents
			}
			files[moduleCase.subject] = moduleCase.source
			result := rule_testing.RunTypedFiles(test, CorrectnessRequireJsonDecode, files, moduleCase.subject)
			if moduleCase.wantMessage == "" {
				rule_testing.ExpectClean(test, result)
				return
			}
			rule_testing.ExpectFindings(test, result, "jsonParse")
			if description := result.Diagnostics[0].Message.Description; description != moduleCase.wantMessage {
				test.Fatalf("the message reads:\n%s\nwant:\n%s", description, moduleCase.wantMessage)
			}
		})
	}
}
