package nexus

import (
	"slices"
	"strings"
	"testing"

	"github.com/system-inc/cohere/internal/typescript_language/rule"
	"github.com/system-inc/cohere/internal/typescript_language/rule_testing"
)

// uppercaseInitialismFiles is a typed program around one subject file: a JSX namespace, a dependency with an
// interface, a class and an interface its consumers merge into as a global, each spelling an initialism in capitals,
// and a project-root tsconfig.
func uppercaseInitialismFiles(subjectFileName string, source string) map[string]string {
	return map[string]string{
		subjectFileName: source,
		"tsconfig.json": `{ "compilerOptions": { "strict": true, "target": "ES2022", "lib": ["ES2022"], ` +
			`"types": ["wire-global"], "jsx": "preserve", "experimentalDecorators": true }, ` +
			`"include": ["**/*.ts", "**/*.tsx"] }`,
		"jsx.d.ts": "declare namespace JSX { interface Element { type: unknown; props: unknown; key: unknown } " +
			"interface IntrinsicElements { [name: string]: unknown } }\n",
		"node_modules/wire/index.d.ts": "export interface Wire { userID: string; fetchURL(): void }\n" +
			"export declare class WireBase { handleURL(): void }\nexport declare function parseURL(): void;\n",
		"node_modules/@types/wire-global/index.d.ts": "interface PageURLSettings { title: string }\n",
	}
}

// uppercaseInitialismFindings runs the rule over one subject file, with no project root, and returns the text each
// finding covers.
func uppercaseInitialismFindings(test *testing.T, subjectFileName string, source string) []string {
	test.Helper()
	result := rule_testing.RunTypedFiles(
		test,
		ConsistencyNoUppercaseInitialism,
		uppercaseInitialismFiles(subjectFileName, source),
		subjectFileName,
	)
	covered := []string{}
	for _, diagnostic := range result.Diagnostics {
		covered = append(covered, result.SourceFile.Text()[diagnostic.Range.Pos():diagnostic.Range.End()])
	}
	return covered
}

// Every spelling of the ruling on #npb05mq both ways, as a type's name: a run of capitals is at most two, and two
// only where the first is a one-letter word, so IOs, IPhone and OkLch pass, and `IOS`, GraphQL and SQLite are told
// our spelling. A plural of a two-letter initialism is a run too (IDs), a capital before a listed spelling is a
// one-letter word (XOAuth1Credentials), an initialism after listed ones is a word of its own (ApiOs), and a version is
// a word with its capital (IpV4).
func TestConsistencyNoUppercaseInitialismReadsTheRuling(test *testing.T) {
	test.Parallel()

	for _, name := range []string{
		"Sqlite", "IOs", "IPhone", "MacOs", "YouTube", "GraphQl", "OkLch", "IpV4", "IpAddress", "ApiOs", "Json",
		"Rgb", "XmlHttpRequest", "XAuthenticationModeType", "AButton", "XOAuth1Credentials", "IOsDevice", "UuidV4",
	} {
		test.Run("passes "+name, func(test *testing.T) {
			test.Parallel()
			if covered := uppercaseInitialismFindings(test, "subject.ts", "export interface "+name+" {}\n"); len(
				covered,
			) > 0 {
				test.Errorf("%s was reported", name)
			}
		})
	}

	for name, suggestion := range map[string]string{
		"IOS":            "IOs",
		"IOSVersion":     "IOsVersion",
		"GraphQL":        "GraphQl",
		"SQLite":         "Sqlite",
		"XMLHttpRequest": "XmlHttpRequest",
		"userID":         "userId",
		"DB":             "Db",
		"JSON":           "Json",
		"APIURL":         "ApiUrl",
		"RGBColor":       "RgbColor",
		"OKLCH":          "OkLch",
		"IDs":            "Ids",
		"MacOSVersion":   "MacOsVersion",
		"YOUTube":        "YouTube",
		"IPv4":           "IpV4",
		"IPAddress":      "IpAddress",
		"APIOs":          "ApiOs",
		"APIOS":          "ApiOs",
		"UUIDv4":         "UuidV4",
	} {
		test.Run("reports "+name, func(test *testing.T) {
			test.Parallel()
			result := rule_testing.RunTypedFiles(
				test,
				ConsistencyNoUppercaseInitialism,
				uppercaseInitialismFiles("subject.ts", "export interface "+name+" {}\n"),
				"subject.ts",
			)
			rule_testing.ExpectFindings(test, result, "uppercaseInitialism")
			if description := result.Diagnostics[0].Message.Description; !strings.Contains(
				description,
				`Use "`+suggestion+`"`,
			) {
				test.Errorf("%s was told %q, want it to suggest %s", name, description, suggestion)
			}
		})
	}
}

