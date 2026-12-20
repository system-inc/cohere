package nexus

import (
	"strings"
	"testing"

	"github.com/system-inc/cohere/internal/typescript_language/rule_testing"
)

const outcomeFile = "/repository/source/Thing.ts"

func TestConsistencyNoBooleanOutcomeFires(test *testing.T) {
	test.Parallel()

	cases := []struct {
		name       string
		sourceText string
	}{
		{
			"interface with success and error",
			"export interface LookupResult {\n    success: boolean;\n    error: string;\n}\n",
		},
		{
			"type literal with ok and value",
			"export type LookupResultType = {\n    ok: boolean;\n    value: string;\n};\n",
		},
		{"failed with a reason", "export interface CallResult {\n    failed: boolean;\n    reason: string;\n}\n"},
		{"succeeded with data", "export interface CallResult {\n    succeeded: boolean;\n    data: string;\n}\n"},
		{
			"isError alone with a message",
			"export interface CallResult {\n    isError: boolean;\n    message: string;\n}\n",
		},
		// The rule keeps no list of third-party envelopes, so a name of the project's own carrying every one of
		// Cloudflare v4's four fields is the project's shape until its owner names it External.
		{
			"cloudflare's four fields under a name of the project's own",
			"export interface R2CloudflareApiResponseInterface {\n    success: boolean;\n    errors: unknown;\n" +
				"    messages: unknown;\n    result: unknown;\n}\n",
		},
		// The External name escapes the type it names, so a type of the project's own with an External one in a field
		// is still the project's.
		{
			"a name of the project's own holding an External type",
			"export interface SyncResult {\n    success: boolean;\n    error: string;\n    payload: PayloadExternalType;\n}\n",
		},
	}
	for _, testCase := range cases {
		test.Run(testCase.name, func(test *testing.T) {
			test.Parallel()
			result := rule_testing.Run(test, ConsistencyNoBooleanOutcome, outcomeFile, testCase.sourceText)
			rule_testing.ExpectFindings(test, result, "booleanOutcome")
		})
	}
}

func TestConsistencyNoBooleanOutcomeStaysSilent(test *testing.T) {
	test.Parallel()

	// Every one of these is a shape that would fire if the rule keyed on the flag name alone. The
	// exemptions are the difference between a rule people keep and one they switch off.
	cases := []struct {
		name       string
		fileName   string
		sourceText string
	}{
		{
			"a flag with no companion is state",
			outcomeFile,
			"export interface ToggleState {\n    isVisible: boolean;\n    succeeded: boolean;\n}\n",
		},
		{
			"a lone flag on a database row",
			outcomeFile,
			"export interface JobRow {\n    id: string;\n    succeeded: boolean;\n}\n",
		},
		{
			"react properties are display state",
			outcomeFile,
			"export interface BannerProperties {\n    isError: boolean;\n    message: string;\n}\n",
		},
		{
			"tanstack field set is not ours",
			outcomeFile,
			"export interface QueryResult {\n    isError: boolean;\n    isLoading: boolean;\n    error: string;\n}\n",
		},
		// An External name says someone outside the project decides the shape. Each body is one the fires
		// table reports under a name of the project's own.
		{
			"an External interface with a flag and a companion",
			outcomeFile,
			"export interface LookupExternalInterface {\n    success: boolean;\n    error: string;\n}\n",
		},
		{
			"an External type alias with a flag and a companion",
			outcomeFile,
			"export type LookupExternalType = {\n    ok: boolean;\n    value: string;\n};\n",
		},
		{
			"cloudflare's v4 envelope declared External",
			outcomeFile,
			"export interface CloudflareApiEnvelopeExternalInterface<ResultType> {\n    success: boolean;\n" +
				"    errors: unknown;\n    messages: unknown;\n    result: ResultType | null;\n}\n",
		},
		// The rule judges a declaration's own members only, External or not, so this row says nothing about
		// the External escape.
		{
			"a type literal inside a field is not judged",
			outcomeFile,
			"export interface WebhookDelivery {\n    delivery: {\n        success: boolean;\n" +
				"        error: string;\n    };\n}\n",
		},
		{
			"isSuccess and isError are one settled state",
			outcomeFile,
			"export interface QueryResult {\n    isSuccess: boolean;\n    isError: boolean;\n    error: string;\n}\n",
		},
		// A discriminated union is the shape this rule steers toward, so it must never fire on one.
		{
			"a union alias is already the answer",
			outcomeFile,
			"export type PostOutcomeType =\n    | { outcome: 'Found'; value: string }\n    | { outcome: 'NotFound'; message: string };\n",
		},
		// A literal arm inside a discriminated union is fine, since only a bare boolean counts.
		{
			"a literal true is not a bare boolean",
			outcomeFile,
			"export interface FoundArm {\n    success: true;\n    value: string;\n}\n",
		},
		{"an unrelated interface", outcomeFile, "export interface Point {\n    x: number;\n    y: number;\n}\n"},
	}
	for _, testCase := range cases {
		test.Run(testCase.name, func(test *testing.T) {
			test.Parallel()
			result := rule_testing.Run(test, ConsistencyNoBooleanOutcome, testCase.fileName, testCase.sourceText)
			rule_testing.ExpectClean(test, result)
		})
	}
}

