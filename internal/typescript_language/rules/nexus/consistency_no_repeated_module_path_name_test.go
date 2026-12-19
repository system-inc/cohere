package nexus

import (
	"slices"
	"testing"

	"github.com/system-inc/cohere/internal/typescript_language/rule"
	"github.com/system-inc/cohere/internal/typescript_language/rule_testing"
)

// repeatedModulePathNameReasoning is the sentence the rule's message ends on, written out here so a rendered text is
// compared whole.
const repeatedModulePathNameReasoning = "The path a caller imports names each thing once, so a module sits in its " +
	"domain's folder, and a lowercase folder beside it named for it holds only the files the module is made of, " +
	"the ones no caller imports."

// repeatedModulePathNameAtProject is the rule's options as a run rooted at `/project` decodes a bare severity.
var repeatedModulePathNameAtProject = ConsistencyNoRepeatedModulePathNameOptions{
	DomainRootNames: defaultDomainRootNames,
	ProjectRoot:     "/project",
}

// Each module named for its own folder below a domain is reported once, at its start, naming the path it moves up
// to and the folder it leaves for the files only it uses.
func TestConsistencyNoRepeatedModulePathNameFires(test *testing.T) {
	test.Parallel()

	cases := []struct {
		fileName    string
		modulePath  string
		replacement string
		folder      string
	}{
		{
			"/project/source/serialization/json/Json.ts",
			"serialization/json/Json.ts", "serialization/Json.ts", "json",
		},
		{"/project/source/system/machine/Machine.ts", "system/machine/Machine.ts", "system/Machine.ts", "machine"},
		// A hyphenated or underscored folder reads as the PascalCase name it spells.
		{
			"/project/source/system/standard-streams/StandardStreams.ts",
			"system/standard-streams/StandardStreams.ts", "system/StandardStreams.ts", "standard-streams",
		},
		{
			"/project/source/system/standard_streams/StandardStreams.ts",
			"system/standard_streams/StandardStreams.ts", "system/StandardStreams.ts", "standard_streams",
		},
		{"/project/source/utilities/next/Next.ts", "utilities/next/Next.ts", "utilities/Next.ts", "next"},
		{"/project/source/components/time/Time.tsx", "components/time/Time.tsx", "components/Time.tsx", "time"},
		{
			"/project/source/components/toggle-group/ToggleGroup.tsx",
			"components/toggle-group/ToggleGroup.tsx", "components/ToggleGroup.tsx", "toggle-group",
		},
		// Deeper than a domain's own folder under ahra's root.
		{
			"/project/modules/environments/systems/scenes/Scenes.ts",
			"systems/scenes/Scenes.ts", "systems/Scenes.ts", "scenes",
		},
		// The nearest root is read, so below Structure's `source/modules` a module's domain is its first folder.
		{
			"/project/source/modules/support/ops/components/ticket/Ticket.tsx",
			"components/ticket/Ticket.tsx", "components/Ticket.tsx", "ticket",
		},
		// The name is read up to its first dot.
		{
			"/project/source/system/machine/Machine.node.ts",
			"system/machine/Machine.node.ts", "system/Machine.node.ts", "machine",
		},
		// A test is test_material.IsTestFile's, a `.test` name right before the extension, so a `.spec` name and a
		// test's helper are judged as modules.
		{
			"/project/source/serialization/json/Json.spec.tsx",
			"serialization/json/Json.spec.tsx", "serialization/Json.spec.tsx", "json",
		},
		{
			"/project/source/serialization/json/Json.test.helpers.ts",
			"serialization/json/Json.test.helpers.ts", "serialization/Json.test.helpers.ts", "json",
		},
	}
	for _, testCase := range cases {
		test.Run(testCase.fileName, func(test *testing.T) {
			test.Parallel()
			result := rule_testing.RunWithOptions(
				test,
				ConsistencyNoRepeatedModulePathName,
				testCase.fileName,
				"export const Value = 1;\n",
				repeatedModulePathNameAtProject,
			)
			rule_testing.ExpectFindings(test, result, "repeatedModulePathName")
			want := `The import path "` + testCase.modulePath + `" names the module twice, once as its folder and ` +
				`once as its file. Move it up to "` + testCase.replacement + `", and keep the folder "` +
				testCase.folder + `" for the files only it uses. ` + repeatedModulePathNameReasoning
			if got := result.Diagnostics[0].Message.Description; got != want {
				test.Errorf("message = %q, want %q", got, want)
			}
			if position := result.Diagnostics[0].Range; position.Pos() != 0 || position.End() != 0 {
				test.Errorf("finding at %d to %d, want zero width at the file's start", position.Pos(), position.End())
			}
		})
	}
}