// Each kind of declared name is judged, and an object literal's key is not.
func TestConsistencyNoUppercaseInitialismJudgesEveryDeclaredName(test *testing.T) {
	test.Parallel()

	cases := []struct {
		name   string
		source string
		want   []string
	}{
		{"a parameter", "export function read(requestID: string) { return requestID; }\n", []string{"requestID"}},
		{
			"a let, a var and a local const",
			"export function read() { let rowID = 1; var pageURL = ''; const userIDs = [rowID]; " +
				"return [pageURL, userIDs]; }\n",
			[]string{"rowID", "pageURL", "userIDs"},
		},
		{
			"a module constant",
			"const BaseURL = 'x';\nexport const HomeURL = BaseURL;\n",
			[]string{"BaseURL", "HomeURL"},
		},
		{"a catch binding", "export function read() { try { return 1; } catch (errorID) { return errorID; } }\n",
			[]string{"errorID"}},
		{
			"a renamed and an array destructured name",
			"export function read(row: { id: number }, pair: number[]) { const { id: rowID } = row; " +
				"const [firstID] = pair; return rowID + firstID; }\n",
			[]string{"rowID", "firstID"},
		},
		{
			"a rest element, an element after a hole and a name renamed from a keyword",
			"export function read({ ...restIDs }: { a: number }, [, secondID]: number[], " +
				"{ static: isStaticURL }: { static: boolean }) { return [restIDs, secondID, isStaticURL]; }\n",
			[]string{"restIDs", "secondID", "isStaticURL"},
		},
		{
			"a callback's destructured parameter and a destructured local",
			"export function read(pairs: [string, number][]) { const [yearID, monthID] = [1, 2]; " +
				"return pairs.map(([keyID, value]) => keyID + value + yearID + monthID); }\n",
			[]string{"yearID", "monthID", "keyID"},
		},
		{"a function", "export function parseURL() { return 1; }\n", []string{"parseURL"}},
		{
			"a function's overloads and a merged interface, once each",
			"export function parseURL(value: string): string;\nexport function parseURL(value: number): number;\n" +
				"export function parseURL(value: unknown) { return value; }\n" +
				"export interface RowID { first: number }\nexport interface RowID { second: number }\n",
			[]string{"parseURL", "RowID"},
		},
		{"a class", "export class HTTPServer {}\n", []string{"HTTPServer"}},
		{"a type alias", "export type JSONValue = string;\n", []string{"JSONValue"}},
		{"an enum and its member", "export enum StateID { OpenURL }\n", []string{"StateID", "OpenURL"}},
		{"a type parameter", "export function read<KeyID>(key: KeyID) { return key; }\n", []string{"KeyID"}},
		{"a namespace", "export namespace HTTPLimits { export const max = 1; }\n", []string{"HTTPLimits"}},
		{
			"a class's method, property, accessor and parameter property",
			"export class Store { rowID = 1; constructor(private storeID: number) {} fetchURL() { return 1; } " +
				"get pageURL() { return ''; } }\n",
			[]string{"rowID", "storeID", "fetchURL", "pageURL"},
		},
		{
			"an interface's and a type literal's members",
			"export interface Row { userID: string; fetchURL(): void }\nexport type Page = { pageURL: string };\n",
			[]string{"userID", "fetchURL", "pageURL"},
		},
		{
			"an import's local names the file chooses",
			"import { Wire as WireAPI } from 'wire';\nimport * as WireSDK from 'wire';\n" +
				"export type Both = [WireAPI, typeof WireSDK];\n",
			[]string{"WireAPI", "WireSDK"},
		},
		{
			"an object literal's keys are wire keys, and are not judged",
			"export const payload = { userID: 1, fetchURL() { return 1; }, get pageURL() { return ''; } };\n",
			nil,
		},
	}
	for _, testCase := range cases {
		test.Run(testCase.name, func(test *testing.T) {
			test.Parallel()
			covered := uppercaseInitialismFindings(test, "subject.ts", testCase.source)
			if !slices.Equal(covered, testCase.want) {
				test.Fatalf("expected findings at %v, got %v", testCase.want, covered)
			}
		})
	}
}

