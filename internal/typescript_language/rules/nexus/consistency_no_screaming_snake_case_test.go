package nexus

import (
	"strings"
	"testing"

	"github.com/system-inc/cohere/internal/typescript_language/rule"
	"github.com/system-inc/cohere/internal/typescript_language/rule_testing"
)

const screamingFile = "/repository/source/Thing.ts"

func TestConsistencyNoScreamingSnakeCaseFires(test *testing.T) {
	test.Parallel()

	cases := []struct {
		name       string
		sourceText string
		wantId     string
	}{
		{"local constant", "const MAX_RETRY_COUNT = 3;\n", "noScreamingSnakeCaseLocal"},
		{"exported constant", "export const HTTP_TIMEOUT = 5000;\n", "noScreamingSnakeCaseExported"},
		{"digits in the name", "const API_V2_URL = 'x';\n", "noScreamingSnakeCaseLocal"},
		{"two words", "const ORDER_COLUMNS = [];\n", "noScreamingSnakeCaseLocal"},
		// Rooted at process but not an environment read, so the exemption must not apply. This is
		// the case that separates "rooted at process" from "reads the environment": it is a plain
		// property access, so it reaches the env check rather than exiting early the way
		// process.argv[2] does as an element access.
		{
			"process.platform is not an env read",
			"const SOME_PLATFORM = process.platform;\n",
			"noScreamingSnakeCaseLocal",
		},
		{"process.argv is not an env read", "const SOME_ARGUMENT = process.argv[2];\n", "noScreamingSnakeCaseLocal"},
		// An env-shaped name whose value comes from somewhere else is still ours to name.
		{"env-looking name from a literal", "const DATABASE_URL = 'postgres://local';\n", "noScreamingSnakeCaseLocal"},
		// One screaming word, a name in capitals listed initialisms can't spell whole, is shouting too.
		{"single all-caps word", "const RED = '#ff0000';\n", "noScreamingWordLocal"},
		{"single all-caps export", "export const RED = '#ff0000';\n", "noScreamingWordExported"},
		{"an env-looking word from a literal", "const PORT = 8080;\n", "noScreamingWordLocal"},
		// One capital before a listed initialism is no listed spelling, so TTS is a word in capitals, never TTs.
		{"one capital before a listed initialism", "const TTS = 'x';\n", "noScreamingWordLocal"},
		{"a word whose split is a guess", "export const IMAGEURL = 'x';\n", "noScreamingWordUnspelled"},
		{"a word with digits", "const AES256 = 'x';\n", "noScreamingWordUnspelled"},
		{"an HTTP method outside a route", "export const POST = async () => 1;\n", "noScreamingWordExported"},
	}
	for _, testCase := range cases {
		test.Run(testCase.name, func(test *testing.T) {
			test.Parallel()
			result := rule_testing.Run(test, ConsistencyNoScreamingSnakeCase, screamingFile, testCase.sourceText)
			rule_testing.ExpectFindings(test, result, testCase.wantId)
		})
	}
}

func TestConsistencyNoScreamingSnakeCaseStaysSilent(test *testing.T) {
	test.Parallel()

	cases := []struct {
		name       string
		sourceText string
	}{
		{"camelCase local", "const orderColumns = [];\n"},
		{"PascalCase export", "export const OrderColumns = [];\n"},
		// Capitals that listed initialisms spell, or a run of two, are an initialism, which
		// nexus/consistency-no-uppercase-initialism judges.
		{"a listed initialism", "const JSON = 1;\nexport const APIURL = 'x';\n"},
		{"a run of two", "const DB = 1;\n"},
		{"a listed spelling and listed initialisms", "const IOS = 1;\nexport const APIOS = 2;\n"},
		{"a listed spelling", "const OKLCH = 'oklch';\n"},
		{"a word read from process.env", "const PORT = process.env.PORT;\n"},
		{"a word with a nullish fallback", "const PORT = process.env.PORT ?? '8080';\n"},
		{"a let word", "let RED = 1;\n"},
		// A shouting let is exotic, and the immutability premise the reasoning rests on does not
		// apply to it.
		{"let is not const", "let MAX_RETRY_COUNT = 3;\n"},
		{"var is not const", "var MAX_RETRY_COUNT = 3;\n"},
		// The exemptions, which are the whole design of the rule.
		{"direct process.env read", "const DATABASE_URL = process.env.DATABASE_URL;\n"},
		{"process.env with a nullish fallback", "const DATABASE_URL = process.env.DATABASE_URL ?? 'local';\n"},
		{"process.env with an or fallback", "const DATABASE_URL = process.env.DATABASE_URL || 'local';\n"},
		{"mixed case with underscore", "const Max_Retry = 3;\n"},
		{"lowercase with underscore", "const max_retry = 3;\n"},
		{"no declarations", "export function run() {\n    return 1;\n}\n"},
	}
	for _, testCase := range cases {
		test.Run(testCase.name, func(test *testing.T) {
			test.Parallel()
			result := rule_testing.Run(test, ConsistencyNoScreamingSnakeCase, screamingFile, testCase.sourceText)
			rule_testing.ExpectClean(test, result)
		})
	}
}

