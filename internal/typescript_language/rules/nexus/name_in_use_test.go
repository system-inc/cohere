package nexus

import (
	"strings"
	"testing"

	"github.com/system-inc/cohere/internal/typescript_language/rule_testing"
)

// nameInUseFiles is interfacePrefixFiles with the browser's globals, and three from an installed package: a kind and
// the alias of another, and a constant in word casing.
func nameInUseFiles(source string) map[string]string {
	files := interfacePrefixFilesWithLibraries(source, platformLibrary)
	files["source/Globals.ts"] = "import 'moods';\n"
	files["node_modules/moods/package.json"] = `{ "name": "moods", "version": "1.0.0", "types": "index.d.ts" }`
	files["node_modules/moods/index.d.ts"] = "export {};\ndeclare global { const WeatherKind: string; " +
		"type ClimateKindType = string; const moodUrl: string }\n"
	return files
}

// nameInUseCase is a source, and the message its last finding has: the id, and what its text holds.
type nameInUseCase struct {
	name   string
	source string
	id     string
	says   string
}

// expectNamesInUse holds each case's last finding to its message.
func expectNamesInUse(test *testing.T, run runInterfacePrefixFiles, cases []nameInUseCase) {
	test.Helper()
	for _, testCase := range cases {
		test.Run(testCase.name, func(test *testing.T) {
			test.Parallel()
			result := run(test, nameInUseFiles(testCase.source))
			if len(result.Diagnostics) == 0 {
				test.Fatal("the rule reports nothing, want a finding")
			}
			said := result.Diagnostics[len(result.Diagnostics)-1].Message
			if said.Id != testCase.id || !strings.Contains(said.Description, testCase.says) {
				test.Errorf("%s says %q, want %s with %q in it", said.Id, said.Description, testCase.id, testCase.says)
			}
			rule_testing.RecordAssertedCase(test, result)
		})
	}
}

// A kind takes two names, its constant's and its paired alias's, and neither is one the file or a global has.
func TestTheTypeSuffixRuleSuggestsNoKindInUse(test *testing.T) {
	test.Parallel()

	const mood = "export const Mood = { Glad: 'Glad' } as const;\n"
	const free = "noConstEnumSuffix"
	const taken = "noConstEnumSuffixTaken"
	const global = "noConstEnumSuffixGlobal"
	const suggested = `Rename to "MoodKind" with a paired "MoodKindType" alias`
	expectNamesInUse(test, runSuffixRule, []nameInUseCase{
		{"nothing has either name", mood, free, suggested},
		{"another kind has the name", "export const MoodKind = { Low: 'Low' } as const;\n" + mood, taken,
			`this file already has a "MoodKind"`},
		{"a function has the name", "export function MoodKind() { return 1; }\n" + mood, taken, `a "MoodKind"`},
		{"an enum has the name", "export enum MoodKind { Low }\n" + mood, taken, `a "MoodKind"`},
		{"an import has the name", "import { Position as MoodKind } from 'editor';\n" + mood, taken, `a "MoodKind"`},
		{"a type has the constant's name", "export type MoodKind = 'Low';\n" + mood, free, suggested},
		{"a type that keeps the constant's name", "export interface MoodKindInterface { low: string }\n" +
			"export interface MoodKind { low: string }\n" + mood, free, suggested},
		{"a type has the alias's name", "export type MoodKindType = 'Low';\n" + mood, taken,
			`this file already has a "MoodKindType"`},
		{"another kind's alias has the name", "export const LowKind = { Low: 'Low' } as const;\n" +
			"export type MoodKindType = (typeof LowKind)[keyof typeof LowKind];\n" + mood, taken, `a "MoodKindType"`},
		{"the alias of the constant itself has the name",
			"export type MoodKindType = (typeof Mood)[keyof typeof Mood];\n" + mood, free, suggested},
		{"an interface that gives the alias's name up", "export interface MoodKindType { low: string }\n" + mood, free,
			suggested},
		{"a constant has the alias's name", "export const MoodKindType = 1;\n" + mood, free, suggested},
		{"a global has the name", "export const Weather = { Dry: 'Dry' } as const;\n", global,
			`"WeatherKind" is already the name of a global`},
		{"a global has the alias's name", "export const Climate = { Dry: 'Dry' } as const;\n", global,
			`"ClimateKindType" is already the name of a global`},
	})
}

