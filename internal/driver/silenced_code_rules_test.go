//go:build cohere_rules

package driver

import (
	"fmt"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/system-inc/cohere/internal/testing/settings_fixture"
)

// silencedCodeRow is one source whose comments cover code that formatting would move away from them.
type silencedCodeRow struct {
	name, fileName, source string
	// fixed is what the rules make of it without formatting it, or empty where they change nothing.
	fixed string
	// pair is the source as the words tell a person to write it.
	pair string
}

// silencedCodeSays is what the run says at such a comment.
const silencedCodeSays = "This file isn't formatted, because that would move the code this comment covers on line "

// silencedCodeRows is every shape of formatting that parts a comment from its code.
func silencedCodeRows() []silencedCodeRow {
	const debuggerNext = "cohere-disable-next-line no-debugger -- kept on purpose"
	const templateNext = "cohere-disable-next-line prefer-template -- kept on purpose"
	const typedRule = "@typescript-eslint/no-unnecessary-template-expression"
	around := func(rules string, source string) string {
		return "/* cohere-disable " + rules + " -- why */\n" + source + "/* cohere-enable " + rules + " -- why */\n"
	}
	block := "if(pick(word)) { debugger; }\n"
	words := "'a few words, and more of them, that make this line longer than a line may be'"
	joined := "record([word, " + words + ", 'total ' + width, 'and some more of them', word, word]);\n"
	typed := "record([word, " + words + ", `${word}`, 'and some more of them', word, word, word]);\n"
	object := "record({ first: " + words + ", second: word, third: 'total ' + width, fourth: word });\n"
	element := "<section title=\"a title long enough to make this line break, with more words in it\" id=\"first\">" +
		"<div title=\"empty on purpose\"></div></section>\n"
	inPage := func(source string) string {
		return "export const view = (\n    <main>\n        " + source + "    </main>\n);\n"
	}
	// opened is a page with an element whose opening tag has the code, and the comment behind it on that line.
	opened := func(name string, element string) silencedCodeRow {
		const comment = "{/* cohere-disable-line prefer-template -- kept */}"
		return silencedCodeRow{
			name: "an opening tag, " + name, fileName: "Probe.tsx",
			source: inPage(strings.Replace(element, "COMMENT", comment, 1)),
			pair:   around("prefer-template", inPage(strings.Replace(element, "COMMENT", "", 1))),
		}
	}
	const tag = "<p title={'total ' + width}>"
	const below = "\n            <b>one</b>\n        </p>\n"
	return []silencedCodeRow{
		opened("a space", tag+" COMMENT"+below),
		opened("a space somebody wrote", tag+"{' '}COMMENT"+below),
		opened("a space and a note before it", tag+" {/* a note */} COMMENT"+below),
		opened("a space and a note behind it", tag+" COMMENT {/* a note */}"+below),
		opened("text", tag+"zero COMMENT"+below),
		opened("text without a space", tag+"zeroCOMMENT"+below),
		opened("a value", tag+"{word}COMMENT"+below),
		opened("an element", tag+"<i>zero</i>COMMENT"+below),
		opened("a child's opening tag", tag+"<i>COMMENT\n                zero\n            </i>\n        </p>\n"),
		opened("all on one line", tag+" COMMENT <b>one</b> <i>some words that make this line too "+
			"long for one</i></p>\n"),
		opened("a tag too long for a line", "<p id=\"a name that makes this tag longer\" lang=\"than a line may be\" "+
			"title={'total ' + width}> COMMENT"+below),
		opened("a fragment in another attribute", "<p title={'total ' + width} data-view={<> COMMENT\n            "+
			"<b>one</b>\n        </>}>two</p>\n"),
		{name: "a block", source: "// " + debuggerNext + "\n" + block, pair: around("no-debugger", block)},
		{name: "a block, for its own line", source: strings.TrimSuffix(block, "\n") +
			" // cohere-disable-line no-debugger -- kept on purpose\n", pair: around("no-debugger", block)},
		{name: "a comment that names no rule", source: "// cohere-disable-next-line\n" + block,
			pair: around("no-debugger", block)},
		{name: "a long line", source: "// " + templateNext + "\n" + joined, pair: around("prefer-template", joined)},
		{name: "a rule that needs types", source: "// cohere-disable-next-line " + typedRule + " -- kept\n" + typed,
			pair: around(typedRule, typed)},
		{name: "two statements", source: "// " + debuggerNext + "\nrecord(1); debugger;\n",
			pair: around("no-debugger", "record(1); debugger;\n")},
		{name: "two findings, one that stays", source: "// " + templateNext + "\nif(pick('one ' + width)) { " +
			"record('total ' + width); }\n",
			pair: around("prefer-template", "if(pick('one ' + width)) { record('total ' + width); }\n")},
		{name: "a comment for two rules", source: "// cohere-disable-next-line no-debugger, prefer-template -- kept\n" +
			"if(pick('one ' + width)) { debugger; }\n",
			pair: around("no-debugger, prefer-template", "if(pick('one ' + width)) { debugger; }\n")},
		{name: "a declaration of two", source: "// " + templateNext + "\nexport const first = 1, second = 'total ' + " +
			"width;\n",
			fixed: "// " + templateNext + "\nexport const first = 1; export const second = 'total ' + width;\n",
			pair:  around("prefer-template", "export const first = 1; export const second = 'total ' + width;\n")},
		{name: "an object", source: "// " + templateNext + "\n" + object, pair: around("prefer-template", object)},
		{name: "an element", fileName: "Probe.tsx",
			source: inPage("{/* cohere-disable-next-line react/self-closing-comp -- kept */}\n        " + element),
			pair:   around("react/self-closing-comp", inPage(element))},
		{name: "behind a brace", source: "if(pick('total ' + width)) { // cohere-disable-line prefer-template -- " +
			"kept\n    record(1);\n}\n",
			pair: around("prefer-template", "if(pick('total ' + width)) { record(1); }\n")},
		{name: "beside a fix above it", source: "export const other = 'other ' + width;\n// " + debuggerNext + "\n" +
			block, fixed: "export const other = `other ${  width}`;\n// " + debuggerNext + "\n" + block,
			pair: "export const other = `other ${width}`;\n" + around("no-debugger", block)},
		{name: "a rule that needs types, beside a fix above it", source: "export const other = 'other ' + width;\n" +
			"// cohere-disable-next-line " + typedRule + " -- kept\n" + typed,
			fixed: "export const other = `other ${  width}`;\n// cohere-disable-next-line " + typedRule + " -- kept\n" +
				typed,
			pair: "export const other = `other ${width}`;\n" + around(typedRule, typed)},
		{name: "a rule that needs types, a stale name beside it and a stale comment below",
			source: "// cohere-disable-next-line no-debugger, " + typedRule + " -- kept\n" + typed +
				"record(1); // cohere-disable-line no-debugger -- stale\n",
			fixed: "// cohere-disable-next-line " + typedRule + " -- kept\n" + typed + "record(1); \n",
			pair:  around(typedRule, typed) + "record(1);\n"},
		{name: "a rule that needs types, and the same comment above it that is stale",
			source: "// cohere-disable-next-line " + typedRule + " -- kept\nrecord(1);\n" +
				"// cohere-disable-next-line " + typedRule + " -- kept\n" + typed,
			fixed: "record(1);\n// cohere-disable-next-line " + typedRule + " -- kept\n" + typed,
			pair:  "record(1);\n" + around(typedRule, typed)},
		{name: "a rule that needs types, beside a fix on its line", source: "// cohere-disable-next-line " + typedRule +
			" -- kept\nrecord([" + words + ", 'total ' + width, `${word}`, 'and some more of them', word]);\n",
			fixed: "// cohere-disable-next-line " + typedRule + " -- kept\nrecord([" + words +
				", `total ${  width}`, `${word}`, 'and some more of them', word]);\n",
			pair: around(typedRule, "record(["+words+
				", `total ${width}`, `${word}`, 'and some more of them', word]);\n")},
	}
}

