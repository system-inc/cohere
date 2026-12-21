package nexus

import (
	"crypto/sha256"
	"strings"
	"testing"

	"github.com/system-inc/cohere/internal/typescript_language/rule"
	"github.com/system-inc/cohere/internal/typescript_language/rule_testing"
)

// rawJsonSubject is the file each case judges, a module of the product.
const rawJsonSubject = "source/orders/Orders.ts"

// rawJsonModuleFile is where the fixture's `paths` map `@nexus/source/serialization/Json`.
const rawJsonModuleFile = "libraries/nexus/source/serialization/Json.ts"

// rawJsonTsconfig is a project that reaches nexus by its alias, as every Structure project does.
const rawJsonTsconfig = `{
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

// rawJsonModuleTemplate stands in for nexus's Json module as it is written: functions that read through `JSON.parse`
// and write through `JSON.stringify`, exported on one `Json` object, its members spelled by the placeholders.
const rawJsonModuleTemplate = `
export type JsonOutcomeType = { outcome: 'Decoded'; value: unknown } | { outcome: 'Invalid'; message: string };

function {read}(text: string, context = 'JSON text'): JsonOutcomeType {
    let value: unknown;
    try {
        value = JSON.parse(text);
    }
    catch(error) {
        if(error instanceof SyntaxError) {
            return { outcome: 'Invalid', message: ` + "`${context}: not valid JSON (${error.message})`" + ` };
        }
        throw error;
    }
    return { outcome: 'Decoded', value };
}

function {readOrThrow}(text: string, context = 'JSON text'): unknown {
    const result = {read}(text, context);
    if(result.outcome === 'Invalid') throw new Error(result.message);
    return result.value;
}

const {write} = JSON.stringify;

function {write}Rows(rows: readonly Record<string, unknown>[]): string {
    return {write}(rows, null, 4);
}

