package nexus

import (
	"strings"
	"testing"

	"github.com/system-inc/cohere/internal/typescript_language/rule"
	"github.com/system-inc/cohere/internal/typescript_language/rule_testing"
)

// instantDoorsFixture stands in for nexus's Instant after the time redo: `InstantType`, a bigint brand only Instant
// reads, and the `Instant` object with the doors the two rules' messages name.
const instantDoorsFixture = `
declare const instantBrand: unique symbol;
export type InstantType = bigint & { readonly [instantBrand]: true };
export interface InstantInterface {
    readonly toMillisecondsSinceUnixEpoch: (instant: InstantType) => number;
    readonly toSecondsSinceUnixEpoch: (instant: InstantType) => number;
    readonly compare: (left: InstantType, right: InstantType) => number;
    readonly isBefore: (left: InstantType, right: InstantType) => boolean;
    readonly isAfter: (left: InstantType, right: InstantType) => boolean;
    readonly equals: (left: InstantType, right: InstantType) => boolean;
}
export const Instant: InstantInterface = {
    toMillisecondsSinceUnixEpoch: (instant) => Number(instant / 1_000_000n),
    toSecondsSinceUnixEpoch: (instant) => Number(instant / 1_000_000_000n),
    compare: (left, right) => (left < right ? -1 : left > right ? 1 : 0),
    isBefore: (left, right) => left < right,
    isAfter: (left, right) => left > right,
    equals: (left, right) => left === right,
};
`

// instantDoorsWithout is the fixture with every line naming member taken out, its declaration and its value.
func instantDoorsWithout(member string) string {
	kept := []string{}
	for _, line := range strings.Split(instantDoorsFixture, "\n") {
		if !strings.Contains(line, member+":") {
			kept = append(kept, line)
		}
	}
	return strings.Join(kept, "\n")
}

// instantDoorsFiles is the fixture's program with source as the subject at subject, and the Instant module given,
// left out where instant is empty.
func instantDoorsFiles(subject string, source string, instant string) map[string]string {
	files := map[string]string{"tsconfig.json": instantTsconfig}
	if instant != "" {
		files[instantCapabilityFile] = instant
	}
	files[subject] = source
	return files
}

// instantDoorsImport imports the fixture's `Instant` and `InstantType`, for a case that holds or calls one.
const instantDoorsImport = "import { Instant, type InstantType } from '@nexus/source/time/Instant';\n"

// instantValueCase is one file a rule judges, the source at subject with the Instant module given, and the message
// ids it should report, none for a file it leaves alone.
type instantValueCase struct {
	name    string
	subject string
	source  string
	instant string
	wantIds []string
}

// runInstantValueCases runs each case under a rule and holds it to its ids.
func runInstantValueCases(test *testing.T, subject rule.Rule[rule.NoOptions], cases []instantValueCase) {
	test.Helper()
	for _, valueCase := range cases {
		test.Run(valueCase.name, func(test *testing.T) {
			test.Parallel()
			fileName := valueCase.subject
			if fileName == "" {
				fileName = instantSubject
			}
			instant := valueCase.instant
			if instant == "" {
				instant = instantDoorsFixture
			}
			if instant == "none" {
				instant = ""
			}
			files := instantDoorsFiles(fileName, valueCase.source, instant)
			result := rule_testing.RunTypedFiles(test, subject, files, fileName)
			if len(valueCase.wantIds) == 0 {
				rule_testing.ExpectClean(test, result)
				return
			}
			rule_testing.ExpectFindings(test, result, valueCase.wantIds...)
			for index, diagnostic := range result.Diagnostics {
				if len(diagnostic.Fixes) != 0 {
					test.Fatalf("finding %d carries a fix: %+v", index, diagnostic.Fixes)
				}
			}
		})
	}
}

// instantElsewhereFixture is an Instant whose one member is named like none of the doors, as a nexus mid-rename may
// have it, with `InstantType` exported.
const instantElsewhereFixture = `
declare const instantBrand: unique symbol;
export type InstantType = bigint & { readonly [instantBrand]: true };
export const Instant = { somethingElse: (instant: InstantType): InstantType => instant };
`

// instantGateCases are the programs the two rules' gate decides, each judging source: an Instant whose one member is
// somethingElse, judged and reporting judgedIds, and four that read nothing, no Instant mapped, an Instant module
// exporting no Instant, an Instant that is a type alone, and an Instant with every door whose module exports no
// `InstantType`.
func instantGateCases(source string, judgedIds []string) []instantValueCase {
	return []instantValueCase{
		{name: "an Instant whose one member is somethingElse", source: source, instant: instantElsewhereFixture,
			wantIds: judgedIds},
		{name: "no Instant mapped", source: source, instant: "none"},
		{name: "an Instant module that exports no Instant", source: source,
			instant: "export type InstantType = bigint & { readonly brand: true };\n"},
		{name: "an Instant that is a type alone", source: source,
			instant: "export type InstantType = bigint & { readonly brand: true };\n" +
				"export interface Instant {\n    readonly somethingElse: () => number;\n}\n"},
		{name: "an Instant module that exports no InstantType", source: source,
			instant: strings.Replace(instantDoorsFixture, "export type InstantType", "type InstantType", 1)},
	}
}

// instantSelfMappedFiles is nexus's own checkout, whose `paths` map its alias to its own root, with source at subject.
func instantSelfMappedFiles(subject string, source string) map[string]string {
	return map[string]string{
		"tsconfig.json":          instantSelfMappedTsconfig,
		"source/time/Instant.ts": instantDoorsFixture,
		subject:                  source,
	}
}

// instantHomeResults are a rule's runs of source in the three files that show it finds its home by the module name the
// program's `paths` give a file, for its test to hold: in nexus's own checkout, `source/time/Instant.ts`, the home,
// which the rule leaves alone, and its sibling `source/time/Cron.ts`, which it judges; and a file at
// `libraries/nexus/source/time/Instant.ts` that the alias doesn't reach, which it judges too.
func instantHomeResults(
	test *testing.T,
	subject rule.Rule[rule.NoOptions],
	source string,
) (rule_testing.Result, rule_testing.Result, rule_testing.Result) {
	test.Helper()
	homeSource := instantDoorsFixture + source
	home := rule_testing.RunTypedFiles(test, subject, instantSelfMappedFiles("source/time/Instant.ts", homeSource),
		"source/time/Instant.ts")
	sibling := rule_testing.RunTypedFiles(test, subject, instantSelfMappedFiles("source/time/Cron.ts", source),
		"source/time/Cron.ts")
	unreached := "vendor/libraries/nexus/source/time/Instant.ts"
	files := instantDoorsFiles(unreached, source, instantDoorsFixture)
	return home, sibling, rule_testing.RunTypedFiles(test, subject, files, unreached)
}
