package nexus

import (
	"slices"
	"strings"
	"testing"

	"github.com/system-inc/cohere/internal/text"
	"github.com/system-inc/cohere/internal/typescript_language/rule_testing"
)

// apiKeySubject is the file each case judges, a module holding a shop's Api.
const apiKeySubject = "source/orders/OrderApi.ts"

// Where the fixture's `paths` map Nexus's modules, and where a look-alike of the shop's own sits.
const (
	apiKeyApiFile       = "libraries/nexus/source/api/Api.ts"
	apiKeyFunctionFile  = "libraries/nexus/source/api/ApiFunction.ts"
	apiKeyLookAlikeFile = "source/framework/Api.ts"
)

// apiKeyApi stands in for Nexus's Api module: what makes an Api and what makes each kind of function.
const apiKeyApi = `
import { ApiFunction } from '@nexus/source/api/ApiFunction';
import { ApiReadFunction } from '@nexus/source/api/ApiReadFunction';
import { ApiReadStreamFunction } from '@nexus/source/api/ApiReadStreamFunction';
import { ApiWriteFunction } from '@nexus/source/api/ApiWriteFunction';
import { ApiWriteStreamFunction } from '@nexus/source/api/ApiWriteStreamFunction';
export interface EntityInterface { readonly table: string }
export interface ApiInterface { readonly [key: string]: ApiFunction | ApiInterface }
export function fromEntity<const Keys extends ApiInterface>(entity: EntityInterface, keys: Keys): Keys { return keys; }
export function group<const Keys extends ApiInterface>(name: string, keys: Keys): Keys { return keys; }
export function described<const Keys extends ApiInterface>(name: string, keys: Keys): Keys { return keys; }
export function read<const Output>(output: Output) { return new ApiReadFunction(output); }
export function readStream<const Output>(output: Output) { return new ApiReadStreamFunction(output); }
export function write<const Output>(output: Output) { return new ApiWriteFunction(output); }
export function writeStream<const Output>(output: Output) { return new ApiWriteStreamFunction(output); }
`

// apiKeyImports opens every case's file.
const apiKeyImports = "import * as Api from '@nexus/source/api/Api';\n" +
	"const Order = { table: 'order' };\nconst Refund = { table: 'refund' };\n"

// apiKeyFiles is the fixture's program with source, below the imports, as the subject.
func apiKeyFiles(source string) map[string]string {
	files := map[string]string{
		"tsconfig.json": apiFunctionExportNameTsconfig,
		apiKeyApiFile:   apiKeyApi,
		apiKeyFunctionFile: "export abstract class ApiFunction {\n    abstract readonly output: unknown;\n}\n" +
			"export class ApiPlainFunction extends ApiFunction { readonly output = 1; }\n",
		apiKeyLookAlikeFile: apiKeyApi,
		"source/orders/OrderFunctions.ts": "import * as Api from '@nexus/source/api/Api';\n" +
			"export const cancelOrder = Api.write(true);\nexport const latestOrder = Api.read('order');\n" +
			"export const RefundApi = Api.fromEntity({ table: 'refund' }, { Create: Api.write(true) });\n",
		apiKeySubject: apiKeyImports + source + "\nexport const used = [Order, Refund];\n",
	}
	for _, class := range []string{
		"ApiReadFunction", "ApiReadStreamFunction", "ApiWriteFunction", "ApiWriteStreamFunction",
	} {
		// Each class has a member of its own, as Nexus's have, so no two are the same type to the checker.
		files["libraries/nexus/source/api/"+class+".ts"] = "import { ApiFunction } from " +
			"'@nexus/source/api/ApiFunction';\n" +
			"export class " + class + "<const Output> extends ApiFunction {\n    readonly is" + class + " = true;\n" +
			"    constructor(readonly output: Output) { super(); }\n}\n"
	}
	return files
}

// orderApi is an Api of an entity with one key in it.
func orderApi(member string) string {
	return "export const OrderApi = Api.fromEntity(Order, { " + member + " });\n"
}

// apiKeyFinding is one finding a case expects: its message's id, the key it covers, and what the message suggests.
type apiKeyFinding struct {
	id       string
	key      string
	suggests string
}