// A name in word casing is suggested only where the declaration could take it: nothing of its meaning is in its scope,
// and no member beside it has it.
func TestTheInitialismRuleSuggestsNoNameInUse(test *testing.T) {
	test.Parallel()

	const free = "uppercaseInitialism"
	const taken = "uppercaseInitialismTaken"
	const global = "uppercaseInitialismGlobal"
	expectNamesInUse(test, runInitialismRule, []nameInUseCase{
		{"an interface beside an interface",
			"export interface IpAddress { id: string }\nexport interface IPAddress { at: number }\n", taken,
			`"IPAddress" spells an initialism in capitals. This file already has a "IpAddress"`},
		{"an interface beside a constant",
			"export const IpAddress = 1;\nexport interface IPAddress { at: number }\n", free, `Use "IpAddress"`},
		{"a constant beside a type", "export type IpAddress = 1;\nexport const IPAddress = 1;\n", free,
			`Use "IpAddress"`},
		{"a constant beside a constant", "export const IpAddress = 1;\nexport const IPAddress = 2;\n", taken,
			`a "IpAddress"`},
		{"a constant beside an import of a type",
			"import type { Position as IpAddress } from 'editor';\nexport const IPAddress = 2;\n", taken,
			`a "IpAddress"`},
		{"a class beside an interface that gives its name up",
			"export interface HttpServer { id: string }\nexport class HTTPServer {}\n", "uppercaseInitialismGivenUp",
			`in capitals. This file already has a "HttpServer". Rename that to "HttpServerInterface" first, then ` +
				`name this one "HttpServer"`},
		{"a class beside a function", "export function HttpServer() {}\nexport class HTTPServer {}\n", taken,
			`a "HttpServer"`},
		{"a class beside a type", "export type HttpServerType = 1;\nexport class HTTPServerType {}\n", taken,
			`a "HttpServerType"`},
		{"an enum beside a constant", "export const StateId = 1;\nexport enum StateID { Open }\n", taken,
			`a "StateId"`},
		{"an exported function beside another",
			"export function parseUrl() {}\nexport function parseURL() {}\n", taken, `a "parseUrl"`},
		{"an import's own name beside another",
			"import { Position as wireApi, type IEditorOptions as wireAPI } from 'editor';\n", taken, `a "wireApi"`},
		{"a namespace import beside a type that gives its name up",
			"import * as WireAPI from 'editor';\nexport type WireApi = 1;\n", "uppercaseInitialismGivenUp",
			`Rename that to "WireApiType" first`},
		{"a local beside a parameter", "export function read(rowId: number) { const rowID = rowId; return rowID; }\n",
			taken, `a "rowId"`},
		{"a local whose name another function has",
			"export function other(rowId: number) { return rowId; }\n" +
				"export function read() { const rowID = 1; return rowID; }\n",
			free, `Use "rowId"`},
		{"a local beside a member of the class around it",
			"export class Book { rowId = 1; read() { const rowID = 2; return rowID; } }\n", free, `Use "rowId"`},
		{"a type parameter beside another", "export function read<KeyId, KeyID>(id: KeyId, key: KeyID) {}\n", taken,
			`a "KeyId"`},
		{"a class's type parameter beside another", "export class Box<KeyId, KeyID> { id?: KeyId; key?: KeyID }\n",
			taken, `a "KeyId"`},
		{"an interface's type parameter beside another",
			"export interface Box<KeyId, KeyID> { id: KeyId; key: KeyID }\n", taken, `a "KeyId"`},
		{"a type parameter beside a member of its class",
			"export class Box<KeyID> { KeyId = 1; key?: KeyID }\n", free, `Use "KeyId"`},
		{"a type a global has", "export interface JSONWebKey { id: string }\n", global,
			`in capitals. "JsonWebKey" is already the name of a global, which this one would hide`},
		{"a constant a global has", "export const moodURL = 1;\n", global, `"moodUrl" is already the name of a global`},
		{"a type a global has, beside a constant of the name",
			"export const JsonWebKey = 1;\nexport interface JSONWebKey { id: string }\n", global, `"JsonWebKey"`},

		{"a method beside a method", "export class Book { fetchUrl() {} fetchURL() {} }\n", taken, `a "fetchUrl"`},
		{"a property a global has the name of", "export class Book { moodURL = 1; }\n", free, `Use "moodUrl"`},
		{"a property the file has the name of", "export const pageUrl = 1;\nexport class Book { pageURL = 1; }\n", free,
			`Use "pageUrl"`},
		{"a static beside a static", "export class Book { static pageUrl = 1; static pageURL = 2; }\n", taken,
			`a "pageUrl"`},
		{"a static beside a member of an instance", "export class Book { pageUrl = 1; static pageURL = 2; }\n", free,
			`Use "pageUrl"`},
		{"a member of an instance beside a static", "export class Book { static pageUrl = 1; pageURL = 2; }\n", free,
			`Use "pageUrl"`},
		{"a private name beside a private name", "export class Book { #pageUrl = 1; #pageURL = 2; }\n", taken,
			`a "pageUrl"`},
		{"a private name beside a public one", "export class Book { pageUrl = 1; #pageURL = 2; }\n", free,
			`Use "pageUrl"`},
		{"a private name beside a quoted one", "export class Book { '#pageUrl' = 1; #pageURL = 2; }\n", free,
			`Use "pageUrl"`},
		{"a public name beside a private one", "export class Book { #pageUrl = 1; pageURL = 2; }\n", free,
			`Use "pageUrl"`},
		{"an accessor beside a property", "export class Book { pageUrl = 1; get pageURL() { return 2; } }\n", taken,
			`a "pageUrl"`},
		{"an interface's member beside another", "export interface Book { pageUrl: string; pageURL: string }\n", taken,
			`a "pageUrl"`},
		{"a type literal's member beside another", "export type Book = { pageUrl: string; pageURL: string };\n", taken,
			`a "pageUrl"`},
		{"an enum's member beside another", "export enum State { OpenUrl, OpenURL }\n", taken, `a "OpenUrl"`},
		{"a parameter property beside a property",
			"export class Book { bookId = 1; constructor(private bookID: number) {} }\n", taken, `a "bookId"`},
		{"a parameter property beside a parameter",
			"export class Book { constructor(bookId: number, private bookID: number) {} }\n", taken, `a "bookId"`},
		{"a parameter property beside neither", "export class Book { constructor(private bookID: number) {} }\n", free,
			`Use "bookId"`},
	})
}

