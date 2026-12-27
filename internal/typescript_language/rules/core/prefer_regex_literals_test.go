package core

import (
	"strings"
	"testing"

	"github.com/system-inc/cohere/internal/typescript_language/rule"
	"github.com/system-inc/cohere/internal/typescript_language/rule_testing"
)

// ESLint's own rows for this rule, tests/lib/rules/prefer-regex-literals.js at eslint 10.8.1, are replayed
// by TestCohereAgreesWithEsLintsCorpora in internal/typescript_language/registry, which holds every reporting
// row to ESLint's places, message ids and suggestions, each suggestion by its id and the whole source it
// writes. The tables here keep the plainest clean row and a reporting row for each id no other table
// asserts, which the rule's documentation reads its examples and ids from, the rows a configuration cohere
// has no counterpart for decides, and the edges ESLint's rows leave out.
//
// `upstreamLanguageOptions` records a case's own languageOptions where it had any, and the rows whose
// verdict it changes are called out at the rows and in the rule's doc comment under the ecmaVersion
// divergence.

const preferRegexLiteralsFile = "prefer_regex_literals.ts"

type preferRegexLiteralsRow struct {
	source                  string
	ids                     []string
	options                 string
	upstreamLanguageOptions string
}

// preferRegexLiteralsClean keeps the plainest of upstream's 63 clean cases.
//
// The rest are the false positives upstream already thought about, and they are the half of the
// corpus that catches a port: eleven are a local binding shadowing the global, which is the whole
// reason this rule reads the checker, and another eleven are string concatenations, which upstream
// deliberately declines to constant-fold. All 63 are ESLint corpus rows, so
// TestCohereAgreesWithEsLintsCoreCorpus in internal/typescript_language/registry holds every one as no finding.
var preferRegexLiteralsClean = []preferRegexLiteralsRow{
	{source: "/abc/"},
}

// preferRegexLiteralsReporting keeps the ids on one row for each id no other test here asserts, and on
// the docs' example. TestCohereAgreesWithEsLintsCorpora holds every reporting row of ESLint's to its
// places, ids and suggestions, so a row here asserts its ids alone.
var preferRegexLiteralsReporting = []preferRegexLiteralsRow{
	{source: "RegExp('*');", ids: []string{"unexpectedRegExp"}},
	{
		source:  "new RegExp(/a/);",
		ids:     []string{"unexpectedRedundantRegExp"},
		options: "{\"disallowRedundantWrapping\":true}",
	},
}

// preferRegexLiteralsDecidedByGlobalsConfiguration holds the four upstream clean cases whose verdict is not
// the rule's to make.
//
// Each is clean upstream only because the ESLint configuration removes a name from the global scope,
// either through `languageOptions.globals` or through a `/* globals X:off */` directive comment.
// With `RegExp` or `String` declared off, upstream's ReferenceTracker finds no global reference and
// the rule never looks at the call.
//
// cohere has no such surface. Globals come from the TypeScript standard library, which always
// declares `RegExp` and `String`, and there is no configuration that can un-declare one. So these
// report here, and pinning them as reporting is the honest record: the brief's instruction for a
// case decided above the rule is to record it at the layer that actually decides it rather than to
// weaken the rule until the case goes green, which would turn a fact about the config into a fact
// about the rule.
//
// The pairing is what makes this legible. Two of the four are byte-identical to reporting rows of
// ESLint's corpus and differ only in the globals setting, which is upstream stating outright that the
// config is the whole difference.
var preferRegexLiteralsDecidedByGlobalsConfiguration = []preferRegexLiteralsRow{
	{source: "/* globals String:off */ new RegExp(String.raw`a`);", ids: []string{"unexpectedRegExp"}},
	{
		source:                  "RegExp('a', String.raw`g`);",
		ids:                     []string{"unexpectedRegExp"},
		upstreamLanguageOptions: "{\"globals\":{\"String\":\"off\"}}",
	},
	{source: "/* globals RegExp:off */ new RegExp('a');", ids: []string{"unexpectedRegExp"}},
	{
		source:                  "RegExp('a');",
		ids:                     []string{"unexpectedRegExp"},
		upstreamLanguageOptions: "{\"globals\":{\"RegExp\":\"off\"}}",
	},
}