// Each exemption the other naming rules hold is held here, each beside a control the exemption does not reach, so a
// rule that dropped one reports the row it guards.
func TestConsistencyNoUppercaseInitialismLeavesOthersSpellings(test *testing.T) {
	test.Parallel()

	cases := []struct {
		name   string
		source string
		want   []string
	}{
		{
			"an External interface's members at every depth",
			"export interface StatusExternalInterface { userID: string; fetchURL(): void; nested: { rowID: number }[] }\n",
			nil,
		},
		{
			"an External type alias's members",
			"export type StatusExternalType = { userID: string };\n",
			nil,
		},
		{
			"control, the same shape as the project's own",
			"export interface StatusShape { userID: string; fetchURL(): void; nested: { rowID: number }[] }\n",
			[]string{"userID", "fetchURL", "rowID"},
		},
		{
			"an External type's own name and a method's parameter are the project's",
			"export interface StatusIDExternalInterface { fetch(requestID: string): void }\n",
			[]string{"StatusIDExternalInterface", "requestID"},
		},
		{
			"a dependency's members restated by a class",
			"import type { Wire } from 'wire';\n" +
				"export class Local implements Wire { userID = ''; fetchURL(): void {} ownURL = ''; }\n",
			[]string{"ownURL"},
		},
		{
			"an External interface's members restated by a class",
			"export interface StatusExternalInterface { userID: string }\n" +
				"export class Local implements StatusExternalInterface { userID = ''; ownURL = ''; }\n",
			[]string{"ownURL"},
		},
		{
			"a dependency base's method, and an override",
			"import { WireBase } from 'wire';\nexport class Local extends WireBase { handleURL(): void {} }\n" +
				"export class Other extends WireBase { override handleURL(): void {} }\n",
			nil,
		},
		{
			"an interface merged into a dependency's global one, and its members",
			"interface PageURLSettings { pageURL: string }\n",
			nil,
		},
		{
			"control, an interface of the project's own in the same kind of file",
			"interface SiteURLSettings { pageURL: string }\n",
			[]string{"SiteURLSettings", "pageURL"},
		},
		{
			"a decorated member",
			"declare function GraphQlField(): PropertyDecorator;\nexport class Input { @GraphQlField() hasPDFCopy = true; }\n",
			nil,
		},
		{"toJSON", "export class Money { toJSON() { return 1; } }\nexport interface Json { toJSON(): unknown }\n", nil},
		{
			"ambient declarations",
			"declare global { var pageURL: string; function parseURL(): void }\ndeclare function readURL(): void;\n" +
				"declare class HTTPThing { fetchURL(): void }\nexport {};\n",
			nil,
		},
		{
			"an import keeping the module's name",
			"import { parseURL } from 'wire';\nexport const kept = parseURL;\n",
			nil,
		},
		{
			"a shorthand destructured name",
			"import type { Wire } from 'wire';\nexport function read(row: Wire) { const { userID } = row; return userID; }\n",
			nil,
		},
		{
			"screaming snake case",
			"export const MAX_URL_LENGTH = 1;\nexport function read() { const HTTP_STATUS_OK = 200; return HTTP_STATUS_OK; }\n",
			nil,
		},
		{
			"a screaming word, which listed initialisms can't spell whole",
			"export const PORT = 1;\n" +
				"export interface Settings { IMAGEURL: string; RED: number; TTS: string; DOS: string }\n" +
				"export enum Level { DEBUG }\n",
			nil,
		},
		{
			"control, capitals that spell initialisms",
			"export const DB = 1;\n" +
				"export interface Settings { JSON: string; APIURL: string; OKLCH: string; IOS: boolean }\n" +
				"export function APIOS() { return 1; }\n",
			[]string{"DB", "JSON", "APIURL", "OKLCH", "IOS", "APIOS"},
		},
	}
	for _, testCase := range cases {
		test.Run(testCase.name, func(test *testing.T) {
			test.Parallel()
			covered := uppercaseInitialismFindings(test, "subject.ts", testCase.source)
			if !slices.Equal(covered, testCase.want) {
				test.Fatalf("expected findings at %v, got %v", testCase.want, covered)
			}
		})
	}
}