// A domain's own module, a module named apart from its folder, and every file that is no production module pass.
// The baseline first: the same run on `serialization/json/Json.ts` reports, so a clean case below is clean for its
// own shape, not because the options or the harness judge nothing.
func TestConsistencyNoRepeatedModulePathNameStaysSilent(test *testing.T) {
	test.Parallel()

	baseline := rule_testing.RunWithOptions(
		test,
		ConsistencyNoRepeatedModulePathName,
		"/project/source/serialization/json/Json.ts",
		"export const Value = 1;\n",
		repeatedModulePathNameAtProject,
	)
	rule_testing.ExpectFindings(test, baseline, "repeatedModulePathName")

	cases := []string{
		// A domain holds a module of its own name, the domain being the first word of every path in it.
		"/project/source/environment/Environment.ts",
		"/project/modules/porings/Porings.ts",
		"/project/modules/standard-streams/StandardStreams.ts",
		"/project/source/modules/account/Account.ts",
		// A root holds one too, for the same reason.
		"/project/source/Source.ts",
		// A module named apart from its folder, and the folder beside it holding what it is made of.
		"/project/source/system/Machine.ts",
		"/project/source/system/machine/NativeMachine.ts",
		"/project/source/serialization/json/JsonParser.ts",
		// Test material, by its name or its folder: a test, a scenes file, and a fixture in a `tests` folder.
		"/project/source/serialization/json/Json.Test.ts",
		"/project/source/serialization/json/Json.Test.tsx",
		"/project/source/serialization/json/Json.Node.Test.ts",
		"/project/source/serialization/tests/json/Json.ts",
		"/project/source/serialization/json/Json.WebBrowser.Scenes.tsx",
		// A declaration file.
		"/project/source/serialization/json/Json.d.ts",
		// No TypeScript.
		"/project/source/serialization/json/Json.js",
		// Under no domain root.
		"/project/library/serialization/json/Json.ts",
		"/project/serialization/json/Json.ts",
		// A generated file's name is its generator's.
		"/project/source/serialization/json/Json.Generated.ts",
		// Under a folder whose files are someone else's, or outside the project.
		"/project/node_modules/library/source/serialization/json/Json.ts",
		"/project/source/vendor/serialization/json/Json.ts",
		"/elsewhere/source/serialization/json/Json.ts",
	}
	for _, fileName := range cases {
		test.Run(fileName, func(test *testing.T) {
			test.Parallel()
			result := rule_testing.RunWithOptions(
				test,
				ConsistencyNoRepeatedModulePathName,
				fileName,
				"export const Value = 1;\n",
				repeatedModulePathNameAtProject,
			)
			rule_testing.ExpectClean(test, result)
		})
	}
}

