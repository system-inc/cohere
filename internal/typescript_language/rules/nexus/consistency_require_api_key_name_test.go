package nexus

import (
	"slices"
	"strings"
	"testing"

	"github.com/system-inc/cohere/internal/text"
	"github.com/system-inc/cohere/internal/typescript_language/rule_testing"
)

// apiKeysWrapped are the ways an Api's object can be written in place with something about it, each around `<keys>`.
var apiKeysWrapped = map[string]string{
	"in parentheses":             "({ <keys> })",
	"as const":                   "{ <keys> } as const",
	"as const, written in front": "<const>{ <keys> }",
	"as a type":                  "{ <keys> } as ApiInterface",
	"with satisfies":             "{ <keys> } satisfies ApiInterface",
	"as const, then satisfies":   "{ <keys> } as const satisfies ApiInterface",
	"satisfies, then as a type, in parentheses": "(({ <keys> }) satisfies ApiInterface) as ApiInterface",
}

// wrappedOrderApi is an Api whose object is written as argument, beside the type some ways of writing it name.
func wrappedOrderApi(argument string) string {
	return "import type { ApiInterface } from '@nexus/source/api/ApiTree';\n" +
		"export const OrderApi = Api.fromEntity(Order, " + argument + ");\nexport type Keys = ApiInterface;\n"
}

// apiKeySubject is the file each case judges, a module holding a shop's Api.
const apiKeySubject = "source/orders/OrderApi.ts"

// Where the fixture's `paths` map Nexus's modules, and where a look-alike of the shop's own sits.
const (
	apiKeyApiFile       = "libraries/nexus/source/api/Api.ts"
	apiKeyTreeFile      = "libraries/nexus/source/api/ApiTree.ts"
	apiKeyFunctionFile  = "libraries/nexus/source/api/ApiFunction.ts"
	apiKeyLookAlikeFile = "source/framework/Api.ts"
)

// apiKeyTree stands in for the module Nexus's Api takes its makers from, where each has a name of its own.
const apiKeyTree = `
import { ApiFunction } from '@nexus/source/api/ApiFunction';
export interface EntityInterface { readonly table: string }
export interface PlacementInterface { readonly within: string }
export interface ApiInterface { readonly [key: string]: ApiFunction | ApiInterface }
export function entityTree<const Keys extends ApiInterface>(
    entity: EntityInterface, keys: Keys, placement?: PlacementInterface,
): Keys { return keys; }
export function groupTree<const Keys extends ApiInterface>(
    name: string, keys: Keys, placement?: PlacementInterface,
): Keys { return keys; }
`