// TestFormattingLeavesAFileWhoseCommentItWouldPartFromItsCode: the code and the comment stay as they were in a whole
// run, in a second one that replays what the first found, with `--fix`, and on an editor's save. The rules' own fixes
// land. Without the comment the same code is fixed, and written as the words say, it is formatted and stays.
func TestFormattingLeavesAFileWhoseCommentItWouldPartFromItsCode(test *testing.T) {
	test.Parallel()
	for _, row := range silencedCodeRows() {
		test.Run(row.name, func(test *testing.T) {
			test.Parallel()
			fileName := row.fileName
			if fileName == "" {
				fileName = "Probe.ts"
			}
			head := partedCodeSetup + partedCodeHelpers
			want := head + row.source
			if row.fixed != "" {
				want = head + row.fixed
			}
			expect := func(way string, got string) {
				test.Helper()
				if got != want {
					test.Errorf("%s wrote\n%s\nwant\n%s", way, got, want)
				}
			}

			root := partedCodeProject(test, fileName, partedCodeHelpers+row.source)
			path := filepath.Join(root, fileName)
			output, _ := runInProcess(test, root, nil, "--no-fix")
			if readForTest(test, path) != head+row.source || strings.Count(output, silencedCodeSays) != 1 {
				test.Errorf("--no-fix should say it once, and write nothing:\n%s", output)
			}
			for _, way := range []string{"a whole run", "a second run"} {
				output, code := runCohereInProcess(test, root)
				expect(way, readForTest(test, path))
				if code != 1 || strings.Count(output, silencedCodeSays) != 1 {
					test.Errorf("%s exited %d and should say once why the file isn't formatted:\n%s", way, code, output)
				}
			}

			root = partedCodeProject(test, fileName, partedCodeHelpers+row.source)
			runCohereInProcess(test, root, "--fix")
			expect("--fix", readForTest(test, filepath.Join(root, fileName)))
			saved, errors, _ := runCohereWithStdin(test, inProcessRun{}, root, head+row.source, "--fix", "--format",
				"--stdin-filepath", fileName)
			expect("a save", saved)
			if strings.Count(errors, silencedCodeSays) != 1 {
				test.Errorf("a save should say it once:\n%s", errors)
			}

			root = partedCodeProject(test, fileName, partedCodeHelpers+row.pair)
			path = filepath.Join(root, fileName)
			output, _ = runCohereInProcess(test, root)
			once := readForTest(test, path)
			if once == head+row.pair || strings.Contains(output, silencedCodeSays) ||
				strings.Contains(output, "unused-disable") || strings.Contains(output, "require-description") {
				test.Errorf("written as told, the file should be formatted and settled:\n%s\n%s", once, output)
			}
			covered := []string{"debugger;", "'total ' + width", "`${word}`", "></div>"}
			for _, kept := range covered {
				if strings.Contains(row.pair, kept) != strings.Contains(once, kept) {
					test.Errorf("written as told, the file lost or gained %q:\n%s", kept, once)
				}
			}
			runCohereInProcess(test, root)
			if twice := readForTest(test, path); twice != once {
				test.Errorf("a second run changed the file from\n%s\nto\n%s", once, twice)
			}

			withoutComment := strings.ReplaceAll(row.source, "cohere-disable", "a")
			root = partedCodeProject(test, fileName, partedCodeHelpers+withoutComment)
			runCohereInProcess(test, root)
			written := readForTest(test, filepath.Join(root, fileName))
			if slices.ContainsFunc(covered, func(code string) bool { return strings.Contains(written, code) }) {
				test.Errorf("without its comment the code wasn't fixed, so the row shows nothing:\n%s", written)
			}
		})
	}
}

