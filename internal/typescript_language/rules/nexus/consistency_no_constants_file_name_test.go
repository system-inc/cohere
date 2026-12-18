package nexus

import (
	"testing"

	"github.com/system-inc/cohere/internal/typescript_language/rule_testing"
)

func TestConsistencyNoConstantsFileNameFires(test *testing.T) {
	test.Parallel()

	cases := []struct {
		fileName string
		message  string
	}{
		{
			"/project/source/Constants.ts",
			`File name "Constants.ts" ends in "Constants", so it holds values with no home, apart from the code ` +
				`that gives them their meaning. Move each value into the file that uses it most and export it from ` +
				`there, so a reader finds it beside what it means.`,
		},
		{
			"/project/source/FlexConstants.ts",
			`File name "FlexConstants.ts" ends in "Constants", so it holds values with no home, apart from the code ` +
				`that gives them their meaning. Move each value into the file that uses it most and export it from ` +
				`there, so a reader finds it beside what it means.`,
		},
		{
			"/project/source/health-metric-constants.ts",
			`File name "health-metric-constants.ts" ends in "constants", so it holds values with no home, apart ` +
				`from the code that gives them their meaning. Move each value into the file that uses it most and ` +
				`export it from there, so a reader finds it beside what it means.`,
		},
		// The underscore separates, and capitals are one word, so the word is matched in any case.
		{
			"/project/source/HEALTH_CONSTANTS.ts",
			`File name "HEALTH_CONSTANTS.ts" ends in "CONSTANTS", so it holds values with no home, apart from the ` +
				`code that gives them their meaning. Move each value into the file that uses it most and export it ` +
				`from there, so a reader finds it beside what it means.`,
		},
		{
			"/project/source/HealthMetricConstants.tsx",
			`File name "HealthMetricConstants.tsx" ends in "Constants", so it holds values with no home, apart from ` +
				`the code that gives them their meaning. Move each value into the file that uses it most and export ` +
				`it from there, so a reader finds it beside what it means.`,
		},
		// A role marker is set aside, and the name before it still ends in the word.
		{
			"/project/source/Constants.Test.ts",
			`File name "Constants.Test.ts" ends in "Constants", so it holds values with no home, apart from the ` +
				`code that gives them their meaning. Move each value into the file that uses it most and export it ` +
				`from there, so a reader finds it beside what it means.`,
		},
	}
	for _, testCase := range cases {
		test.Run(testCase.fileName, func(test *testing.T) {
			test.Parallel()
			result := rule_testing.RunWithOptions(
				test,
				ConsistencyNoConstantsFileName,
				testCase.fileName,
				"export const Value = 1;\n",
				consistencyNoFileNameAtProject,
			)
			rule_testing.ExpectFindings(test, result, "constantsFileName")
			if got := result.Diagnostics[0].Message.Description; got != testCase.message {
				test.Errorf("message = %q, want %q", got, testCase.message)
			}
			if position := result.Diagnostics[0].Range; position.Pos() != 0 || position.End() != 0 {
				test.Errorf("finding at %d to %d, want zero width at the file's start", position.Pos(), position.End())
			}
		})
	}
}

// The near misses, and the files that are not the project's to name: generated, Next.js's own, under a folder of
// someone else's, or outside the project.
func TestConsistencyNoConstantsFileNameStaysSilent(test *testing.T) {
	test.Parallel()

	cases := []string{
		// A name ends in what the file is, and a map of constants is a map.
		"/project/source/ConstantsMap.ts",
		"/project/source/constantsLoader.ts",
		// The word is held whole.
		"/project/source/myconstants.ts",
		"/project/source/Constant.ts",
		// A folder of that name is no file's name.
		"/project/source/constants/Thing.ts",
		"/project/source/HealthConstants.Generated.ts",
		"/project/node_modules/library/Constants.ts",
		"/project/vendor/Constants.ts",
		"/project/third_party/library/Constants.ts",
		"/project/source/testdata/Constants.ts",
		"/elsewhere/Constants.ts",
	}
	for _, fileName := range cases {
		test.Run(fileName, func(test *testing.T) {
			test.Parallel()
			result := rule_testing.RunWithOptions(
				test,
				ConsistencyNoConstantsFileName,
				fileName,
				"export const Value = 1;\n",
				consistencyNoFileNameAtProject,
			)
			rule_testing.ExpectClean(test, result)
		})
	}
}

// With no root handed in, a folder of someone else's cannot be told from the project's own, so nothing is judged.
func TestConsistencyNoConstantsFileNameJudgesNothingWithoutARoot(test *testing.T) {
	test.Parallel()

	result := rule_testing.Run(
		test,
		ConsistencyNoConstantsFileName,
		"/project/source/Constants.ts",
		"export const Value = 1;\n",
	)
	rule_testing.ExpectClean(test, result)
}