// apiKeyApi stands in for Nexus's Api module: what makes an Api, each a const over a function of another module, and
// what makes each kind of function.
const apiKeyApi = `
import { entityTree, groupTree } from '@nexus/source/api/ApiTree';
import { ApiReadFunction } from '@nexus/source/api/ApiReadFunction';
import { ApiReadStreamFunction } from '@nexus/source/api/ApiReadStreamFunction';
import { ApiWriteFunction } from '@nexus/source/api/ApiWriteFunction';
import { ApiWriteStreamFunction } from '@nexus/source/api/ApiWriteStreamFunction';
export const fromEntity = entityTree;
export const group = groupTree;
export const described = groupTree;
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
		apiKeyTreeFile:  apiKeyTree,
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
		// Asserted by hand, so the documentation's clean file is the one written for it
		// (TestConsistencyRequireApiKeyNameShowsAReaderWhatItAsks).
		if len(result.Diagnostics) != 0 {
			test.Fatalf("the rule reported %v", result.MessageIds())
		}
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

// The documentation shows the shortest file with a finding the rule's tests record, and the shortest without one. These
// two are written for a reader: one key wrong, then the same Api named well.
func TestConsistencyRequireApiKeyNameShowsAReaderWhatItAsks(test *testing.T) {
	test.Parallel()
	shown := func(functions string) rule_testing.Result {
		files := apiKeyFiles("")
		files[apiKeySubject] = "import * as Api from '@nexus/source/api/Api';\nconst Order = { table: 'order' };\n" +
			"export const OrderApi = Api.fromEntity(Order, {\n" + functions + "});\n"
		expectFixedProgramTypeChecks(test, files, apiKeySubject, files[apiKeySubject])
		return rule_testing.RunTypedFiles(test, ConsistencyRequireApiKeyName, files, apiKeySubject)
	}
	rule_testing.ExpectFindings(test, shown("    cancel: Api.write({ description: 'Cancels an order.' }),\n"),
		"requireUpperCamelCase")
	rule_testing.ExpectClean(test, shown("    Read: Api.read({ description: 'Reads an order.' }),\n"+
		"    Newest: Api.read({ description: 'Reads the order placed last.' }),\n"+
		"    Cancel: Api.write({ description: 'Cancels an order.' }),\n"))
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
		{"a read's key with an underscore", orderApi("Ready_ToPrint: Api.read(1)"),
			one("requireUpperCamelCase", "Ready_ToPrint", "`ReadyToPrint`")},
		{"a quoted key with a hyphen", orderApi("'check-out': Api.write(true)"),
			one("requireUpperCamelCase", "'check-out'", "`CheckOut`")},
		{"a nested Api's key that opens small",
			orderApi("refund: Api.fromEntity(Refund, { Create: Api.write(true) })"),
			one("requireUpperCamelCase", "refund", "`Refund`")},
		{"casing before an initialism, both mended by one name", orderApi("cancelURL: Api.write(true)"),
			one("requireUpperCamelCase", "cancelURL", "`CancelUrl`")},
		{"a key of capitals and an underscore", orderApi("CANCEL_ALL: Api.write(true)"),
			one("requireUpperCamelCase", "CANCEL_ALL", "`CancelAll`")},
		{"a key that opens on a number", orderApi("'2ndAttempt': Api.write(true)"),
			one("requireUpperCamelCaseUnspelled", "'2ndAttempt'", "`CheckOut`")},
		{"a key whose spelling Nexus would refuse", orderApi("x_postDraft: Api.write(true)"),
			one("requireUpperCamelCaseUnspelled", "x_postDraft", "`CheckOut`")},
		{"a key as a brand's owner spells it", orderApi("iMessage: Api.group('iMessage', { Read: Api.read(1) })"),
			one("requireUpperCamelCaseUnspelled", "iMessage", "`CheckOut`")},

		{"two functions joined by Or", orderApi("AssignOrUnassign: Api.write(true)"),
			one("noTwoFunctions", "AssignOrUnassign", "`Or`")},
		{"two functions joined by And", orderApi("CancelAndRefund: Api.write(true)"),
			one("noTwoFunctions", "CancelAndRefund", "`And`")},
		{"two functions before a verb misspelled", orderApi("CancleOrRefund: Api.write(true)"),
			one("noTwoFunctions", "CancleOrRefund", "`Or`")},

		{"two functions, the second a verb under a prefix", orderApi("TagOrUntagAll: Api.write(true)"),
			one("noTwoFunctions", "TagOrUntagAll", "`Or`")},

		{"a quality alone", orderApi("Deep: Api.write(true)"), one("requireVerb", "Deep", "`Create`")},
		{"a quality before a thing", orderApi("DeepShelf: Api.write(true)"),
			one("requireVerb", "DeepShelf", "`Create`")},
		{"a quality before a small word", orderApi("DeepDown: Api.write(true)"),
			one("requireVerb", "DeepDown", "`Create`")},
		{"a thing before a verb", orderApi("LibraryPrint: Api.write(true)"),
			one("requireVerb", "LibraryPrint", "`Create`")},
		{"a thing that only ends as a verb and a small word", orderApi("Carton: Api.write(true)"),
			one("requireVerb", "Carton", "`Create`")},
		{"a British verb in another form", orderApi("Favourited: Api.write(true)"),
			one("requirePlainVerb", "Favourited", "`Favourite`")},

		{"a write named for a thing", orderApi("Thing: Api.write(true)"), one("requireVerb", "Thing", "`Create`")},
		{"a streamed write named for a thing", orderApi("Thing: Api.writeStream(true)"),
			one("requireVerb", "Thing", "`Create`")},
		{"a write's verb misspelled", orderApi("Publsh: Api.write(true)"),
			one("requireSpelledVerb", "Publsh", "`Publish`")},
		{"a misspelled verb with a word after it", orderApi("PublshDraft: Api.write(true)"),
			one("requireSpelledVerb", "PublshDraft", "`PublishDraft`")},
		{"a slip near two verbs, one of them what programs do", orderApi("AproveAll: Api.write(true)"),
			one("requireSpelledVerb", "AproveAll", "mean `ApproveAll`?")},
		{"a verb run together before another verb", orderApi("BackupDelete: Api.write(true)"),
			one("requireVerbFirstAlone", "BackupDelete", "does: `DeleteBackup`.")},
		{"one no dictionary has as a thing", orderApi("LoginUpdate: Api.write(true)"),
			one("requireVerbFirstAlone", "LoginUpdate", "does: `UpdateLogin`.")},
		{"another, before a verb that names a thing as often", orderApi("CleanupReport: Api.write(true)"),
			one("requireVerbApart", "CleanupReport", "`CleanUpReport`")},
		{"a verb and a small word that are no verb, before a verb", orderApi("TimeoutReset: Api.write(true)"),
			one("requireVerbFirstAlone", "TimeoutReset", "does: `ResetTimeout`.")},
		{"a thing that is a verb's form too, before a verb", orderApi("MeetingCancel: Api.write(true)"),
			one("requireVerbFirstAlone", "MeetingCancel", "does: `CancelMeeting`.")},
		{"a verb's form before another verb", orderApi("NotesUpdate: Api.write(true)"),
			one("requireVerbFirst", "NotesUpdate", "write `UpdateNotes`. If `Note` is, write `NoteUpdate`.")},
		{"a verb's form that is a quality too, before a verb that names a thing as often",
			orderApi("CancelledOrder: Api.write(true)"),
			one("requirePlainVerb", "CancelledOrder", "`CancelOrder`")},
		{"a thing that is a verb's form too, in a longer thing's name", orderApi("MeetingRoom: Api.write(true)"),
			one("requireVerb", "MeetingRoom", "`Create`")},
		{"a thing that is a verb's form too, alone", orderApi("Meeting: Api.write(true)"),
			one("requirePlainVerb", "Meeting", "`Meet`")},
		{"a verb run together before a thing that is a verb too", orderApi("CheckoutOrder: Api.write(true)"),
			one("requireVerbApart", "CheckoutOrder", "`CheckOutOrder`")},
		{"a plural before a verb that says how something is too", orderApi("ShelvesClear: Api.write(true)"),
			one("requireVerbFirst", "ShelvesClear", "write `ClearShelves`. If `Shelve` is, write `ShelveClear`.")},
		{"a verb's form before its particle", orderApi("LoggedOut: Api.write(true)"),
			one("requirePlainVerb", "LoggedOut", "`LogOut`")},
		{"an Api placed in another, whose placement holds no key",
			"export const OrderApi = Api.fromEntity(Order, { Thing: Api.write(true) }, { within: 'chat_room' });\n",
			one("requireVerb", "Thing", "`Create`")},
		{"a group placed in another",
			"export const OrdersApi = Api.group('Orders', { Thing: Api.write(true) }, { within: 'chat_room' });\n",
			one("requireVerb", "Thing", "`Create`")},
		{"a write's verb in another form", orderApi("CancelledToday: Api.write(true)"),
			one("requirePlainVerb", "CancelledToday", "`CancelToday`")},
		{"a write named for the thing a verb makes", orderApi("Checkout: Api.write(true)"),
			one("requireVerbApart", "Checkout", "`CheckOut`")},

		{"a read that goes on after Read", orderApi("ReadNewest: Api.read(1)"),
			one("requireNameOfWhatIsRead", "ReadNewest", "`Newest`")},
		{"a streamed read that goes on after List", orderApi("ListExpired: Api.readStream(1)"),
			one("requireNameOfWhatIsRead", "ListExpired", "`Expired`")},
		{"a thing whose own name opens with Read, which nothing tells apart", orderApi("ReadReceipts: Api.read(1)"),
			one("requireNameOfWhatIsRead", "ReadReceipts", "`Receipts`")},
		{"a write's verb of four letters with two swapped", orderApi("LsitAll: Api.write(true)"),
			one("requireSpelledVerbEither", "LsitAll", "`ListAll` or `SlitAll`")},
		{"a read that goes on to a key the Api has",
			orderApi("Newest: Api.read(1), ReadNewest: Api.read(2)"),
			one("requireNameOfWhatIsReadTaken", "ReadNewest", "already has that key")},
	})
}

// A name is told only where the rule accepts it and the Api has no key of it yet. A name with a mistake of its own is
// followed to the one that mends both, and where none is left the message gives none.
func TestConsistencyRequireApiKeyNameTellsOnlyANameItAccepts(test *testing.T) {
	test.Parallel()
	for _, row := range []struct {
		name    string
		members string
		id      string
		key     string
		says    string
		unsaid  string
	}{
		{"a read cased and shortened at once", "readNewest: Api.read(1)",
			"requireUpperCamelCaseRenamed", "readNewest", "does: `Newest`.", "`ReadNewest`"},
		{"a write cased and in its plain form at once", "cancelled: Api.write(true)",
			"requireUpperCamelCaseRenamed", "cancelled", "does: `Cancel`.", "`Cancelled`"},
		{"a write cased, near two verbs", "lsitAll: Api.write(true)",
			"requireUpperCamelCaseUnspelled", "lsitAll", "`CheckOut`", "`LsitAll`"},
		{"a write cased that no name mends", "thing: Api.write(true)",
			"requireUpperCamelCaseUnspelled", "thing", "`CheckOut`", "`Thing`"},
		{"a read cased that no name mends", "readById: Api.read(1)",
			"requireUpperCamelCaseUnspelled", "readById", "`CheckOut`", "`ReadById`"},
		{"a cased name another rule refuses", "'fetch-order': Api.write(true)",
			"requireUpperCamelCaseUnspelled", "'fetch-order'", "`CheckOut`", "`FetchOrder`"},
		{"a cased name the Api has", "cancel: Api.write(true), Cancel: Api.write(true)",
			"requireUpperCamelCaseUnspelled", "cancel", "`CheckOut`", "`Cancel`"},
		{"a read after a read", "ReadListNewest: Api.read(1)",
			"requireNameOfWhatIsRead", "ReadListNewest", "Is it `Newest`?", "`ListNewest`"},
		{"a plain form the Api has", "Cancelled: Api.write(true), Cancel: Api.write(true)",
			"requirePlainVerbUnnamed", "Cancelled", "as in `Create`", "`: `Cancel`"},
		{"a verb apart the Api has", "Checkout: Api.write(true), CheckOut: Api.write(true)",
			"requireVerb", "Checkout", "Open it with a verb", "`CheckOut`"},
		{"a verb brought first the Api has", "MeetingCancel: Api.write(true), CancelMeeting: Api.write(true)",
			"requireVerb", "MeetingCancel", "Open it with a verb", "`CancelMeeting`"},
		{"two readings, one of which the Api has", "NotesUpdate: Api.write(true), UpdateNotes: Api.write(true)",
			"requireVerbFirstAlone", "NotesUpdate", "does: `NoteUpdate`.", "`UpdateNotes`"},
		{"two readings, both of which the Api has",
			"NotesUpdate: Api.write(true), UpdateNotes: Api.write(true), NoteUpdate: Api.write(true)",
			"requirePlainVerbUnnamed", "NotesUpdate", "as in `Create`", "`NoteUpdate`"},
		{"a spelling the Api has", "Publsh: Api.write(true), Publish: Api.write(true)",
			"requireSpelledVerbUnnamed", "Publsh", "Open it with a verb", "`Publish`"},
		{"two spellings, one of which the Api has", "Lsit: Api.write(true), List: Api.write(true)",
			"requireSpelledVerb", "Lsit", "mean `Slit`?", "`List`"},
	} {
		test.Run(row.name, func(test *testing.T) {
			test.Parallel()
			files := apiKeyFiles(orderApi(row.members))
			expectApiKeyFindings(test, files, []apiKeyFinding{{id: row.id, key: row.key, suggests: row.says}})
			result := rule_testing.RunTypedFiles(test, ConsistencyRequireApiKeyName, files, apiKeySubject)
			if said := result.Diagnostics[0].Message.Description; strings.Contains(said, row.unsaid) {
				test.Errorf("the message %q says %q", said, row.unsaid)
			}
		})
	}
}

