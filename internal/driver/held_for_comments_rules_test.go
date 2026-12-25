//go:build cohere_rules

package driver

import (
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/system-inc/cohere/internal/testing/settings_fixture"
)

// A comment somebody wrote is still there after a run with fixes, and the finding whose fix would have deleted it says
// so, whichever of a run's ways a fix reaches a file by. Each fixture is one rule's fix that deletes a comment today:
// a rule that learns to keep it needs another rule in its place here, since a fix that keeps it holds nothing.

const (
	// commentedDebugger is a finding whose fix deletes the comment, in a run that doesn't format: the formatter moves
	// the comment out of the statement.
	commentedDebugger = "export function stop(): void {\n    debugger /* why */;\n}\n"
	// commentedCoercion is one the formatter leaves as it is.
	commentedCoercion = "export function isSet(count: number): boolean {\n    return !!(/* why */ count);\n}\n"
	// commentedTernary has a finding whose fix keeps the comment and writes commentedCoercion. That one's rule needs
	// types, so the round after meets the fix that deletes the comment, in its walk.
	commentedTernary = "export function isSet(count: number): boolean {\n" +
		"    return !(/* why */ count) ? false : true;\n}\n"

	// commentedFragment has a finding whose fix takes the empty fragment out, and only over what that leaves one whose
	// fix deletes the comment. Neither rule needs types, so the pass after meets it, over text no walk has read.
	commentedFragment      = "export const empty = <p><></></p /* why */>;\n"
	commentedFragmentFixed = "export const empty = <p></p /* why */>;\n"

	heldForItsComment = "not fixed: the fix would delete the comment `/* why */`"

	// partedCoercion has a finding held for two reasons: its fix deletes the comment beside the code, and a disable
	// comment that may be meant for the code covers another line (program.PartedCode).
	partedCoercion = "export function read(count: number): object {\n" +
		"    // cohere-disable-next-line no-implicit-coercion -- kept on purpose\n" +
		"    return {\n        isSet: !!(/* why */ count),\n    };\n}\n"
	// partedDebugger is one like it, for a run that doesn't format.
	partedDebugger = "export function stop(isDone: boolean): void {\n" +
		"    // cohere-disable-next-line no-debugger -- kept on purpose\n" +
		"    if(isDone) {\n        debugger /* why */;\n    }\n}\n"

	// partedWords is how what a finding says of the disable comment starts, and partedEnd how it ends.
	partedWords = "The disable comment on line 2 may be meant for this code, but it covers only line 3."
	partedEnd   = "If the comment is stale, delete it. Until then, --fix changes neither."
)

// commentsProject is a project of Source.ts, holding text, under the rules these fixtures break.
func commentsProject(test *testing.T, text string) string {
	test.Helper()
	return roundsProject(test, map[string]string{
		"Source.ts": text,
		"tsconfig.json": `{"compilerOptions":{"strict":true,"noEmit":true,"target":"es2022","module":"esnext",` +
			`"moduleResolution":"bundler","jsx":"preserve","lib":["ES2022"],"types":[]},` +
			`"include":["*.ts","*.tsx"],"exclude":["Cohere.ts"]}`,
		"Cohere.ts": settings_fixture.CohereTypeScript(`{"rules":{` +
			`"no-debugger":"error","no-unneeded-ternary":"error","no-implicit-coercion":"error",` +
			`"react/jsx-no-useless-fragment":"error","react/self-closing-comp":"error",` +
			`"@typescript-eslint/no-array-constructor":"error",` +
			`"@typescript-eslint/prefer-nullish-coalescing":"error",` +
			`"@typescript-eslint/consistent-generic-constructors":"error",` +
			`"structure/consistency-require-organized-imports":"error"}}`),
	})
}

func TestARunWithFixesKeepsACommentAndSaysWhy(test *testing.T) {
	test.Parallel()
	unformatted := [][]string{{"--no-format"}, {"--no-format", "--no-cache"}, {"--no-format", "--verbose"}}
	everyWay := append([][]string{{"--fix"}}, unformatted...)
	for name, row := range map[string]struct {
		file, text, fixed string
		runs              [][]string
	}{
		"a fix of the walk":           {"Source.ts", commentedCoercion, commentedCoercion, everyWay},
		"a fix of the walk after":     {"Source.ts", commentedTernary, commentedCoercion, everyWay},
		"a fix met in the pass after": {"Paragraph.tsx", commentedFragment, commentedFragmentFixed, unformatted},
	} {
		for _, arguments := range row.runs {
			test.Run(name+" "+strings.Join(append([]string{"cohere"}, arguments...), " "), func(test *testing.T) {
				test.Parallel()
				root := commentsProject(test, settledText)
				writeTree(test, root, map[string]string{
					row.file: row.text,
					// Without it a page is a type error, and lint doesn't run beside one.
					"Page.d.ts": "declare namespace JSX {\n    interface Element {}\n" +
						"    interface IntrinsicElements {\n        [name: string]: object;\n    }\n}\n",
				})
				output, exitCode := runCohereInProcess(test, root, arguments...)
				if got := readForTest(test, filepath.Join(root, row.file)); got != row.fixed {
					test.Errorf("the run left\n%s\nwant\n%s", got, row.fixed)
				}
				if said := strings.Count(output, heldForItsComment); said != 1 {
					test.Errorf("the run says why the fix is held %d times, want once", said)
				}
				if exitCode != 1 {
					test.Errorf("exit %d, want 1 for the finding that is left", exitCode)
				}
				if test.Failed() {
					test.Log(output)
				}
			})
		}
	}
}