// Next.js reads a route's exports by name, and every one it reads in capitals, `GET`, `POST`, `DELETE` and the other
// methods, is a screaming word, which nexus/consistency-no-screaming-snake-case judges, in a route or out of one.
func TestConsistencyNoUppercaseInitialismLeavesNextRouteContractsAlone(test *testing.T) {
	test.Parallel()

	source := "export async function GET() { return 1; }\nexport const POST = async () => 1;\n" +
		"export function DELETE() { return 1; }\n"
	for _, fileName := range []string{"app/api/report/route.ts", "source/Report.ts"} {
		if got := uppercaseInitialismFindings(test, fileName, source); len(got) > 0 {
			test.Errorf("%s: an HTTP method's name was reported: %q", fileName, got)
		}
	}
}

// Where the name's words split is a guess, ABCart reading Cart or art and HTTPx2 a letter no reader gives the run's
// last capital to, the finding names no spelling and offers no rename, though each is a local the fix could reach.
func TestConsistencyNoUppercaseInitialismSuggestsNoGuess(test *testing.T) {
	test.Parallel()

	for _, name := range []string{"ABCart", "HTTPx2"} {
		test.Run(name, func(test *testing.T) {
			test.Parallel()
			result := rule_testing.RunTypedFiles(
				test,
				ConsistencyNoUppercaseInitialism,
				uppercaseInitialismFiles(
					"subject.ts",
					"function shop() { const "+name+" = 1; return "+name+"; }\nexport const kept = shop();\n",
				),
				"subject.ts",
			)
			rule_testing.ExpectFindings(test, result, "uppercaseInitialismUnspelled")
			if len(result.Diagnostics[0].Fixes) > 0 {
				test.Errorf("a guessed split was offered a rename: %v", result.Diagnostics[0].Fixes)
			}
			if strings.Contains(result.Diagnostics[0].Message.Description, "HttPx2") {
				test.Errorf("a guessed split was named: %q", result.Diagnostics[0].Message.Description)
			}
		})
	}
}