// Generated code is held to the rule like hand-written code (Kirk's ruling on generated code, #c076xbg):
// a generator emitting a boolean outcome is fixed at the generator. The rule used to skip these files.
func TestConsistencyNoBooleanOutcomeHoldsGeneratedFilesToTheRule(test *testing.T) {
	test.Parallel()
	for _, fileName := range []string{"/repository/source/generated/Api.ts", "/repository/source/Api.generated.ts"} {
		result := rule_testing.Run(
			test,
			ConsistencyNoBooleanOutcome,
			fileName,
			"export interface LookupResult {\n    success: boolean;\n    error: string;\n}\n",
		)
		rule_testing.ExpectFindings(test, result, "booleanOutcome")
	}
}

// A declaration file the project writes is the project's. A real run never lints a file under node_modules, so
// a check that counted every declaration file as a dependency's would only ever silence one of these.
func TestConsistencyNoBooleanOutcomeJudgesAProjectsOwnDeclarationFile(test *testing.T) {
	test.Parallel()
	result := rule_testing.Run(test, ConsistencyNoBooleanOutcome, "/repository/source/Lookup.d.ts",
		"export interface LookupResult {\n    success: boolean;\n    error: string;\n}\n")
	rule_testing.ExpectFindings(test, result, "booleanOutcome")
}

func TestConsistencyNoBooleanOutcomeRespectsTheAllowedTypeNamesOption(test *testing.T) {
	test.Parallel()

	// Telemetry envelopes carry timing or cost on both paths, since a failed model call still bills.
	// Splitting those into a union puts the cost in the success arm and loses it where it is needed.
	sourceText := "export interface ClaudeCallResultInterface {\n    success: boolean;\n    error: string;\n}\n"

	withoutOption := rule_testing.Run(test, ConsistencyNoBooleanOutcome, outcomeFile, sourceText)
	rule_testing.ExpectFindings(test, withoutOption, "booleanOutcome")

	withOption := rule_testing.RunWithOptions(test, ConsistencyNoBooleanOutcome, outcomeFile, sourceText,
		ConsistencyNoBooleanOutcomeOptions{AllowedTypeNames: []string{"ClaudeCallResultInterface"}})
	rule_testing.ExpectClean(test, withOption)
}

// The suggestion strips role suffixes so the name it offers is one someone would actually write.
func TestConsistencyNoBooleanOutcomeSuggestsAStrippedName(test *testing.T) {
	test.Parallel()

	result := rule_testing.Run(test, ConsistencyNoBooleanOutcome, outcomeFile,
		"export interface ClaudeCallResultInterface {\n    success: boolean;\n    error: string;\n}\n")
	rule_testing.ExpectFindings(test, result, "booleanOutcome")

	description := result.Diagnostics[0].Message.Description
	if !strings.Contains(description, "ClaudeCallOutcomeType") {
		test.Fatalf("expected a stripped suggestion, got: %s", description)
	}
}