// TestPreferRegexLiteralsReportsWhatTheGlobalsConfigurationWouldHaveSilenced pins those four as reporting.
//
// Asserting the divergence rather than deleting the cases is the point: if cohere ever grows a
// surface for declaring a global off, this test is what tells the next reader these four were a
// known consequence of not having one, and it fails the moment the behaviour changes in either
// direction.
func TestPreferRegexLiteralsReportsWhatTheGlobalsConfigurationWouldHaveSilenced(test *testing.T) {
	test.Parallel()

	for _, row := range preferRegexLiteralsDecidedByGlobalsConfiguration {
		test.Run(row.source, func(test *testing.T) {
			test.Parallel()
			rule_testing.ExpectFindings(test, runPreferRegexLiterals(test, row), row.ids...)
		})
	}
}

// preferRegexLiteralsDecidedByEcmaVersion holds the thirteen upstream cases whose verdict depends on
// which edition of JavaScript the file claims to be.
//
// ESLint carries `languageOptions.ecmaVersion` per config, and this rule consults it twice: through
// `getRegexppEcmaVersion`, which decides whether a pattern or a flag parses, and through the global
// scope, which decides whether `globalThis` exists as a name at all. cohere has no equivalent. A
// program is compiled once against one set of compiler options, and a rule cannot ask what language
// edition an individual file claims, so validity here is judged at the latest edition.
//
// The rows below record what cohere does, with upstream's own gate in the note. They split three
// ways and the directions are opposite, which is why they are one table rather than one sentence:
//
//   - `globalThis` did not exist before ES2020, so upstream is silent on the three cases pinned at
//     ecmaVersion 5, 2015 and 2017 and cohere reports them. Reporting is the safe direction: the
//     code is a `RegExp` construction either way, and every file in this codebase targets an
//     edition where `globalThis` is real.
//   - The `d`, `u`, `v` and `uv` flags each arrived in a known year, so upstream withholds the
//     suggestion when a case is pinned before it and cohere offers one. Also the safe direction: a
//     suggestion is never applied without a human, and the literal it proposes is valid today.
//   - Inline modifiers, `(?i:foo)`, are an ES2025 addition, so this one runs the other way. Cohere
//     withholds where upstream at ecmaVersion 2025 offers. Measured directly against eslint 10.8.1:
//     the same input yields no suggestion at 2024 and one at 2025, so cohere currently matches the
//     2024 reading. This is the one row where closing the gap would mean teaching the pattern
//     scanner a syntax it does not know, rather than reading a version we do not have.
//
// One row is not about the version at all and rides along because it is the same kind of fact.
// `new window['RegExp'](...)` reports upstream only because the config declares `window` a global;
// with no DOM library in the fixture program the checker resolves nothing, so cohere is silent. It
// is pinned here rather than deleted so the difference stays visible.
var preferRegexLiteralsDecidedByLanguageEdition = []preferRegexLiteralsRow{
	// Upstream is silent because `globalThis` is not a name before ES2020. Cohere reports.
	{
		source:                  "new globalThis.RegExp('a');",
		ids:                     []string{"unexpectedRegExp"},
		upstreamLanguageOptions: "ecmaVersion 5, silent upstream",
	},

	// Upstream withholds the suggestion because the flag does not exist at the pinned edition.
	// Cohere offers one.
	{
		source:                  "new RegExp(/a/, 'd');",
		ids:                     []string{"unexpectedRedundantRegExpWithFlags"},
		options:                 "{\"disallowRedundantWrapping\":true}",
		upstreamLanguageOptions: "ecmaVersion 2021, no suggestion upstream",
	},
	{
		source:                  "RegExp('abc', 'u');",
		ids:                     []string{"unexpectedRegExp"},
		upstreamLanguageOptions: "ecmaVersion 3, no suggestion upstream",
	},
	{
		source:                  "new RegExp('abc', 'd');",
		ids:                     []string{"unexpectedRegExp"},
		upstreamLanguageOptions: "ecmaVersion 2021, no suggestion upstream",
	},
	{
		source:                  "new RegExp('[[A--B]]', 'v')",
		ids:                     []string{"unexpectedRegExp"},
		upstreamLanguageOptions: "ecmaVersion 2023, no suggestion upstream",
	},
	{
		source:                  "new RegExp('[[A&&&]]', 'v')",
		ids:                     []string{"unexpectedRegExp"},
		upstreamLanguageOptions: "ecmaVersion 2024, no suggestion upstream",
	},
	{
		source:                  "new RegExp(/a/, 'v')",
		ids:                     []string{"unexpectedRedundantRegExpWithFlags"},
		options:                 "{\"disallowRedundantWrapping\":true}",
		upstreamLanguageOptions: "ecmaVersion 2023, no suggestion upstream",
	},
	{
		source:                  "new RegExp(/[[A--B]]/v, 'u')",
		ids:                     []string{"unexpectedRedundantRegExpWithFlags"},
		options:                 "{\"disallowRedundantWrapping\":true}",
		upstreamLanguageOptions: "ecmaVersion 2024, no suggestion upstream",
	},
	{
		source:                  "new RegExp(/[[A--B]]/v, 'g')",
		ids:                     []string{"unexpectedRedundantRegExpWithFlags"},
		options:                 "{\"disallowRedundantWrapping\":true}",
		upstreamLanguageOptions: "ecmaVersion 2024, one suggestion upstream",
	},

	// The other direction: an ES2025 syntax the pattern scanner does not know, so cohere withholds
	// where upstream at 2025 offers.
	{
		source:                  "new RegExp('(?i:foo)bar')",
		ids:                     []string{"unexpectedRegExp"},
		upstreamLanguageOptions: "ecmaVersion 2025, one suggestion upstream",
	},
}