// A name nothing outside the file can name is renamed at every reference; a method, a property, a type, an import
// and anything exported are reported without a rename, and so is a name whose new spelling is taken in the file.
func TestConsistencyNoUppercaseInitialismRenamesWhatTheFileOwns(test *testing.T) {
	test.Parallel()

	renamed := []struct {
		name, source, want string
	}{
		{
			"a parameter",
			"export function read(requestID: string) { return requestID; }\n",
			"export function read(requestId: string) { return requestId; }\n",
		},
		{
			"a local",
			"export function read() { const rowID = 1; return rowID + rowID; }\n",
			"export function read() { const rowId = 1; return rowId + rowId; }\n",
		},
		{
			"a file-local function",
			"function parseURL(value: string) { return value; }\nexport const shown = parseURL('x');\n",
			"function parseUrl(value: string) { return value; }\nexport const shown = parseUrl('x');\n",
		},
		{
			"a listed spelling",
			"export function open() { const SQLiteHandle = 1; return SQLiteHandle; }\n",
			"export function open() { const SqliteHandle = 1; return SqliteHandle; }\n",
		},
		{
			"a version",
			"export function open() { const clientIPv4 = 1; return clientIPv4; }\n",
			"export function open() { const clientIpV4 = 1; return clientIpV4; }\n",
		},
		{
			"an initialism after listed ones",
			"export function open() { const hostAPIOs = 2; return hostAPIOs; }\n",
			"export function open() { const hostApiOs = 2; return hostApiOs; }\n",
		},
	}
	for _, testCase := range renamed {
		test.Run(testCase.name, func(test *testing.T) {
			test.Parallel()
			result := rule_testing.RunTypedFiles(
				test,
				ConsistencyNoUppercaseInitialism,
				uppercaseInitialismFiles("subject.ts", testCase.source),
				"subject.ts",
			)
			rule_testing.ExpectFixedSource(test, result, testCase.want)
		})
	}

	unfixed := []struct {
		name, source string
	}{
		{"an exported function", "export function parseURL(value: string) { return value; }\n"},
		{"an exported constant", "export const HomeURL = 'x';\n"},
		{"a constant exported by a clause", "const HomeURL = 'x';\nexport { HomeURL };\n"},
		{"an exported destructured constant", "export const { id: rowID } = { id: 1 };\n"},
		{"an enum member", "export function read() { enum State { OpenURL } return State.OpenURL; }\n"},
		{"a method", "export class Book { fetchURL(): void {} }\n"},
		{"a class property", "export class Book { pageURL = ''; }\n"},
		{"a parameter property", "export class Book { constructor(private bookID: number) {} }\n"},
		{"a type", "export interface BookID { value: number }\n"},
		{"an import alias", "import { Wire as WireAPI } from 'wire';\nexport type Kept = WireAPI;\n"},
	}
	for _, testCase := range unfixed {
		test.Run(testCase.name, func(test *testing.T) {
			test.Parallel()
			result := rule_testing.RunTypedFiles(
				test,
				ConsistencyNoUppercaseInitialism,
				uppercaseInitialismFiles("subject.ts", testCase.source),
				"subject.ts",
			)
			rule_testing.ExpectFindings(test, result, "uppercaseInitialism")
			for _, diagnostic := range result.Diagnostics {
				if len(diagnostic.Fixes) > 0 {
					test.Errorf("offered a rename: %v", diagnostic.Fixes)
				}
			}
		})
	}
}

// A name whose new spelling is taken where it stands has no rename, and its message says so.
func TestConsistencyNoUppercaseInitialismOffersNoRenameToANameInUse(test *testing.T) {
	test.Parallel()

	result := rule_testing.RunTypedFiles(
		test,
		ConsistencyNoUppercaseInitialism,
		uppercaseInitialismFiles(
			"subject.ts",
			"export function read(rowId: number) { const rowID = rowId; return rowID; }\n",
		),
		"subject.ts",
	)
	rule_testing.ExpectFindings(test, result, "uppercaseInitialismTaken")
	if fixes := result.Diagnostics[0].Fixes; len(fixes) > 0 {
		test.Errorf("offered a rename: %v", fixes)
	}
}