// TestAFileWhoseCommentsKeepTheirCodeIsFormatted is the other side: each of these is formatted, and nothing is said.
func TestAFileWhoseCommentsKeepTheirCodeIsFormatted(test *testing.T) {
	test.Parallel()
	const next = "// cohere-disable-next-line prefer-template -- kept\n"
	const line = " // cohere-disable-line prefer-template -- kept"
	inPage := func(element string) string {
		return "export const view = (\n    <main>\n        " + element + "\n    </main>\n);\n"
	}
	for _, row := range []struct{ name, source, want string }{
		{"the code stays on the line", next + "record( 'total '+width )\n", next + "record('total ' + width);\n"},
		{"the code stays before the comment", "record( 'total '+width )" + line + "\n",
			"record('total ' + width);" + line + "\n"},
		{"other code on the line moves", next + "record('total ' + width, function() { debugger; record(1); });\n",
			next + "record('total ' + width, function() {\n    record(1);\n});\n"},
		{"other code on the line moves, with a fix on both sides", next + "debugger; record('total ' + width, " +
			"function() { debugger; record(1); });\n",
			next + "record('total ' + width, function() {\n    record(1);\n});\n"},
		{"above an opening tag with a space behind it", inPage("{/* cohere-disable-next-line prefer-template " +
			"-- kept */}\n<p title={'total ' + width}> \n<b>one</b></p>"),
			inPage("{/* cohere-disable-next-line prefer-template -- kept */}\n        <p title={'total ' + width}>\n" +
				"            <b>one</b>\n        </p>")},
		{"both lines move down", "record( [ word,word ] );record(1);\n" + next + "record( 'total '+width );\n",
			"record([word, word]);\nrecord(1);\n" + next + "record('total ' + width);\n"},
		{"quotes and signs change", next + "record( \"total \"+(width) )\n", next + "record('total ' + width);\n"},
		{"an exponent loses its plus below it", next + "record( 'total '+width );\nrecord( 1e+10 );\n",
			next + "record('total ' + width);\nrecord(1e10);\n"},
		{"an exponent loses its plus above it", "record( 1e+10 );\n" + next + "record( 'total '+width );\n",
			"record(1e10);\n" + next + "record('total ' + width);\n"},
		{"an attribute stops spelling out its quotes", next + "record( 'total '+width );\nexport const view = " +
			"<p title=\"say &quot;hi&quot; now\">one</p>;\n",
			next + "record('total ' + width);\nexport const view = <p title='say \"hi\" now'>one</p>;\n"},
		{"an attribute stops spelling out its apostrophe", next + "record( 'total '+width );\nexport const view = " +
			"<p title='it&apos;s here'>one</p>;\n",
			next + "record('total ' + width);\nexport const view = <p title=\"it's here\">one</p>;\n"},
		{"a stale comment above code that moves", next + "if(pick(word)) { record(1); }\n",
			"if(pick(word)) {\n    record(1);\n}\n"},
		{"a pair around code that moves", "/* cohere-disable prefer-template -- kept */\nif(pick(word)) { " +
			"record('total ' + width); }\n/* cohere-enable prefer-template -- kept */\n",
			"/* cohere-disable prefer-template -- kept */\nif(pick(word)) {\n    record('total ' + width);\n}\n" +
				"/* cohere-enable prefer-template -- kept */\n"},
	} {
		test.Run(row.name, func(test *testing.T) {
			test.Parallel()
			root := partedCodeProject(test, "Probe.tsx", partedCodeHelpers+row.source)
			output, _ := runCohereInProcess(test, root)
			written := readForTest(test, filepath.Join(root, "Probe.tsx"))
			got := strings.TrimPrefix(written, partedCodeSetup+partedCodeHelpers)
			if got != row.want || strings.Contains(output, silencedCodeSays) {
				test.Errorf("wrote\n%s\nwant\n%s\n%s", got, row.want, output)
			}
			head := partedCodeSetup + partedCodeHelpers
			saved, errors, _ := runCohereWithStdin(test, inProcessRun{}, root, head+row.source, "--fix", "--format",
				"--stdin-filepath", "Probe.tsx")
			if saved != head+row.want || strings.Contains(errors, silencedCodeSays) {
				test.Errorf("a save wrote\n%s\nwant\n%s\n%s", saved, head+row.want, errors)
			}
		})
	}
}

