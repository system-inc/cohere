package nexus

import (
	"maps"
	"slices"
	"strings"
	"testing"

	"github.com/system-inc/cohere/internal/text"
	"github.com/system-inc/cohere/internal/typescript_language/rule"
	"github.com/system-inc/cohere/internal/typescript_language/rule_testing"
	"github.com/system-inc/cohere/internal/typescript_language/rules/typescript"
)

// apiKeyOutcomeFile is where the neighbors' fixture declares what a request answers with, and apiKeyRequested the read
// function whose request answers it.
const (
	apiKeyOutcomeFile = "libraries/nexus/source/api/ApiOutcome.ts"
	apiKeyRequested   = `import { ApiFunction } from '@nexus/source/api/ApiFunction';
import type { ApiOutcomeType } from '@nexus/source/api/ApiOutcome';
export class ApiReadFunction<const Output> extends ApiFunction {
    constructor(readonly output: Output) { super(); }
    request(identifier: string): Promise<ApiOutcomeType<Output>> { return Promise.reject(new Error(identifier)); }
}
`
)

// neighborFiles is another rule's fixture with Nexus's Api beside it, and source, below the imports, at subject.
func neighborFiles(fixture map[string]string, subject string, source string) map[string]string {
	files := maps.Clone(fixture)
	for name, contents := range apiKeyFiles("") {
		if strings.HasPrefix(name, "libraries/nexus/source/api/") {
			files[name] = contents
		}
	}
	files["libraries/nexus/source/api/ApiReadFunction.ts"] = apiKeyRequested
	files[apiKeyOutcomeFile] = answerNameOutcomes
	files[subject] = apiKeyImports + source + "\nexport const used = [Order, Refund];\n"
	return files
}

// runUnrecorded runs a neighbor by the harness's guarded run, with no guards, since that run is never recorded for the
// documentation: a neighbor's page shows an example from its own tests, not the shortest Api of these.
func runUnrecorded[Options any](
	test *testing.T,
	subject rule.Rule[Options],
	files map[string]string,
	subjectFile string,
) rule_testing.Result {
	test.Helper()
	return rule_testing.RunTypedFilesGuarded(test, subject, files, subjectFile, rule.Given[Options]{}, nil)
}

// runNeighbor is a case's run of one rule, which holds the rule's options out of the table.
func runNeighbor[Options any](
	subject rule.Rule[Options],
	fixture map[string]string,
	subjectFile string,
) func(test *testing.T, source string) rule_testing.Result {
	return func(test *testing.T, source string) rule_testing.Result {
		test.Helper()
		return runUnrecorded(test, subject, neighborFiles(fixture, subjectFile, source), subjectFile)
	}
}

// runOnTheApisName runs the constant-casing rule on a file holding only an Api of that name, which another file
// imports.
func runOnTheApisName(test *testing.T, name string) rule_testing.Result {
	test.Helper()
	files := apiKeyFiles("")
	files["source/bills/BillApi.ts"] = "import * as Api from '@nexus/source/api/Api';\n" +
		"export const " + name + " = Api.group('Bills', { Read: Api.read(1) });\n"
	files["source/bills/BillPage.ts"] = "import { " + name + " } from './BillApi';\n" +
		"export const shown = [" + name + "];\n"
	return runUnrecorded(test, ConsistencyRequireConstantCasing, files, "source/bills/BillApi.ts")
}