// expectApiKeyFindings checks a case's program compiles, since a value of no type holds no function and would pass for
// the wrong reason, then that the rule reports exactly the findings, in order.
func expectApiKeyFindings(test *testing.T, files map[string]string, want []apiKeyFinding) {
	test.Helper()
	expectFixedProgramTypeChecks(test, files, apiKeySubject, files[apiKeySubject])
	result := rule_testing.RunTypedFiles(test, ConsistencyRequireApiKeyName, files, apiKeySubject)
	if len(want) == 0 {
		rule_testing.ExpectClean(test, result)
		return
	}
	ids := make([]string, 0, len(want))
	for _, finding := range want {
		ids = append(ids, finding.id)
	}
	rule_testing.ExpectFindings(test, result, ids...)
	for index, finding := range want {
		diagnostic := result.Diagnostics[index]
		covered := result.SourceFile.Text()[diagnostic.Range.Pos():diagnostic.Range.End()]
		if text.TrimWhitespace(covered) != finding.key {
			test.Errorf("finding %d covers %q, want %q", index, covered, finding.key)
		}
		if !strings.Contains(diagnostic.Message.Description, finding.suggests) {
			test.Errorf("the message %q doesn't say %q", diagnostic.Message.Description, finding.suggests)
		}
	}
}

// apiKeyCase is a file and what the rule says of it.
type apiKeyCase struct {
	name   string
	source string
	want   []apiKeyFinding
}

// runApiKeyCases runs each case as its own test.
func runApiKeyCases(test *testing.T, cases []apiKeyCase) {
	test.Helper()
	for _, row := range cases {
		test.Run(row.name, func(test *testing.T) {
			test.Parallel()
			expectApiKeyFindings(test, apiKeyFiles(row.source), row.want)
		})
	}
}

// Each mistake a key can make is reported once, on the key, with what to write instead.
func TestConsistencyRequireApiKeyNameReportsEachMistake(test *testing.T) {
	test.Parallel()
	one := func(id string, key string, suggests string) []apiKeyFinding {
		return []apiKeyFinding{{id: id, key: key, suggests: suggests}}
	}
	runApiKeyCases(test, []apiKeyCase{
		{"a write's key that opens small", orderApi("cancel: Api.write(true)"),
			one("requireUpperCamelCase", "cancel", "`Cancel`")},
		{"a read's key with an underscore", orderApi("Ready_ToShip: Api.read(1)"),
			one("requireUpperCamelCase", "Ready_ToShip", "`ReadyToShip`")},
		{"a quoted key with a hyphen", orderApi("'check-out': Api.write(true)"),
			one("requireUpperCamelCase", "'check-out'", "`CheckOut`")},
		{"a nested Api's key that opens small",
			orderApi("refund: Api.fromEntity(Refund, { Create: Api.write(true) })"),
			one("requireUpperCamelCase", "refund", "`Refund`")},
		{"casing before an initialism, both mended by one name", orderApi("readURL: Api.read(1)"),
			one("requireUpperCamelCase", "readURL", "`ReadUrl`")},
		{"a key of capitals and an underscore", orderApi("CANCEL_ALL: Api.write(true)"),
			one("requireUpperCamelCase", "CANCEL_ALL", "`CancelAll`")},
		{"a key that can't be spelled as a name", orderApi("'2': Api.write(true)"),
			one("requireUpperCamelCaseUnspelled", "'2'", "`CheckOut`")},

		{"two functions joined by Or", orderApi("AssignOrUnassign: Api.write(true)"),
			one("noTwoFunctions", "AssignOrUnassign", "`Or`")},
		{"two functions joined by And", orderApi("CancelAndRefund: Api.write(true)"),
			one("noTwoFunctions", "CancelAndRefund", "`And`")},
		{"two functions before a verb misspelled", orderApi("CancleOrRefund: Api.write(true)"),
			one("noTwoFunctions", "CancleOrRefund", "`Or`")},

		{"a write named for a thing", orderApi("Thing: Api.write(true)"), one("requireVerb", "Thing", "`Create`")},
		{"a streamed write named for a thing", orderApi("Thing: Api.writeStream(true)"),
			one("requireVerb", "Thing", "`Create`")},
		{"a write's verb misspelled", orderApi("Publsh: Api.write(true)"),
			one("requireSpelledVerb", "Publsh", "`Publish`")},
		{"a misspelled verb with a word after it", orderApi("PublshDraft: Api.write(true)"),
			one("requireSpelledVerb", "PublshDraft", "`PublishDraft`")},
		{"a slip near two verbs", orderApi("AproveAll: Api.write(true)"),
			one("requireSpelledVerbEither", "AproveAll", "`ApproveAll` or `ProveAll`")},
		{"a slip near only a rare verb", orderApi("Forkk: Api.write(true)"),
			one("requireSpelledVerbUnnamed", "Forkk", "Check its spelling")},
		{"a write's verb in another form", orderApi("CancelledToday: Api.write(true)"),
			one("requirePlainVerb", "CancelledToday", "`CancelToday`")},
		{"a write named for the thing a verb makes", orderApi("Checkout: Api.write(true)"),
			one("requireVerbApart", "Checkout", "`CheckOut`")},

		{"a read that goes on after Read", orderApi("ReadLatest: Api.read(1)"),
			one("requireNameOfWhatIsRead", "ReadLatest", "`Latest`")},
		{"a streamed read that goes on after List", orderApi("ListStale: Api.readStream(1)"),
			one("requireNameOfWhatIsRead", "ListStale", "`Stale`")},
		{"a read that goes on to a key the Api has",
			orderApi("Latest: Api.read(1), ReadLatest: Api.read(2)"),
			one("requireNameOfWhatIsReadTaken", "ReadLatest", "already has that key")},
	})
}