// A file's stem is judged when the project root is known, with no rename, and a name a framework or a tool chooses,
// a locale table among them, is left; with no root, no file name is judged.
func TestConsistencyNoUppercaseInitialismJudgesFileNames(test *testing.T) {
	test.Parallel()

	cases := []struct {
		name     string
		fileName string
		want     []string
	}{
		{"a stem spelling an initialism", "source/GraphQLClient.ts", []string{"uppercaseInitialismFileName"}},
		{"a stem whose split is a guess", "source/ABCart.ts", []string{"uppercaseInitialismFileNameUnspelled"}},
		{"a stem spelled as words", "source/GraphQlClient.ts", nil},
		{"a stem that is a screaming word", "source/IMAGEURL.ts", nil},
		{
			"control, a stem in capitals that spells an initialism",
			"source/APIURL.ts",
			[]string{"uppercaseInitialismFileName"},
		},
		{"a locale table", "source/translations/zh-TW.ts", nil},
		{"a tool's configuration", "source/SQL.config.ts", nil},
	}
	for _, testCase := range cases {
		test.Run(testCase.name, func(test *testing.T) {
			test.Parallel()
			result := rule_testing.RunTypedFilesWithOptionsFor(
				test,
				ConsistencyNoUppercaseInitialism,
				uppercaseInitialismFiles(testCase.fileName, "export const shown = 1;\n"),
				testCase.fileName,
				func(directory string) ProjectRootOptions { return ProjectRootOptions{ProjectRoot: directory} },
			)
			rule_testing.ExpectFindings(test, result, testCase.want...)
			for _, diagnostic := range result.Diagnostics {
				if len(diagnostic.Fixes) > 0 {
					test.Errorf("a file name was offered a rename: %v", diagnostic.Fixes)
				}
			}
		})
	}

	unrooted := rule_testing.RunTypedFiles(
		test,
		ConsistencyNoUppercaseInitialism,
		uppercaseInitialismFiles("source/GraphQLClient.ts", "export const shown = 1;\n"),
		"source/GraphQLClient.ts",
	)
	rule_testing.ExpectClean(test, unrooted)
}

// The message names the name and the spelling word casing gives it, split at the listed initialisms.
func TestConsistencyNoUppercaseInitialismNamesTheSuggestion(test *testing.T) {
	test.Parallel()

	result := rule_testing.RunTypedFiles(
		test,
		ConsistencyNoUppercaseInitialism,
		uppercaseInitialismFiles("subject.ts", "export interface HTTPAPIKey {}\n"),
		"subject.ts",
	)
	rule_testing.ExpectFindings(test, result, "uppercaseInitialism")
	description := result.Diagnostics[0].Message.Description
	if !strings.Contains(description, `Identifier "HTTPAPIKey"`) || !strings.Contains(description, `Use "HttpApiKey"`) {
		test.Errorf("the message reads %q", description)
	}
}

// uppercaseInitialismKindRead is the read that makes a constant a kind, its values read as a union in its own file.
func uppercaseInitialismKindRead(kind string) string {
	return "export type " + kind + "Type = (typeof " + kind + ")[keyof typeof " + kind + "];\n"
}