// The rules that read a key, a function's declaration or a call through an Api speak there as they do anywhere, and
// each is quiet on the same code mended.
func TestTheOtherRulesSpeakInsideAnApi(test *testing.T) {
	test.Parallel()
	plain := map[string]string{"tsconfig.json": apiFunctionExportNameTsconfig}
	requested := "export const OrderApi = Api.fromEntity(Order, { Read: Api.read('order') });\n"
	cycle := map[string]string{
		"tsconfig.json": apiFunctionExportNameTsconfig,
		"source/orders/RefundApi.ts": "import * as Api from '@nexus/source/api/Api';\n" +
			"import { OrderApi } from './OrderApi';\n" +
			"export const RefundApi = Api.group('Refunds', { Create: Api.write(true) });\n" +
			"export function orders() { return OrderApi; }\n",
		"source/orders/ReturnApi.ts": "import * as Api from '@nexus/source/api/Api';\n" +
			"export const ReturnApi = Api.group('Returns', { Create: Api.write(true) });\n",
	}
	for _, row := range []struct {
		name     string
		run      func(test *testing.T, source string) rule_testing.Result
		mistaken string
		mended   string
		id       string
		covers   string
	}{
		{"an abbreviation in a key", runNeighbor(ConsistencyNoAbbreviatedIdentifier, plain, apiKeySubject),
			orderApi("CancelMsg: Api.write(true)"), orderApi("CancelMessage: Api.write(true)"),
			"abbreviatedSuffix", "CancelMsg"},
		{"a replaced word in a key", runNeighbor(ConsistencyNoReplacedWord, plain, apiKeySubject),
			orderApi("Refetch: Api.write(true)"), orderApi("Refresh: Api.write(true)"),
			"replacedWordInName", "Refetch"},
		{"a schema's field built in a declaration",
			runNeighbor(ConsistencyRequireSchemaFieldByReference, schemaFieldFiles(schemaFieldSubject, ""),
				apiKeySubject),
			"import * as Schema from '@nexus/source/schema/Schema';\n" +
				orderApi("Cancel: Api.write({ input: Schema.input({ note: Schema.string() }) })"),
			"import * as Schema from '@nexus/source/schema/Schema';\n" +
				"import { PostFields } from '../posts/PostHomes';\n" +
				orderApi("Cancel: Api.write({ input: Schema.input({ note: PostFields.title }) })"),
			schemaFieldInPlaceId, "Schema.string()"},
		{"a boolean's name in a declaration",
			runNeighbor(ConsistencyRequireBooleanName, fieldNameFixture(""), "subject.ts"),
			"import * as Schema from '@nexus/source/schema/Schema';\n" +
				orderApi("Cancel: Api.write({ output: Schema.object({ late: Schema.boolean() }) })"),
			"import * as Schema from '@nexus/source/schema/Schema';\n" +
				orderApi("Cancel: Api.write({ output: Schema.object({ isLate: Schema.boolean() }) })"),
			"fieldQuestion", "late"},
		{"a Date in a declaration", runNeighbor(CorrectnessNoDate, noDateFiles(noDateSubject, "", nil), apiKeySubject),
			orderApi("Cancel: Api.write({ handler: () => new Date(0) })"),
			orderApi("Cancel: Api.write({ handler: () => 0 })"),
			noDateValue, "Date"},
		{"the clock read in a declaration",
			runNeighbor(CorrectnessRequireClock, clockFiles(clockSubject, "", nil), apiKeySubject),
			orderApi("Cancel: Api.write({ handler: () => Date.now() })"),
			"import { Clock } from '@nexus/source/time/Clock';\n" +
				orderApi("Cancel: Api.write({ handler: () => Clock.nowInMilliseconds() })"),
			"dateNow", "Date.now()"},
		{"JSON parsed in a declaration",
			runNeighbor(CorrectnessNoRawJson, rawJsonFiles(rawJsonSubject, ""), apiKeySubject),
			orderApi("Cancel: Api.write({ handler: (text: string) => { JSON.parse(text); } })"),
			orderApi("Cancel: Api.write({ handler: (text: string) => { void text; } })"),
			"jsonParse", "JSON.parse"},
		{"a request's outcome dropped", runNeighbor(CorrectnessRequireUsedOutcome, plain, apiKeySubject),
			requested + "export async function show() { await OrderApi.Read.request('1'); }\n",
			requested + "export async function show() { return await OrderApi.Read.request('1'); }\n",
			"outcomeDroppedByStatement", "OrderApi.Read.request('1')"},
		{"a request's outcome named an answer", runNeighbor(ConsistencyNoAnswerInOutcomeName, plain, apiKeySubject),
			requested + "export async function show() {\n" +
				"    const answer = await OrderApi.Read.request('1');\n    return answer;\n}\n",
			requested + "export async function show() {\n" +
				"    const outcome = await OrderApi.Read.request('1');\n    return outcome;\n}\n",
			"valueNamedAnswer", "answer"},
		{"a request nobody waits for", runNeighbor(typescript.NoFloatingPromises, plain, apiKeySubject),
			requested + "export function show() { OrderApi.Read.request('1'); }\n",
			requested + "export function show() { return OrderApi.Read.request('1'); }\n",
			"floatingVoid", "OrderApi.Read.request('1');"},
		{"an Api's own name", runOnTheApisName,
			"billApi", "BillApi", "requirePascalCaseExported", "billApi"},
		{"an Api nested in another across an import cycle",
			runNeighbor(CorrectnessNoImportCycleLoadTimeRead, cycle, apiKeySubject),
			"import { RefundApi } from './RefundApi';\n" + orderApi("Refund: RefundApi"),
			"import { ReturnApi } from './ReturnApi';\n" + orderApi("Return: ReturnApi"),
			correctnessNoImportCycleLoadTimeReadId, "RefundApi"},
	} {
		test.Run(row.name, func(test *testing.T) {
			test.Parallel()
			reported := row.run(test, row.mistaken)
			rule_testing.ExpectFindings(test, reported, row.id)
			covered := reported.Diagnostics[0].Range
			if got := text.TrimWhitespace(reported.SourceFile.Text()[covered.Pos():covered.End()]); got != row.covers {
				test.Errorf("the finding covers %q, want %q", got, row.covers)
			}
			if mended := row.run(test, row.mended); len(mended.Diagnostics) != 0 {
				test.Errorf("the mended code is still told %v", mended.MessageIds())
			}
		})
	}
}