// A file whose only fix is held is named as changing by no run, and the footer and `--json` count the fix held.
func TestACheckCountsAFixHeldForItsComment(test *testing.T) {
	test.Parallel()
	root := commentsProject(test, commentedDebugger)
	check, _ := runInProcess(test, root, nil, "--no-fix", "--no-format", "--no-cache")
	if !strings.Contains(check, heldForItsComment) || !strings.Contains(check, "⚠ 1 repair held") ||
		wouldRewrite(check, "Source.ts") {
		test.Errorf("the check doesn't count the fix held, or names the file as changing:\n%s", check)
	}
	checkJson, _ := runInProcess(test, root, nil, "--no-fix", "--no-format", "--no-cache", "--json")
	held := heldFindingsIn(test, checkJson)["Source.ts no-debugger"]
	if held.FixHeld.Reason != "the fix would delete the comment `/* why */`" || len(held.FixHeld.Runtimes) != 0 {
		test.Errorf("the finding's held fix is %+v\n%s", held.FixHeld, checkJson)
	}
	if count := summaryOfRun(test, checkJson).RepairsHeld; count != 1 {
		test.Errorf("the summary counts %d repairs held, want 1\n%s", count, checkJson)
	}
}

// A finding whose disable comment is parted from it, and whose fix would delete a comment too, says both, each once:
// the first after its message, the second as why it isn't fixed. Neither comment is lost, nor the code between them.
func TestAFindingHeldForTwoReasonsSaysEachOnce(test *testing.T) {
	test.Parallel()
	expectKept := func(test *testing.T, written string) {
		test.Helper()
		for _, kept := range []string{"cohere-disable-next-line no-implicit-coercion", "!!(/* why */ count)"} {
			if strings.Count(written, kept) != 1 {
				test.Errorf("the run left no %q:\n%s", kept, written)
			}
		}
	}
	for _, arguments := range [][]string{
		{}, {"--fix"}, {"--no-format"}, {"--no-cache"}, {"--no-fix"}, {"--no-fix", "--no-format"},
	} {
		// A run of the fix phase alone prints the fixes it held, and the disable comment's own finding is none.
		saysOfTheComment := 1
		if slices.Equal(arguments, []string{"--fix"}) {
			saysOfTheComment = 0
		}
		test.Run(strings.Join(append([]string{"cohere"}, arguments...), " "), func(test *testing.T) {
			test.Parallel()
			root := commentsProject(test, partedCoercion)
			output, exitCode := runCohereInProcess(test, root, arguments...)
			var said []string
			for line := range strings.SplitSeq(output, "\n") {
				if strings.Contains(line, partedWords) || strings.Contains(line, heldForItsComment) {
					said = append(said, line)
				}
			}
			if exitCode != 1 || len(said) != 1 || strings.Count(said[0], partedWords) != 1 ||
				!strings.Contains(said[0], partedEnd+" [no-implicit-coercion/") ||
				!strings.HasSuffix(said[0], " · "+heldForItsComment) ||
				strings.Count(output, "It covers only line 3, and line 4 has a finding") != saysOfTheComment {
				test.Errorf("exit %d, and want one line that says both, and %d of the disable comment's own:\n%s",
					exitCode, saysOfTheComment, output)
			}
			if !strings.Contains(output, "⚠ 1 repair held") {
				test.Errorf("the footer doesn't count one repair held:\n%s", output)
			}
			expectKept(test, readForTest(test, filepath.Join(root, "Source.ts")))
		})
		test.Run(strings.Join(append([]string{"cohere", "--json"}, arguments...), " "), func(test *testing.T) {
			test.Parallel()
			root := commentsProject(test, partedCoercion)
			output, _ := runInProcess(test, root, nil, append(arguments, "--json")...)
			held := heldFindingsIn(test, output)
			finding := held["Source.ts no-implicit-coercion"]
			if len(held) != 1 || finding.FixHeld.Reason != "the fix would delete the comment `/* why */`" ||
				strings.Count(finding.Message, partedWords) != 1 || !strings.HasSuffix(finding.Message, partedEnd) ||
				strings.Contains(finding.Message, "would delete") {
				test.Errorf("want one finding held for its comment, whose message says the other, got %+v\n%s", held,
					output)
			}
			if count := summaryOfRun(test, output).RepairsHeld; count != 1 {
				test.Errorf("the summary counts %d repairs held, want 1\n%s", count, output)
			}
			expectKept(test, readForTest(test, filepath.Join(root, "Source.ts")))
		})
	}
	test.Run("an editor's save", func(test *testing.T) {
		test.Parallel()
		saved, said, exitCode := runCohereWithStdin(test, inProcessRun{}, commentsProject(test, settledText),
			partedCoercion, "--fix", "--stdin-filepath", "Source.ts")
		if exitCode != 0 {
			test.Errorf("exit %d, and it said:\n%s", exitCode, said)
		}
		expectKept(test, saved)
	})
}