export const Json = {
    {write},
    {read},
    {readOrThrow},
    {write}Rows,
};
`

// rawJsonModuleFixture is the module with its members spelled write, read and readOrThrow, from its first line, since
// the fixture's files are written without a leading newline and a case reads its spans off the text it gave.
func rawJsonModuleFixture(write string, read string, readOrThrow string) string {
	return strings.NewReplacer("{write}", write, "{read}", read, "{readOrThrow}", readOrThrow).
		Replace(strings.TrimPrefix(rawJsonModuleTemplate, "\n"))
}

// rawJsonEncodeModule is nexus's Json as it is today, with encode and decode, and rawJsonSerializeModule as Kirk's
// ruling renames it, with serialize and deserialize.
var (
	rawJsonEncodeModule    = rawJsonModuleFixture("encode", "decode", "decodeOrThrow")
	rawJsonSerializeModule = rawJsonModuleFixture("serialize", "deserialize", "deserializeOrThrow")
)

// rawJsonBothModule is a `Json` midway through the rename, keeping the older spelling beside the newer.
var rawJsonBothModule = strings.Replace(rawJsonSerializeModule, "export const Json = {",
	"export const Json = {\n    encode: serialize,\n    decode: deserialize,\n"+
		"    decodeOrThrow: deserializeOrThrow,", 1)

// rawJsonWorld is a module of the product that exports a value named as the global is.
const rawJsonWorld = `
export const JSON = {
    parse: (text: string): string => text,
    stringify: (value: unknown): string => String(value),
};
`

// rawJsonFiles is the fixture's program, on today's `Json`, with source as the subject at subject.
func rawJsonFiles(subject string, source string) map[string]string {
	return map[string]string{
		"tsconfig.json":         rawJsonTsconfig,
		rawJsonModuleFile:       rawJsonEncodeModule,
		"source/world/World.ts": rawJsonWorld,
		subject:                 source,
	}
}

// The rule's whole messages, as a reader sees them: a parse and a stringify each sent to the members of a `Json`
// spelled serialize, of one spelled encode, and to the module alone where its `Json` has neither.
const (
	rawJsonParseOpening = "`JSON.parse` returns `any`, and that `any` flows unchecked into every read downstream, " +
		"which is where most no-unsafe findings come from. "
	rawJsonParseClosing = " For a deep clone, use `structuredClone`. There is no fix, since each returns a " +
		"checked or `unknown` value where `JSON.parse` returns `any`."
	rawJsonParseSerializeMessage = rawJsonParseOpening + "Read the text through '@nexus/source/serialization/Json' " +
		"instead: `Json.deserializeOrThrow(text, context, Schema)` with the value's schema when the code reads " +
		"fields, or `Json.deserialize(text, context)` and handle its 'Invalid' outcome where bad input already falls " +
		"back. Name the source in `context`." + rawJsonParseClosing
	rawJsonParseEncodeMessage = rawJsonParseOpening + "Read the text through '@nexus/source/serialization/Json' " +
		"instead: `Json.decodeOrThrow(text, context, Schema)` with the value's schema when the code reads fields, or " +
		"`Json.decode(text, context)` and handle its 'Invalid' outcome where bad input already falls back. Name the " +
		"source in `context`." + rawJsonParseClosing
	rawJsonParseModuleMessage = rawJsonParseOpening + "Read the text through '@nexus/source/serialization/Json' " +
		"instead, the one place this program's JSON text is read." + rawJsonParseClosing
	rawJsonStringifyOpening = "`JSON.stringify` writes JSON text outside '@nexus/source/serialization/Json', the one " +
		"place this program's JSON is written and read, so how a value becomes JSON text is decided there once. "
	rawJsonStringifySerializeMessage = rawJsonStringifyOpening +
		"Write it with `Json.serialize(value)` from '@nexus/source/serialization/Json' instead."
	rawJsonStringifyEncodeMessage = rawJsonStringifyOpening +
		"Write it with `Json.encode(value)` from '@nexus/source/serialization/Json' instead."
	rawJsonStringifyModuleMessage = rawJsonStringifyOpening + "Write it through '@nexus/source/serialization/Json' " +
		"instead."
)

// The messages in a program whose nexus keeps the older structured-text module alone: a parse sent to its functions,
// or to the module alone where it misses one, and a stringify sent to the module alone, since it has no plain write.
const (
	rawJsonParseOlderMessage = rawJsonParseOpening + "Read the text through " +
		"'@nexus/source/structured-text/json/Json' instead: `parseJsonOrThrow(text, context, isValue)` with a guard " +
		"from '@nexus/source/validation/Guard' when the code reads fields, or `parseJson(text, context)` and handle " +
		"its 'Invalid' outcome where bad input already falls back. Name the source in `context`." + rawJsonParseClosing
	rawJsonParseOlderModuleMessage = rawJsonParseOpening + "Read the text through " +
		"'@nexus/source/structured-text/json/Json' instead, the one place this program's JSON text is read." +
		rawJsonParseClosing
	rawJsonStringifyOlderMessage = "`JSON.stringify` writes JSON text outside " +
		"'@nexus/source/structured-text/json/Json', the one place this program's JSON is written and read, so how a " +
		"value becomes JSON text is decided there once. Write it through '@nexus/source/structured-text/json/Json' " +
		"instead."
)

// rawJsonOlderModuleFile is where the fixture's `paths` map the older `@nexus/source/structured-text/json/Json`.
const rawJsonOlderModuleFile = "libraries/nexus/source/structured-text/json/Json.ts"

// rawJsonOlderModule stands in for the older module as an older nexus keeps it: its parse calls exported as functions,
// each reading through `JSON.parse`, and a sorted writer through `JSON.stringify`, but no plain write.
const rawJsonOlderModule = `export type JsonParseOutcomeType =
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

