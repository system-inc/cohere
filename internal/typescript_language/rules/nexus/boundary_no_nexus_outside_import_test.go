package nexus

import (
	"testing"

	"github.com/system-inc/cohere/internal/typescript_language/rule"
	"github.com/system-inc/cohere/internal/typescript_language/rule_testing"
)

const nexusFile = "/repository/libraries/nexus/code-quality/Thing.ts"

func TestBoundaryNoNexusOutsideImportFires(test *testing.T) {
	test.Parallel()

	// All three import shapes, because a boundary that only guards the static form is a boundary
	// with a documented way around it.
	cases := []struct {
		name       string
		sourceText string
	}{
		{"static", "import { Thing } from '@structure/source/Thing';\n"},
		{"static default", "import Thing from '@project/Project';\n"},
		{"static bare alias", "import '@base';\n"},
		{"dynamic", "export async function load() {\n    return await import('@structure/source/Thing');\n}\n"},
		{"require", "const thing = require('@base/source/Thing');\n"},
	}
	for _, testCase := range cases {
		test.Run(testCase.name, func(test *testing.T) {
			test.Parallel()
			result := rule_testing.Run(test, BoundaryNoNexusOutsideImport, nexusFile, testCase.sourceText)
			rule_testing.ExpectFindings(test, result, "forbiddenOutsideImport")
		})
	}
}

func TestBoundaryNoNexusOutsideImportStaysSilent(test *testing.T) {
	test.Parallel()

	cases := []struct {
		name       string
		fileName   string
		sourceText string
	}{
		// Inside nexus, reaching sideways and downward is exactly what nexus is supposed to do.
		{"relative", nexusFile, "import { Thing } from './Thing';\n"},
		{"parent relative", nexusFile, "import { Thing } from '../Thing';\n"},
		{"nexus alias", nexusFile, "import { Thing } from '@nexus/code-quality/Thing';\n"},
		{"package", nexusFile, "import * as NodePath from 'node:path';\n"},

		// The prefix has to end at a boundary. A package genuinely named "@projections" is not
		// "@project", and flagging it would be the rule claiming a name it never meant to.
		{"lookalike alias", nexusFile, "import { Thing } from '@projections/Thing';\n"},
		{"lookalike base", nexusFile, "import { Thing } from '@basement/Thing';\n"},

		// Outside nexus, every one of these is legal, so the rule must decline the file entirely.
		{
			"outside nexus static",
			"/repository/libraries/structure/source/Thing.ts",
			"import { Thing } from '@project/Project';\n",
		},
		{
			"outside nexus dynamic",
			"/repository/source/Thing.ts",
			"export async function load() {\n    return await import('@structure/source/Thing');\n}\n",
		},

		// A path that merely mentions nexus is not the nexus library.
		{
			"nexus lookalike path",
			"/repository/libraries/nexus-template/source/Thing.ts",
			"import { Thing } from '@project/Project';\n",
		},

		// A computed specifier has no string to read, and the rule must not crash reaching for one.
		{
			"computed dynamic import",
			nexusFile,
			"export async function load(name: string) {\n    return await import(name);\n}\n",
		},

		// A method named require is not the CommonJS require.
		{
			"method named require",
			nexusFile,
			"declare const loader: { require(name: string): unknown };\nconst thing = loader.require('@base/source/Thing');\n",
		},
	}
	for _, testCase := range cases {
		test.Run(testCase.name, func(test *testing.T) {
			test.Parallel()
			result := rule_testing.Run(test, BoundaryNoNexusOutsideImport, testCase.fileName, testCase.sourceText)
			rule_testing.ExpectClean(test, result)
		})
	}
}

// TestBoundaryNoNexusOutsideImportReportsTheSpecifier pins where the finding lands.
//
// This rule reported the whole declaration until a census compared it against its two sibling
// boundary rules, which both wrap the node in `imports.SpecifierNode`. Every fixture above stayed
// green through the change, because `ExpectFindings` asserts message ids and count and nothing
// else: a rule whose defect is where it points passes a complete fixture pair while being wrong.
//
// The difference is narrower than it first looks, and the measurement is worth keeping. On a
// single-line import the two spellings agree, because `ctx.ReportNode` routes through `TokenRange`
// and strips leading trivia, so a comment above the statement does not move the finding. Measured
// on eight shapes; seven agreed.
//
// The eighth is a multiline import, which is common in real code. There the declaration starts on
// the line of the `import` keyword while the specifier sits several lines down, so the finding
// landed on line 1 and an `eslint-disable-next-line` written above the specifier could not reach
// it. A `-next-line` directive matches the line after itself, so the finding was unreachable by any
// suppression the author could write, and it read as a real finding in every count.
func TestBoundaryNoNexusOutsideImportReportsTheSpecifier(test *testing.T) {
	test.Parallel()

	for _, testCase := range []struct {
		name       string
		sourceText string
		want       string
	}{
		{
			"a single-line import reports the specifier",
			"import { Thing } from '@structure/source/Thing';",
			"'@structure/source/Thing'",
		},
		{
			// The shape that was wrong. The declaration spans four lines and the specifier is on
			// the last of them.
			"a multiline import reports the specifier rather than the declaration",
			"import {\n  Thing,\n  Other,\n} from '@structure/source/Thing';",
			"'@structure/source/Thing'",
		},
		{
			"a dynamic import reports the specifier",
			"const loaded = await import('@structure/source/Thing');",
			"'@structure/source/Thing'",
		},
		{
			"a require call reports the specifier",
			"const loaded = require('@structure/source/Thing');",
			"'@structure/source/Thing'",
		},
	} {
		test.Run(testCase.name, func(test *testing.T) {
			test.Parallel()
			result := rule_testing.Run(test, BoundaryNoNexusOutsideImport, nexusFile, testCase.sourceText)
			if len(result.Diagnostics) != 1 {
				test.Fatalf("want exactly one finding, got %d", len(result.Diagnostics))
			}
			reported := testCase.sourceText[result.Diagnostics[0].Range.Pos():result.Diagnostics[0].Range.End()]
			if reported != testCase.want {
				test.Errorf("finding covers %q, want %q", reported, testCase.want)
			}
		})
	}
}

// Nexus's own files are told by their path from the project root (#cqzwpnc): a project checked out under a folder
// named libraries/nexus judges its own file as a plain root does, which is not at all, and nexus's folder inside the
// root still reports.
func TestBoundaryNoNexusOutsideImportJudgesTheSameWhereverTheProjectSits(test *testing.T) {
	test.Parallel()

	planted := []string{"/work/libraries/nexus/project"}
	sourceText := "import { Thing } from '@project/Project';\n"
	rule_testing.ExpectTheSameWhereverTheProjectSits(test, BoundaryNoNexusOutsideImport, planted, "/source/Thing.ts",
		sourceText, rule.Given[rule.NoOptions]{}, false)
	rule_testing.ExpectTheSameWhereverTheProjectSits(test, BoundaryNoNexusOutsideImport, planted,
		"/libraries/nexus/source/Thing.ts", sourceText, rule.Given[rule.NoOptions]{}, true)
}