// What follows `Read` or `List` is asked about where it can be a thing's name, and never where it opens with a small
// word that can't.
func TestConsistencyRequireApiKeyNameAsksForTheThingRead(test *testing.T) {
	test.Parallel()
	for _, word := range apiKeyNoNames {
		key := "List" + word + "Shelf"
		expectApiKeyFindings(test, apiKeyFiles(orderApi(key+": Api.read(1)")), []apiKeyFinding{{
			id: "requireNameOfWhatIsReadUnnamed", key: key, suggests: "the thing you get, as in `Newest`",
		}})
	}
	for _, key := range []string{"ListBeforeNoon", "ReadViaPartner", "ListPerShelf", "ReadById", "ListAll", "ReadMe"} {
		expectApiKeyFindings(test, apiKeyFiles(orderApi(key+": Api.read(1)")), []apiKeyFinding{{
			id: "requireNameOfWhatIsReadUnnamed", key: key, suggests: "the thing you get, as in `Newest`",
		}})
	}
	for _, name := range []string{
		"Inbox", "Allowances", "Onboarding", "Tomorrow", "Afternoon", "Overdue", "Percentages", "About",
		"OutsideTemperature",
	} {
		expectApiKeyFindings(test, apiKeyFiles(orderApi("Read"+name+": Api.read(1)")), []apiKeyFinding{{
			id: "requireNameOfWhatIsRead", key: "Read" + name, suggests: "Is it `" + name + "`?",
		}})
	}
}

