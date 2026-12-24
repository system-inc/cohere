package typescript_literal

import (
	"slices"
	"testing"
)

// A rule's places are its row, or the reason or departure left behind without one, and its row in each override.
func TestRuleKeyPositionsAreEveryPlaceTheRuleIsNamed(test *testing.T) {
	test.Parallel()
	const text = "export default {\n    departures: { gone: 'Why.', left: 'Why.' },\n    overrides: [\n" +
		"        { files: ['a/**'], rules: { 'gone': 'off' } },\n        { files: ['b/**'], rulesFrom: [] },\n" +
		"        { files: ['gone'], rules: { on: 'off', gone: 'off' } },\n    ],\n" +
		"    rules: { gone: 'error' }, // gone\n};\n"
	for name, want := range map[string][]Position{
		"gone":   {{4, 37}, {6, 48}, {8, 14}},
		"left":   {{2, 33}},
		"nobody": nil,
	} {
		if got := RuleKeyPositions(text, name); !slices.Equal(got, want) {
			test.Errorf("%s is named at %v, want %v", name, got, want)
		}
	}
}

// Taking rules out of the overrides leaves each what else it says, and one that says nothing more goes whole with the
// comments over it, `overrides` too with the last of them.
func TestOverrideRuleRemovalsTakeAnOverrideThatSaysNothingMore(test *testing.T) {
	test.Parallel()
	const first = "        // About a.\n        { files: ['a/**'], rules: { gone: 'off' } },\n"
	for name, testCase := range map[string][2]string{
		"one of two rules": {
			"export default {\n    overrides: [{ files: ['a/**'], rules: { gone: 'off', on: 'off' } }],\n};\n",
			"export default {\n    overrides: [{ files: ['a/**'], rules: { on: 'off' } }],\n};\n",
		},
		"both the rules asked for": {
			"export default {\n    overrides: [\n        { files: ['a/**'], rules: { gone: 'off', went: 'off' } },\n" +
				"        { files: ['b/**'], rules: { on: 'off' } },\n    ],\n};\n",
			"export default {\n    overrides: [\n        { files: ['b/**'], rules: { on: 'off' } },\n    ],\n};\n",
		},
		"the first of two overrides": {
			"export default {\n    overrides: [\n" + first +
				"        // About b.\n        { files: ['b/**'], rules: { on: 'off' } },\n    ],\n};\n",
			"export default {\n    overrides: [\n        // About b.\n" +
				"        { files: ['b/**'], rules: { on: 'off' } },\n    ],\n};\n",
		},
		"the only override": {
			"export default {\n    rules: {},\n    // Both.\n    overrides: [\n" + first + "    ],\n};\n",
			"export default {\n    rules: {},\n};\n",
		},
		"an override narrowed to a set": {
			"export default {\n    overrides: [{ files: ['a/**'], rulesFrom: ['cohere:adamic'], " +
				"rules: { gone: 'off' }, reason: 'Why.' }],\n};\n",
			"export default {\n    overrides: [{ files: ['a/**'], rulesFrom: ['cohere:adamic'], " +
				"reason: 'Why.' }],\n};\n",
		},
		"a rule no override names": {
			"export default {\n    rules: { gone: 'off' },\n    overrides: [{ files: ['gone'], rules: {} }],\n};\n",
			"export default {\n    rules: { gone: 'off' },\n    overrides: [{ files: ['gone'], rules: {} }],\n};\n",
		},
	} {
		got := testCase[0]
		for _, removal := range slices.Backward(OverrideRuleRemovals(testCase[0], []string{"gone", "went"})) {
			got = got[:removal.Start] + got[removal.End:]
		}
		if got != testCase[1] {
			test.Errorf("%s: got\n%s\nwant\n%s", name, got, testCase[1])
		}
	}
}