// A kind's keys and string values are judged, an exported `as const` object its file reads as a value union, and
// every other object literal is left as before: one not asserted `as const`, one never read so, one not exported, and
// one the read keys by another constant's keys. An External kind, by its name, by a read in an External type or by
// an External type in its annotation or `satisfies`, is left, each beside the repro it differs from.
func TestConsistencyNoUppercaseInitialismJudgesKinds(test *testing.T) {
	test.Parallel()

	repro := "export const DeliveryServiceKind = { UPS: 'UPS', Shippo: 'Shippo', USPS: 'USPS' } as const;\n" +
		uppercaseInitialismKindRead("DeliveryServiceKind")
	cases := []struct {
		name   string
		source string
		other  string
		want   []string
	}{
		{"the repro, at its keys and its values", repro, "", []string{"UPS", "'UPS'", "USPS", "'USPS'"}},
		{
			"a kind spelled as words",
			"export const DeliveryServiceKind = " +
				"{ Ups: 'Ups', Shippo: 'Shippo', Usps: 'Usps', IOs: 'IOs' } as const;\n" +
				uppercaseInitialismKindRead("DeliveryServiceKind"),
			"",
			nil,
		},
		{
			"a kind in parentheses that satisfies a type of the project's own, exported by a clause",
			"type Carrier = string;\n" +
				"const CarrierKind = ({ GraphQL: 'GraphQL' } as const) satisfies Record<string, Carrier>;\n" +
				"export { CarrierKind };\n" + uppercaseInitialismKindRead("CarrierKind"),
			"",
			[]string{"GraphQL", "'GraphQL'"},
		},
		{
			"only a key or value with a name's shape",
			"export const ErrorKind = { NOT_FOUND: 'NOT_FOUND', Path: 'a/BB', 'JSONError': 'JsonError', " +
				"Code: 'HTTPCode', Count: 404, IMAGEURL: `IMAGEURL` } as const;\n" +
				uppercaseInitialismKindRead("ErrorKind"),
			"",
			[]string{"'JSONError'", "'HTTPCode'", "IMAGEURL", "`IMAGEURL`"},
		},
		{
			"an External kind by its name",
			"export const DeliveryServiceExternalKind = { UPS: 'UPS', USPS: 'USPS' } as const;\n" +
				uppercaseInitialismKindRead("DeliveryServiceExternalKind"),
			"",
			nil,
		},
		// External goes right before Kind, so a name with External after it, or with External and no Kind, is the
		// project's kind, and so is ExternalKind alone, which names no outside system's thing. The first two are read
		// by a type of the project's, since a paired alias, `DeliveryServiceKindExternalType`, ends in ExternalType.
		{
			"a kind named with External after its Kind",
			"export const DeliveryServiceKindExternal = { UPS: 'UPS', USPS: 'USPS' } as const;\n" +
				"export type DeliveryService = " +
				"(typeof DeliveryServiceKindExternal)[keyof typeof DeliveryServiceKindExternal];\n",
			"",
			[]string{"UPS", "'UPS'", "USPS", "'USPS'"},
		},
		{
			"a kind named External without Kind",
			"export const DeliveryServiceExternal = { UPS: 'UPS' } as const;\n" +
				"export type DeliveryService = (typeof DeliveryServiceExternal)[keyof typeof DeliveryServiceExternal];\n",
			"",
			[]string{"UPS", "'UPS'"},
		},
		{
			"a kind named ExternalKind alone",
			"export const ExternalKind = { UPS: 'UPS' } as const;\n" + uppercaseInitialismKindRead("ExternalKind"),
			"",
			[]string{"UPS", "'UPS'"},
		},
		{
			"an External kind by a read in an External type, after a read of the project's",
			repro + "export type DeliveryServiceExternalType = " +
				"(typeof DeliveryServiceKind)[keyof typeof DeliveryServiceKind];\n",
			"",
			nil,
		},
		{
			"an External kind by a read in an External type, before a read of the project's",
			"export const DeliveryServiceKind = { UPS: 'UPS', USPS: 'USPS' } as const;\n" +
				"export type DeliveryServiceExternalType = " +
				"(typeof DeliveryServiceKind)[keyof typeof DeliveryServiceKind];\n" +
				uppercaseInitialismKindRead("DeliveryServiceKind"),
			"",
			nil,
		},
		{
			"an External kind by its satisfies",
			"type CarrierExternalType = string;\n" +
				"export const CarrierKind = { UPS: 'UPS' } as const satisfies Record<string, CarrierExternalType>;\n" +
				uppercaseInitialismKindRead("CarrierKind"),
			"",
			nil,
		},
		{
			"an External kind by its annotation",
			"type CarrierExternalType = string;\n" +
				"export const CarrierKind: Readonly<Record<'UPS', CarrierExternalType>> = { UPS: 'UPS' } as const;\n" +
				uppercaseInitialismKindRead("CarrierKind"),
			"",
			nil,
		},
		{
			"an object never read as a value union, and one not asserted as const",
			"export const payload = { userID: 1, UPS: 'UPS' };\n" +
				"export const Carriers = { UPS: 'UPS' } as const;\n" +
				"export const Services = { USPS: 'USPS' };\n" + uppercaseInitialismKindRead("Services"),
			"",
			nil,
		},
		{
			"a constant that is not exported",
			"const CarrierKind = { UPS: 'UPS' } as const;\n" + uppercaseInitialismKindRead("CarrierKind"),
			"",
			nil,
		},
		{
			"a read keyed by another constant's keys",
			"export const Labels = { UPS: 'UPS' } as const;\nexport const Keys = { UPS: 1 } as const;\n" +
				"export type Label = (typeof Labels)[keyof typeof Keys];\n",
			"",
			nil,
		},
		{
			"a kind another file declares, judged there",
			"import { CarrierKind } from './carriers';\n" + uppercaseInitialismKindRead("CarrierKind"),
			"export const CarrierKind = { UPS: 'UPS' } as const;\n",
			nil,
		},
	}
	for _, testCase := range cases {
		test.Run(testCase.name, func(test *testing.T) {
			test.Parallel()
			files := uppercaseInitialismFiles("subject.ts", testCase.source)
			if testCase.other != "" {
				files["carriers.ts"] = testCase.other
			}
			result := rule_testing.RunTypedFiles(test, ConsistencyNoUppercaseInitialism, files, "subject.ts")
			covered := []string{}
			for _, diagnostic := range result.Diagnostics {
				covered = append(covered, result.SourceFile.Text()[diagnostic.Range.Pos():diagnostic.Range.End()])
			}
			if !slices.Equal(covered, testCase.want) {
				test.Fatalf("expected findings at %v, got %v", testCase.want, covered)
			}
		})
	}
}