// An editor's save keeps the comment too, in the text it hands over and in what a first fix makes of it.
func TestASaveKeepsAComment(test *testing.T) {
	test.Parallel()
	for name, text := range map[string]string{
		"a fix of the walk":                      commentedCoercion,
		"a fix met after another fix has landed": commentedTernary,
	} {
		test.Run(name, func(test *testing.T) {
			test.Parallel()
			root := commentsProject(test, settledText)
			saved, said, exitCode := runCohereWithStdin(test, inProcessRun{}, root, text,
				"--fix", "--stdin-filepath", "Source.ts")
			if saved != commentedCoercion || exitCode != 0 {
				test.Errorf("exit %d, and the save is answered with\n%s\nwant\n%s\nit said:\n%s",
					exitCode, saved, commentedCoercion, said)
			}
		})
	}
}

// Why a fix is held is the same words from the cache as from a run without one: from the cache of each file's findings,
// after an edit to another file, and from the cache of the whole run. Each step first shows that it replayed.
func TestAHeldFixSaysWhyFromTheCache(test *testing.T) {
	test.Parallel()
	for name, row := range map[string]struct{ text, says string }{
		"held for its comment":                      {commentedDebugger, ""},
		"held for a disable comment's code as well": {partedDebugger, partedWords},
	} {
		test.Run(name, func(test *testing.T) {
			test.Parallel()
			expectHeldFixFromTheCache(test, row.text, row.says)
		})
	}
}

// expectHeldFixFromTheCache is one row of the test above: the finding of text, whose message has says in it.
func expectHeldFixFromTheCache(test *testing.T, text string, says string) {
	test.Helper()
	fixture := newRunCacheFixture(test)
	fixture.write("source/Stop.ts", text)
	fixture.commit()
	check := func(arguments ...string) (string, summaryJson) {
		output, _ := fixture.runAs(inProcessRun{}, fixture.root, nil,
			append(arguments, "--no-fix", "--no-format", "--json")...)
		return output, summaryOfRun(test, output)
	}
	findingIn := func(output string) string {
		for line := range strings.SplitSeq(output, "\n") {
			if strings.Contains(line, `"rule":"no-debugger"`) {
				return line
			}
		}
		return ""
	}

	uncached, _ := check("--no-cache")
	want := findingIn(uncached)
	if !strings.Contains(want, "\"reason\":\"the fix would delete the comment `/* why */`\"") ||
		!strings.Contains(want, says) {
		test.Fatalf("a run with no cache doesn't say why the fix is held:\n%s", uncached)
	}
	check()
	fixture.write("source/nested/b.ts", "import { a } from \"../a\";\nexport const b = a + 2;\n")
	edited, summary := check()
	if summary.Cache.Replayed || summary.Checked != 1 || summary.Cache.FilesReplayed == 0 {
		test.Fatalf("after an edit to another file %d files were checked and %d replayed, so Stop.ts's finding may "+
			"not be the cache's:\n%s", summary.Checked, summary.Cache.FilesReplayed, edited)
	}
	if got := findingIn(edited); got != want {
		test.Errorf("the finding replayed for its file is\n%s\nwant\n%s", got, want)
	}
	check()
	whole, summary := check()
	if !summary.Cache.Replayed {
		test.Fatalf("a run over an unchanged tree wasn't replayed whole:\n%s", whole)
	}
	if got := findingIn(whole); got != want {
		test.Errorf("the finding of a run replayed whole is\n%s\nwant\n%s", got, want)
	}

	fixture.runAs(inProcessRun{}, fixture.root, nil, "--no-format")
	if got := readForTest(test, filepath.Join(fixture.root, "source/Stop.ts")); got != text {
		test.Errorf("a run with fixes over the cached finding left\n%s", got)
	}
}