// Each neighbor of a mistake is left alone: what a read may be named that a write may not, words that only open as
// Read, List, Or and And do, and the things the rule misses on purpose.
func TestConsistencyRequireApiKeyNameStaysQuiet(test *testing.T) {
	test.Parallel()
	quiet := func(name string, source string) apiKeyCase { return apiKeyCase{name: name, source: source} }
	runApiKeyCases(test, []apiKeyCase{
		quiet("the plain keys of an Api", orderApi("Read: Api.read(1), List: Api.read(2), Cancel: Api.write(true), "+
			"Refund: Api.fromEntity(Refund, { Create: Api.write(true) })")),
		quiet("a verb of two words", orderApi("CheckOut: Api.write(true), SignIn: Api.writeStream(true)")),
		quiet("reads named for what you get", orderApi("ReadyToShip: Api.read(1), Listing: Api.read(2), "+
			"Latest: Api.readStream(3), Exists: Api.read(4), Checkout: Api.read(5)")),
		quiet("a read whose thing holds And", orderApi("TermsAndConditions: Api.read(1), ProfitOrLoss: Api.read(2)")),
		quiet("a write whose words only open as Or and And", orderApi("SortOrders: Api.write(true), "+
			"SyncAndroid: Api.write(true)")),
		quiet("a write named for a thing that is a verb too", orderApi("Order: Api.write(true)")),
		quiet("a verb no dictionary has", orderApi("Upsert: Api.write(true), Unarchive: Api.write(true), "+
			"Slugify: Api.write(true)")),
		quiet("a word nobody knows", orderApi("Xyzzyx: Api.write(true)")),
		quiet("a nested Api named for a thing", orderApi("Thing: Api.group('Thing', { Read: Api.read(1) })")),
		quiet("a key on a listed brand", orderApi("iMessage: Api.group('iMessage', { Read: Api.read(1) }), "+
			"iMessageThing: Api.write(true)")),
		quiet("an initialism in capitals, which another rule reports",
			orderApi("ReadURL: Api.read(1), CANCEL: Api.write(true), URLThing: Api.write(true)")),
		quiet("a function of neither kind", "import { ApiPlainFunction } from '@nexus/source/api/ApiFunction';\n"+
			orderApi("Thing: new ApiPlainFunction()")),
		quiet("a value typed any", "declare const anything: any;\n"+orderApi("Thing: anything")),
		quiet("a read with a number after it", orderApi("Read2: Api.read(1)")),
		quiet("keys that open on a letter English has no word with",
			orderApi("ÉThing: Api.write(true), ÉReadLatest: Api.read(1), É: Api.read(2), Ü: Api.write(true)")),
		quiet("a class of the shop's own named as a write is",
			"import { ApiPlainFunction } from '@nexus/source/api/ApiFunction';\n"+
				"class ApiWriteFunction extends ApiPlainFunction {}\n"+orderApi("Thing: new ApiWriteFunction()")),
		quiet("a getter", orderApi("get Thing() { return Api.write(true); }")),
		quiet("a key computed from a value",
			"const key = 'thing';\n"+orderApi("[key]: Api.write(true)")),
		quiet("the object of another function of the Api module",
			"export const Described = Api.described('Orders', { thing: Api.write(true) });\n"),
		quiet("an object with no Api about it", "export const functions = { thing: Api.write(true) };\n"),
	})
}