// Each neighbor of a mistake is left alone: what a read may be named that a write may not, words that only open as
// Read, List, Or and And do, and the things the rule misses on purpose.
func TestConsistencyRequireApiKeyNameStaysQuiet(test *testing.T) {
	test.Parallel()
	quiet := func(name string, source string) apiKeyCase { return apiKeyCase{name: name, source: source} }
	runApiKeyCases(test, []apiKeyCase{
		quiet("the plain keys of an Api", orderApi("Read: Api.read(1), List: Api.read(2), "+
			"Cancel: Api.write(true), Refund: Api.fromEntity(Refund, { Create: Api.write(true) })")),
		quiet("a verb of two words", orderApi("CheckOut: Api.write(true), PlugIn: Api.writeStream(true)")),
		quiet("reads named for what you get", orderApi("ReadyToPrint: Api.read(1), Listing: Api.read(2), "+
			"Newest: Api.readStream(3), Exists: Api.read(4), Checkout: Api.read(5)")),
		quiet("a read whose thing holds And", orderApi("TermsAndConditions: Api.read(1), ProfitOrLoss: Api.read(2)")),
		quiet("a write whose words only open as Or and And", orderApi("SortOrders: Api.write(true), "+
			"SyncAndroid: Api.write(true)")),
		quiet("And further on, in a thing's name or not", orderApi("PrintBlackAndWhite: Api.write(true), "+
			"SaveOrderAndClose: Api.write(true)")),
		quiet("And before a word that is no verb", orderApi("SyncAndThings: Api.write(true), "+
			"PageAndBack: Api.write(true), CleanAnd: Api.write(true)")),
		quiet("a quality before a verb", orderApi("DeepClone: Api.write(true), ForcedRefresh: Api.write(true), "+
			"DeepUnarchive: Api.write(true)")),
		quiet("a British spelling of a verb", orderApi("Favourite: Api.write(true), "+
			"FavouriteOrder: Api.write(true)")),
		quiet("a plural that is no verb's form, before a verb", orderApi("LibrariesPrint: Api.write(true)")),
		quiet("a write named for a thing that is a verb too", orderApi("Order: Api.write(true)")),
		quiet("a verb no dictionary has", orderApi("Upsert: Api.write(true), Unarchive: Api.write(true), "+
			"Slugify: Api.write(true)")),
		quiet("verbs of software's that a dictionary has as things", orderApi("TriageTicket: Api.write(true), "+
			"Favorite: Api.write(true), CheckpointRun: Api.write(true)")),
		quiet("a verb the boolean rule knows and a dictionary has as a thing",
			orderApi("UppercaseTitle: Api.write(true)")),
		quiet("initials, each one letter from a verb", orderApi("OtpSend: Api.write(true), "+
			"SeoRefresh: Api.write(true), SsnVerify: Api.write(true), ErpSync: Api.write(true)")),
		quiet("initials of four letters", orderApi("TotpEnroll: Api.write(true), IbanVerify: Api.write(true), "+
			"SamlConnect: Api.write(true)")),
		quiet("a thing whose name opens with Read, by another word", orderApi("SeenReceipts: Api.read(1), "+
			"SeenStatus: Api.read(2), CatalogPrice: Api.read(3)")),
		quiet("a word with a number in it", orderApi("E2eRun: Api.write(true), Thing2All: Api.write(true)")),
		quiet("a name near only a rare verb", orderApi("VimeoSync: Api.write(true)")),
		quiet("a word nobody knows", orderApi("Xyzzyx: Api.write(true)")),
		quiet("a nested Api named for a thing", orderApi("Thing: Api.group('Thing', { Read: Api.read(1) })")),
		quiet("a key Nexus refuses itself", orderApi("XThing: Api.write(true), ReadXPost: Api.read(1)")),
		quiet("an initialism in capitals, which another rule reports",
			orderApi("ReadURL: Api.read(1), CANCEL: Api.write(true), URLThing: Api.write(true)")),
		quiet("a function of neither kind", "import { ApiPlainFunction } from '@nexus/source/api/ApiFunction';\n"+
			orderApi("Thing: new ApiPlainFunction()")),
		quiet("a value typed any", "declare const anything: any;\n"+orderApi("Thing: anything")),
		quiet("a read with a number after it", orderApi("Read2: Api.read(1)")),
		quiet("a write that opens on a letter and a number", orderApi("B2Order: Api.write(true)")),
		quiet("keys that open on a letter English has no word with",
			orderApi("ÉThing: Api.write(true), ÉReadNewest: Api.read(1), É: Api.read(2), Ü: Api.write(true)")),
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
		{"by makers of the shop's own",
			"import { ApiWriteFunction } from '@nexus/source/api/ApiWriteFunction';\n" +
				"const ShopApi = { write: (output: boolean) => new ApiWriteFunction(output) };\n" +
				orderApi("Thing: ShopApi.write(true)"), thing},
		{"by a maker in parentheses", "export const OrderApi = (Api.fromEntity)(Order, { Thing: Api.write(true) });\n",
			thing},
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
				"export const OtherApi = Other.fromEntity(Order, " +
				"{ Thing: Other.write(true), thing: Api.write(true) });\n",
			nil},
	})
}

