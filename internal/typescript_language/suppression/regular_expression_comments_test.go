package suppression

import (
	"slices"
	"testing"
)

// Only a parse can tell a regular expression from a division, so the comments of a file that parses are the tree's,
// with JSX in it or without. The text reader guesses each of these wrong, or the row shows nothing.
func TestCommentsBesideASlashTheTextReaderMisreads(test *testing.T) {
	test.Parallel()
	const line = "// eslint-disable-line no-var"
	const next = "// eslint-disable-next-line no-var"
	const block = "/* eslint-disable no-var */"
	for _, row := range []struct {
		name, source string
		want         []string
	}{
		{"a quote in an expression after a condition", "if(a) /'/.test(b); " + line + "\n", []string{line}},
		{"a backtick in one", "if(a) /[`]/.test(b);\n" + next + "\nvar c = 1;\n", []string{next}},
		{"an expression after typeof", "const a = typeof /'/; " + line + "\n", []string{line}},
		{"an expression after return", "function a() { return /\"/.test(b); } " + line + "\n", []string{line}},
		{"an expression after of", "for(const a of /x'/.exec(b)) {} " + line + "\n", []string{line}},
		{"a division after an assertion", "const a = b! / 2; const c = '/'; " + line + "\n", []string{line}},
		{"a division after an object", "const a = {} / 1; " + line + "\n", []string{line}},
		{"a division after an increment", "const a = b++ / 2; " + line + "\n", []string{line}},
		{"an expression behind a no-break space", "const a =\u00a0/\"/; " + line + "\n", []string{line}},
		{"an expression behind a zero width space", "const a =\u200b/\"/; " + line + "\n", []string{line}},
		{"every comment under one", "if(a) /`/.test(b);\n" + block + "\nvar c;\n/* eslint-enable no-var */\n",
			[]string{block, "/* eslint-enable no-var */"}},

		// The other way round: text that is no comment silences nothing.
		{"an expression that holds a disable", "if(a) /[" + block + "]/.test(b);\nvar c = 1;\n", nil},
		{"a string that holds a disable", "if(a) /'/.test(b + '" + block + "');\nvar c = 1;\n", nil},
	} {
		if got := commentTexts(row.source, scanComments(row.source)); slices.Equal(got, row.want) {
			test.Errorf("%s: the text reader finds %q too, so this row shows nothing", row.name, got)
		}
		for _, fileName := range []string{"/repository/Code.ts", "/repository/View.tsx", "/repository/Plain.js"} {
			if fileName == "/repository/Plain.js" && row.name == "a division after an assertion" {
				continue // `b!` is TypeScript's own.
			}
			sourceFile := parseNamed(fileName, row.source)
			if len(sourceFile.Diagnostics()) != 0 {
				test.Errorf("%s: %q doesn't parse as %s", row.name, row.source, fileName)
			}
			if got := commentTexts(row.source, commentsOf(sourceFile)); !slices.Equal(got, row.want) {
				test.Errorf("%s: %q in %s holds the comments %q, want %q",
					row.name, row.source, fileName, got, row.want)
			}
		}
	}
}

// A range ends at its enable, on one line too, with a slash the text reader misreads before either comment.
func TestARangeBesideASlashTheTextReaderMisreads(test *testing.T) {
	test.Parallel()
	const opens = disableDebugger
	const ends = enableDebugger
	const quote = "if(a) /'/.test(b); "
	for _, row := range []struct {
		name, source string
		reported     []string
	}{
		{"behind an expression", quote + opens + " debugger; " + ends + " debugger;\n",
			[]string{"1:95 no-debugger"}},
		{"code before it too", "debugger; " + quote + opens + " debugger; " + ends + " debugger;\n",
			[]string{"1:1 no-debugger", "1:105 no-debugger"}},
		{"an expression inside it", opens + " debugger; " + quote + ends + " debugger;\n",
			[]string{"1:95 no-debugger"}},
		{"an expression before an enable on a later line",
			opens + "\ndebugger; " + quote + ends + " debugger;\n", []string{"2:62 no-debugger"}},
		{"under an expression that holds a backtick",
			"if(a) /[`]/.test(b);\n" + opens + " debugger; " + ends + " debugger;\n",
			[]string{"2:76 no-debugger"}},
		{"behind a division", "const c = a! / 2; const d = '/'; " + opens + " debugger; " + ends + " debugger;\n",
			[]string{"1:109 no-debugger"}},
		{"around several lines, opened behind an expression",
			quote + "/* cohere-disable no-debugger */\ndebugger;\nb();\n/* cohere-enable no-debugger */\ndebugger;\n",
			[]string{"5:1 no-debugger"}},
		{"around several lines, an expression among them",
			"/* cohere-disable no-debugger */\ndebugger;\nif(a) /[`']/.test(b);\n" +
				"/* cohere-enable no-debugger */\ndebugger;\n",
			[]string{"5:1 no-debugger"}},
		{"an enable that is text", quote + opens + " debugger; b('" + ends + "'); debugger;\n", []string{}},
	} {
		byText := stillReported(indexOf(row.source, scanComments(row.source)), row.source)
		if slices.Equal(byText, row.reported) {
			test.Errorf("%s: the text reader reports %v too, so this row shows nothing", row.name, byText)
		}
		for _, fileName := range []string{"/repository/Code.ts", "/repository/View.tsx"} {
			sourceFile := parseNamed(fileName, row.source)
			if len(sourceFile.Diagnostics()) != 0 {
				test.Errorf("%s: %q doesn't parse as %s", row.name, row.source, fileName)
			}
			if reported := stillReported(Build(sourceFile), row.source); !slices.Equal(reported, row.reported) {
				test.Errorf("%s: %q in %s reports %v, want %v", row.name, row.source, fileName, reported,
					row.reported)
			}
		}
	}
}

// A script's first line is no code, so a quote or two slashes on it hide no directive.
func TestDirectivesUnderAScriptsFirstLine(test *testing.T) {
	test.Parallel()
	source := "#!/usr//bin/env -S node --title='a /* b\n/* eslint-disable-next-line no-var */\nvar c = 1;\n"
	for _, fileName := range []string{"/repository/Code.ts", "/repository/Plain.js"} {
		if directives := Build(parseNamed(fileName, source)).Directives(); len(directives) != 1 {
			test.Errorf("%s: %d directives, want 1", fileName, len(directives))
		}
	}
}

// While a file is half written its directives are still honored.
func TestDirectivesOfAFileThatDoesNotParse(test *testing.T) {
	test.Parallel()
	source := "const a = ;\nconst b = 'c;\n// eslint-disable-next-line no-var\nvar d = 1;\n"
	sourceFile := parseNamed("/repository/Code.ts", source)
	if len(sourceFile.Diagnostics()) == 0 {
		test.Fatal("the source parses, so this proves nothing")
	}
	if directives := Build(sourceFile).Directives(); len(directives) != 1 {
		test.Errorf("%d directives, want 1", len(directives))
	}
}