// A kind's finding names the kind, the member and the spelling word casing gives it, and names none where the split
// is a guess. Both name the kind's External name as the remedy for another system's values.
func TestConsistencyNoUppercaseInitialismNamesAKindsSpelling(test *testing.T) {
	test.Parallel()

	result := rule_testing.RunTypedFiles(
		test,
		ConsistencyNoUppercaseInitialism,
		uppercaseInitialismFiles(
			"subject.ts",
			"export const ImageKind = { IMAGEURL: 'USPS' } as const;\n"+uppercaseInitialismKindRead("ImageKind"),
		),
		"subject.ts",
	)
	rule_testing.ExpectFindings(test, result, "uppercaseInitialismKindUnspelled", "uppercaseInitialismKind")
	spelled := result.Diagnostics[1].Message.Description
	if !strings.Contains(spelled, `The kind ImageKind spells "USPS"`) || !strings.Contains(spelled, `Use "Usps"`) {
		test.Errorf("the message reads %q", spelled)
	}
	unspelled := result.Diagnostics[0].Message.Description
	if strings.Contains(unspelled, "Use ") {
		test.Errorf("a guessed split was named: %q", unspelled)
	}
	// An outside system's values, Shippo's `TRANSIT` among them, are kept by naming the kind External, and both
	// findings say so, since respelling them would break the parsing of what that system sends.
	for _, description := range []string{spelled, unspelled} {
		if !strings.Contains(description, "name the kind ImageExternalKind, External right before Kind") {
			test.Errorf("the message names no External remedy: %q", description)
		}
	}
}

// The External name a kind's finding offers puts External right before Kind, whatever order the kind's own name has,
// and is a name rule.IsExternalKindName accepts, even for a kind with no word but its role.
func TestConsistencyNoUppercaseInitialismOffersTheExternalKindName(test *testing.T) {
	test.Parallel()

	for kind, want := range map[string]string{
		"ImageKind":              "ImageExternalKind",
		"HttpMethodKindExternal": "HttpMethodExternalKind",
		"HttpMethodExternal":     "HttpMethodExternalKind",
		"Operator":               "OperatorExternalKind",
		"ExternalKind":           "ExternalExternalKind",
		"Kind":                   "KindExternalKind",
	} {
		if got := externalKindNameOf(kind); got != want || !rule.IsExternalKindName(got) {
			test.Errorf("externalKindNameOf(%q) = %q, want %q, a name IsExternalKindName accepts", kind, got, want)
		}
	}
}