// Something written about an Api's object leaves its keys judged, by this rule and by the initialism rule.
func TestConsistencyRequireApiKeyNameReadsAnObjectThroughWhatIsAboutIt(test *testing.T) {
	test.Parallel()
	for name, argument := range apiKeysWrapped {
		test.Run(name, func(test *testing.T) {
			test.Parallel()
			source := wrappedOrderApi(strings.Replace(argument, "<keys>", "Thing: Api.write(true)", 1))
			expectApiKeyFindings(test, apiKeyFiles(source), []apiKeyFinding{{id: "requireVerb", key: "Thing"}})
		})
	}
}

// The same for an initialism in capitals.
func TestConsistencyNoUppercaseInitialismReadsAnApisKeysThroughWhatIsAboutThem(test *testing.T) {
	test.Parallel()
	for name, argument := range apiKeysWrapped {
		test.Run(name, func(test *testing.T) {
			test.Parallel()
			files := apiKeyFiles(wrappedOrderApi(strings.Replace(argument, "<keys>", "ReadURL: Api.read(1)", 1)))
			expectFixedProgramTypeChecks(test, files, apiKeySubject, files[apiKeySubject])
			result := rule_testing.RunTypedFiles(test, ConsistencyNoUppercaseInitialism, files, apiKeySubject)
			rule_testing.ExpectFindings(test, result, "uppercaseInitialismApiKey")
		})
	}
}

