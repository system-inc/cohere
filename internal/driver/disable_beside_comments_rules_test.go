//go:build cohere_rules

package driver

import (
	"path/filepath"
	"strings"
	"testing"
)

// TestADisableBesideAnotherCommentKeepsItsCode formats a line whose comment is in use, with another comment beside it,
// between it and the code, or in the code. The code and the comment stay in a whole run, and a second one changes
// nothing. A row whose comment silences nothing as it starts would show nothing, so it fails.
func TestADisableBesideAnotherCommentKeepsItsCode(test *testing.T) {
	test.Parallel()
	const line = "cohere-disable-line prefer-template -- kept on purpose"
	const next = "cohere-disable-next-line prefer-template -- kept on purpose"
	const other = "cohere-disable-line no-debugger -- kept too"
	const block = "if(pick(word)) { record('total ' + width); }"
	const list = "record([word, word, word, 'total ' + width, word, 'some more words', 'and enough of them to make " +
		"this line break in two', word, word]"
	const element = "<b title={'total ' + width}>one</b>"
	inPage := func(children string) string {
		return "export const view = (\n    <main title=\"a title\">\n        " + children + "\n    </main>\n);\n"
	}
	for _, row := range []struct{ name, source string }{
		{"a note between", block + " /* note */ // " + line + "\n"},
		{"two notes between", block + " /* note */ /* more */ // " + line + "\n"},
		{"a note between and a block comment", block + " /* note */ /* " + line + " */\n"},
		{"a note behind", block + " /* " + line + " */ /* note */\n"},
		{"a line comment behind", block + " /* " + line + " */ // a note of its own\n"},
		{"notes on both sides", block + " /* note */ /* " + line + " */ // a note of its own\n"},
		{"another disable between", "if(pick(word)) { debugger; record('total ' + width); } /* " + other + " */ // " +
			line + "\n"},
		{"a note between, before more code", block + " /* note */ // " + line + "\nrecord(1);\n"},
		{"a note in front of the code", "/* " + line + " */ /* note */ " + block + "\n"},
		{"a note in the block", "if(pick(word)) { /* note */ record('total ' + width); /* more */ } // " + line + "\n"},
		{"a note before the block", "if(pick(word)) /* note */ { record('total ' + width); } /* more */ // " + line +
			"\n"},
		{"a note behind a brace", "if(pick('total ' + width)) { /* note */ // " + line + "\n    record(1);\n}\n"},
		{"a note behind the comment behind a brace", "if(pick('total ' + width)) { /* " + line + " */ // note\n" +
			"    record(1);\n}\n"},
		{"a note behind a bracket", "record('total ' + width, [ /* note */ // " + line + "\n    record,\n    pick,\n" +
			"]);\n"},
		{"a note between, behind a long line", list + "); /* note */ // " + line + "\n"},
		{"a note between, behind an argument", "record(\n    pick(word) ? [word, 'total ' + width, 'words that make " +
			"this long', 'and some more', word] : word, /* note */ // " + line + "\n    word,\n);\n"},
		{"above, a line comment behind it", "/* " + next + " */ // a note of its own\n" + block + "\n"},
		{"above, a note behind it", "/* " + next + " */ /* note */\n" + block + "\n"},
		{"above, a note in front of it", "/* note */ // " + next + "\n" + block + "\n"},
		{"above, a note in front of the code", "// " + next + "\n/* note */ " + block + "\n"},
		{"above, a line comment behind the code", "// " + next + "\n" + block + " // a note\n"},
		{"above, a note in the block", "// " + next + "\nif(pick(word)) { /* note */ record('total ' + width); }\n"},
		{"above, a note in a long line", "// " + next + "\nrecord([word, /* note */ 'some words that make this line " +
			"long', word, word, 'total ' + width, /* more */ word, word, word, word]);\n"},
		{"above, a line comment behind a long line", "// " + next + "\n" + list + "); // a note\n"},
		{"above a property, a note behind it", "record({\n    /* " + next + " */ /* note */\n    total: () => { " +
			"return 'total ' + width; },\n    size: 1,\n});\n"},
		{"above a class member, a note in front of it", "export class Holder {\n    /* note */ // " + next +
			"\n    read() { return 'total ' + width; }\n}\n"},
		{"behind a class member, a note between", "export class Holder {\n    read() { return 'total ' + width; } " +
			"/* note */ // " + line + "\n}\n"},
		{"an element, a note between", inPage(`<section title="a title long enough to break this line in two" id="a">` +
			element + "</section>{/* note */}{/* " + line + " */}")},
		{"an element, a note between with spaces", inPage(`<section title="a title long enough to break this line" ` +
			`id="a">` + element + "</section> {/* note */} {/* " + line + " */}")},
		{"an element, a note behind", inPage(`<section title="a title long enough to break this line in two" id="a">` +
			element + "</section>{/* " + line + " */}{/* note */}")},
		{"an element behind a note", inPage("{/* " + line + ` */}{/* note */}<section title="a title long enough to ` +
			`break this line" id="a">` + element + "</section>")},
		{"above an element, a note behind it", inPage("{/* " + next + " */}{/* note */}\n        " +
			`<section title="a title long enough to break this line in two and then some" id="a">` + element +
			"</section>")},
		{"behind an opening tag, a note between", "export const view = (\n    <main title={'total ' + width}>{/* " +
			"note */}{/* " + line + " */}\n        <b>one</b>\n    </main>\n);\n"},
	} {
		test.Run(row.name, func(test *testing.T) {
			test.Parallel()
			source := partedCodeHelpers + row.source
			root := partedCodeProject(test, "Probe.tsx", source)
			path := filepath.Join(root, "Probe.tsx")
			output, _ := runInProcess(test, root, nil, "--lint", "--no-fix", "--no-cache")
			if strings.Contains(output, "prefer-template") {
				test.Fatalf("the comment isn't in use as the row starts, so the row shows nothing:\n%s", output)
			}
			runCohereInProcess(test, root, "--format-only", "Probe.tsx")
			output, _ = runCohereInProcess(test, root)
			once := readForTest(test, path)
			if !strings.Contains(once, "'total ' + width") || !strings.Contains(once, "prefer-template -- kept") {
				test.Errorf("the run lost the comment or its code:\n%s\n%s", once, output)
			}
			if strings.Contains(source, "debugger;") && !strings.Contains(once, "debugger;") {
				test.Errorf("the run lost what the other comment covers:\n%s\n%s", once, output)
			}
			if once == partedCodeSetup+source {
				test.Errorf("the file wasn't formatted, so nothing was parted:\n%s", once)
			}
			runCohereInProcess(test, root)
			if twice := readForTest(test, path); twice != once {
				test.Errorf("a second run changed the file from\n%s\nto\n%s", once, twice)
			}
		})
	}
}
