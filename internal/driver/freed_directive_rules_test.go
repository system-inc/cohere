//go:build cohere_rules

package driver

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// Formatting never hides a type error, whichever run does it (#p7p4dwt). Each file has one, under a `@ts-ignore` that a
// line in between keeps from it, and after any run that writes, a check still reports the error.
func TestNoRunThatFormatsHidesATypeError(test *testing.T) {
	test.Parallel()
	const code = "export const count: number = 'a';\n"
	for name, text := range map[string]string{
		"a needless format-ignore":              "// @ts-ignore\n/* cohere-format-ignore: why */\n" + code,
		"a needless format-ignore, no reason":   "// @ts-ignore\n/* cohere-format-ignore */\n" + code,
		"a no-break space before words":         "// @ts-ignore\n\u00a0// words\n" + code,
		"a no-break space after a block":        "// @ts-ignore\n/* words */\u00a0\n" + code,
		"a line that holds a no-break space":    "// @ts-ignore\n\u00a0\n" + code,
		"a no-break space and unformatted code": "// @ts-ignore\n\u00a0// words\nexport const count:number   = 'a'\n",
	} {
		for _, writes := range [][]string{{"--format-only"}, {"--fix"}, {}} {
			test.Run(name+strings.Join(writes, ""), func(test *testing.T) {
				test.Parallel()
				requireTypeErrorOutlives(test, text, writes)
			})
		}
	}
	// Taking out a disable comment that silences nothing is lint's fix, so only the formatter is asked.
	requireTypeErrorOutlives(test, "// @ts-ignore\n\u00a0// cohere-disable-next-line no-var -- why\n"+code,
		[]string{"--format-only"})
}

// requireTypeErrorOutlives requires the type error in text to be there after a run that writes, and after another.
func requireTypeErrorOutlives(test *testing.T, text string, writes []string) {
	test.Helper()
	root := plantedFormatProject(test, map[string]string{"Source.ts": text})
	for range 2 {
		runCohereInProcess(test, root, writes...)
	}
	output, code := runCohereInProcess(test, root, "--no-fix")
	if code != 1 || !strings.Contains(output, "error TS2322") || strings.Contains(output, "This is a bug in cohere") {
		written, readError := os.ReadFile(filepath.Join(root, "Source.ts"))
		test.Errorf("after %v, over %q (%v), a check exited %d, want 1 and the type error:\n%s", writes, written,
			readError, code, output)
	}
}

// A file formatting would hide a type error in is a finding at its directive, and is left as it is. A file with no type
// error yet is said too, since the formatter can't tell.
func TestAFileFormattingWouldHideATypeErrorInIsAFinding(test *testing.T) {
	test.Parallel()
	const text = "export const first = 1;\n// @ts-ignore\n\u00a0// words\nexport const count:number = 2;\n"
	root := plantedFormatProject(test, map[string]string{"Source.ts": text})
	source := filepath.Join(root, "Source.ts")
	runCohereInProcess(test, root, "--format-only")
	for _, arguments := range [][]string{{}, {}, {"--no-fix"}, {"--no-cache"}, {"--format-only"}} {
		output, code := runCohereInProcess(test, root, arguments...)
		said := source + ":2:1 - the formatter could not check this file: " +
			"it holds a `@ts-ignore` that a line in between keeps from the code below"
		if code != 1 || strings.Count(output, said) != 1 {
			test.Errorf("%v exited %d, want 1 and once %q:\n%s", arguments, code, said, output)
		}
	}
	// Lint's own fixes may land, and the formatting doesn't.
	written, readError := os.ReadFile(source)
	if readError != nil || !strings.Contains(string(written), "// @ts-ignore\n\u00a0// words\n") {
		test.Errorf("the file is now %q (%v), want the no-break space as it was", written, readError)
	}
}

// A needless format-ignore that keeps a `@ts-ignore` from the code below is still reported by a run that writes, with
// why it stays.
func TestANeedlessFormatIgnoreThatStaysSaysWhy(test *testing.T) {
	test.Parallel()
	root := plantedFormatProject(test, map[string]string{
		"Source.ts": "// @ts-ignore\n/* cohere-format-ignore: why */\nexport const count: number = 2;\n",
	})
	const said = "Source.ts:2:1 - format ignore over a node the formatter prints the same. It stays, since " +
		"without it the `@ts-ignore` above would silence type errors in the code below " +
		"[format/ignore-over-formatted-node]"
	for _, arguments := range [][]string{{"--verbose"}, {"--verbose", "--no-fix"}} {
		if output, code := runCohereInProcess(test, root, arguments...); code != 1 || !strings.Contains(output, said) {
			test.Errorf("%v exited %d, want 1 and %q:\n%s", arguments, code, said, output)
		}
	}
}
