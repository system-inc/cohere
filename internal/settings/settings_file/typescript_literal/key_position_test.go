package typescript_literal

import "testing"

func TestKeyPositionIsWhereTheKeyIsWritten(test *testing.T) {
	test.Parallel()
	text := "import type { CohereConfigurationInterface } from '@system-inc/cohere/CohereConfiguration';\n\n" +
		"export default {\n    rules: {},\n    $schema: 'x',\n    'format': {},\n} satisfies CohereConfigurationInterface;\n"
	for key, want := range map[string][2]int{"rules": {4, 5}, "$schema": {5, 5}, "format": {6, 5}} {
		line, column, found := KeyPosition(text, key)
		if !found || line != want[0] || column != want[1] {
			test.Errorf("%s sits at line %d, column %d (found %t), want line %d, column %d", key, line, column, found,
				want[0], want[1])
		}
	}
	if _, _, found := KeyPosition(text, "go"); found {
		test.Error("a key the file does not write was found")
	}
	if _, _, found := KeyPosition("not typescript at all {", "rules"); found {
		test.Error("text with no settings object had a key found in it")
	}
}

// A key's column counts UTF-16 units, as an editor does: an accented letter before it is one, and an emoji two.
func TestKeyPositionCountsUtf16Units(test *testing.T) {
	test.Parallel()
	for before, want := range map[string]int{"eeeee": 30, "ééééé": 30, "😀😀😀😀😀": 35} {
		text := "export default { /* " + before + " */ rules: {} };\n"
		if line, column, found := KeyPosition(text, "rules"); !found || line != 1 || column != want {
			test.Errorf("behind %q, rules sits at line %d, column %d (found %t), want line 1, column %d", before, line,
				column, found, want)
		}
	}
}

// WithoutKey takes the key, its comma, its own-line comments above and its comment after it, wherever it sits, and
// leaves every other comment and a key's name inside a string or a comment alone.
func TestWithoutKeyTakesTheKeyAndItsComments(test *testing.T) {
	test.Parallel()
	const head = "import type { CohereConfigurationInterface } from '@system-inc/cohere/CohereConfiguration';\n\n"
	const tail = "} satisfies CohereConfigurationInterface;\n"
	for name, testCase := range map[string][2]string{
		"first": {
			"export default {\n    $schema: 'x',\n    // Kept.\n    rules: {},\n" + tail,
			"export default {\n    // Kept.\n    rules: {},\n" + tail,
		},
		"last without a comma": {
			"export default {\n    rules: {},\n    '$schema': 'x' // Goes.\n" + tail,
			"export default {\n    rules: {},\n" + tail,
		},
		"middle with a comment above": {
			"export default {\n    a: 1,\n    // Goes.\n    $schema: 'x', // Goes.\n    // Kept.\n    b: 2,\n" + tail,
			"export default {\n    a: 1,\n    // Kept.\n    b: 2,\n" + tail,
		},
		"a comment after a gap stays": {
			"export default {\n    // Kept.\n\n    $schema: 'x',\n    b: 2,\n" + tail,
			"export default {\n    // Kept.\n\n    b: 2,\n" + tail,
		},
		"the name in a string and a comment": {
			"export default {\n    // $schema\n    b: '$schema',\n" + tail,
			"export default {\n    // $schema\n    b: '$schema',\n" + tail,
		},
		"on one line": {
			"export default { $schema: 'x', b: 2 " + tail,
			"export default { b: 2 " + tail,
		},
	} {
		if got := WithoutKey(head+testCase[0], "$schema"); got != head+testCase[1] {
			test.Errorf("%s: got\n%s\nwant\n%s", name, got, head+testCase[1])
		}
	}
}