// TestFormattingIsHeldWhereTheGuardHoldsAFix settles a file again, without the fix that would leave a type error
// (typeGuard). A comment in it keeps its code then too, and one whose code stays holds nothing.
func TestFormattingIsHeldWhereTheGuardHoldsAFix(test *testing.T) {
	test.Parallel()
	const next = "// cohere-disable-next-line prefer-const -- kept on purpose\n"
	const block = next + "if(Date.now() > 1) { let kept = 1; Math.abs(kept); }\n"
	for _, row := range []struct{ name, source, want string }{
		{"the code would move", block + guardedOwns, block + guardedOwns},
		{"only code beside it moves, which a rule fixes", next + "let kept = 1; export interface TakerInterface { " +
			"take(value: string): void }\nexport const used = kept;\n" + guardedOwns,
			next + "let kept = 1;\nexport interface TakerInterface {\n    take: (value: string) => void;\n}\n" +
				"export const used = kept;\n" + guardedOwnsFormatted},
	} {
		test.Run(row.name, func(test *testing.T) {
			test.Parallel()
			root := writeGuardedProject(test, map[string]string{"Owns.ts": row.source})
			output, _ := runCohereInProcess(test, root)
			if written := readForTest(test, filepath.Join(root, "Owns.ts")); written != row.want {
				test.Errorf("wrote\n%s\nwant\n%s\n%s", written, row.want, output)
			}
			isHeld := row.source == row.want
			if strings.Contains(output, silencedCodeSays) != isHeld || !strings.Contains(output, "not fixed: ") {
				test.Errorf("want the fix held, and the formatting held: %t\n%s", isHeld, output)
			}
		})
	}
}