func TestConsistencyNoScreamingSnakeCaseRespectsTheAllowOption(test *testing.T) {
	test.Parallel()

	sourceText := "const STRIPE_WEBHOOK_SECRET = readSecret();\n"

	withoutOption := rule_testing.Run(test, ConsistencyNoScreamingSnakeCase, screamingFile, sourceText)
	rule_testing.ExpectFindings(test, withoutOption, "noScreamingSnakeCaseLocal")

	withOption := rule_testing.RunWithOptions(test, ConsistencyNoScreamingSnakeCase, screamingFile, sourceText,
		ConsistencyNoScreamingSnakeCaseOptions{Allow: []string{"STRIPE_WEBHOOK_SECRET"}})
	rule_testing.ExpectClean(test, withOption)

	// Exact match only. An allowlist that matched by prefix would admit names nobody approved.
	nearMiss := rule_testing.RunWithOptions(test, ConsistencyNoScreamingSnakeCase, screamingFile,
		"const STRIPE_WEBHOOK_SECRET_OLD = readSecret();\n",
		ConsistencyNoScreamingSnakeCaseOptions{Allow: []string{"STRIPE_WEBHOOK_SECRET"}})
	rule_testing.ExpectFindings(test, nearMiss, "noScreamingSnakeCaseLocal")
}

// Next.js reads a route's exports by name, so a route's `POST` keeps its capitals, and a word the allow option names
// keeps them as a snake case name does.
func TestConsistencyNoScreamingSnakeCaseLeavesAWordItsGrammarFixes(test *testing.T) {
	test.Parallel()

	route := rule_testing.Run(test, ConsistencyNoScreamingSnakeCase, "/repository/app/api/report/route.ts",
		"export const POST = async () => 1;\nexport const OPTIONS = async () => 1;\n")
	rule_testing.ExpectClean(test, route)

	// A route's local is no export Next.js reads, and neither is a namespace's export.
	routeLocal := rule_testing.Run(test, ConsistencyNoScreamingSnakeCase, "/repository/app/api/report/route.ts",
		"const POST = 1;\nexport const handler = POST;\n")
	rule_testing.ExpectFindings(test, routeLocal, "noScreamingWordLocal")
	routeNamespace := rule_testing.Run(test, ConsistencyNoScreamingSnakeCase, "/repository/app/api/report/route.ts",
		"export namespace Methods { export const POST = 1; }\n")
	rule_testing.ExpectFindings(test, routeNamespace, "noScreamingWordExported")

	allowed := rule_testing.RunWithOptions(test, ConsistencyNoScreamingSnakeCase, screamingFile, "const PORT = 8080;\n",
		ConsistencyNoScreamingSnakeCaseOptions{Allow: []string{"PORT"}})
	rule_testing.ExpectClean(test, allowed)
}

// A screaming word is told the spelling word casing gives it, opening lower-case where it is file-local, and how a
// name mirroring an outside grammar keeps its capitals; where its split is a guess, it is told no spelling.
func TestConsistencyNoScreamingSnakeCaseSpellsAScreamingWord(test *testing.T) {
	test.Parallel()

	for _, testCase := range []struct {
		source, messageId, want string
	}{
		{"const RED = 1;\n", "noScreamingWordLocal", `should be camelCase ("red")`},
		{"export const RED = 1;\n", "noScreamingWordExported", `should be PascalCase ("Red")`},
		{"const PORT = 1;\n", "noScreamingWordLocal", `("port")`},
		{"const IMAGEURL = 1;\n", "noScreamingWordUnspelled", "No spelling is suggested"},
	} {
		result := rule_testing.Run(test, ConsistencyNoScreamingSnakeCase, screamingFile, testCase.source)
		rule_testing.ExpectFindings(test, result, testCase.messageId)
		description := result.Diagnostics[0].Message.Description
		if !strings.Contains(description, testCase.want) || !strings.Contains(description, "`allow` option") {
			test.Errorf("%q was told %q, want it to hold %s and the allow option", testCase.source, description,
				testCase.want)
		}
	}
}

// The message has to carry a name the author can actually use, and the two forms differ by export.
func TestConsistencyNoScreamingSnakeCaseSuggestsTheRightCasing(test *testing.T) {
	test.Parallel()

	local := rule_testing.Run(test, ConsistencyNoScreamingSnakeCase, screamingFile, "const MAX_RETRY_COUNT = 3;\n")
	rule_testing.ExpectFindings(test, local, "noScreamingSnakeCaseLocal")
	if !strings.Contains(local.Diagnostics[0].Message.Description, `"maxRetryCount"`) {
		test.Fatalf("expected a camelCase suggestion, got: %s", local.Diagnostics[0].Message.Description)
	}

	exported := rule_testing.Run(
		test,
		ConsistencyNoScreamingSnakeCase,
		screamingFile,
		"export const MAX_RETRY_COUNT = 3;\n",
	)
	rule_testing.ExpectFindings(test, exported, "noScreamingSnakeCaseExported")
	if !strings.Contains(exported.Diagnostics[0].Message.Description, `"MaxRetryCount"`) {
		test.Fatalf("expected a PascalCase suggestion, got: %s", exported.Diagnostics[0].Message.Description)
	}
}

// The rule hands next_js the file's path from the project root (#cqzwpnc): IsRouteContractExport looks for a folder
// named app, which a checkout under one supplies, and a planted root there must judge as the plain root does.
func TestConsistencyNoScreamingSnakeCaseJudgesTheSameWhereverTheProjectSits(test *testing.T) {
	test.Parallel()

	rule_testing.ExpectTheSameWhereverTheProjectSits(
		test,
		ConsistencyNoScreamingSnakeCase,
		[]string{"/work/app/project"},
		"/source/route.ts",
		"export const POST = async () => 1;\n",
		rule.Given[ConsistencyNoScreamingSnakeCaseOptions]{},
		true,
	)
	rule_testing.ExpectTheSameWhereverTheProjectSits(
		test,
		ConsistencyNoScreamingSnakeCase,
		[]string{"/work/app/project"},
		"/app/api/report/route.ts",
		"export const POST = async () => 1;\n",
		rule.Given[ConsistencyNoScreamingSnakeCaseOptions]{},
		false,
	)
}