// A name only an inner scope has is suggested where that scope doesn't use the type, and not where it does, since the
// inner name would take the type's place there.
func TestANameAnInnerScopeHasIsInUseWhereTheTypeIsUsed(test *testing.T) {
	test.Parallel()

	const entity = "export interface IEntity { id: string }\n"
	const free = `Name it "EntityInterface"`
	const taken = `this file already has a "EntityInterface"`
	for _, testCase := range []struct {
		name   string
		source string
		says   string
	}{
		{"a function's type parameter, the type used beside it",
			entity + "export function wrap<EntityInterface>(held: IEntity, other: EntityInterface) {}\n", taken},
		{"a function's type parameter, the type unused there",
			entity + "export function wrap<EntityInterface>(other: EntityInterface) {}\nexport let held: IEntity;\n",
			free},
		{"a class's type parameter, the type used in it",
			entity + "export class Box<EntityInterface> { held?: IEntity; other?: EntityInterface }\n", taken},
		{"an interface's type parameter, the type used in it",
			entity + "export interface BoxInterface<EntityInterface> { held: IEntity; other: EntityInterface }\n",
			taken},
		{"a namespace's own type, the type used in it",
			entity + "export namespace Box { type EntityInterface = 1; " +
				"export type HeldType = [IEntity, EntityInterface]; }\n", taken},
		{"a namespace's own type, the type unused there",
			entity + "export namespace Box { export type EntityInterface = 1; }\n", free},
		{"another type of the same name used there",
			entity + "export namespace Box { type IEntity = 1; type EntityInterface = 2; " +
				"export type HeldType = [IEntity, EntityInterface]; }\n", free},
		{"the type's own type parameter, which hides it from no use",
			"export interface IEntity<EntityInterface> { held: EntityInterface }\n", free},
		{"the name only in a comment", entity + "// An EntityInterface.\nexport let held: IEntity;\n", free},
	} {
		test.Run(testCase.name, func(test *testing.T) {
			test.Parallel()
			result := runPrefixRule(test, nameInUseFiles(testCase.source))
			if len(result.Diagnostics) == 0 {
				test.Fatal("the rule reports nothing, want the interface")
			}
			if said := result.Diagnostics[0].Message.Description; !strings.Contains(said, testCase.says) {
				test.Errorf("it says %q, want %q in it", said, testCase.says)
			}
			rule_testing.RecordAssertedCase(test, result)
		})
	}
}