// A tree that names its own domain roots is read by those names alone: a `library` root is judged, and `source` is
// then a folder like any other. The baseline first, the default roots judging the same `source` path.
func TestConsistencyNoRepeatedModulePathNameReadsConfiguredRoots(test *testing.T) {
	test.Parallel()

	libraryRoots := ConsistencyNoRepeatedModulePathNameOptions{
		DomainRootNames: []string{"library"},
		ProjectRoot:     "/project",
	}
	cases := []struct {
		name     string
		fileName string
		options  ConsistencyNoRepeatedModulePathNameOptions
		reported bool
	}{
		{"the default roots", "/project/source/serialization/json/Json.ts", repeatedModulePathNameAtProject, true},
		{"a configured root", "/project/library/serialization/json/Json.ts", libraryRoots, true},
		{"a configured root's domain", "/project/library/serialization/Serialization.ts", libraryRoots, false},
		{"a default root not configured", "/project/source/serialization/json/Json.ts", libraryRoots, false},
	}
	for _, testCase := range cases {
		test.Run(testCase.name, func(test *testing.T) {
			test.Parallel()
			result := rule_testing.RunWithOptions(
				test,
				ConsistencyNoRepeatedModulePathName,
				testCase.fileName,
				"export const Value = 1;\n",
				testCase.options,
			)
			if testCase.reported {
				rule_testing.ExpectFindings(test, result, "repeatedModulePathName")
				return
			}
			rule_testing.ExpectClean(test, result)
		})
	}
}

// A bare severity, and an options object that names no roots, decode to the default roots at the run's project root.
// Written roots are read as written, and an empty list, a name that is no folder's, an unknown key, or a run with no
// project root are refused by name.
func TestConsistencyNoRepeatedModulePathNameDecodesItsOptions(test *testing.T) {
	test.Parallel()

	base := rule.OptionsBase{ProjectRoot: "/project"}
	for _, raw := range []string{"", "{}"} {
		decoded, decodeError := decodeConsistencyNoRepeatedModulePathNameOptions([]byte(raw), base)
		if decodeError != nil {
			test.Fatalf("decoding %q: %v", raw, decodeError)
		}
		if !slices.Equal(decoded.DomainRootNames, defaultDomainRootNames) || decoded.ProjectRoot != "/project" {
			test.Errorf("decoding %q gave %+v, want the default roots at /project", raw, decoded)
		}
	}

	written, writtenError := decodeConsistencyNoRepeatedModulePathNameOptions(
		[]byte(`{"domainRootNames": ["library"]}`),
		base,
	)
	if writtenError != nil {
		test.Fatalf("decoding written roots: %v", writtenError)
	}
	if !slices.Equal(written.DomainRootNames, []string{"library"}) {
		test.Errorf("written roots decoded to %v, want [library]", written.DomainRootNames)
	}

	refused := []struct {
		name string
		raw  string
		base rule.OptionsBase
	}{
		{"an empty list", `{"domainRootNames": []}`, base},
		{"an empty name", `{"domainRootNames": [""]}`, base},
		{"a path for a name", `{"domainRootNames": ["source/modules"]}`, base},
		{"an unknown key", `{"domainRoots": ["source"]}`, base},
		{"the project root written in", `{"ProjectRoot": "/elsewhere"}`, base},
		{"no project root", "", rule.OptionsBase{}},
	}
	for _, testCase := range refused {
		if _, decodeError := decodeConsistencyNoRepeatedModulePathNameOptions(
			[]byte(testCase.raw),
			testCase.base,
		); decodeError == nil {
			test.Errorf("%s decoded, want it refused", testCase.name)
		}
	}
}

// With no project root, nothing is judged, as the file-name rules judge nothing then. Run bound, so the docs capture
// never shows a repeated name as a clean example.
func TestConsistencyNoRepeatedModulePathNameJudgesNothingWithoutARoot(test *testing.T) {
	test.Parallel()

	unconfigured := rule.Bind(
		ConsistencyNoRepeatedModulePathName,
		rule.Given[ConsistencyNoRepeatedModulePathNameOptions]{},
	)
	result := rule_testing.RunBound(
		test,
		unconfigured,
		"/project/source/serialization/json/Json.ts",
		"export const Value = 1;\n",
	)
	rule_testing.ExpectClean(test, result)
}