// An object made elsewhere and handed over by its name is read by neither rule, with or without something about it.
func TestConsistencyRequireApiKeyNameLeavesAnObjectMadeElsewhere(test *testing.T) {
	test.Parallel()
	for _, argument := range []string{"keys", "(keys)", "keys as ApiInterface", "keys satisfies ApiInterface"} {
		test.Run(argument, func(test *testing.T) {
			test.Parallel()
			files := apiKeyFiles("const keys = { Thing: Api.write(true), ReadURL: Api.read(1) } as const;\n" +
				wrappedOrderApi(argument))
			expectApiKeyFindings(test, files, nil)
			result := rule_testing.RunTypedFiles(test, ConsistencyNoUppercaseInitialism, files, apiKeySubject)
			if len(result.Diagnostics) != 0 {
				test.Errorf("the initialism rule reported %v", result.MessageIds())
			}
		})
	}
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
		{"a spelling Nexus would refuse", orderApi("XPostURL: Api.read(1)"), "uppercaseInitialismApiKeyUnspelled",
			`"XPostURL"`},
		{"an object with no Api about it", "export const functions = { ReadURL: Api.read(1) };\n", "", ""},
		{"the object another call takes",
			"export const Described = Api.described('Orders', { ReadURL: Api.read(1) });\n", "", ""},
		{"where an Api is placed",
			"export const OrderApi = Api.fromEntity(Order, { Read: Api.read(1) }, { within: 'CHAT' });\n", "", ""},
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

// Nexus's Api may export its makers as consts over another module's functions, as the fixture has them, or export those
// functions under its own names, and a file calls the same two either way, by the namespace or by an import.
func TestConsistencyRequireApiKeyNameGoesByWhatApiExports(test *testing.T) {
	test.Parallel()
	consts := "export const fromEntity = entityTree;\nexport const group = groupTree;\n"
	if strings.Count(apiKeyApi, consts) != 1 {
		test.Fatal("the fixture's Api doesn't export its makers as the consts this case replaces")
	}
	for name, source := range map[string]string{
		"by the namespace": orderApi("Thing: Api.write(true)"),
		"by an import": "import { fromEntity as entityApi } from '@nexus/source/api/Api';\n" +
			"export const OrderApi = entityApi(Order, { Thing: Api.write(true) });\n",
	} {
		test.Run(name, func(test *testing.T) {
			test.Parallel()
			files := apiKeyFiles(source)
			files[apiKeyApiFile] = strings.Replace(apiKeyApi, consts,
				"export { entityTree as fromEntity, groupTree as group } from '@nexus/source/api/ApiTree';\n", 1)
			expectApiKeyFindings(test, files, []apiKeyFinding{{id: "requireVerb", key: "Thing"}})
		})
	}
}