// TestPreferRegexLiteralsRecordsTheLanguageEditionDivergence pins those cases at what cohere does.
//
// Asserting them rather than deleting them is the point. Each is a real behavioural difference from
// upstream, and a difference nobody wrote down is one the next reader rediscovers as a bug. If
// cohere ever grows a per-file language edition, this test is what fails and tells them these rows
// were a known consequence of not having one.
//
// Only the finding is asserted here, not the suggestion. The finding is the part that is stable
// across editions for these rows; the suggestion is exactly what the edition decides, and it is
// described at each row rather than pinned, so this test does not have to be rewritten every time
// the pattern scanner learns a new syntax.
func TestPreferRegexLiteralsRecordsTheLanguageEditionDivergence(test *testing.T) {
	test.Parallel()

	for _, row := range preferRegexLiteralsDecidedByLanguageEdition {
		test.Run(row.source, func(test *testing.T) {
			test.Parallel()
			rule_testing.ExpectFindings(test, runPreferRegexLiterals(test, row), row.ids...)
		})
	}
}

// TestPreferRegexLiteralsFollowsWindowAsTheGlobalObject pins the `window` row.
//
// The calls come from the shelf's ReferenceTracker, which takes an undeclared `window` for the runtime's
// global object, as it does for every rule on it. ESLint's corpus runs this row with `window` declared a
// browser global and reports it, so the two agree here; without that config ESLint is silent, which is
// the one edge the ESLint table leaves out.
func TestPreferRegexLiteralsFollowsWindowAsTheGlobalObject(test *testing.T) {
	test.Parallel()

	rule_testing.ExpectFindings(test, rule_testing.RunTyped(test, PreferRegexLiterals, preferRegexLiteralsFile,
		"new window['RegExp']('\\x56\\x78\\x45', '');"), "unexpectedRegExp")
	rule_testing.ExpectFindings(test, rule_testing.RunTyped(test, PreferRegexLiterals, preferRegexLiteralsFile,
		"window.RegExp('a');"), "unexpectedRegExp")
}

func TestPreferRegexLiteralsStaysSilent(test *testing.T) {
	test.Parallel()

	for _, row := range preferRegexLiteralsClean {
		test.Run(row.source, func(test *testing.T) {
			test.Parallel()
			rule_testing.ExpectClean(test, runPreferRegexLiterals(test, row))
		})
	}
}

