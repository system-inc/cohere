package typescript_literal

import "testing"

// without is text with removals taken out, last first so each still stands where it was found.
func without(text string, removals []Removal) string {
	for index := len(removals) - 1; index >= 0; index-- {
		text = text[:removals[index].Start] + text[removals[index].End:]
	}
	return text
}

// Taking a rule's row and its departure out takes their lines, commas and the comments that describe them, leaves every
// other entry as it was, and leaves no empty block behind.
func TestEntriesAreTakenOutWithWhatDescribesThem(test *testing.T) {
	test.Parallel()
	const head, tail = "export default {\n    extends: ['cohere:adamic'],\n", "} satisfies CohereConfigurationInterface;\n"
	both := map[string][]string{"rules": {"no-var"}, "departures": {"no-var"}}
	for _, fixture := range []struct {
		name    string
		text    string
		entries map[string][]string
		want    string
	}{
		{"one of two rows, with its comment",
			"    rules: {\n        // Ours since July.\n        'no-var': 'error',\n        eqeqeq: 'off', // kept\n    },\n",
			both, "    rules: {\n        eqeqeq: 'off', // kept\n    },\n"},
		{"the last of two rows", "    rules: {\n        eqeqeq: 'off',\n        'no-var': 'error',\n    },\n", both,
			"    rules: {\n        eqeqeq: 'off',\n    },\n"},
		{"a row and its departure, each alone in its block",
			"    rules: { 'no-var': 'error' },\n    departures: {\n        'no-var':\n            'Ahead of the set.',\n    },\n",
			both, ""},
		{"two rows that are the whole block", "    rules: {\n        eqeqeq: 'off',\n        'no-var': 'error',\n    },\n",
			map[string][]string{"rules": {"no-var", "eqeqeq"}}, ""},
		{"a name written twice in the asking", "    rules: {\n        eqeqeq: 'off',\n        'no-var': 'error',\n    },\n",
			map[string][]string{"rules": {"no-var", "no-var"}}, "    rules: {\n        eqeqeq: 'off',\n    },\n"},
		{"a name in an override alone stays", "    overrides: [{ files: ['a/**'], rules: { 'no-var': 'error' } }],\n", both,
			"    overrides: [{ files: ['a/**'], rules: { 'no-var': 'error' } }],\n"},
	} {
		text := head + fixture.text + tail
		if got := without(text, EntryRemovals(text, fixture.entries)); got != head+fixture.want+tail {
			test.Errorf("%s:\n%s\nwant\n%s", fixture.name, got, head+fixture.want+tail)
		}
	}
}

// An entry's position is its name's, inside its own block and no other.
func TestAnEntryIsFoundInItsOwnBlock(test *testing.T) {
	test.Parallel()
	text := "export default {\n    rules: { eqeqeq: 'off', 'no-var': 'error' },\n    departures: {\n        'no-var': 'Why.',\n    },\n};\n"
	for _, row := range []struct {
		key, name    string
		line, column int
		isFound      bool
	}{{"rules", "no-var", 2, 29, true}, {"departures", "no-var", 4, 9, true}, {"departures", "eqeqeq", 0, 0, false},
		{"reasons", "no-var", 0, 0, false}, {"rules", "rules", 0, 0, false}} {
		if line, column, isFound := EntryPosition(text, row.key, row.name); line != row.line || column != row.column ||
			isFound != row.isFound {
			test.Errorf("%s in %s is at %d:%d (%t), want %d:%d (%t)", row.name, row.key, line, column, isFound, row.line,
				row.column, row.isFound)
		}
	}
}