// A value's uses are read the same way, an object's shorthand among them, and a name an expression gives itself hides
// what is outside it.
func TestAValueAnInnerScopeHasIsInUseWhereTheOuterIsUsed(test *testing.T) {
	test.Parallel()

	const free = "uppercaseInitialism"
	const taken = "uppercaseInitialismTaken"
	const row = "export const rowID = 1;\n"
	for _, testCase := range []nameInUseCase{
		{"a parameter, the constant used beside it",
			row + "export function read(rowId: number) { return rowId + rowID; }\n", taken, `a "rowId"`},
		{"a parameter, the constant used in a shorthand",
			row + "export function read(rowId: number) { return { rowId, rowID }; }\n", taken, `a "rowId"`},
		{"a parameter, the constant's name only a key",
			row + "export function read(rowId: number) { return { rowID: rowId }; }\n", free, `Use "rowId"`},
		{"a parameter, the constant's name only a property read",
			row + "export function read(rowId: { rowID: number }) { return rowId.rowID; }\n", free, `Use "rowId"`},
		{"a function expression's own name",
			row + "export const read = function rowId() { return rowID; };\n", taken, `a "rowId"`},
		{"a class expression's own name",
			row + "export const Read = class rowId { held = rowID; };\n", taken, `a "rowId"`},
		{"a parameter beside a type of the name outside",
			"export type rowId = 1;\n" + row + "export function read(rowId: number) { return rowId + rowID; }\n", taken,
			`a "rowId"`},
		{"a type of the name outside, the constant used beside nothing",
			"export type rowId = 1;\n" + row + "export function read() { return rowID; }\n", free, `Use "rowId"`},
	} {
		test.Run(testCase.name, func(test *testing.T) {
			test.Parallel()
			result := runInitialismRule(test, nameInUseFiles(testCase.source))
			if len(result.Diagnostics) == 0 {
				test.Fatal("the rule reports nothing, want the constant")
			}
			said := result.Diagnostics[0].Message
			if said.Id != testCase.id || !strings.Contains(said.Description, testCase.says) {
				test.Errorf("%s says %q, want %s with %q in it", said.Id, said.Description, testCase.id, testCase.says)
			}
			rule_testing.RecordAssertedCase(test, result)
		})
	}
}