export function stringifyJsonWithSortedKeys(value: Record<string, unknown>): string {
    return JSON.stringify(value, Object.keys(value).sort());
}
`

// rawJsonFinding is one finding a case expects: the text of the span it reports, and its message's id.
type rawJsonFinding struct {
	span string
	id   string
}

// rawJsonReportedCase is a file the rule reports, at subject, and each finding it expects, in order.
type rawJsonReportedCase struct {
	name     string
	subject  string
	source   string
	findings []rawJsonFinding
}

// rawJsonFormCases are each form of a use of property off `JSON`, each reported over its span under id.
func rawJsonFormCases(property string, id string) []rawJsonReportedCase {
	form := func(name string, source string, span string) rawJsonReportedCase {
		return rawJsonReportedCase{
			name:     property + ": " + name,
			subject:  rawJsonSubject,
			source:   strings.ReplaceAll(source, "{property}", property),
			findings: []rawJsonFinding{{span: strings.ReplaceAll(span, "{property}", property), id: id}},
		}
	}
	return []rawJsonReportedCase{
		form("a call", "export function read(text: string): unknown {\n    return JSON.{property}(text);\n}\n",
			"JSON.{property}"),
		form("an optional read",
			"export function read(text: string): unknown {\n    return JSON?.{property}(text);\n}\n",
			"JSON?.{property}"),
		form("through globalThis",
			"export function read(text: string): unknown {\n    return globalThis.JSON.{property}(text);\n}\n",
			"globalThis.JSON.{property}"),
		form("through parentheses",
			"export function read(text: string): unknown {\n    return (JSON).{property}(text);\n}\n",
			"(JSON).{property}"),
		form("read and handed on, not called", "export const handle: (text: string) => unknown = JSON.{property};\n",
			"JSON.{property}"),
		form("an optional read handed on", "export const handle: (text: string) => unknown = JSON?.{property};\n",
			"JSON?.{property}"),
		form("a key written as a string",
			"export function read(text: string): unknown {\n    return JSON['{property}'](text);\n}\n",
			"JSON['{property}']"),
		form("a key written as a template",
			"export function read(text: string): unknown {\n    return JSON[`{property}`](text);\n}\n",
			"JSON[`{property}`]"),
		form("a key off globalThis",
			"export function read(text: string): unknown {\n    return globalThis.JSON['{property}'](text);\n}\n",
			"globalThis.JSON['{property}']"),
		form("a declared pattern",
			"const { {property} } = JSON;\nexport const handle: (text: string) => unknown = {property};\n",
			"{property}"),
		form("a declared pattern off globalThis",
			"const { {property} } = globalThis.JSON;\nexport const handle: (text: string) => unknown = {property};\n",
			"{property}"),
		form("a declared pattern that renames",
			"const { {property}: handle } = JSON;\nexport const reader: (text: string) => unknown = handle;\n",
			"{property}: handle"),
		form("a declared pattern with a computed string key",
			"const { ['{property}']: handle } = JSON;\nexport const reader: (text: string) => unknown = handle;\n",
			"['{property}']: handle"),
		form("a parameter's default pattern",
			"export function read(text: string, { {property} } = JSON): unknown {\n    return {property}(text);\n}\n",
			"{property}"),
		form("an assigned pattern",
			"let {property}: (text: string) => unknown = String;\n({ {property} } = JSON);\n"+
				"export const handle = {property};\n",
			"{property}"),
		form("an assigned pattern that renames",
			"let handle: (text: string) => unknown = String;\n({ {property}: handle } = JSON);\n"+
				"export const reader = handle;\n",
			"{property}: handle"),
	}
}

// rawJsonReportedCases are each form of both calls, a pattern taking both, and each kind of file the rule judges: a
// module of the product, a test, nexus's own source outside the module, its adapters and environments among them,
// and a file named and placed as the module is that the program's `paths` don't map.
func rawJsonReportedCases() []rawJsonReportedCase {
	both := "export function roundTrip(value: unknown): unknown {\n" +
		"    return JSON.parse(JSON.stringify(value));\n}\n"
	bothFindings := []rawJsonFinding{{"JSON.parse", "jsonParse"}, {"JSON.stringify", "jsonStringify"}}
	cases := append(rawJsonFormCases("parse", "jsonParse"), rawJsonFormCases("stringify", "jsonStringify")...)
	return append(cases,
		rawJsonReportedCase{"a pattern taking both", rawJsonSubject,
			"const { stringify, parse: read } = JSON;\nexport const methods = [stringify, read];\n",
			[]rawJsonFinding{{"stringify", "jsonStringify"}, {"parse: read", "jsonParse"}}},
		rawJsonReportedCase{"a round trip", rawJsonSubject, both, bothFindings},
		rawJsonReportedCase{"a test", "source/orders/Orders.Test.ts", both, bothFindings},
		rawJsonReportedCase{"nexus's own source beside the module",
			"libraries/nexus/source/serialization/json/CanonicalJson.ts", both, bothFindings},
		rawJsonReportedCase{"an adapter in nexus", "libraries/nexus/source/file-system/FileSystemNativeAdapter.ts",
			both, bothFindings},
		rawJsonReportedCase{"a file in nexus's environment folder",
			"libraries/nexus/source/environment/BuildEnvironment.ts", both, bothFindings},
		rawJsonReportedCase{"a project file named and placed as the module", "source/serialization/Json.ts",
			rawJsonEncodeModule, bothFindings},
		rawJsonReportedCase{"a copy of nexus the paths don't map", "vendor/nexus/source/serialization/Json.ts",
			rawJsonEncodeModule, bothFindings},
	)
}

// TestCorrectnessNoRawJsonReportsEachUse is the positive baseline: every use of `parse` or `stringify` off the global
// `JSON` is reported over its span under its call's id, with no fix, in every file but the module's own.
func TestCorrectnessNoRawJsonReportsEachUse(test *testing.T) {
	test.Parallel()
	for _, reportedCase := range rawJsonReportedCases() {
		test.Run(reportedCase.name, func(test *testing.T) {
			test.Parallel()
			files := rawJsonFiles(reportedCase.subject, reportedCase.source)
			result := rule_testing.RunTypedFiles(test, CorrectnessNoRawJson, files, reportedCase.subject)
			wantIds := make([]string, len(reportedCase.findings))
			for index, finding := range reportedCase.findings {
				wantIds[index] = finding.id
			}
			rule_testing.ExpectFindings(test, result, wantIds...)
			for index, diagnostic := range result.Diagnostics {
				reported := reportedCase.source[diagnostic.Range.Pos():diagnostic.Range.End()]
				if reported != reportedCase.findings[index].span {
					test.Fatalf("finding %d spans %q, want %q", index, reported, reportedCase.findings[index].span)
				}
				if len(diagnostic.Fixes) != 0 || len(diagnostic.Suggestions) != 0 {
					test.Fatalf("finding %d carries a fix or a suggestion", index)
				}
			}
		})
	}
}

// rawJsonSilentCase is one file the rule leaves alone.
type rawJsonSilentCase struct {
	name    string
	subject string
	source  string
}

// rawJsonSilentCases are the uses that read neither call off the global `JSON`, and the module's own file.
func rawJsonSilentCases() []rawJsonSilentCase {
	return []rawJsonSilentCase{
		{"a local JSON shadowing the global", rawJsonSubject,
			"const JSON = { parse: (text: string): string => text, stringify: (text: string): string => text };\n" +
				"export function read(text: string): string {\n    return JSON.parse(JSON.stringify(text));\n}\n"},
		{"a parameter named JSON", rawJsonSubject,
			"export function read(JSON: { parse(text: string): string; stringify(text: string): string }, " +
				"text: string): string {\n    return JSON.parse(JSON.stringify(text));\n}\n"},
		{"an import named JSON", rawJsonSubject,
			"// Dependencies - Utilities\nimport { JSON } from '../world/World';\n\n" +
				"export function read(text: string): string {\n    return JSON.parse(JSON.stringify(text));\n}\n"},
		{"a pattern from a local JSON", rawJsonSubject,
			"const JSON = { parse: (text: string): string => text };\nconst { parse } = JSON;\nexport const read = parse;\n"},
		{"another member of JSON", rawJsonSubject, "export const text = JSON.toString();\n"},
		{"a key written as another string", rawJsonSubject, "export const text = JSON['toString']();\n"},
		{"a computed key", rawJsonSubject,
			"export function method(key: 'parse' | 'stringify'): unknown {\n    return JSON[key];\n}\n"},
		{"a parse type, read in a type", rawJsonSubject, "export type Parse = typeof JSON.parse;\n"},
		{"a stringify type, read in a type", rawJsonSubject, "export type Stringify = typeof JSON.stringify;\n"},
		{"a pattern taking another property", rawJsonSubject,
			"const { toString } = JSON;\nexport const describe = toString;\n"},
		{"a pattern taking the rest", rawJsonSubject, "const { ...rest } = JSON;\nexport const methods = rest;\n"},
		{"a pattern taking both from another object", rawJsonSubject,
			"const codec = { parse: (text: string): string => text, stringify: (text: string): string => text };\n" +
				"const { parse, stringify } = codec;\nexport const methods = [parse, stringify];\n"},
		{"an assigned pattern from another object", rawJsonSubject,
			"let stringify: (text: string) => string = String;\n" +
				"({ stringify } = { stringify: (text: string): string => text });\nexport const write = stringify;\n"},
		{"an object literal holding JSON under each name", rawJsonSubject,
			"export const settings = { parse: JSON, stringify: JSON };\n"},
		{"the calls on another object", rawJsonSubject,
			"class Codec {\n    parse(text: string): string {\n        return text;\n    }\n" +
				"    stringify(text: string): string {\n        return text;\n    }\n}\n" +
				"export function read(codec: Codec, text: string): string {\n" +
				"    return codec.parse(codec.stringify(text));\n}\n"},
		{"the words in a string and a comment", rawJsonSubject,
			"// JSON.parse and JSON.stringify are called in Json.ts.\nexport const note = 'JSON.stringify(value)';\n"},
		{"the module's own file", rawJsonModuleFile,
			rawJsonEncodeModule + "export const reader = JSON.parse;\nexport const { stringify } = JSON;\n"},
	}
}

// TestCorrectnessNoRawJsonStaysSilent: none of these reads either call off the global `JSON`, or it is the module's
// own file, where every read parses and every write stringifies.
func TestCorrectnessNoRawJsonStaysSilent(test *testing.T) {
	test.Parallel()
	for _, silentCase := range rawJsonSilentCases() {
		test.Run(silentCase.name, func(test *testing.T) {
			test.Parallel()
			files := rawJsonFiles(silentCase.subject, silentCase.source)
			result := rule_testing.RunTypedFiles(test, CorrectnessNoRawJson, files, silentCase.subject)
			rule_testing.ExpectClean(test, result)
		})
	}
}

// rawJsonProgramCase is one program, its files over the fixture's, and the subject the rule judges in it: the messages
// it reports there, a parse's then a stringify's, or none where the program isn't judged or the file is the module's.
type rawJsonProgramCase struct {
	name         string
	files        map[string]string
	subject      string
	wantMessages []string
}

// rawJsonProgramCases are the programs the gate and the message read: a program whose `paths` map neither module, or
// map it to no file, is not judged; one that has a module is, whatever it exports, and its messages name the calls it
// has, the newer spelling where its `Json` has both; a program that is nexus itself, mapping its own root, declines its
// module's file and judges its others; a program on the older module alone is sent to its functions, a stringify to
// the module alone; and a program with both is judged by the newer, whose own file alone is declined.
func rawJsonProgramCases() []rawJsonProgramCase {
	roundTrip := "export function roundTrip(value: unknown): unknown {\n" +
		"    return JSON.parse(JSON.stringify(value));\n}\n"
	withModule := func(module string) map[string]string {
		return map[string]string{rawJsonModuleFile: module, rawJsonSubject: roundTrip}
	}
	unmapped := strings.Replace(rawJsonTsconfig, `"paths": { "@nexus/*": ["./libraries/nexus/*"] }`,
		`"paths": { "@structure/*": ["./libraries/structure/*"] }`, 1)
	missing := strings.Replace(rawJsonTsconfig, `"./libraries/nexus/*"`, `"./libraries/absent/*"`, 1)
	selfMapped := strings.Replace(rawJsonTsconfig, `"./libraries/nexus/*"`, `"./*"`, 1)
	encodeMessages := []string{rawJsonParseEncodeMessage, rawJsonStringifyEncodeMessage}
	// olderAlone is a program whose nexus keeps only the older module, with subject as the product's file, and both a
	// program that keeps the two, which is judged by the newer.
	olderAlone := func(subject string) map[string]string {
		return map[string]string{
			rawJsonModuleFile: "", rawJsonOlderModuleFile: rawJsonOlderModule, rawJsonSubject: subject,
			"libraries/nexus/source/structured-text/json/StrictJson.ts": subject,
		}
	}
	olderMessages := []string{rawJsonParseOlderMessage, rawJsonStringifyOlderMessage}
	both := map[string]string{rawJsonOlderModuleFile: rawJsonOlderModule, rawJsonSubject: roundTrip}
	return []rawJsonProgramCase{
		{"no Json mapped", map[string]string{rawJsonModuleFile: "", rawJsonSubject: roundTrip}, rawJsonSubject, nil},
		{"paths that don't map nexus", map[string]string{"tsconfig.json": unmapped, rawJsonSubject: roundTrip},
			rawJsonSubject, nil},
		{"paths that map nexus to no file", map[string]string{"tsconfig.json": missing, rawJsonSubject: roundTrip},
			rawJsonSubject, nil},
		{"today's Json, with encode and decode", withModule(rawJsonEncodeModule), rawJsonSubject, encodeMessages},
		{"the renamed Json, with serialize and deserialize", withModule(rawJsonSerializeModule), rawJsonSubject,
			[]string{rawJsonParseSerializeMessage, rawJsonStringifySerializeMessage}},
		{"a Json with both spellings", withModule(rawJsonBothModule), rawJsonSubject,
			[]string{rawJsonParseSerializeMessage, rawJsonStringifySerializeMessage}},
		{"a module whose Json misses a member", withModule(strings.Replace(rawJsonEncodeModule,
			"    decodeOrThrow,\n", "", 1)), rawJsonSubject,
			[]string{rawJsonParseModuleMessage, rawJsonStringifyModuleMessage}},
		{"a module that exports no Json", withModule("export const jsonVersion = 1;\n"), rawJsonSubject,
			[]string{rawJsonParseModuleMessage, rawJsonStringifyModuleMessage}},
		{"a module whose Json is a type alone", withModule("export type Json = { encode: () => string; " +
			"decode: () => unknown; decodeOrThrow: () => unknown };\n"), rawJsonSubject,
			[]string{rawJsonParseModuleMessage, rawJsonStringifyModuleMessage}},
		{"nexus judged from its own root: the module's file", map[string]string{
			"tsconfig.json": selfMapped, rawJsonModuleFile: "", "source/serialization/Json.ts": rawJsonEncodeModule,
		}, "source/serialization/Json.ts", nil},
		{"nexus judged from its own root: a file beside it", map[string]string{
			"tsconfig.json": selfMapped, rawJsonModuleFile: "", "source/serialization/Json.ts": rawJsonEncodeModule,
			"source/serialization/json/CanonicalJson.ts": roundTrip,
		}, "source/serialization/json/CanonicalJson.ts", encodeMessages},
		{"the older module alone: a module of the product", olderAlone(roundTrip), rawJsonSubject, olderMessages},
		{"the older module alone: nexus's source beside it", olderAlone(roundTrip),
			"libraries/nexus/source/structured-text/json/StrictJson.ts", olderMessages},
		{"the older module alone: its own file", olderAlone(roundTrip), rawJsonOlderModuleFile, nil},
		{"the older module alone, missing parseJsonOrThrow", map[string]string{
			rawJsonModuleFile: "", rawJsonSubject: roundTrip,
			rawJsonOlderModuleFile: strings.Replace(rawJsonOlderModule, "export function parseJsonOrThrow",
				"function parseJsonOrThrow", 1),
		}, rawJsonSubject, []string{rawJsonParseOlderModuleMessage, rawJsonStringifyOlderMessage}},
		{"both modules: a module of the product", both, rawJsonSubject, encodeMessages},
		{"both modules: the newer module's own file", both, rawJsonModuleFile, nil},
		{"both modules: the older module's file", both, rawJsonOlderModuleFile, encodeMessages},
	}
}

// TestCorrectnessNoRawJsonReadsTheProgramsModule: the module gates which programs are judged and which file is
// declined, and its `Json` names the members each message sends to.
func TestCorrectnessNoRawJsonReadsTheProgramsModule(test *testing.T) {
	test.Parallel()
	for _, programCase := range rawJsonProgramCases() {
		test.Run(programCase.name, func(test *testing.T) {
			test.Parallel()
			files := rawJsonFiles(rawJsonSubject, "")
			for name, contents := range programCase.files {
				if contents == "" {
					delete(files, name)
					continue
				}
				files[name] = contents
			}
			result := rule_testing.RunTypedFiles(test, CorrectnessNoRawJson, files, programCase.subject)
			if len(programCase.wantMessages) == 0 {
				rule_testing.ExpectClean(test, result)
				return
			}
			rule_testing.ExpectFindings(test, result, "jsonParse", "jsonStringify")
			for index, diagnostic := range result.Diagnostics {
				description := diagnostic.Message.Description
				if description != programCase.wantMessages[index] {
					test.Fatalf("finding %d reads:\n%s\nwant:\n%s", index, description,
						programCase.wantMessages[index])
				}
			}
		})
	}
}

// rawJsonFingerprintOf is the rule's program fingerprint over a fixture, read through a probe that runs the rule's own
// ProgramFingerprint with the view the walk hands it.
func rawJsonFingerprintOf(test *testing.T, files map[string]string) [sha256.Size]byte {
	test.Helper()
	var fingerprint [sha256.Size]byte
	probe := CorrectnessNoRawJson
	probe.Run = func(ruleContext rule.Context, options rule.Given[rule.NoOptions]) rule.Listeners {
		fingerprint = CorrectnessNoRawJson.ProgramFingerprint(ruleContext.Program, options)
		return nil
	}
	rule_testing.RunTypedFiles(test, probe, files, rawJsonSubject)
	if fingerprint == ([sha256.Size]byte{}) {
		test.Fatal("the probe never ran, so no fingerprint was read")
	}
	return fingerprint
}

// The calls a module has change a finding's message with the subject's own bytes unchanged, so each module's file is
// the cache's input. On a program mapping only one of the modules, an edit to that module's text that changes the
// message moves the fingerprint, so a cached verdict naming the calls it no longer has never replays, and an edit to a
// file the rule never reads holds it, so the cache doesn't walk files whose verdict can't change.
func TestCorrectnessNoRawJsonFingerprintsEachModulesText(test *testing.T) {
	test.Parallel()
	roundTrip := "export function roundTrip(value: unknown): unknown {\n" +
		"    return JSON.parse(JSON.stringify(value));\n}\n"
	cases := []struct {
		name       string
		moduleFile string
		module     string
		edited     string
		other      string
		before     string
		after      string
	}{
		{"the newer module", rawJsonModuleFile, rawJsonEncodeModule,
			strings.Replace(rawJsonEncodeModule, "    decodeOrThrow,\n", "", 1), rawJsonOlderModuleFile,
			rawJsonParseEncodeMessage, rawJsonParseModuleMessage},
		{"the older module", rawJsonOlderModuleFile, rawJsonOlderModule,
			strings.Replace(rawJsonOlderModule, "export function parseJsonOrThrow", "function parseJsonOrThrow", 1),
			rawJsonModuleFile, rawJsonParseOlderMessage, rawJsonParseOlderModuleMessage},
	}
	for _, fingerprintCase := range cases {
		test.Run(fingerprintCase.name, func(test *testing.T) {
			test.Parallel()
			program := func(module string, world string) map[string]string {
				files := rawJsonFiles(rawJsonSubject, roundTrip)
				delete(files, fingerprintCase.other)
				files[fingerprintCase.moduleFile] = module
				files["source/world/World.ts"] = world
				return files
			}
			base := program(fingerprintCase.module, rawJsonWorld)
			edited := program(fingerprintCase.edited, rawJsonWorld)
			// The edit is one that matters: the parse's message before it and after it differ.
			verdicts := []struct {
				files map[string]string
				want  string
			}{{base, fingerprintCase.before}, {edited, fingerprintCase.after}}
			for _, verdict := range verdicts {
				result := rule_testing.RunTypedFiles(test, CorrectnessNoRawJson, verdict.files, rawJsonSubject)
				rule_testing.ExpectFindings(test, result, "jsonParse", "jsonStringify")
				if description := result.Diagnostics[0].Message.Description; description != verdict.want {
					test.Fatalf("the parse reads:\n%s\nwant:\n%s", description, verdict.want)
				}
			}
			baseFingerprint := rawJsonFingerprintOf(test, base)
			if rawJsonFingerprintOf(test, edited) == baseFingerprint {
				test.Error("an edit to the module's text that changes the message left the fingerprint unchanged, " +
					"so a cached verdict would replay the old message")
			}
			unrelated := program(fingerprintCase.module, rawJsonWorld+"export const world = 1;\n")
			if rawJsonFingerprintOf(test, unrelated) != baseFingerprint {
				test.Error("an edit to a file the rule never reads moved the fingerprint, so the cache walks files " +
					"whose verdict can't change")
			}
		})
	}
}