// A suggestion that would delete a comment is still offered. Its line says that it would, and `--json` has the comment.
func TestASuggestionThatDeletesACommentIsOfferedAndSaysSo(test *testing.T) {
	test.Parallel()
	root := commentsProject(test, "export const list: unknown[] = Array /* why */ ();\n"+
		"export const other: unknown[] = Array();\n")
	check, _ := runInProcess(test, root, nil, "--no-fix", "--no-format", "--no-cache")
	if strings.Count(check, "· suggestion, not applied: ") != 2 ||
		strings.Count(check, "It also deletes a comment.") != 1 {
		test.Errorf("the check doesn't offer both and say which deletes a comment:\n%s", check)
	}
	checkJson, _ := runInProcess(test, root, nil, "--no-fix", "--no-format", "--no-cache", "--json")
	if strings.Count(checkJson, `"deletes":["/* why */"]`) != 1 || strings.Count(checkJson, `"deletes"`) != 1 {
		test.Errorf("the comment isn't named by the one suggestion that deletes it:\n%s", checkJson)
	}
}

// A suggestion that would write the code below a `//` comment behind it isn't offered, as text or in `--json`, and the
// finding stays. The same code with a block comment has its suggestion.
func TestASuggestionThatHidesCodeIsLeftOut(test *testing.T) {
	test.Parallel()
	const source = "declare let book: { title: string } | undefined;\ndeclare const second: { title: string };\n" +
		"if (!book) %s\n    book = second;\nexport const shown = book;\n"
	for name, row := range map[string]struct {
		comment string
		offered int
	}{
		"a line comment":  {"// none yet", 0},
		"a block comment": {"/* none yet */", 1},
	} {
		test.Run(name, func(test *testing.T) {
			test.Parallel()
			root := commentsProject(test, strings.Replace(source, "%s", row.comment, 1))
			check, _ := runInProcess(test, root, nil, "--no-fix", "--no-format", "--no-cache")
			if !strings.Contains(check, "@typescript-eslint/prefer-nullish-coalescing") ||
				strings.Count(check, "· suggestion, not applied: ") != row.offered {
				test.Errorf("want the finding with %d suggestions:\n%s", row.offered, check)
			}
			checkJson, _ := runInProcess(test, root, nil, "--no-fix", "--no-format", "--no-cache", "--json")
			if strings.Count(checkJson, "book ??= second") != row.offered {
				test.Errorf("want %d suggestions that write the code:\n%s", row.offered, checkJson)
			}
		})
	}
}

// A block comment written back before other text ends where it did, so that fix is made.
func TestAFixThatMovesABlockCommentIsMade(test *testing.T) {
	test.Parallel()
	root := commentsProject(test, "export const shelf: /* by title */\nMap<string, number> = new Map();\n")
	output, exitCode := runCohereInProcess(test, root, "--no-format", "--no-cache")
	const want = "export const shelf = new Map/* by title */<string, number>();\n"
	if got := readForTest(test, filepath.Join(root, "Source.ts")); got != want || exitCode != 0 {
		test.Errorf("exit %d, and the run left\n%s\nwant\n%s\nit said:\n%s", exitCode, got, want, output)
	}
}

// The imports of a Windows file are sorted with every comment still there, since the fix writes the comments back with
// the file's own line endings.
func TestSortedImportsOfAWindowsFileKeepTheirComments(test *testing.T) {
	test.Parallel()
	windows := func(text string) string { return strings.ReplaceAll(text, "\n", "\r\n") }
	const rest = "\nexport const all = [apple, zebra];\n"
	root := commentsProject(test, windows("/* why zebra,\n   on two lines */\n"+
		"import { zebra } from './Zebra'; // striped\nimport { apple } from './Apple';\n"+rest))
	writeTree(test, root, map[string]string{
		"Apple.ts": "export const apple = 1;\n", "Zebra.ts": "export const zebra = 2;\n",
	})
	output, _ := runCohereInProcess(test, root, "--no-format", "--no-cache")
	got := readForTest(test, filepath.Join(root, "Source.ts"))
	apple, zebra := strings.Index(got, "import { apple }"), strings.Index(got, "import { zebra }")
	if apple < 0 || zebra < apple || strings.Count(got, windows("/* why zebra,\n   on two lines */")) != 1 ||
		strings.Count(got, "import { zebra } from './Zebra'; // striped\r\n") != 1 ||
		strings.Count(got, "\n") != strings.Count(got, "\r\n") || strings.Contains(output, "not fixed") {
		test.Errorf("the run left\n%q\nit said:\n%s", got, output)
	}
}