// A key told its abbreviation or its replaced word is told nothing more, whichever of this rule's own mistakes it holds
// too, and the same mistake in a key with no such word is this rule's to tell.
func TestConsistencyRequireApiKeyNameLeavesAKeyToldItsWords(test *testing.T) {
	test.Parallel()
	files := apiKeyFiles(orderApi("Msg: Api.write(true), cancelMsg: Api.write(true), fetchOrder: Api.write(true), " +
		"TmpOrder: Api.write(true), cancelOrder: Api.write(true), Thing: Api.write(true), " +
		"'fetch-order': Api.write(true), MsgOrder: Api.write(true)"))
	covered := func(result rule_testing.Result) []string {
		keys := []string{}
		for _, diagnostic := range result.Diagnostics {
			keys = append(keys, strings.Trim(text.TrimWhitespace(
				result.SourceFile.Text()[diagnostic.Range.Pos():diagnostic.Range.End()]), "'"))
		}
		return keys
	}
	told := covered(rule_testing.RunTypedFiles(test, ConsistencyRequireApiKeyName, files, apiKeySubject))
	if want := []string{"cancelOrder", "Thing", "fetch-order", "MsgOrder"}; !slices.Equal(told, want) {
		test.Errorf("the rule reports %v, want %v", told, want)
	}
	words := covered(rule_testing.RunTypedFiles(test, ConsistencyNoAbbreviatedIdentifier, files, apiKeySubject))
	words = append(words,
		covered(rule_testing.RunTypedFiles(test, ConsistencyNoReplacedWord, files, apiKeySubject))...)
	if want := []string{"Msg", "cancelMsg", "TmpOrder", "fetchOrder"}; !slices.Equal(words, want) {
		test.Errorf("the rules on words report %v, want %v", words, want)
	}
}