func TestPreferRegexLiteralsFires(test *testing.T) {
	test.Parallel()

	for _, row := range preferRegexLiteralsReporting {
		test.Run(row.source, func(test *testing.T) {
			test.Parallel()
			rule_testing.ExpectFindings(test, runPreferRegexLiterals(test, row), row.ids...)
		})
	}
}

func runPreferRegexLiterals(test *testing.T, row preferRegexLiteralsRow) rule_testing.Result {
	test.Helper()
	if row.options == "" {
		return rule_testing.RunTyped(test, PreferRegexLiterals, preferRegexLiteralsFile, row.source)
	}
	// Routed through the rule's own registered decoder rather than by building the options struct,
	// so the wire shape and the json tag are under test too. cohere's config layer unwraps the
	// `[severity, options]` tuple before dispatch, so the decoder receives the bare object even
	// though upstream's corpus writes it inside an array.
	decoded, decodeOptionsError := rule.DecodeOptionsInto[PreferRegexLiteralsOptions]()([]byte(row.options))
	if decodeOptionsError != nil {
		test.Fatalf("decoding options %s: %v", row.options, decodeOptionsError)
	}
	return rule_testing.RunTypedWithOptions(test, PreferRegexLiterals, preferRegexLiteralsFile, row.source, decoded)
}

// TestPreferRegexLiteralsNeedsTheTypedHarness pins the checker declaration.
//
// A typed rule handed a nil checker goes silent rather than crashing, which is the more dangerous
// failure: every StaysSilent case would pass vacuously and the suite would stay green over a rule
// that had stopped working. This asserts the typed harness is what makes it report, so a later
// revert of `NeedsTypeChecker` fails loudly.
func TestPreferRegexLiteralsNeedsTheTypedHarness(test *testing.T) {
	test.Parallel()

	const source = "new RegExp('abc');"
	rule_testing.ExpectFindings(test,
		rule_testing.RunTyped(test, PreferRegexLiterals, preferRegexLiteralsFile, source),
		"unexpectedRegExp")
	rule_testing.ExpectClean(test,
		rule_testing.Run(test, PreferRegexLiterals, preferRegexLiteralsFile, source))
}

// TestPreferRegexLiteralsReportsTheWholeCall asserts where the finding points.
//
// `ExpectFindings` asserts ids and count and nothing else, so a rule anchored on the callee rather
// than the call would pass every table above while pointing at the wrong span, and the suggestion it
// carries would then replace the wrong bytes. Upstream reports the whole call expression.
func TestPreferRegexLiteralsReportsTheWholeCall(test *testing.T) {
	test.Parallel()

	const source = "const pattern = new RegExp('abc', 'g');"
	result := rule_testing.RunTyped(test, PreferRegexLiterals, preferRegexLiteralsFile, source)
	if len(result.Diagnostics) != 1 {
		test.Fatalf("wanted one finding, got %d", len(result.Diagnostics))
	}
	reported := source[result.Diagnostics[0].Range.Pos():result.Diagnostics[0].Range.End()]
	if reported != "new RegExp('abc', 'g')" {
		test.Errorf("wanted the whole call, got %q", reported)
	}
}

// TestPreferRegexLiteralsExplainsWhyItMatters asserts the rendered message text exactly.
//
// Asserting the id alone cannot see a reworded description, and a rule whose message merely restates
// its own name is the first one somebody disables. Compared against a literal typed here rather than
// against the rule's own constant, since comparing a diagnostic to the constant it was built from is
// an equality that moves on both sides under mutation and therefore proves nothing.
func TestPreferRegexLiteralsExplainsWhyItMatters(test *testing.T) {
	test.Parallel()

	result := rule_testing.RunTyped(test, PreferRegexLiterals, preferRegexLiteralsFile, "new RegExp('abc');")
	if len(result.Diagnostics) != 1 {
		test.Fatalf("wanted one finding, got %d", len(result.Diagnostics))
	}
	description := result.Diagnostics[0].Message.Description
	if !strings.HasPrefix(description, "This builds a regular expression by handing constant strings") {
		test.Errorf("message does not open by naming the mistake: %q", description)
	}
	if !strings.Contains(description, "Write the regular expression literal.") {
		test.Errorf("message does not say what to do instead: %q", description)
	}
}