// TestAFileLeftUnformattedFailsTheRun counts what is said of it as a finding, in each run, where nothing else is wrong.
func TestAFileLeftUnformattedFailsTheRun(test *testing.T) {
	test.Parallel()
	const source = "// cohere-disable-next-line prefer-const -- kept\n" +
		"if(Date.now() > 1) { let kept = 1; Math.abs(kept); }\n"
	root := writeGuardedProject(test, map[string]string{"Code.ts": source})
	for _, arguments := range [][]string{nil, nil, {"--no-fix"}, {"--no-cache"}} {
		output, code := runCohereInProcess(test, root, arguments...)
		if code != 1 || !strings.Contains(output, " 1 finding ") || strings.Count(output, silencedCodeSays) != 1 {
			test.Errorf("a run with %v exited %d, want 1 and one finding:\n%s", arguments, code, output)
		}
		if written := readForTest(test, filepath.Join(root, "Code.ts")); written != source {
			test.Errorf("a run with %v wrote\n%s\nwant\n%s", arguments, written, source)
		}
	}
}

// TestAFileWithAByteOrderMarkKeepsItsCode counts places without the mark, in each way of running. The mark is
// unicode-bom's to take, which it does in a file left unformatted too, and with that rule off the mark stays.
func TestAFileWithAByteOrderMarkKeepsItsCode(test *testing.T) {
	test.Parallel()
	const mark = "\ufeff"
	const block = "if(Date.now() > 1) { debugger; } "
	const held = block + "// cohere-disable-line no-debugger -- kept\n" + partedCodeSetup + partedCodeHelpers
	const next = partedCodeSetup + partedCodeHelpers + "// cohere-disable-next-line prefer-template -- kept\n"
	comment := fmt.Sprintf("Code.ts:1:%d", len(block)+1)
	// at is where the run says it, and empty where the file is formatted.
	for _, row := range []struct{ name, source, fixed, at string }{
		{"the code would move", held, held, comment},
		{"the code would move, with a fix below it", held + "export const other = 'other ' + width;\n",
			held + "export const other = `other ${  width}`;\n", comment},
		{"the code stays, with a fix on both sides", next + "debugger; record('total ' + width, function() { " +
			"debugger; record(1); });\n", next + "record('total ' + width, function() {\n    record(1);\n});\n", ""},
	} {
		for severity, kept := range map[string]string{"off": mark, "error": ""} {
			project := func(test *testing.T) string {
				root := partedCodeProject(test, "Code.ts", "")
				writeTree(test, root, map[string]string{
					"Code.ts": mark + row.source,
					"Cohere.ts": settings_fixture.CohereTypeScript(`{"extends":"./NexusCohere.jsonc","rules":{` +
						`"no-debugger":"error","prefer-template":"error","unicode-bom":"` + severity + `"}}`),
				})
				return root
			}
			for _, way := range []string{"--no-fix", "--fix", "--no-cache", "a save"} {
				test.Run(row.name+", unicode-bom "+severity+", "+way, func(test *testing.T) {
					test.Parallel()
					root, want := project(test), kept+row.fixed
					var written string
					var output string
					between := " - "
					if way == "a save" {
						between = ": "
						written, output, _ = runCohereWithStdin(test, inProcessRun{}, root, mark+row.source, "--fix",
							"--format", "--stdin-filepath", "Code.ts")
					} else {
						output, _ = runCohereInProcess(test, root, way)
						written = readForTest(test, filepath.Join(root, "Code.ts"))
					}
					if way == "--no-fix" {
						want = mark + row.source
					}
					if written != want {
						test.Errorf("wrote\n%q\nwant\n%q\n%s", written, want, output)
					}
					isHeld := row.at != ""
					if strings.Contains(output, silencedCodeSays) != isHeld ||
						isHeld && !strings.Contains(output, row.at+between+silencedCodeSays) {
						test.Errorf("want it said at %q, and nowhere if that is empty:\n%s", row.at, output)
					}
				})
			}
		}
	}
}