// What an Api is, and what a key holds, are told by where Nexus declares them, however the file reaches them, and by
// nothing else.
func TestConsistencyRequireApiKeyNameReadsNexusHoweverItIsReached(test *testing.T) {
	test.Parallel()
	thing := []apiKeyFinding{{id: "requireVerb", key: "Thing"}}
	runApiKeyCases(test, []apiKeyCase{
		{"through a group", "export const OrdersApi = Api.group('Orders', { Thing: Api.write(true) });\n", thing},
		{"in an Api nested in another", orderApi("Refund: Api.fromEntity(Refund, { Thing: Api.write(true) })"), thing},
		{"by a named import under another name",
			"import { fromEntity as entityApi, write as change } from '@nexus/source/api/Api';\n" +
				"export const OrderApi = entityApi(Order, { Thing: change(true) });\n", thing},
		{"in parentheses", "export const OrderApi = (Api.fromEntity)(Order, ({ Thing: Api.write(true) }));\n", thing},
		{"by a const of another file, a write and a read",
			"import { cancelOrder, latestOrder } from './OrderFunctions';\n" +
				orderApi("Thing: cancelOrder, Other: latestOrder"), thing},
		{"by a shorthand key", "const Thing = Api.write(true);\n" + orderApi("Thing"), thing},
		{"by a class of the shop's own that extends a write",
			"import { ApiWriteFunction } from '@nexus/source/api/ApiWriteFunction';\n" +
				"class LoggedWrite extends ApiWriteFunction<boolean> {}\n" +
				orderApi("Thing: new LoggedWrite(true)"), thing},
		{"by a nested Api of another file, which is a thing",
			"import { RefundApi } from './OrderFunctions';\n" + orderApi("Thing: RefundApi"), nil},
		{"by another module's functions of the same names",
			"import * as Other from '../framework/Api';\n" +
				"export const OtherApi = Other.fromEntity(Order, { Thing: Other.write(true), thing: Api.write(true) });\n",
			nil},
	})
}

// apiKeyEveryMistake is one Api's keys with a mistake of every kind, some of which both rules could report.
const apiKeyEveryMistake = "readURL: Api.read(1), ReadURL: Api.read(2), CANCEL: Api.write(true), " +
	"cancel: Api.write(true), Form_Cancel: Api.write(true), URLThing: Api.write(true), Thing: Api.write(true), " +
	"ReadURLOrId: Api.write(true), ABCart: Api.write(true), Create: Api.write(true)"

// nexus/consistency-no-uppercase-initialism reports the keys spelled in capitals, and between it and this rule each
// mistaken key has exactly one finding.
func TestConsistencyRequireApiKeyNameSharesAKeyWithTheInitialismRule(test *testing.T) {
	test.Parallel()
	files := apiKeyFiles(orderApi(apiKeyEveryMistake))
	expectFixedProgramTypeChecks(test, files, apiKeySubject, files[apiKeySubject])
	covered := func(result rule_testing.Result) []string {
		keys := []string{}
		for _, diagnostic := range result.Diagnostics {
			keys = append(keys, text.TrimWhitespace(
				result.SourceFile.Text()[diagnostic.Range.Pos():diagnostic.Range.End()]))
		}
		return keys
	}
	named := covered(rule_testing.RunTypedFiles(test, ConsistencyRequireApiKeyName, files, apiKeySubject))
	if want := []string{"readURL", "cancel", "Form_Cancel", "Thing"}; !slices.Equal(named, want) {
		test.Errorf("this rule reports %v, want %v", named, want)
	}
	spelled := covered(rule_testing.RunTypedFiles(test, ConsistencyNoUppercaseInitialism, files, apiKeySubject))
	if want := []string{"ReadURL", "CANCEL", "URLThing", "ReadURLOrId", "ABCart"}; !slices.Equal(spelled, want) {
		test.Errorf("the initialism rule reports %v, want %v", spelled, want)
	}
}

// An initialism in an Api's key is told its spelling, and the keys of any other object are left as they were.
func TestConsistencyNoUppercaseInitialismJudgesAnApisKeys(test *testing.T) {
	test.Parallel()
	for _, row := range []struct {
		name   string
		source string
		id     string
		says   string
	}{
		{"a certain spelling", orderApi("ReadURL: Api.read(1)"), "uppercaseInitialismApiKey", `Use "ReadUrl"`},
		{"a screaming word", orderApi("CANCEL: Api.write(true)"), "uppercaseInitialismApiKey", `Use "Cancel"`},
		{"a guess", orderApi("ABCart: Api.read(1)"), "uppercaseInitialismApiKeyUnspelled", `"ABCart"`},
		{"an object with no Api about it", "export const functions = { ReadURL: Api.read(1) };\n", "", ""},
		{"a key spelled as words", orderApi("ReadUrl: Api.read(1)"), "", ""},
	} {
		test.Run(row.name, func(test *testing.T) {
			test.Parallel()
			files := apiKeyFiles(row.source)
			result := rule_testing.RunTypedFiles(test, ConsistencyNoUppercaseInitialism, files, apiKeySubject)
			if row.id == "" {
				rule_testing.ExpectClean(test, result)
				return
			}
			rule_testing.ExpectFindings(test, result, row.id)
			if !strings.Contains(result.Diagnostics[0].Message.Description, row.says) {
				test.Errorf("the message %q doesn't say %q", result.Diagnostics[0].Message.Description, row.says)
			}
		})
	}
}
