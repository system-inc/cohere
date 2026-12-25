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
